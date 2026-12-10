import { useRef, useState } from 'react'
import { Bot, Send, Sparkles, Square, User } from 'lucide-react'
import { ApiError, streamPerguntaIA } from '../api'

interface Props {
  apiKey: string
  onAbrirConexao?: () => void
}

interface MensagemChat {
  id: number
  role: 'user' | 'assistant'
  content: string
  meta?: string
}

const SUGESTOES = [
  'Onde estou perdendo vendas nas buscas?',
  'Resumo de vendas por canal nos últimos 30 dias',
  'Como está o faturamento confirmado da loja?',
  'Qual é o prazo de troca e devolução?',
]

export function ChatIATab({ apiKey, onAbrirConexao }: Props) {
  const [sessionId] = useState('painel-1')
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
    setStatusAtual('Resposta interrompida.')
  }

  const enviarTexto = async (textoUsuario: string) => {
    const limpo = textoUsuario.trim()
    if (!limpo || streaming) return
    if (!apiKey) {
      setErro('Configure sua chave de acesso para conversar com o assistente.')
      return
    }

    setPergunta('')
    setErro('')
    setStatusAtual('Consultando assistente...')
    setStreaming(true)

    const userMsgId = Date.now()
    const assistantMsgId = userMsgId + 1
    setMensagens((prev) => [
      ...prev,
      { id: userMsgId, role: 'user', content: limpo },
      { id: assistantMsgId, role: 'assistant', content: '' },
    ])

    const controller = new AbortController()
    abortRef.current = controller

    try {
      await streamPerguntaIA(apiKey, limpo, sessionId, controller.signal, {
        onStatus: ({ step, tool }) => {
          if (step === 'cache') {
            setStatusAtual('Recuperando resposta recente...')
          } else if (tool) {
            setStatusAtual('Consultando dados da loja...')
          } else if (step) {
            setStatusAtual('Analisando...')
          }
        },
        onDelta: (delta) => {
          setStatusAtual('Respondendo...')
          setMensagens((prev) =>
            prev.map((m) => (m.id === assistantMsgId ? { ...m, content: m.content + delta } : m)),
          )
        },
        onDone: ({ cached }) => {
          setStatusAtual('')
          setMensagens((prev) =>
            prev.map((m) =>
              m.id === assistantMsgId ? { ...m, meta: cached ? 'Resposta instantânea' : 'Atualizado agora' } : m,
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
        const msg = err instanceof ApiError ? err.message : 'Assistente temporariamente indisponível.'
        setErro(msg)
        setStatusAtual('')
      }
    } finally {
      abortRef.current = null
      setStreaming(false)
    }
  }

  const enviar = (e: React.FormEvent) => {
    e.preventDefault()
    void enviarTexto(pergunta)
  }

  if (!apiKey) {
    return (
      <div className="dp-card flex flex-col items-center justify-center gap-4 px-6 py-16 text-center">
        <div className="flex h-11 w-11 items-center justify-center rounded-xl border border-[#27272C] bg-[#1A1A1F] text-[#9896FF]">
          <Sparkles className="h-5 w-5" strokeWidth={1.6} />
        </div>
        <h2 className="text-xl font-semibold tracking-tight text-[#FAFAFA]">
          Conecte sua loja para usar o Assistente IA
        </h2>
        <p className="max-w-md text-sm text-[#A1A1AA]">
          O assistente analisa pedidos, faturamento, tendências de busca e políticas da sua loja em tempo real.
        </p>
        {onAbrirConexao && (
          <button type="button" onClick={onAbrirConexao} className="dp-btn-primary mt-1 px-5 py-2 text-sm">
            Configurar Conexão
          </button>
        )}
      </div>
    )
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight text-[#FAFAFA]">Assistente IA</h1>
          <p className="mt-1 text-sm text-[#A1A1AA]">
            Consulte vendas, canais, tendências de busca e políticas da loja em linguagem natural.
          </p>
        </div>
        <span className="dp-badge-accent inline-flex items-center gap-1.5 px-3 py-1 text-xs font-medium">
          <Sparkles className="h-3.5 w-3.5" strokeWidth={1.6} />
          Streaming em tempo real
        </span>
      </div>

      {/* Chips de sugestões */}
      <div className="flex flex-wrap items-center gap-2">
        {SUGESTOES.map((sugestao) => (
          <button
            key={sugestao}
            type="button"
            disabled={streaming}
            onClick={() => void enviarTexto(sugestao)}
            className="dp-btn-ghost px-3.5 py-1.5 text-xs"
          >
            {sugestao}
          </button>
        ))}
      </div>

      {/* Área de conversa */}
      <div className="dp-card min-h-[400px] max-h-[540px] space-y-4 overflow-y-auto p-5">
        {mensagens.length === 0 && (
          <div className="flex flex-col items-center justify-center py-20 text-center">
            <div className="flex h-12 w-12 items-center justify-center rounded-2xl border border-[#27272C] bg-[#1A1A1F] text-[#9896FF]">
              <Bot className="h-6 w-6" strokeWidth={1.6} />
            </div>
            <p className="mt-4 text-lg font-semibold tracking-tight text-[#FAFAFA]">
              Como posso ajudar na gestão hoje?
            </p>
            <p className="mt-1.5 max-w-md text-xs leading-relaxed text-[#A1A1AA]">
              Escolha uma sugestão acima ou digite sua pergunta sobre faturamento, canais de venda, buscas sem resultado
              ou políticas da loja.
            </p>
          </div>
        )}

        {mensagens.map((m) => (
          <div key={m.id} className={`flex items-start gap-3 ${m.role === 'user' ? 'justify-end' : 'justify-start'}`}>
            {m.role === 'assistant' && (
              <div className="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-[#27272C] bg-[#1A1A1F] text-[#9896FF]">
                <Bot className="h-4 w-4" strokeWidth={1.6} />
              </div>
            )}
            <div
              className={`max-w-[82%] rounded-xl px-4 py-3 text-sm leading-relaxed whitespace-pre-wrap ${
                m.role === 'user'
                  ? 'border border-[#2D2D35] bg-[#1A1A1F] text-[#FAFAFA]'
                  : 'border border-[#1F1F24] bg-[#0A0A0C] text-[#E4E4E7]'
              }`}
            >
              {m.content || (streaming ? '...' : '')}
              {m.meta && <div className="mt-2 text-[11px] text-[#71717A]">{m.meta}</div>}
            </div>
            {m.role === 'user' && (
              <div className="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-[#27272C] bg-[#131316] text-[#A1A1AA]">
                <User className="h-4 w-4" strokeWidth={1.6} />
              </div>
            )}
          </div>
        ))}

        {statusAtual && (
          <div className="dp-badge-accent inline-flex items-center gap-2 px-3 py-1 text-xs font-medium">
            <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-[#9896FF]" />
            {statusAtual}
          </div>
        )}
      </div>

      {erro && <div className="dp-badge-err rounded-xl px-4 py-3 text-sm">{erro}</div>}

      {/* Input */}
      <form onSubmit={enviar} className="flex items-center gap-2.5">
        <input
          value={pergunta}
          onChange={(e) => setPergunta(e.target.value)}
          maxLength={1000}
          placeholder="Pergunte sobre vendas, canais, buscas ou políticas da loja..."
          disabled={streaming}
          className="dp-input flex-1 px-4 py-2.5 text-sm"
        />
        {streaming ? (
          <button
            type="button"
            onClick={parar}
            className="dp-btn-danger inline-flex items-center gap-2 px-5 py-2.5 text-sm"
          >
            <Square className="h-3.5 w-3.5" strokeWidth={1.8} />
            Parar
          </button>
        ) : (
          <button
            type="submit"
            className="dp-btn-primary inline-flex items-center gap-2 px-5 py-2.5 text-sm"
          >
            <Send className="h-3.5 w-3.5" strokeWidth={1.8} />
            Enviar
          </button>
        )}
      </form>
    </div>
  )
}
