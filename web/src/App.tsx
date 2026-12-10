import { useCallback, useEffect, useState } from 'react'
import { API_URL, AuthMe, apiRequest } from './api'
import { AnalyticsTab } from './components/AnalyticsTab'
import { ChatIATab } from './components/ChatIATab'
import { PedidosTab } from './components/PedidosTab'
import { SimuladorBuscaTab } from './components/SimuladorBuscaTab'
import { SimuladorWebhookTab } from './components/SimuladorWebhookTab'

type Tab = 'pedidos' | 'analytics' | 'simulador' | 'webhooks' | 'chat'

const STORAGE_API_KEY = 'loja_api_key'
const STORAGE_TENANT_KEY = 'loja_tenant_key'
const STORAGE_WEBHOOK_SECRET = 'loja_webhook_secret'

export default function App() {
  const [tab, setTab] = useState<Tab>('pedidos')
  const [apiKey, setApiKey] = useState(() => sessionStorage.getItem(STORAGE_API_KEY) ?? '')
  const [tenantKey, setTenantKey] = useState(() => sessionStorage.getItem(STORAGE_TENANT_KEY) ?? '')
  const [webhookSecret, setWebhookSecret] = useState(() => sessionStorage.getItem(STORAGE_WEBHOOK_SECRET) ?? '')

  const [apiOnline, setApiOnline] = useState<boolean | null>(null)
  const [identidade, setIdentidade] = useState<AuthMe | null>(null)

  const salvarSessao = (k: string, t: string, w: string) => {
    sessionStorage.setItem(STORAGE_API_KEY, k)
    sessionStorage.setItem(STORAGE_TENANT_KEY, t)
    sessionStorage.setItem(STORAGE_WEBHOOK_SECRET, w)
  }

  const limparSessao = () => {
    sessionStorage.removeItem(STORAGE_API_KEY)
    sessionStorage.removeItem(STORAGE_TENANT_KEY)
    sessionStorage.removeItem(STORAGE_WEBHOOK_SECRET)
    setApiKey('')
    setTenantKey('')
    setWebhookSecret('')
    setIdentidade(null)
  }

  const verificarConexao = useCallback(async () => {
    try {
      await apiRequest('/health')
      setApiOnline(true)
    } catch {
      setApiOnline(false)
    }

    if (!apiKey.trim()) {
      setIdentidade(null)
      return
    }
    try {
      const { data } = await apiRequest<AuthMe>('/auth/me', { apiKey: apiKey.trim() })
      setIdentidade(data)
    } catch {
      setIdentidade(null)
    }
  }, [apiKey])

  useEffect(() => {
    void verificarConexao()
  }, [verificarConexao])

  return (
    <div className="min-h-screen bg-slate-950 text-slate-100">
      <header className="border-b border-slate-800 bg-slate-900/80 backdrop-blur">
        <div className="mx-auto max-w-6xl space-y-4 px-4 py-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h1 className="text-lg font-bold tracking-tight text-white">projeto_loja — Painel Multi-Tenant</h1>
              <p className="text-xs text-slate-400">API: {API_URL}</p>
            </div>

            <div className="flex flex-wrap items-center gap-2 text-xs">
              <span
                className={`rounded-full px-2.5 py-1 font-medium ${
                  apiOnline === true
                    ? 'bg-emerald-950 text-emerald-300'
                    : apiOnline === false
                      ? 'bg-rose-950 text-rose-300'
                      : 'bg-slate-800 text-slate-300'
                }`}
              >
                {apiOnline === true ? 'API Online' : apiOnline === false ? 'API Offline' : 'Verificando...'}
              </span>
              {identidade ? (
                <>
                  <span className="rounded-full bg-indigo-950 px-2.5 py-1 font-mono text-indigo-300">
                    tenant: {identidade.tenant_id}
                  </span>
                  <span className="rounded-full bg-purple-950 px-2.5 py-1 font-mono text-purple-300">
                    role: {identidade.role}
                  </span>
                </>
              ) : (
                <span className="rounded-full bg-slate-800 px-2.5 py-1 text-slate-400">Não autenticado</span>
              )}
            </div>
          </div>

          <div className="grid gap-2 md:grid-cols-4">
            <input
              type="password"
              value={apiKey}
              onChange={(e) => {
                setApiKey(e.target.value)
                salvarSessao(e.target.value, tenantKey, webhookSecret)
              }}
              placeholder="Bearer API Key (ex: chave-admin)"
              className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-xs text-slate-100 outline-none focus:border-indigo-500"
            />
            <input
              type="password"
              value={tenantKey}
              onChange={(e) => {
                setTenantKey(e.target.value)
                salvarSessao(apiKey, e.target.value, webhookSecret)
              }}
              placeholder="X-Tenant-Key (pública da loja)"
              className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-xs text-slate-100 outline-none focus:border-indigo-500"
            />
            <input
              type="password"
              value={webhookSecret}
              onChange={(e) => {
                setWebhookSecret(e.target.value)
                salvarSessao(apiKey, tenantKey, e.target.value)
              }}
              placeholder="Webhook Secret HMAC (para criar pedidos)"
              className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-xs text-slate-100 outline-none focus:border-indigo-500"
            />
            <button
              type="button"
              onClick={limparSessao}
              className="rounded-lg border border-slate-700 px-3 py-1.5 text-xs text-slate-300 hover:bg-slate-800"
            >
              Limpar Sessão (sessionStorage)
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-4 py-6">
        <nav className="mb-6 flex flex-wrap gap-2 border-b border-slate-800 pb-3">
          {(
            [
              ['pedidos', 'Pedidos'],
              ['analytics', 'Financeiro & Tendências'],
              ['simulador', 'Simulador de Busca'],
              ['webhooks', 'Webhooks (HMAC)'],
              ['chat', 'Chat IA (SSE)'],
            ] as [Tab, string][]
          ).map(([id, label]) => (
            <button
              key={id}
              type="button"
              onClick={() => setTab(id)}
              className={`rounded-lg px-4 py-2 text-sm font-medium transition ${
                tab === id
                  ? 'bg-indigo-600 text-white'
                  : 'bg-slate-900 text-slate-300 hover:bg-slate-800 hover:text-white'
              }`}
            >
              {label}
            </button>
          ))}
        </nav>

        {tab === 'pedidos' && <PedidosTab apiKey={apiKey.trim()} webhookSecret={webhookSecret} />}
        {tab === 'analytics' && <AnalyticsTab apiKey={apiKey.trim()} />}
        {tab === 'simulador' && <SimuladorBuscaTab tenantKey={tenantKey.trim()} />}
        {tab === 'webhooks' && (
          <SimuladorWebhookTab webhookSecret={webhookSecret} tenantIdPadrao={identidade?.tenant_id ?? 'default'} />
        )}
        {tab === 'chat' && <ChatIATab apiKey={apiKey.trim()} />}
      </main>
    </div>
  )
}
