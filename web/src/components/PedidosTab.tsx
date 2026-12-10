import { useCallback, useEffect, useState } from 'react'
import { FileSpreadsheet, Plus, RefreshCw, Trash2 } from 'lucide-react'
import { ApiError, ImportarCSVResponse, Pedido, apiRequest, assinarHMAC, formatarCentavos, importarPedidosCSV } from '../api'
import { CanalEmblema, nomeCanalAmigavel } from './CanalEmblema'

const STATUS_OPCOES = [
  { value: 'CONFIRMADO', label: 'Confirmado' },
  { value: 'EM_PREPARACAO', label: 'Em preparação' },
  { value: 'ENVIADO', label: 'Enviado' },
  { value: 'ENTREGUE', label: 'Entregue' },
  { value: 'CANCELADO', label: 'Cancelado' },
]

interface Props {
  apiKey: string
  webhookSecret: string
  buscaGlobal?: string
  acaoExterna?: { tipo: 'novo' | 'csv'; seq: number } | null
}

function classeSelectStatus(status: string): string {
  switch (status) {
    case 'CONFIRMADO':
    case 'ENTREGUE':
      return 'border-[#34D399]/35 bg-[#34D399]/10 text-[#34D399]'
    case 'pendente_confirmacao':
    case 'EM_PREPARACAO':
    case 'ENVIADO':
      return 'border-[#FBBF24]/35 bg-[#FBBF24]/10 text-[#FBBF24]'
    case 'CANCELADO':
      return 'border-[#F87171]/35 bg-[#F87171]/10 text-[#F87171]'
    default:
      return 'border-[#26262C] bg-[#1A1A1F] text-[#FAFAFA]'
  }
}

export function PedidosTab({ apiKey, webhookSecret, buscaGlobal = '', acaoExterna }: Props) {
  const [pedidos, setPedidos] = useState<Pedido[]>([])
  const [page, setPage] = useState(1)
  const [total, setTotal] = useState(0)
  const [filtroCliente, setFiltroCliente] = useState('')
  const [filtroStatus, setFiltroStatus] = useState('')
  const [loading, setLoading] = useState(false)
  const [erro, setErro] = useState('')
  const [sucesso, setSucesso] = useState('')

  const [modalNovo, setModalNovo] = useState(false)
  const [cliente, setCliente] = useState('')
  const [itemNome, setItemNome] = useState('')
  const [itemPrecoReais, setItemPrecoReais] = useState('')
  const [criando, setCriando] = useState(false)

  const [modalCSV, setModalCSV] = useState(false)
  const [canalCSV, setCanalCSV] = useState('mercado_livre')
  const [arquivoCSV, setArquivoCSV] = useState<File | null>(null)
  const [importandoCSV, setImportandoCSV] = useState(false)
  const [resumoCSV, setResumoCSV] = useState<ImportarCSVResponse | null>(null)

  useEffect(() => {
    if (!acaoExterna) return
    if (acaoExterna.tipo === 'novo') setModalNovo(true)
    if (acaoExterna.tipo === 'csv') {
      setResumoCSV(null)
      setModalCSV(true)
    }
  }, [acaoExterna])

  const termoBuscaEfetivo = (filtroCliente || buscaGlobal).trim()

  const carregarPedidos = useCallback(async () => {
    if (!apiKey) return
    setLoading(true)
    setErro('')
    try {
      const params = new URLSearchParams({ page: String(page), limit: '10' })
      if (termoBuscaEfetivo) params.set('cliente', termoBuscaEfetivo)
      if (filtroStatus) params.set('status', filtroStatus)

      const { data, headers } = await apiRequest<Pedido[]>(`/pedidos?${params.toString()}`, { apiKey })
      setPedidos(Array.isArray(data) ? data : [])
      setTotal(Number(headers.get('X-Total-Count') ?? '0'))
    } catch (e) {
      setErro(e instanceof ApiError ? e.message : 'Não foi possível carregar os pedidos.')
    } finally {
      setLoading(false)
    }
  }, [apiKey, page, termoBuscaEfetivo, filtroStatus])

  useEffect(() => {
    void carregarPedidos()
  }, [carregarPedidos])

  const criarPedido = async (e: React.FormEvent) => {
    e.preventDefault()
    setErro('')
    setSucesso('')
    const preco = Number(itemPrecoReais.replace(',', '.'))
    if (!cliente.trim() || !itemNome.trim() || Number.isNaN(preco) || preco <= 0) {
      setErro('Preencha cliente, produto e um valor positivo em reais (ex: 199,90).')
      return
    }
    if (!webhookSecret.trim()) {
      setErro('Informe o Segredo de Assinatura (HMAC) em "Chaves" para registrar pedidos manuais.')
      return
    }

    setCriando(true)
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
      setModalNovo(false)
      setSucesso('Pedido registrado com sucesso.')
      await carregarPedidos()
    } catch (err) {
      setErro(err instanceof ApiError ? err.message : 'Não foi possível registrar o pedido.')
    } finally {
      setCriando(false)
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
      setSucesso(`Status do pedido #${id} atualizado.`)
      await carregarPedidos()
    } catch (err) {
      setErro(err instanceof ApiError ? err.message : 'Não foi possível atualizar o status.')
    }
  }

  const removerPedido = async (id: number) => {
    setErro('')
    setSucesso('')
    try {
      await apiRequest(`/pedidos/${id}`, { method: 'DELETE', apiKey })
      setSucesso(`Pedido #${id} removido.`)
      await carregarPedidos()
    } catch (err) {
      setErro(err instanceof ApiError ? err.message : 'Não foi possível remover o pedido.')
    }
  }

  const enviarCSV = async (e: React.FormEvent) => {
    e.preventDefault()
    setErro('')
    setSucesso('')
    setResumoCSV(null)
    if (!arquivoCSV) {
      setErro('Selecione um arquivo CSV para importar.')
      return
    }
    setImportandoCSV(true)
    try {
      const resp = await importarPedidosCSV(apiKey, canalCSV, arquivoCSV)
      setResumoCSV(resp)
      setSucesso(`Importação concluída: ${resp.importados} novo(s), ${resp.duplicados} já existente(s).`)
      await carregarPedidos()
    } catch (err) {
      if (err instanceof ApiError && err.status === 403) {
        setErro('Apenas perfis administrador ou financeiro podem importar planilhas.')
      } else {
        setErro(err instanceof ApiError ? err.message : 'Não foi possível importar a planilha.')
      }
    } finally {
      setImportandoCSV(false)
    }
  }

  const valorPagina = pedidos.reduce((acc, p) => acc + (p.items ?? []).reduce((s, i) => s + i.preco, 0), 0)

  return (
    <div className="space-y-6">
      {/* Page Header com KPIs inline */}
      <div className="flex flex-wrap items-end justify-between gap-6">
        <div>
          <h1 className="text-[28px] font-semibold leading-tight tracking-[-0.02em] text-[#FAFAFA]">Pedidos</h1>
          <p className="mt-1 text-sm text-[#A1A1AA]">
            Acompanhe vendas de todos os canais, atualize status e importe planilhas.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-6">
          <div>
            <p className="text-[11px] font-medium uppercase tracking-[0.05em] text-[#71717A]">Total de Pedidos</p>
            <p className="mt-0.5 text-2xl font-semibold text-[#FAFAFA] tabular-nums">{total}</p>
          </div>
          <div className="hidden h-9 w-px bg-[#222228] sm:block" />
          <div>
            <p className="text-[11px] font-medium uppercase tracking-[0.05em] text-[#71717A]">Volume na Página</p>
            <p className="mt-0.5 text-2xl font-semibold text-[#34D399] tabular-nums">{formatarCentavos(valorPagina)}</p>
          </div>
        </div>
      </div>

      {/* Filter Bar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <div className="inline-flex rounded-full border border-[#1F1F24] bg-[#131316] p-1">
            {[
              { value: '', label: 'Todos' },
              { value: 'CONFIRMADO', label: 'Confirmados' },
              { value: 'ENVIADO', label: 'Enviados' },
              { value: 'CANCELADO', label: 'Cancelados' },
            ].map((st) => (
              <button
                key={st.value || 'all'}
                type="button"
                onClick={() => {
                  setPage(1)
                  setFiltroStatus(st.value)
                }}
                className={`rounded-full px-3 py-1 text-xs font-medium transition ${
                  filtroStatus === st.value ? 'bg-[#232329] text-[#FAFAFA]' : 'text-[#A1A1AA] hover:text-[#FAFAFA]'
                }`}
              >
                {st.label}
              </button>
            ))}
          </div>

          <input
            value={filtroCliente}
            onChange={(e) => {
              setPage(1)
              setFiltroCliente(e.target.value)
            }}
            placeholder="Filtrar cliente..."
            className="dp-input w-44 px-3.5 py-1.5 text-xs"
          />

          <button
            type="button"
            onClick={() => void carregarPedidos()}
            className="dp-btn-ghost inline-flex items-center gap-1.5 px-3.5 py-1.5 text-xs"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} strokeWidth={1.6} />
            Atualizar
          </button>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => {
              setResumoCSV(null)
              setModalCSV(true)
            }}
            className="dp-btn-ghost inline-flex items-center gap-1.5 px-4 py-1.5 text-xs"
          >
            <FileSpreadsheet className="h-3.5 w-3.5" strokeWidth={1.6} />
            Importar CSV
          </button>
          <button
            type="button"
            onClick={() => setModalNovo(true)}
            className="dp-btn-primary inline-flex items-center gap-1.5 px-4 py-1.5 text-xs"
          >
            <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
            Novo Pedido
          </button>
        </div>
      </div>

      {erro && <div className="dp-badge-err rounded-2xl px-4 py-3 text-sm">{erro}</div>}
      {sucesso && <div className="dp-badge-ok rounded-2xl px-4 py-3 text-sm">{sucesso}</div>}

      {/* Tabela Dark Pro */}
      <div className="dp-card overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-[#1F1F24]">
            <tr>
              <th className="dp-th px-5 py-3.5">Canal / Pedido</th>
              <th className="dp-th px-5 py-3.5">Cliente &amp; Produtos</th>
              <th className="dp-th px-5 py-3.5 text-right">Valor</th>
              <th className="dp-th px-5 py-3.5">Status</th>
              <th className="dp-th px-5 py-3.5 text-right">Ações</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#1F1F24]">
            {loading ? (
              <tr>
                <td colSpan={5} className="px-5 py-12 text-center text-sm text-[#71717A]">
                  Carregando pedidos...
                </td>
              </tr>
            ) : pedidos.length === 0 ? (
              <tr>
                <td colSpan={5} className="px-5 py-12 text-center text-sm text-[#71717A]">
                  Nenhum pedido encontrado.
                </td>
              </tr>
            ) : (
              pedidos.map((p) => {
                const totalPedido = (p.items ?? []).reduce((acc, item) => acc + item.preco, 0)
                const resumoItens = (p.items ?? []).map((i) => i.nome).join(', ')
                return (
                  <tr key={p.pedido_id} className="transition hover:bg-[#1A1A1F]/40">
                    <td className="px-5 py-3.5">
                      <div className="flex items-center gap-3">
                        <CanalEmblema canal={p.canal} />
                        <div>
                          <p className="font-mono text-sm font-medium text-[#FAFAFA] tabular-nums">#{p.pedido_id}</p>
                          <p className="text-xs text-[#71717A]">{nomeCanalAmigavel(p.canal)}</p>
                        </div>
                      </div>
                    </td>
                    <td className="px-5 py-3.5">
                      <p className="font-medium text-[#FAFAFA]">{p.cliente}</p>
                      <p className="max-w-md truncate text-xs text-[#71717A]" title={resumoItens}>
                        {resumoItens || 'Sem itens detalhados'}
                      </p>
                    </td>
                    <td className="px-5 py-3.5 text-right font-mono text-sm font-medium text-[#FAFAFA] tabular-nums">
                      {formatarCentavos(totalPedido)}
                    </td>
                    <td className="px-5 py-3.5">
                      <select
                        value={p.status}
                        onChange={(e) => void alterarStatus(p.pedido_id, e.target.value)}
                        aria-label={`Status do pedido ${p.pedido_id}`}
                        className={`rounded-full border px-3 py-1 text-xs font-medium outline-none transition ${classeSelectStatus(p.status)}`}
                      >
                        {p.status === 'pendente_confirmacao' && (
                          <option value="pendente_confirmacao" disabled className="bg-[#131316] text-[#FBBF24]">
                            Aguardando confirmação
                          </option>
                        )}
                        {STATUS_OPCOES.map((s) => (
                          <option key={s.value} value={s.value} className="bg-[#131316] text-[#FAFAFA]">
                            {s.label}
                          </option>
                        ))}
                      </select>
                    </td>
                    <td className="px-5 py-3.5 text-right">
                      <button
                        type="button"
                        onClick={() => void removerPedido(p.pedido_id)}
                        className="dp-btn-danger inline-flex items-center gap-1 px-3 py-1 text-xs"
                      >
                        <Trash2 className="h-3 w-3" strokeWidth={1.6} />
                        Remover
                      </button>
                    </td>
                  </tr>
                )
              })
            )}
          </tbody>
        </table>
      </div>

      {/* Paginação */}
      <div className="flex items-center justify-between text-xs text-[#71717A] tabular-nums">
        <span>Mostrando página {page} &middot; {total} pedido(s) no total</span>
        <div className="flex items-center gap-2">
          <button
            type="button"
            disabled={page <= 1}
            onClick={() => setPage((p) => Math.max(1, p - 1))}
            className="dp-btn-ghost px-3.5 py-1.5 text-xs"
          >
            Anterior
          </button>
          <button
            type="button"
            disabled={page * 10 >= total}
            onClick={() => setPage((p) => p + 1)}
            className="dp-btn-ghost px-3.5 py-1.5 text-xs"
          >
            Próxima
          </button>
        </div>
      </div>

      {/* Modal Novo Pedido */}
      {modalNovo && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4"
          onClick={() => setModalNovo(false)}
        >
          <form
            onSubmit={criarPedido}
            onClick={(e) => e.stopPropagation()}
            className="dp-card w-full max-w-md space-y-5 p-6"
          >
            <div className="flex items-start justify-between gap-4">
              <div>
                <p className="text-[11px] font-medium uppercase tracking-wider text-[#9896FF]">Venda Manual</p>
                <h2 className="mt-0.5 text-xl font-semibold text-[#FAFAFA]">Novo Pedido</h2>
              </div>
              <button type="button" onClick={() => setModalNovo(false)} className="dp-btn-ghost px-3 py-1 text-xs">
                Fechar
              </button>
            </div>

            <div className="space-y-3.5">
              <label className="block text-xs text-[#A1A1AA]">
                Nome do cliente
                <input
                  value={cliente}
                  onChange={(e) => setCliente(e.target.value)}
                  placeholder="Ex: Maria Oliveira"
                  className="dp-input mt-1.5 w-full px-4 py-2 text-sm"
                />
              </label>
              <label className="block text-xs text-[#A1A1AA]">
                Produto
                <input
                  value={itemNome}
                  onChange={(e) => setItemNome(e.target.value)}
                  placeholder="Ex: Teclado Mecânico"
                  className="dp-input mt-1.5 w-full px-4 py-2 text-sm"
                />
              </label>
              <label className="block text-xs text-[#A1A1AA]">
                Valor em reais (R$)
                <input
                  value={itemPrecoReais}
                  onChange={(e) => setItemPrecoReais(e.target.value)}
                  placeholder="Ex: 249,90"
                  className="dp-input mt-1.5 w-full px-4 py-2 text-sm tabular-nums"
                />
              </label>
            </div>

            <div className="flex justify-end gap-2.5 border-t border-[#1F1F24] pt-4">
              <button type="button" onClick={() => setModalNovo(false)} className="dp-btn-ghost px-4 py-2 text-xs">
                Cancelar
              </button>
              <button type="submit" disabled={criando} className="dp-btn-primary px-5 py-2 text-xs">
                {criando ? 'Salvando...' : 'Criar Pedido'}
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Modal Importar CSV */}
      {modalCSV && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4"
          onClick={() => setModalCSV(false)}
        >
          <form
            onSubmit={enviarCSV}
            onClick={(e) => e.stopPropagation()}
            className="dp-card w-full max-w-lg space-y-5 p-6"
          >
            <div className="flex items-start justify-between gap-4">
              <div>
                <p className="text-[11px] font-medium uppercase tracking-wider text-[#9896FF]">Marketplaces</p>
                <h2 className="mt-0.5 text-xl font-semibold text-[#FAFAFA]">Importar Planilha CSV</h2>
                <p className="mt-1 text-xs text-[#A1A1AA]">
                  Aceita separador vírgula ou ponto e vírgula (até 5 MB). Pedidos já importados não são duplicados.
                </p>
              </div>
              <button type="button" onClick={() => setModalCSV(false)} className="dp-btn-ghost px-3 py-1 text-xs">
                Fechar
              </button>
            </div>

            <div className="space-y-3.5">
              <label className="block text-xs text-[#A1A1AA]">
                Canal de origem
                <select
                  value={canalCSV}
                  onChange={(e) => setCanalCSV(e.target.value)}
                  className="dp-input mt-1.5 w-full px-4 py-2 text-sm"
                >
                  <option value="mercado_livre">Mercado Livre</option>
                  <option value="shopee">Shopee</option>
                  <option value="outro">Outro Marketplace</option>
                </select>
              </label>

              <label className="block text-xs text-[#A1A1AA]">
                Arquivo (.csv)
                <input
                  type="file"
                  accept=".csv,text/csv"
                  onChange={(e) => setArquivoCSV(e.target.files?.[0] ?? null)}
                  className="dp-input mt-1.5 w-full px-4 py-1.5 text-sm file:mr-3 file:rounded-full file:border-0 file:bg-[#232329] file:px-3 file:py-1 file:text-xs file:text-[#FAFAFA]"
                />
              </label>
            </div>

            {resumoCSV && (
              <div className="dp-panel space-y-2 p-3.5 text-xs tabular-nums">
                <div className="flex flex-wrap gap-2">
                  <span className="dp-badge-ok px-3 py-1">
                    Importados: <strong>{resumoCSV.importados}</strong>
                  </span>
                  <span className="dp-badge-neutral px-3 py-1">
                    Já existentes: <strong>{resumoCSV.duplicados}</strong>
                  </span>
                  <span className="dp-badge-warn px-3 py-1">
                    Erros: <strong>{resumoCSV.erros.length}</strong>
                  </span>
                </div>
                {resumoCSV.erros.length > 0 && (
                  <ul className="list-disc space-y-0.5 pl-4 text-[#F87171]">
                    {resumoCSV.erros.slice(0, 8).map((item, idx) => (
                      <li key={idx}>
                        Linha {item.linha}: {item.motivo}
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            )}

            <div className="flex justify-end gap-2.5 border-t border-[#1F1F24] pt-4">
              <button type="button" onClick={() => setModalCSV(false)} className="dp-btn-ghost px-4 py-2 text-xs">
                Fechar
              </button>
              <button type="submit" disabled={importandoCSV} className="dp-btn-primary px-5 py-2 text-xs">
                {importandoCSV ? 'Importando...' : 'Importar Pedidos'}
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  )
}
