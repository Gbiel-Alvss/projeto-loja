import { useState } from 'react'
import { ApiError, apiRequest, assinarHMAC, assinarHMACBase64 } from '../api'

type Provedor = 'generic' | 'shopify' | 'woocommerce'

interface Props {
  webhookSecret: string
  tenantIdPadrao: string
}

interface LogWebhook {
  id: number
  hora: string
  provedor: Provedor
  externalId: string
  statusHttp: number
  acao: string
}

export function SimuladorWebhookTab({ webhookSecret, tenantIdPadrao }: Props) {
  const [provedor, setProvedor] = useState<Provedor>('generic')
  const [tenantId, setTenantId] = useState(tenantIdPadrao || 'default')
  const [externalId, setExternalId] = useState('1001')
  const [cliente, setCliente] = useState('Lucas Lima')
  const [produto, setProduto] = useState('Teclado Mecânico')
  const [valor, setValor] = useState('199.90')
  const [status, setStatus] = useState('paid')
  const [adulterarPayload, setAdulterarPayload] = useState(false)
  const [enviando, setEnviando] = useState(false)
  const [logs, setLogs] = useState<LogWebhook[]>([])

  const montarPayload = (): string => {
    const [firstName, ...rest] = cliente.trim().split(/\s+/)
    const lastName = rest.join(' ')
    if (provedor === 'shopify') {
      return JSON.stringify({
        id: Number(externalId) || externalId,
        total_price: valor.trim(),
        financial_status: status,
        customer: { first_name: firstName || 'Cliente', last_name: lastName },
        line_items: [{ title: produto.trim(), quantity: 1 }],
      })
    }
    if (provedor === 'woocommerce') {
      return JSON.stringify({
        id: Number(externalId) || externalId,
        total: valor.trim(),
        status,
        billing: { first_name: firstName || 'Cliente', last_name: lastName },
        line_items: [{ name: produto.trim(), quantity: 1 }],
      })
    }
    return JSON.stringify({
      external_id: externalId.trim(),
      cliente: cliente.trim(),
      produto: produto.trim(),
      quantidade: 1,
      valor: valor.trim(),
      status,
    })
  }

  const disparar = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!webhookSecret.trim()) {
      setLogs((prev) => [
        {
          id: Date.now(),
          hora: new Date().toLocaleTimeString('pt-BR'),
          provedor,
          externalId,
          statusHttp: 0,
          acao: 'Informe o Webhook Secret HMAC na barra superior.',
        },
        ...prev.slice(0, 14),
      ])
      return
    }

    setEnviando(true)
    const hora = new Date().toLocaleTimeString('pt-BR')
    const rawBody = montarPayload()
    const bodyEnviado = adulterarPayload ? rawBody + ' ' : rawBody

    try {
      const extraHeaders: Record<string, string> = {
        'X-Tenant-ID': tenantId.trim() || 'default',
        'X-Webhook-Timestamp': String(Math.floor(Date.now() / 1000)),
      }
      if (provedor === 'generic') {
        extraHeaders['X-Webhook-Signature'] = 'sha256=' + (await assinarHMAC(rawBody, webhookSecret.trim()))
      } else if (provedor === 'shopify') {
        extraHeaders['X-Shopify-Hmac-Sha256'] = await assinarHMACBase64(rawBody, webhookSecret.trim())
      } else {
        extraHeaders['X-Wc-Webhook-Signature'] = await assinarHMACBase64(rawBody, webhookSecret.trim())
      }

      const { data, status: httpStatus } = await apiRequest<{ status?: string; pedido?: { pedido_id?: number; status?: string } }>(
        `/webhooks/pedidos/${provedor}`,
        {
          method: 'POST',
          body: bodyEnviado,
          extraHeaders,
        },
      )

      const resumo = `${data.status ?? 'ok'}${data.pedido?.pedido_id ? ` (pedido #${data.pedido.pedido_id} • ${data.pedido.status})` : ''}`
      setLogs((prev) => [{ id: Date.now(), hora, provedor, externalId, statusHttp: httpStatus, acao: resumo }, ...prev.slice(0, 14)])
    } catch (err) {
      const statusHttp = err instanceof ApiError ? err.status : 0
      const acao = err instanceof ApiError ? err.message : 'Falha de rede'
      setLogs((prev) => [{ id: Date.now(), hora, provedor, externalId, statusHttp, acao }, ...prev.slice(0, 14)])
    } finally {
      setEnviando(false)
    }
  }

  return (
    <div className="space-y-6">
      <form onSubmit={disparar} className="space-y-4 rounded-xl border border-slate-800 bg-slate-900/70 p-5">
        <div>
          <h2 className="text-sm font-semibold uppercase tracking-wider text-slate-300">
            Simulador de Webhook Assinado (POST /webhooks/pedidos/:provedor)
          </h2>
          <p className="mt-1 text-xs text-slate-400">
            Assina o JSON via Web Crypto API (<code className="text-indigo-300">HMAC-SHA256</code> hex ou base64) sem enviar{' '}
            <code className="text-indigo-300">Authorization: Bearer</code>. Reenvie o mesmo <code className="text-indigo-300">external_id</code>{' '}
            para testar idempotência (<code className="text-emerald-300">200 duplicado</code>) ou altere o status para{' '}
            <code className="text-amber-300">cancelled</code> (<code className="text-indigo-300">200 atualizado</code>).
          </p>
        </div>

        <div className="grid gap-3 md:grid-cols-3">
          <label className="text-xs text-slate-400">
            Provedor (Adapter)
            <select
              value={provedor}
              onChange={(e) => setProvedor(e.target.value as Provedor)}
              className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            >
              <option value="generic">generic (X-Webhook-Signature hex)</option>
              <option value="shopify">shopify (X-Shopify-Hmac-Sha256 base64)</option>
              <option value="woocommerce">woocommerce (X-Wc-Webhook-Signature base64)</option>
            </select>
          </label>
          <label className="text-xs text-slate-400">
            X-Tenant-ID
            <input
              value={tenantId}
              onChange={(e) => setTenantId(e.target.value)}
              placeholder="default"
              className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
          </label>
          <label className="text-xs text-slate-400">
            External ID
            <input
              value={externalId}
              onChange={(e) => setExternalId(e.target.value)}
              placeholder="1001"
              className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
          </label>
          <label className="text-xs text-slate-400">
            Cliente
            <input
              value={cliente}
              onChange={(e) => setCliente(e.target.value)}
              className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
          </label>
          <label className="text-xs text-slate-400">
            Produto
            <input
              value={produto}
              onChange={(e) => setProduto(e.target.value)}
              className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
            />
          </label>
          <div className="grid grid-cols-2 gap-2">
            <label className="text-xs text-slate-400">
              Valor (R$)
              <input
                value={valor}
                onChange={(e) => setValor(e.target.value)}
                placeholder="199.90"
                className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
              />
            </label>
            <label className="text-xs text-slate-400">
              Status
              <select
                value={status}
                onChange={(e) => setStatus(e.target.value)}
                className="mt-1 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100"
              >
                <option value="paid">paid (CONFIRMADO)</option>
                <option value="pending">pending (EM_PREPARACAO)</option>
                <option value="shipped">shipped (ENVIADO)</option>
                <option value="delivered">delivered (ENTREGUE)</option>
                <option value="cancelled">cancelled (CANCELADO)</option>
              </select>
            </label>
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
          <label className="flex items-center gap-2 text-xs text-slate-300">
            <input
              type="checkbox"
              checked={adulterarPayload}
              onChange={(e) => setAdulterarPayload(e.target.checked)}
              className="accent-rose-500"
            />
            Adulterar 1 byte após assinar (testar 401 HMAC)
          </label>

          <button
            type="submit"
            disabled={enviando}
            className="rounded-lg bg-indigo-600 px-5 py-2 text-sm font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
          >
            {enviando ? 'Enviando...' : 'Assinar e Disparar Webhook'}
          </button>
        </div>

        <pre className="overflow-x-auto rounded-lg border border-slate-800 bg-slate-950 p-3 text-xs text-slate-300">
          {montarPayload()}
        </pre>
      </form>

      <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-4">
        <h3 className="mb-3 text-xs font-semibold uppercase tracking-wider text-slate-400">Disparos recentes</h3>
        {logs.length === 0 ? (
          <p className="text-sm text-slate-500">Nenhum webhook disparado nesta sessão.</p>
        ) : (
          <ul className="space-y-2 text-sm">
            {logs.map((l) => (
              <li key={l.id} className="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-slate-950 px-3 py-2">
                <div>
                  <span className="font-mono text-xs text-slate-500">[{l.hora}]</span>{' '}
                  <span className="rounded bg-slate-800 px-1.5 py-0.5 font-mono text-xs text-indigo-300">{l.provedor}</span>{' '}
                  <span className="font-mono text-xs text-slate-200">ext={l.externalId}</span>
                </div>
                <span
                  className={`rounded px-2 py-0.5 text-xs font-medium ${
                    l.statusHttp === 201
                      ? 'bg-emerald-950 text-emerald-300'
                      : l.statusHttp === 200
                        ? 'bg-indigo-950 text-indigo-200'
                        : 'bg-rose-950 text-rose-300'
                  }`}
                >
                  {l.statusHttp || 'ERR'} — {l.acao}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  )
}
