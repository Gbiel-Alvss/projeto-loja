import { useRef, useState } from 'react'
import { ApiError, streamPerguntaIA } from '../api'

interface Props {
  apiKey: string
}

interface MensagemChat {
  id: number
  role: 'user' | 'assistant'
  content: string
  meta?: string
}

export function ChatIATab({ apiKey }: Props) {
  const [sessionId, setSessionId] = useState('painel-1')
  const [pergunta, setPergunta] = useState('')
  const [mensagens, setMensagens] = useState<MensagemChat[]>([])
  const [statusAtual, setStatusAtual] = useState('')
  const [erro, setErro] = useState('')
  const [streaming, setStreaming] = useState(false)
  const abortRef = useRef<AbortController | null>(null)

  const parar = () => {
    abortRef.current?.abort()
    abortRef.current = null
    setStreaming(false)
    setStatusAtual('Stream interrompido pelo usuário.')
  }

  const enviar = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!pergunta.trim() || streaming) return
    if (!apiKey) {
      setErro('Informe a API Key (perfil admin) na barra superior para usar o assistente IA.')
      return
    }

    const textoUsuario = pergunta.trim()
    setPergunta('')
    setErro('')
    setStatusAtual('Conectando ao stream SSE...')
    setStreaming(true)

    const userMsgId = Date.now()
    const assistantMsgId = userMsgId + 1
    setMensagens((prev) => [
      ...prev,
      { id: userMsgId, role: 'user', content: textoUsuario },
      { id: assistantMsgId, role: 'assistant', content: '' },
    ])

    const controller = new AbortController()
    abortRef.current = controller

    try {
      await streamPerguntaIA(apiKey, textoUsuario, sessionId.trim(), controller.signal, {
        onStatus: ({ step, tool }) => {
          if (step === 'cache') {
            setStatusAtual('Semantic Cache hit (tenant isolado)')
          } else if (tool) {
            setStatusAtual(`Executando tool: ${tool}...`)
          } else if (step) {
            setStatusAtual(step)
          }
        },
        onDelta: (delta) => {
          setStatusAtual('Gerando resposta...')
          setMensagens((prev) =>
            prev.map((m) => (m.id === assistantMsgId ? { ...m, content: m.content + delta } : m)),
          )
        },
        onDone: ({ cached }) => {
          setStatusAtual('')
          setMensagens((prev) =>
            prev.map((m) =>
              m.id === assistantMsgId ? { ...m, meta: cached ? 'Semantic Cache (hit)' : 'Gemini SSE (live)' } : m,
            ),
          )
        },
        onError: (msg) => {
          setErro(msg)
          setStatusAtual('')
        },
      })
    } catch (err) {
      if ((err as Error).name !== 'AbortError') {
        const msg = err instanceof ApiError ? `[${err.status}] ${err.message}` : 'Falha na conexão SSE'
        setErro(msg)
        setStatusAtual('')
      }
    } finally {
      abortRef.current = null
      setStreaming(false)
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-900/70 px-4 py-3">
        <div>
          <h2 className="text-sm font-semibold uppercase tracking-wider text-slate-300">
            Assistente IA — Streaming SSE (POST /ia/perguntar/stream)
          </h2>
          <p className="text-xs text-slate-400">
            Consome eventos tipados (<code className="text-indigo-300">status</code>,{' '}
            <code className="text-indigo-300">delta</code>, <code className="text-indigo-300">done</code>,{' '}
            <code className="text-indigo-300">error</code>) via <code className="text-indigo-300">fetch + ReadableStream</code>.
          </p>
        </div>
        <label className="flex items-center gap-2 text-xs text-slate-300">
          Session ID:
          <input
            value={sessionId}
            onChange={(e) => setSessionId(e.target.value)}
            className="w-36 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-100"
          />
        </label>
      </div>

      <div className="min-h-[320px] max-h-[460px] space-y-3 overflow-y-auto rounded-xl border border-slate-800 bg-slate-950 p-4">
        {mensagens.length === 0 && (
          <p className="text-center text-sm text-slate-500">
            Pergunte algo como: &ldquo;Qual o faturamento atual e quais os termos mais buscados sem resultado?&rdquo;
          </p>
        )}
        {mensagens.map((m) => (
          <div key={m.id} className={`flex ${m.role === 'user' ? 'justify-end' : 'justify-start'}`}>
            <div
              className={`max-w-[85%] rounded-xl px-4 py-2.5 text-sm whitespace-pre-wrap ${
                m.role === 'user'
                  ? 'bg-indigo-600 text-white'
                  : 'border border-slate-800 bg-slate-900 text-slate-100'
              }`}
            >
              {m.content || (streaming ? '...' : '')}
              {m.meta && <div className="mt-1.5 text-[11px] text-slate-400">{m.meta}</div>}
            </div>
          </div>
        ))}
        {statusAtual && (
          <div className="inline-flex items-center gap-2 rounded-full border border-indigo-800 bg-indigo-950/70 px-3 py-1 text-xs text-indigo-200">
            <span className="h-2 w-2 animate-pulse rounded-full bg-indigo-400" />
            {statusAtual}
          </div>
        )}
      </div>

      {erro && <div className="rounded-lg border border-rose-800 bg-rose-950/60 px-4 py-2 text-sm text-rose-200">{erro}</div>}

      <form onSubmit={enviar} className="flex gap-2">
        <input
          value={pergunta}
          onChange={(e) => setPergunta(e.target.value)}
          placeholder="Digite sua pergunta para o agente..."
          disabled={streaming}
          className="flex-1 rounded-lg border border-slate-700 bg-slate-900 px-4 py-2.5 text-sm text-slate-100 outline-none focus:border-indigo-500"
        />
        {streaming ? (
          <button
            type="button"
            onClick={parar}
            className="rounded-lg bg-rose-600 px-5 py-2.5 text-sm font-medium text-white hover:bg-rose-500"
          >
            Parar
          </button>
        ) : (
          <button
            type="submit"
            className="rounded-lg bg-indigo-600 px-5 py-2.5 text-sm font-medium text-white hover:bg-indigo-500"
          >
            Enviar
          </button>
        )}
      </form>
    </div>
  )
}
