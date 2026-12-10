import { useState } from 'react'
import { Check, Copy, Search, Send } from 'lucide-react'
import { API_URL, ApiError, apiRequest } from '../api'

interface Props {
  tenantKey: string
  modoProducao?: boolean
  ocultarCardSDK?: boolean
}

interface LogEvento {
  id: number
  termo: string
  status: number
  detalhe: string
  hora: string
}

export function SimuladorBuscaTab({ tenantKey, modoProducao = false, ocultarCardSDK = false }: Props) {
  const [termo, setTermo] = useState('')
  const [resultados, setResultados] = useState('0')
  const [categoria, setCategoria] = useState('perifericos')
  const [logs, setLogs] = useState<LogEvento[]>([])
  const [enviando, setEnviando] = useState(false)
  const [copiado, setCopiado] = useState('')

  const chaveSnippet = tenantKey.trim() || 'SUA_CHAVE_PUBLICA'
  const snippetScript = `<script\n  src="${API_URL}/sdk/loja-tracker.js"\n  data-tenant-key="${chaveSnippet}"\n  defer>\n</script>`
  const exemploBusca = `window.LojaSDK.trackBusca("tenis corrida", 12)`
  const exemploPedido = `window.LojaSDK.trackPedido({ external_id: "PED-1042", cliente: "Maria", produto: "Tênis", quantidade: 1, valor_centavos: 29990 })`

  const copiarTexto = async (id: string, texto: string) => {
    try {
      await navigator.clipboard.writeText(texto)
      setCopiado(id)
      setTimeout(() => setCopiado(''), 2000)
    } catch {
      // ignora se clipboard não estiver disponível
    }
  }

  const enviar = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!termo.trim()) return
    setEnviando(true)
    const hora = new Date().toLocaleTimeString('pt-BR')
    try {
      const { status } = await apiRequest('/eventos/busca', {
        method: 'POST',
        tenantKey,
        body: JSON.stringify({
          termo: termo.trim(),
          resultados_encontrados: Math.max(0, Number(resultados) || 0),
          categoria: categoria.trim(),
        }),
      })
      setLogs((prev) => [
        { id: Date.now(), termo: termo.trim(), status, detalhe: '202 Accepted — evento enfileirado', hora },
        ...prev.slice(0, 14),
      ])
      setTermo('')
    } catch (err) {
      const status = err instanceof ApiError ? err.status : 0
      const detalhe = err instanceof ApiError ? err.message : 'Falha de rede'
      setLogs((prev) => [{ id: Date.now(), termo: termo.trim(), status, detalhe, hora }, ...prev.slice(0, 14)])
    } finally {
      setEnviando(false)
    }
  }

  return (
    <div className="space-y-6">
      {!modoProducao && (
        <form onSubmit={enviar} className="dp-card space-y-4 p-5">
          <div>
            <div className="flex items-center gap-2">
              <Search className="h-4 w-4 text-[#9896FF]" strokeWidth={1.6} />
              <h2 className="text-base font-semibold text-[#FAFAFA]">Simulador de Busca na Loja</h2>
            </div>
            <p className="mt-1 text-xs text-[#A1A1AA]">
              Dispare termos buscados usando a chave pública configurada para testar o ranking de oportunidades.
            </p>
          </div>

          <div className="grid gap-3 md:grid-cols-4">
            <input
              value={termo}
              onChange={(e) => setTermo(e.target.value)}
              maxLength={100}
              placeholder="Termo buscado (ex: Teclado Mecânico)"
              className="dp-input px-3.5 py-2 text-sm"
            />
            <input
              type="number"
              min={0}
              value={resultados}
              onChange={(e) => setResultados(e.target.value)}
              placeholder="Resultados encontrados"
              className="dp-input px-3.5 py-2 text-sm tabular-nums"
            />
            <input
              value={categoria}
              onChange={(e) => setCategoria(e.target.value)}
              placeholder="Categoria"
              className="dp-input px-3.5 py-2 text-sm"
            />
            <button
              type="submit"
              disabled={enviando}
              className="dp-btn-primary inline-flex items-center justify-center gap-1.5 px-4 py-2 text-sm"
            >
              <Send className="h-3.5 w-3.5" strokeWidth={1.6} />
              {enviando ? 'Enviando...' : 'Disparar Evento'}
            </button>
          </div>
        </form>
      )}

      {!ocultarCardSDK && (
        <section className="dp-card space-y-5 p-5">
          <div>
            <h2 className="text-base font-semibold text-[#FAFAFA]">Instalar no Site (SDK)</h2>
            <p className="mt-1 text-xs text-[#A1A1AA]">
              Cole este snippet único no <code className="text-[#FAFAFA]">&lt;head&gt;</code> da loja para capturar
              buscas e pedidos automaticamente usando apenas a chave pública{' '}
              <code className="text-[#9896FF]">X-Tenant-Key</code>.
            </p>
          </div>

          <div className="space-y-2">
            <div className="flex items-center justify-between text-xs text-[#A1A1AA]">
              <span>Tag de instalação</span>
              <button
                type="button"
                onClick={() => void copiarTexto('script', snippetScript)}
                className={`inline-flex items-center gap-1 px-3.5 py-1 text-xs ${
                  modoProducao ? 'dp-btn-primary' : 'dp-btn-ghost'
                }`}
              >
                {copiado === 'script' ? (
                  <Check className="h-3.5 w-3.5 text-[#34D399]" strokeWidth={1.8} />
                ) : (
                  <Copy className="h-3.5 w-3.5" strokeWidth={1.6} />
                )}
                {copiado === 'script' ? 'Copiado' : 'Copiar tag'}
              </button>
            </div>
            <pre className="dp-panel overflow-x-auto p-3.5 font-mono text-xs text-[#E4E4E7]">{snippetScript}</pre>
          </div>

          <div className="grid gap-4 md:grid-cols-2">
            <div className="space-y-2">
              <div className="flex items-center justify-between text-xs text-[#A1A1AA]">
                <span>Exemplo: registrar busca</span>
                <button
                  type="button"
                  onClick={() => void copiarTexto('busca', exemploBusca)}
                  className="dp-btn-ghost px-3 py-0.5 text-xs"
                >
                  {copiado === 'busca' ? 'Copiado' : 'Copiar'}
                </button>
              </div>
              <pre className="dp-panel overflow-x-auto p-3 font-mono text-xs text-[#E4E4E7]">{exemploBusca}</pre>
            </div>

            <div className="space-y-2">
              <div className="flex items-center justify-between text-xs text-[#A1A1AA]">
                <span>Exemplo: registrar pedido (página de Obrigado)</span>
                <button
                  type="button"
                  onClick={() => void copiarTexto('pedido', exemploPedido)}
                  className="dp-btn-ghost px-3 py-0.5 text-xs"
                >
                  {copiado === 'pedido' ? 'Copiado' : 'Copiar'}
                </button>
              </div>
              <pre className="dp-panel overflow-x-auto p-3 font-mono text-xs text-[#E4E4E7]">{exemploPedido}</pre>
            </div>
          </div>
        </section>
      )}

      {!modoProducao && (
        <div className="dp-card p-5">
          <p className="mb-3 text-[11px] font-semibold uppercase tracking-wider text-[#71717A]">
            Histórico da Sessão
          </p>
          {logs.length === 0 ? (
            <p className="text-sm text-[#71717A]">Nenhum evento disparado nesta sessão.</p>
          ) : (
            <ul className="divide-y divide-[#1F1F24] text-sm">
              {logs.map((l) => (
                <li key={l.id} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
                  <div>
                    <span className="font-mono text-xs text-[#71717A] tabular-nums">[{l.hora}]</span>{' '}
                    <span className="font-medium text-[#FAFAFA]">{l.termo}</span>
                  </div>
                  <span
                    className={`px-2.5 py-0.5 text-xs font-medium tabular-nums ${
                      l.status === 202 ? 'dp-badge-ok' : l.status === 429 ? 'dp-badge-warn' : 'dp-badge-err'
                    }`}
                  >
                    {l.status || 'ERR'} &mdash; {l.detalhe}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  )
}
