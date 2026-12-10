import { useState } from 'react'
import { ShieldCheck, Webhook } from 'lucide-react'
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
          acao: 'Informe o Webhook Secret HMAC nas chaves extras.',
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

      const { data, status: httpStatus } = await apiRequest<{
        status?: string
        pedido?: { pedido_id?: number; status?: string }
      }>(`/webhooks/pedidos/${provedor}`, {
        method: 'POST',
        body: bodyEnviado,
        extraHeaders,
      })

      const resumo = `${data.status ?? 'ok'}${data.pedido?.pedido_id ? ` (pedido #${data.pedido.pedido_id} · ${data.pedido.status})` : ''}`
      setLogs((prev) => [
        { id: Date.now(), hora, provedor, externalId, statusHttp: httpStatus, acao: resumo },
        ...prev.slice(0, 14),
      ])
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
      <form onSubmit={disparar} className="dp-card space-y-5 p-5">
        <div>
          <div className="flex items-center gap-2">
            <Webhook className="h-4 w-4 text-[#9896FF]" strokeWidth={1.6} />
            <h2 className="text-base font-semibold text-[#FAFAFA]">Simulador de Pedido Externo (Webhook)</h2>
          </div>
          <p className="mt-1 text-xs text-[#A1A1AA]">
            Envia um pedido assinado com o segredo HMAC configurado. Reenvie o mesmo código externo para validar
            proteção contra duplicidade ou altere o status para cancelado.
          </p>
        </div>

        <div className="grid gap-3.5 md:grid-cols-3">
          <label className="text-xs text-[#A1A1AA]">
            Provedor (Adapter)
            <select
              value={provedor}
              onChange={(e) => setProvedor(e.target.value as Provedor)}
              className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm"
            >
              <option value="generic">generic (X-Webhook-Signature hex)</option>
              <option value="shopify">shopify (X-Shopify-Hmac-Sha256 base64)</option>
              <option value="woocommerce">woocommerce (X-Wc-Webhook-Signature base64)</option>
            </select>
          </label>
          <label className="text-xs text-[#A1A1AA]">
            X-Tenant-ID
            <input
              value={tenantId}
              onChange={(e) => setTenantId(e.target.value)}
              placeholder="default"
              className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm"
            />
          </label>
          <label className="text-xs text-[#A1A1AA]">
            External ID
            <input
              value={externalId}
              onChange={(e) => setExternalId(e.target.value)}
              placeholder="1001"
              className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm tabular-nums"
            />
          </label>
          <label className="text-xs text-[#A1A1AA]">
            Cliente
            <input
              value={cliente}
              onChange={(e) => setCliente(e.target.value)}
              className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm"
            />
          </label>
          <label className="text-xs text-[#A1A1AA]">
            Produto
            <input
              value={produto}
              onChange={(e) => setProduto(e.target.value)}
              className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm"
            />
          </label>
          <div className="grid grid-cols-2 gap-2.5">
            <label className="text-xs text-[#A1A1AA]">
              Valor (R$)
              <input
                value={valor}
                onChange={(e) => setValor(e.target.value)}
                placeholder="199.90"
                className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm tabular-nums"
              />
            </label>
            <label className="text-xs text-[#A1A1AA]">
              Status
              <select
                value={status}
                onChange={(e) => setStatus(e.target.value)}
                className="dp-input mt-1.5 w-full px-3.5 py-2 text-sm"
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
          <label className="flex items-center gap-2 text-xs text-[#A1A1AA]">
            <input
              type="checkbox"
              checked={adulterarPayload}
              onChange={(e) => setAdulterarPayload(e.target.checked)}
              className="accent-[#9896FF]"
            />
            Adulterar 1 byte após assinar (testar 401 HMAC)
          </label>

          <button
            type="submit"
            disabled={enviando}
            className="dp-btn-ghost inline-flex items-center gap-1.5 px-4 py-2 text-sm"
          >
            <ShieldCheck className="h-4 w-4 text-[#9896FF]" strokeWidth={1.6} />
            {enviando ? 'Enviando...' : 'Assinar e Disparar Webhook'}
          </button>
        </div>

        <pre className="dp-panel overflow-x-auto p-3.5 font-mono text-xs text-[#E4E4E7]">{montarPayload()}</pre>
      </form>

      <div className="dp-card p-5">
        <p className="mb-3 text-[11px] font-semibold uppercase tracking-wider text-[#71717A]">Disparos Recentes</p>
        {logs.length === 0 ? (
          <p className="text-sm text-[#71717A]">Nenhum webhook disparado nesta sessão.</p>
        ) : (
          <ul className="divide-y divide-[#1F1F24] text-sm">
            {logs.map((l) => (
              <li key={l.id} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
                <div className="flex items-center gap-2">
                  <span className="font-mono text-xs text-[#71717A] tabular-nums">[{l.hora}]</span>
                  <span className="dp-badge-accent px-2 py-0.5 font-mono text-xs">{l.provedor}</span>
                  <span className="font-mono text-xs text-[#FAFAFA] tabular-nums">ext={l.externalId}</span>
                </div>
                <span
                  className={`px-2.5 py-0.5 text-xs font-medium tabular-nums ${
                    l.statusHttp === 201 ? 'dp-badge-ok' : l.statusHttp === 200 ? 'dp-badge-warn' : 'dp-badge-err'
                  }`}
                >
                  {l.statusHttp || 'ERR'} &mdash; {l.acao}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  )
}
