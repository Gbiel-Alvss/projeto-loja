import { useState } from 'react'
import { API_URL, ApiError, apiRequest } from '../api'

interface Props {
  tenantKey: string
}

interface LogEvento {
  id: number
  termo: string
  status: number
  detalhe: string
  hora: string
}

export function SimuladorBuscaTab({ tenantKey }: Props) {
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
        { id: Date.now(), termo: termo.trim(), status, detalhe: '202 Accepted — enfileirado no BuscaWorker', hora },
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
      <form onSubmit={enviar} className="rounded-xl border border-slate-800 bg-slate-900/70 p-5">
        <h2 className="mb-1 text-sm font-semibold uppercase tracking-wider text-slate-300">
          Simulador de Busca Pública (POST /eventos/busca)
        </h2>
        <p className="mb-4 text-xs text-slate-400">
          Usa o header <code className="text-indigo-300">X-Tenant-Key</code> configurado na barra superior para alimentar o{' '}
          <code className="text-indigo-300">BuscaWorker</code> sem bloquear a requisição HTTP.
        </p>

        <div className="grid gap-3 md:grid-cols-4">
          <input
            value={termo}
            onChange={(e) => setTermo(e.target.value)}
            maxLength={100}
            placeholder="Termo buscado (ex: Teclado Mecânico)"
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none focus:border-indigo-500"
          />
          <input
            type="number"
            min={0}
            value={resultados}
            onChange={(e) => setResultados(e.target.value)}
            placeholder="Resultados encontrados"
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none focus:border-indigo-500"
          />
          <input
            value={categoria}
            onChange={(e) => setCategoria(e.target.value)}
            placeholder="Categoria"
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none focus:border-indigo-500"
          />
          <button
            type="submit"
            disabled={enviando}
            className="rounded-lg bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
          >
            {enviando ? 'Enviando...' : 'Disparar Evento'}
          </button>
        </div>
      </form>

      <section className="space-y-4 rounded-xl border border-indigo-900/60 bg-slate-900/80 p-5">
        <div>
          <h2 className="text-sm font-semibold uppercase tracking-wider text-indigo-300">Instalar no Site (SDK)</h2>
          <p className="mt-1 text-xs text-slate-400">
            Cole este snippet único no <code className="text-indigo-300">&lt;head&gt;</code> da loja para capturar buscas e pedidos
            automaticamente usando apenas a chave pública <code className="text-indigo-300">X-Tenant-Key</code>.
          </p>
        </div>

        <div className="space-y-2">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>Tag de instalação</span>
            <button
              type="button"
              onClick={() => void copiarTexto('script', snippetScript)}
              className="rounded border border-slate-700 px-2.5 py-1 text-slate-200 hover:bg-slate-800"
            >
              {copiado === 'script' ? 'Copiado!' : 'Copiar tag'}
            </button>
          </div>
          <pre className="overflow-x-auto rounded-lg border border-slate-800 bg-slate-950 p-3 text-xs text-emerald-300">
            {snippetScript}
          </pre>
        </div>

        <div className="grid gap-3 md:grid-cols-2">
          <div className="space-y-1.5">
            <div className="flex items-center justify-between text-xs text-slate-400">
              <span>Exemplo: registrar busca</span>
              <button
                type="button"
                onClick={() => void copiarTexto('busca', exemploBusca)}
                className="rounded border border-slate-700 px-2 py-0.5 text-slate-200 hover:bg-slate-800"
              >
                {copiado === 'busca' ? 'Copiado!' : 'Copiar'}
              </button>
            </div>
            <pre className="overflow-x-auto rounded-lg border border-slate-800 bg-slate-950 p-2.5 text-xs text-indigo-200">
              {exemploBusca}
            </pre>
          </div>

          <div className="space-y-1.5">
            <div className="flex items-center justify-between text-xs text-slate-400">
              <span>Exemplo: registrar pedido (página de Obrigado)</span>
              <button
                type="button"
                onClick={() => void copiarTexto('pedido', exemploPedido)}
                className="rounded border border-slate-700 px-2 py-0.5 text-slate-200 hover:bg-slate-800"
              >
                {copiado === 'pedido' ? 'Copiado!' : 'Copiar'}
              </button>
            </div>
            <pre className="overflow-x-auto rounded-lg border border-slate-800 bg-slate-950 p-2.5 text-xs text-indigo-200">
              {exemploPedido}
            </pre>
          </div>
        </div>
      </section>

      <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-4">
        <h3 className="mb-3 text-xs font-semibold uppercase tracking-wider text-slate-400">Eventos recentes</h3>
        {logs.length === 0 ? (
          <p className="text-sm text-slate-500">Nenhum evento disparado nesta sessão.</p>
        ) : (
          <ul className="space-y-2 text-sm">
            {logs.map((l) => (
              <li key={l.id} className="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-slate-950 px-3 py-2">
                <div>
                  <span className="font-mono text-xs text-slate-500">[{l.hora}]</span>{' '}
                  <span className="font-medium text-slate-100">{l.termo}</span>
                </div>
                <span
                  className={`rounded px-2 py-0.5 text-xs font-medium ${
                    l.status === 202
                      ? 'bg-emerald-950 text-emerald-300'
                      : l.status === 429
                        ? 'bg-amber-950 text-amber-300'
                        : 'bg-rose-950 text-rose-300'
                  }`}
                >
                  {l.status || 'ERR'} — {l.detalhe}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  )
}
