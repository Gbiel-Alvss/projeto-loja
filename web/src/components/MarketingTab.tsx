import { useCallback, useEffect, useState } from 'react'
import { Package, RefreshCw, ShieldAlert } from 'lucide-react'
import {
  ApiError,
  MarketplacePergunta,
  TendenciasResponse,
  apiRequest,
  aprovarPerguntaMarketplace,
  listarPerguntasMarketplace,
} from '../api'
import { RegrasECopilotoPanel } from './RegrasECopilotoPanel'

interface Props {
  apiKey: string
  buscaRapida?: string
}

export function MarketingTab({ apiKey, buscaRapida = '' }: Props) {
  const [dias, setDias] = useState(30)
  const [topBuscas, setTopBuscas] = useState<TendenciasResponse | null>(null)
  const [oportunidades, setOportunidades] = useState<TendenciasResponse | null>(null)
  const [perguntas, setPerguntas] = useState<MarketplacePergunta[]>([])
  const [rascunhos, setRascunhos] = useState<Record<number, string>>({})
  const [carregando, setCarregando] = useState(false)
  const [aprovandoId, setAprovandoId] = useState<number | null>(null)
  const [erro, setErro] = useState('')
  const [aviso, setAviso] = useState('')

  const carregar = useCallback(async () => {
    if (!apiKey) return
    setCarregando(true)
    setErro('')
    try {
      const [respTop, respOport, respPergs] = await Promise.all([
        apiRequest<TendenciasResponse>(`/analytics/tendencias?dias=${dias}&limite=15&sem_resultado=false`, { apiKey }),
        apiRequest<TendenciasResponse>(`/analytics/tendencias?dias=${dias}&limite=15&sem_resultado=true`, { apiKey }),
        listarPerguntasMarketplace(apiKey),
      ])
      setTopBuscas(respTop.data)
      setOportunidades(respOport.data)
      setPerguntas(respPergs)
      setRascunhos((prev) => {
        const next = { ...prev }
        for (const p of respPergs) {
          if (next[p.id] === undefined) next[p.id] = p.resposta_final || p.sugestao_ia || ''
        }
        return next
      })
    } catch (e) {
      setErro(e instanceof ApiError ? e.message : 'Não foi possível carregar os dados de demanda e buscas.')
    } finally {
      setCarregando(false)
    }
  }, [apiKey, dias])

  useEffect(() => {
    void carregar()
  }, [carregar])

  const aprovar = async (id: number) => {
    const texto = (rascunhos[id] ?? '').trim()
    if (!texto) {
      setErro('Escreva ou revise a resposta antes de publicar.')
      return
    }
    setErro('')
    setAviso('')
    setAprovandoId(id)
    try {
      const atualizada = await aprovarPerguntaMarketplace(apiKey, id, texto)
      setPerguntas((prev) => prev.map((p) => (p.id === id ? atualizada : p)))
      setAviso('Resposta publicada no Mercado Livre.')
    } catch (e) {
      setErro(e instanceof ApiError ? e.message : 'Falha ao publicar resposta.')
    } finally {
      setAprovandoId(null)
    }
  }

  const filtro = buscaRapida.trim().toLowerCase()
  const listaOport = (oportunidades?.tendencias ?? []).filter((t) => !filtro || t.termo.toLowerCase().includes(filtro))
  const listaTop = (topBuscas?.tendencias ?? []).filter((t) => !filtro || t.termo.toLowerCase().includes(filtro))
  const perguntasPendentes = perguntas.filter((p) => p.status !== 'respondida').length

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-6">
        <div>
          <h1 className="text-[28px] font-semibold leading-tight tracking-[-0.02em] text-[#FAFAFA]">
            Demanda &amp; Buscas
          </h1>
          <p className="mt-1 text-sm text-[#A1A1AA]">
            Oportunidades perdidas na vitrine, termos mais buscados e perguntas de anúncios.
          </p>
        </div>

        <div className="flex items-center gap-6">
          <div>
            <p className="text-[11px] font-medium uppercase tracking-[0.05em] text-[#71717A]">Oportunidades</p>
            <p className="mt-0.5 text-2xl font-semibold text-[#F87171] tabular-nums">{listaOport.length}</p>
          </div>
          <div className="h-9 w-px bg-[#222228]" />
          <div>
            <p className="text-[11px] font-medium uppercase tracking-[0.05em] text-[#71717A]">Perguntas Pendentes</p>
            <p className="mt-0.5 text-2xl font-semibold text-[#FBBF24] tabular-nums">{perguntasPendentes}</p>
          </div>
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex rounded-full border border-[#1F1F24] bg-[#131316] p-1">
          {[7, 15, 30, 90].map((d) => (
            <button
              key={d}
              type="button"
              onClick={() => setDias(d)}
              className={`rounded-full px-3.5 py-1 text-xs font-medium tabular-nums transition ${
                dias === d ? 'bg-[#232329] text-[#FAFAFA]' : 'text-[#A1A1AA] hover:text-[#FAFAFA]'
              }`}
            >
              {d}d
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

      <div className="grid gap-5 md:grid-cols-2">
        <section className="dp-card overflow-hidden">
          <div className="border-b border-[#1F1F24] px-6 py-4">
            <h2 className="text-base font-semibold text-[#FAFAFA]">Oportunidades Perdidas</h2>
            <p className="mt-0.5 text-xs text-[#71717A]">Buscas com 0 resultados</p>
          </div>
          {listaOport.length === 0 ? (
            <p className="px-6 py-6 text-sm text-[#71717A]">Nenhuma busca sem resultado no período.</p>
          ) : (
            <table className="w-full text-left text-sm">
              <thead className="border-b border-[#1F1F24]">
                <tr>
                  <th className="dp-th px-6 py-2.5">Termo</th>
                  <th className="dp-th px-6 py-2.5 text-right">Volume</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#1F1F24]">
                {listaOport.map((t) => (
                  <tr key={t.termo} className="hover:bg-[#1A1A1F]/40">
                    <td className="px-6 py-3 font-medium text-[#FAFAFA]">{t.termo}</td>
                    <td className="px-6 py-3 text-right font-mono text-xs text-[#F87171] tabular-nums">
                      {t.total_buscas} busca(s)
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </section>

        <section className="dp-card overflow-hidden">
          <div className="border-b border-[#1F1F24] px-6 py-4">
            <h2 className="text-base font-semibold text-[#FAFAFA]">Termos Mais Buscados</h2>
            <p className="mt-0.5 text-xs text-[#71717A]">Ranking de pesquisas na vitrine</p>
          </div>
          {listaTop.length === 0 ? (
            <p className="px-6 py-6 text-sm text-[#71717A]">Nenhuma busca registrada no período.</p>
          ) : (
            <table className="w-full text-left text-sm">
              <thead className="border-b border-[#1F1F24]">
                <tr>
                  <th className="dp-th px-6 py-2.5">Termo</th>
                  <th className="dp-th px-6 py-2.5 text-right">Buscas</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#1F1F24]">
                {listaTop.map((t) => (
                  <tr key={t.termo} className="hover:bg-[#1A1A1F]/40">
                    <td className="px-6 py-3">
                      <p className="font-medium text-[#FAFAFA]">{t.termo}</p>
                      <p className="text-xs text-[#71717A] tabular-nums">
                        média de {t.media_resultados.toFixed(1)} resultados
                      </p>
                    </td>
                    <td className="px-6 py-3 text-right font-mono text-xs text-[#9896FF] tabular-nums">
                      {t.total_buscas}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </section>
      </div>

      <section className="dp-card space-y-4 p-6">
        <div>
          <h2 className="text-base font-semibold text-[#FAFAFA]">Perguntas de Anúncios (Mercado Livre)</h2>
          <p className="mt-0.5 text-xs text-[#A1A1AA]">
            Revise a sugestão preparada com base nas políticas da loja e publique em um clique.
          </p>
        </div>

        {perguntas.length === 0 ? (
          <p className="py-4 text-sm text-[#71717A]">Nenhuma pergunta recebida até o momento.</p>
        ) : (
          <div className="space-y-4">
            {perguntas.map((p) => {
              const respondida = p.status === 'respondida'
              return (
                <div key={p.id} className="dp-panel space-y-3 p-4">
                  <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-mono text-[#A1A1AA]">Anúncio {p.item_id || p.external_question_id}</span>
                      {p.confianca && (
                        <span
                          className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${
                            p.confianca === 'alta'
                              ? 'bg-[#34D399]/10 text-[#34D399]'
                              : p.confianca === 'media'
                                ? 'bg-[#FBBF24]/10 text-[#FBBF24]'
                                : 'bg-[#F87171]/10 text-[#F87171]'
                          }`}
                        >
                          Confiança {p.confianca === 'alta' ? 'Alta' : p.confianca === 'media' ? 'Média' : 'Baixa'}
                        </span>
                      )}
                    </div>
                    <span className={`px-2.5 py-0.5 font-medium ${respondida ? 'dp-badge-ok' : 'dp-badge-warn'}`}>
                      {respondida ? 'Respondida' : 'Aguardando aprovação'}
                    </span>
                  </div>

                  {p.produto_resumo && (
                    <div className="flex items-center gap-2 rounded-lg border border-[#1F1F24] bg-[#0A0A0C] px-3 py-1.5 text-xs text-[#A1A1AA]">
                      <Package className="h-3.5 w-3.5 shrink-0 text-[#9896FF]" strokeWidth={1.6} />
                      <span className="truncate">{p.produto_resumo}</span>
                    </div>
                  )}

                  {p.compliance_ajustado && (
                    <div className="flex items-start gap-2 rounded-lg border border-[#FBBF24]/30 bg-[#FBBF24]/10 px-3 py-2 text-xs text-[#FBBF24]">
                      <ShieldAlert className="mt-0.5 h-3.5 w-3.5 shrink-0" strokeWidth={1.6} />
                      <span>
                        Aviso de compliance: a sugestão foi ajustada automaticamente para evitar contato externo ou links proibidos.
                      </span>
                    </div>
                  )}

                  <p className="text-sm font-medium text-[#FAFAFA]">&ldquo;{p.pergunta}&rdquo;</p>
                  <textarea
                    rows={3}
                    disabled={respondida}
                    value={rascunhos[p.id] ?? ''}
                    onChange={(e) => setRascunhos((prev) => ({ ...prev, [p.id]: e.target.value }))}
                    placeholder="Escreva a resposta para o comprador..."
                    className="w-full rounded-xl border border-[#26262C] bg-[#0A0A0C] p-3 text-sm text-[#FAFAFA] placeholder-[#71717A] outline-none focus:border-[#9896FF] disabled:opacity-60"
                  />
                  {!respondida && (
                    <div className="flex justify-end">
                      <button
                        type="button"
                        disabled={aprovandoId === p.id}
                        onClick={() => void aprovar(p.id)}
                        className="dp-btn-primary px-5 py-1.5 text-xs"
                      >
                        {aprovandoId === p.id ? 'Publicando...' : 'Aprovar e Responder'}
                      </button>
                    </div>
                  )}
                </div>
              )
            })}
          </div>
        )}
      </section>

      <RegrasECopilotoPanel apiKey={apiKey} />
    </div>
  )
}
