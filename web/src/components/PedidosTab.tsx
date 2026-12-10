import { useCallback, useEffect, useState } from 'react'
import { ApiError, Pedido, apiRequest, assinarHMAC, formatarCentavos } from '../api'

const STATUS_OPCOES = ['CONFIRMADO', 'EM_PREPARACAO', 'ENVIADO', 'ENTREGUE', 'CANCELADO']

interface Props {
  apiKey: string
  webhookSecret: string
}

export function PedidosTab({ apiKey, webhookSecret }: Props) {
  const [pedidos, setPedidos] = useState<Pedido[]>([])
  const [page, setPage] = useState(1)
  const [total, setTotal] = useState(0)
  const [filtroCliente, setFiltroCliente] = useState('')
  const [filtroStatus, setFiltroStatus] = useState('')
  const [loading, setLoading] = useState(false)
  const [erro, setErro] = useState('')
  const [sucesso, setSucesso] = useState('')

  const [cliente, setCliente] = useState('')
  const [itemNome, setItemNome] = useState('')
  const [itemPrecoReais, setItemPrecoReais] = useState('')
  const [buscaIdCross, setBuscaIdCross] = useState('')

  const carregarPedidos = useCallback(async () => {
    if (!apiKey) {
      setPedidos([])
      setErro('Informe a API Key na barra superior para listar pedidos.')
      return
    }
    setLoading(true)
    setErro('')
    try {
      const params = new URLSearchParams({ page: String(page), limit: '10' })
      if (filtroCliente.trim()) params.set('cliente', filtroCliente.trim())
      if (filtroStatus) params.set('status', filtroStatus)

      const { data, headers } = await apiRequest<Pedido[]>(`/pedidos?${params.toString()}`, { apiKey })
      setPedidos(Array.isArray(data) ? data : [])
      setTotal(Number(headers.get('X-Total-Count') ?? '0'))
    } catch (e) {
      const msg = e instanceof ApiError ? `[${e.status}] ${e.message}` : 'Erro ao carregar pedidos'
      setErro(msg)
    } finally {
      setLoading(false)
    }
  }, [apiKey, page, filtroCliente, filtroStatus])

  useEffect(() => {
    void carregarPedidos()
  }, [carregarPedidos])

  const criarPedido = async (e: React.FormEvent) => {
    e.preventDefault()
    setErro('')
    setSucesso('')
    const preco = Number(itemPrecoReais.replace(',', '.'))
    if (!cliente.trim() || !itemNome.trim() || Number.isNaN(preco) || preco <= 0) {
      setErro('Preencha cliente, item e um preço positivo em reais (ex: 199.90).')
      return
    }
    if (!webhookSecret.trim()) {
      setErro('Informe o Webhook Secret (HMAC) na barra superior para assinar POST /pedidos.')
      return
    }

    try {
      const payload = JSON.stringify({
        cliente: cliente.trim(),
        items: [{ nome: itemNome.trim(), preco }],
      })
      const sig = await assinarHMAC(payload, webhookSecret.trim())
      await apiRequest('/pedidos', {
        method: 'POST',
        apiKey,
        body: payload,
        extraHeaders: { 'X-Signature': sig },
      })
      setCliente('')
      setItemNome('')
      setItemPrecoReais('')
      setSucesso('Pedido criado com sucesso!')
      await carregarPedidos()
    } catch (err) {
      setErro(err instanceof ApiError ? `[${err.status}] ${err.message}` : 'Falha ao criar pedido')
    }
  }

  const alterarStatus = async (id: number, status: string) => {
    setErro('')
    setSucesso('')
    try {
      await apiRequest(`/pedidos/${id}`, {
        method: 'PATCH',
        apiKey,
        body: JSON.stringify({ status }),
      })
      setSucesso(`Pedido #${id} atualizado para ${status}.`)
      await carregarPedidos()
    } catch (err) {
      setErro(err instanceof ApiError ? `[${err.status}] ${err.message}` : 'Falha ao atualizar status')
    }
  }

  const removerPedido = async (id: number) => {
    setErro('')
    setSucesso('')
    try {
      await apiRequest(`/pedidos/${id}`, {
        method: 'DELETE',
        apiKey,
      })
      setSucesso(`Pedido #${id} removido.`)
      await carregarPedidos()
    } catch (err) {
      setErro(err instanceof ApiError ? `[${err.status}] ${err.message}` : 'Falha ao remover pedido')
    }
  }

  const testarBuscaPorID = async () => {
    if (!buscaIdCross.trim()) return
    setErro('')
    setSucesso('')
    try {
      const { data } = await apiRequest<Pedido>(`/pedidos?id=${encodeURIComponent(buscaIdCross.trim())}`, { apiKey })
      setSucesso(`Pedido #${data.pedido_id} encontrado: ${data.cliente} (${data.status}).`)
    } catch (err) {
      setErro(err instanceof ApiError ? `[${err.status}] ${err.message}` : 'Erro na consulta')
    }
  }

  return (
    <div className="space-y-6">
      <form onSubmit={criarPedido} className="rounded-xl border border-slate-800 bg-slate-900/70 p-4">
        <h2 className="mb-3 text-sm font-semibold uppercase tracking-wider text-slate-300">Novo Pedido</h2>
        <div className="grid gap-3 md:grid-cols-4">
          <input
            value={cliente}
            onChange={(e) => setCliente(e.target.value)}
            placeholder="Nome do cliente"
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none focus:border-indigo-500"
          />
          <input
            value={itemNome}
            onChange={(e) => setItemNome(e.target.value)}
            placeholder="Nome do item"
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none focus:border-indigo-500"
          />
          <input
            value={itemPrecoReais}
            onChange={(e) => setItemPrecoReais(e.target.value)}
            placeholder="Preço em R$ (ex: 249.90)"
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none focus:border-indigo-500"
          />
          <button
            type="submit"
            className="rounded-lg bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500"
          >
            Criar Pedido
          </button>
        </div>
      </form>

      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-900/70 p-4">
        <div className="flex flex-wrap items-center gap-2">
          <input
            value={filtroCliente}
            onChange={(e) => {
              setPage(1)
              setFiltroCliente(e.target.value)
            }}
            placeholder="Filtrar por cliente..."
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-sm text-slate-100"
          />
          <select
            value={filtroStatus}
            onChange={(e) => {
              setPage(1)
              setFiltroStatus(e.target.value)
            }}
            className="rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-sm text-slate-100"
          >
            <option value="">Todos os status</option>
            {STATUS_OPCOES.map((s) => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
          </select>
          <button
            type="button"
            onClick={() => void carregarPedidos()}
            className="rounded-lg border border-slate-700 px-3 py-1.5 text-sm text-slate-200 hover:bg-slate-800"
          >
            Atualizar
          </button>
        </div>

        <div className="flex items-center gap-2">
          <input
            value={buscaIdCross}
            onChange={(e) => setBuscaIdCross(e.target.value)}
            placeholder="Testar ID (404 cross-tenant)"
            className="w-48 rounded-lg border border-slate-700 bg-slate-950 px-3 py-1.5 text-sm text-slate-100"
          />
          <button
            type="button"
            onClick={() => void testarBuscaPorID()}
            className="rounded-lg border border-slate-700 px-3 py-1.5 text-sm text-slate-200 hover:bg-slate-800"
          >
            Buscar ID
          </button>
        </div>
      </div>

      {erro && <div className="rounded-lg border border-rose-800 bg-rose-950/60 px-4 py-2.5 text-sm text-rose-200">{erro}</div>}
      {sucesso && (
        <div className="rounded-lg border border-emerald-800 bg-emerald-950/60 px-4 py-2.5 text-sm text-emerald-200">{sucesso}</div>
      )}

      <div className="overflow-x-auto rounded-xl border border-slate-800 bg-slate-900/70">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-slate-800 text-xs uppercase text-slate-400">
            <tr>
              <th className="px-4 py-3">ID</th>
              <th className="px-4 py-3">Cliente</th>
              <th className="px-4 py-3">Itens</th>
              <th className="px-4 py-3">Status</th>
              <th className="px-4 py-3 text-right">Ações</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-800">
            {loading ? (
              <tr>
                <td colSpan={5} className="px-4 py-6 text-center text-slate-400">
                  Carregando pedidos...
                </td>
              </tr>
            ) : pedidos.length === 0 ? (
              <tr>
                <td colSpan={5} className="px-4 py-6 text-center text-slate-400">
                  Nenhum pedido encontrado para este tenant.
                </td>
              </tr>
            ) : (
              pedidos.map((p) => (
                <tr key={p.pedido_id} className="hover:bg-slate-800/40">
                  <td className="px-4 py-3 font-mono text-slate-300">#{p.pedido_id}</td>
                  <td className="px-4 py-3 font-medium text-slate-100">{p.cliente}</td>
                  <td className="px-4 py-3 text-slate-300">
                    {p.items?.map((i, idx) => (
                      <span key={idx} className="mr-2 inline-block rounded bg-slate-800 px-2 py-0.5 text-xs">
                        {i.nome} ({formatarCentavos(i.preco)})
                      </span>
                    ))}
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex flex-col gap-1">
                      {p.status === 'pendente_confirmacao' && (
                        <span className="inline-block w-fit rounded bg-amber-950 px-2 py-0.5 text-[11px] font-medium text-amber-300">
                          SDK • pendente_confirmacao
                        </span>
                      )}
                      <select
                        value={p.status}
                        onChange={(e) => void alterarStatus(p.pedido_id, e.target.value)}
                        className="rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-100"
                      >
                        {p.status === 'pendente_confirmacao' && (
                          <option value="pendente_confirmacao" disabled>
                            pendente_confirmacao
                          </option>
                        )}
                        {STATUS_OPCOES.map((s) => (
                          <option key={s} value={s}>
                            {s}
                          </option>
                        ))}
                      </select>
                    </div>
                  </td>
                  <td className="px-4 py-3 text-right">
                    <button
                      type="button"
                      onClick={() => void removerPedido(p.pedido_id)}
                      className="rounded border border-rose-800 px-2.5 py-1 text-xs text-rose-300 hover:bg-rose-950"
                    >
                      Remover
                    </button>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      <div className="flex items-center justify-between text-xs text-slate-400">
        <span>Total de pedidos do tenant: {total}</span>
        <div className="flex items-center gap-2">
          <button
            type="button"
            disabled={page <= 1}
            onClick={() => setPage((p) => Math.max(1, p - 1))}
            className="rounded border border-slate-700 px-3 py-1 disabled:opacity-40"
          >
            Anterior
          </button>
          <span>Página {page}</span>
          <button
            type="button"
            disabled={page * 10 >= total}
            onClick={() => setPage((p) => p + 1)}
            className="rounded border border-slate-700 px-3 py-1 disabled:opacity-40"
          >
            Próxima
          </button>
        </div>
      </div>
    </div>
  )
}
