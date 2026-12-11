import { useCallback, useEffect, useState } from 'react'
import { ChevronLeft, ChevronRight, RefreshCw } from 'lucide-react'
import {
  ApiError,
  Lead,
  LeadStatus,
  atualizarStatusLeadAdmin,
  listarLeadsAdmin,
} from '../api'

interface Props {
  apiKey: string
  buscaRapida?: string
}

const STATUS_OPCOES: { valor: '' | LeadStatus; label: string }[] = [
  { valor: '', label: 'Todos' },
  { valor: 'novo', label: 'Novo' },
  { valor: 'em_contato', label: 'Em Contato' },
  { valor: 'qualificado', label: 'Qualificado' },
  { valor: 'convertido', label: 'Convertido' },
  { valor: 'descartado', label: 'Descartado' },
]

const STATUS_EDITAVEIS: { valor: LeadStatus; label: string }[] = [
  { valor: 'novo', label: 'Novo' },
  { valor: 'em_contato', label: 'Em Contato' },
  { valor: 'qualificado', label: 'Qualificado' },
  { valor: 'convertido', label: 'Convertido' },
  { valor: 'descartado', label: 'Descartado' },
]

function corStatus(status: string): string {
  switch (status) {
    case 'novo':
      return 'border-[#9896FF]/40 bg-[#9896FF]/10 text-[#9896FF]'
    case 'em_contato':
      return 'border-[#FBBF24]/40 bg-[#FBBF24]/10 text-[#FBBF24]'
    case 'qualificado':
      return 'border-[#38BDF8]/40 bg-[#38BDF8]/10 text-[#38BDF8]'
    case 'convertido':
      return 'border-[#34D399]/40 bg-[#34D399]/10 text-[#34D399]'
    default:
      return 'border-[#3F3F46] bg-[#1A1A1F] text-[#A1A1AA]'
  }
}

function formatarData(iso: string): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString('pt-BR', {
    day: '2-digit',
    month: '2-digit',
    year: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

export function LeadsTab({ apiKey, buscaRapida = '' }: Props) {
  const [statusFiltro, setStatusFiltro] = useState<'' | LeadStatus>('')
  const [page, setPage] = useState(1)
  const [leads, setLeads] = useState<Lead[]>([])
  const [total, setTotal] = useState(0)
  const [totalPages, setTotalPages] = useState(1)
  const [carregando, setCarregando] = useState(false)
  const [atualizandoId, setAtualizandoId] = useState<number | null>(null)
  const [erro, setErro] = useState('')
  const [aviso, setAviso] = useState('')

  const carregar = useCallback(async () => {
    if (!apiKey) return
    setCarregando(true)
    setErro('')
    try {
      const resp = await listarLeadsAdmin(apiKey, {
        status: statusFiltro || undefined,
        page,
        limit: 20,
      })
      setLeads(resp.leads ?? [])
      setTotal(resp.total ?? 0)
      setTotalPages(resp.total_pages ?? 1)
    } catch (e) {
      setErro(e instanceof ApiError ? e.message : 'Não foi possível carregar os leads.')
    } finally {
      setCarregando(false)
    }
  }, [apiKey, page, statusFiltro])

  useEffect(() => {
    void carregar()
  }, [carregar])

  const alterarStatus = async (id: number, novoStatus: LeadStatus) => {
    setErro('')
    setAviso('')
    setAtualizandoId(id)
    try {
      const atualizado = await atualizarStatusLeadAdmin(apiKey, id, novoStatus)
      setLeads((prev) => prev.map((l) => (l.id === id ? atualizado : l)))
      setAviso(`Status do lead #${id} atualizado.`)
    } catch (e) {
      setErro(e instanceof ApiError ? e.message : 'Falha ao atualizar status do lead.')
    } finally {
      setAtualizandoId(null)
    }
  }

  const termo = buscaRapida.trim().toLowerCase()
  const leadsFiltrados = leads.filter((l) => {
    if (!termo) return true
    return (
      l.nome.toLowerCase().includes(termo) ||
      l.email.toLowerCase().includes(termo) ||
      l.empresa.toLowerCase().includes(termo) ||
      l.canais.toLowerCase().includes(termo) ||
      l.whatsapp.toLowerCase().includes(termo)
    )
  })

  const qtdNovos = leads.filter((l) => l.status === 'novo').length
  const qtdConvertidos = leads.filter((l) => l.status === 'convertido').length

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-6">
        <div>
          <h1 className="text-[28px] font-semibold leading-tight tracking-[-0.02em] text-[#FAFAFA]">
            Leads Comerciais
          </h1>
          <p className="mt-1 text-sm text-[#A1A1AA]">
            Solicitações de demonstração capturadas pela landing page. Acesso exclusivo do administrador da plataforma.
          </p>
        </div>

        <div className="flex items-center gap-6">
          <div>
            <p className="text-[11px] font-medium uppercase tracking-[0.05em] text-[#71717A]">Total</p>
            <p className="mt-0.5 text-2xl font-semibold text-[#FAFAFA] tabular-nums">{total}</p>
          </div>
          <div className="h-9 w-px bg-[#222228]" />
          <div>
            <p className="text-[11px] font-medium uppercase tracking-[0.05em] text-[#71717A]">Novos (pág.)</p>
            <p className="mt-0.5 text-2xl font-semibold text-[#9896FF] tabular-nums">{qtdNovos}</p>
          </div>
          <div className="h-9 w-px bg-[#222228]" />
          <div>
            <p className="text-[11px] font-medium uppercase tracking-[0.05em] text-[#71717A]">Convertidos</p>
            <p className="mt-0.5 text-2xl font-semibold text-[#34D399] tabular-nums">{qtdConvertidos}</p>
          </div>
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex flex-wrap rounded-full border border-[#1F1F24] bg-[#131316] p-1">
          {STATUS_OPCOES.map((opt) => (
            <button
              key={opt.valor || 'todos'}
              type="button"
              onClick={() => {
                setPage(1)
                setStatusFiltro(opt.valor)
              }}
              className={`rounded-full px-3.5 py-1 text-xs font-medium transition ${
                statusFiltro === opt.valor ? 'bg-[#232329] text-[#FAFAFA]' : 'text-[#A1A1AA] hover:text-[#FAFAFA]'
              }`}
            >
              {opt.label}
            </button>
          ))}
        </div>

        <button
          type="button"
          onClick={() => void carregar()}
          className="dp-btn-ghost inline-flex items-center gap-1.5 px-3.5 py-1.5 text-xs"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${carregando ? 'animate-spin' : ''}`} strokeWidth={1.6} />
          Atualizar
        </button>
      </div>

      {erro && <div className="dp-badge-err rounded-2xl px-4 py-3 text-sm">{erro}</div>}
      {aviso && <div className="dp-badge-ok rounded-2xl px-4 py-3 text-sm">{aviso}</div>}

      <section className="dp-card overflow-hidden">
        {leadsFiltrados.length === 0 ? (
          <p className="px-6 py-10 text-center text-sm text-[#71717A]">
            {carregando ? 'Carregando leads...' : 'Nenhum lead encontrado para o filtro selecionado.'}
          </p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-[#1F1F24]">
                <tr>
                  <th className="dp-th px-5 py-3">Lead / Empresa</th>
                  <th className="dp-th px-5 py-3">Contato</th>
                  <th className="dp-th px-5 py-3">Canais &amp; Mensagem</th>
                  <th className="dp-th px-5 py-3">Recebido em</th>
                  <th className="dp-th px-5 py-3 text-right">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#1F1F24]">
                {leadsFiltrados.map((lead) => (
                  <tr key={lead.id} className="hover:bg-[#1A1A1F]/40">
                    <td className="px-5 py-3.5 align-top">
                      <p className="font-medium text-[#FAFAFA]">{lead.nome}</p>
                      <p className="mt-0.5 text-xs text-[#71717A]">
                        {lead.empresa || 'Empresa não informada'} &middot; #{lead.id}
                      </p>
                    </td>
                    <td className="px-5 py-3.5 align-top">
                      <p className="text-xs text-[#FAFAFA]">{lead.email}</p>
                      <p className="mt-0.5 font-mono text-xs text-[#A1A1AA] tabular-nums">
                        {lead.whatsapp || 'Sem WhatsApp'}
                      </p>
                    </td>
                    <td className="max-w-xs px-5 py-3.5 align-top">
                      <p className="text-xs font-medium text-[#FAFAFA]">{lead.canais || 'Não informado'}</p>
                      {lead.mensagem && (
                        <p className="mt-1 line-clamp-2 text-xs text-[#71717A]" title={lead.mensagem}>
                          {lead.mensagem}
                        </p>
                      )}
                    </td>
                    <td className="whitespace-nowrap px-5 py-3.5 align-top font-mono text-xs text-[#A1A1AA] tabular-nums">
                      {formatarData(lead.criado_em)}
                    </td>
                    <td className="px-5 py-3.5 text-right align-top">
                      <select
                        value={lead.status}
                        disabled={atualizandoId === lead.id}
                        onChange={(e) => void alterarStatus(lead.id, e.target.value as LeadStatus)}
                        className={`rounded-full border px-3 py-1 text-xs font-medium outline-none transition disabled:opacity-50 ${corStatus(
                          lead.status,
                        )}`}
                      >
                        {STATUS_EDITAVEIS.map((opt) => (
                          <option key={opt.valor} value={opt.valor} className="bg-[#131316] text-[#FAFAFA]">
                            {opt.label}
                          </option>
                        ))}
                      </select>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        {totalPages > 1 && (
          <div className="flex items-center justify-between border-t border-[#1F1F24] px-5 py-3 text-xs text-[#A1A1AA]">
            <span className="tabular-nums">
              Página {page} de {totalPages} ({total} leads)
            </span>
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={page <= 1}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
                className="dp-btn-ghost inline-flex items-center gap-1 px-3 py-1 text-xs disabled:opacity-40"
              >
                <ChevronLeft className="h-3.5 w-3.5" />
                Anterior
              </button>
              <button
                type="button"
                disabled={page >= totalPages}
                onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                className="dp-btn-ghost inline-flex items-center gap-1 px-3 py-1 text-xs disabled:opacity-40"
              >
                Próxima
                <ChevronRight className="h-3.5 w-3.5" />
              </button>
            </div>
          </div>
        )}
      </section>
    </div>
  )
}
