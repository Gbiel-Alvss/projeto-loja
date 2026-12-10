import { useCallback, useEffect, useRef, useState } from 'react'
import { Download, Printer, RefreshCw, Sparkles, Square } from 'lucide-react'
import {
  ApiError,
  FaturamentoResponse,
  RelatorioExecutivoResponse,
  TendenciasResponse,
  apiRequest,
  formatarCentavos,
  streamPerguntaIA,
} from '../api'
import { CanalEmblema, nomeCanalAmigavel } from './CanalEmblema'

const STORE_NAME = (import.meta.env.VITE_STORE_NAME as string | undefined)?.trim() || 'Relatório Comercial'

interface Props {
  apiKey: string
  buscaRapida?: string
}

export function RelatorioExecutivoTab({ apiKey, buscaRapida = '' }: Props) {
  const [dias, setDias] = useState(30)
  const [relatorio, setRelatorio] = useState<RelatorioExecutivoResponse | null>(null)
  const [faturamentoFallback, setFaturamentoFallback] = useState<FaturamentoResponse | null>(null)
  const [tendenciasFallback, setTendenciasFallback] = useState<TendenciasResponse | null>(null)
  const [semResultadoFallback, setSemResultadoFallback] = useState(false)
  const [modoRestrito, setModoRestrito] = useState(false)
  const [loading, setLoading] = useState(false)
  const [erro, setErro] = useState('')

  const [analiseIA, setAnaliseIA] = useState('')
  const [statusIA, setStatusIA] = useState('')
  const [erroIA, setErroIA] = useState('')
  const [streamingIA, setStreamingIA] = useState(false)
  const abortRef = useRef<AbortController | null>(null)

  const carregarFallbackPerfil = useCallback(async () => {
    setModoRestrito(true)
    setFaturamentoFallback(null)
    setTendenciasFallback(null)

    let carregouAlgum = false
    try {
      const { data } = await apiRequest<FaturamentoResponse>('/faturamento', { apiKey })
      setFaturamentoFallback(data)
      carregouAlgum = true
    } catch {
      // perfil sem acesso financeiro
    }

    try {
      const params = new URLSearchParams({
        dias: String(dias),
        limite: '15',
        sem_resultado: String(semResultadoFallback),
      })
      const { data } = await apiRequest<TendenciasResponse>(`/analytics/tendencias?${params.toString()}`, { apiKey })
      setTendenciasFallback(data)
      carregouAlgum = true
    } catch {
      // perfil sem acesso marketing
    }

    if (!carregouAlgum) {
      setErro('Seu perfil atual não possui permissão para visualizar indicadores consolidados.')
    }
  }, [apiKey, dias, semResultadoFallback])

  const carregar = useCallback(async () => {
    if (!apiKey) return
    setLoading(true)
    setErro('')
    setModoRestrito(false)
    try {
      const { data } = await apiRequest<RelatorioExecutivoResponse>(`/analytics/relatorio?dias=${dias}`, { apiKey })
      setRelatorio(data)
      setFaturamentoFallback(null)
      setTendenciasFallback(null)
    } catch (e) {
      setRelatorio(null)
      if (e instanceof ApiError && e.status === 403) {
        await carregarFallbackPerfil()
      } else {
        setErro(e instanceof ApiError ? e.message : 'Não foi possível carregar os indicadores da loja.')
      }
    } finally {
      setLoading(false)
    }
  }, [apiKey, dias, carregarFallbackPerfil])

  useEffect(() => {
    void carregar()
  }, [carregar])

  const exportarCSV = () => {
    if (!relatorio) return
    const linhas: string[] = [
      'Secao;Indicador;Valor',
      `KPI;Periodo (dias);${relatorio.periodo_dias}`,
      `KPI;Total de Pedidos;${relatorio.vendas.total_pedidos}`,
      `KPI;Pedidos Confirmados;${relatorio.vendas.pedidos_pagos}`,
      `KPI;Pedidos Aguardando Confirmacao;${relatorio.vendas.pedidos_pendentes}`,
      `KPI;Pedidos Cancelados;${relatorio.vendas.pedidos_cancelados}`,
      `KPI;Receita Confirmada (R$);${(relatorio.vendas.receita_confirmada_centavos / 100).toFixed(2).replace('.', ',')}`,
      `KPI;Receita Pendente (R$);${(relatorio.vendas.receita_pendente_centavos / 100).toFixed(2).replace('.', ',')}`,
      `KPI;Ticket Medio (R$);${(relatorio.vendas.ticket_medio_centavos / 100).toFixed(2).replace('.', ',')}`,
      `KPI;Taxa de Buscas Sem Resultado (%);${relatorio.buscas.taxa_sem_resultado_pct.toFixed(2).replace('.', ',')}`,
      '',
      'Vendas por Canal;Pedidos;Receita Confirmada (R$);Ticket Medio (R$)',
      ...relatorio.por_canal.map(
        (c) =>
          `${nomeCanalAmigavel(c.canal)};${c.total_pedidos};${(c.receita_confirmada_centavos / 100).toFixed(2).replace('.', ',')};${(c.ticket_medio_centavos / 100).toFixed(2).replace('.', ',')}`,
      ),
      '',
      'Serie Diaria;Pedidos;Receita Confirmada (R$);Buscas',
      ...relatorio.serie_diaria.map(
        (d) => `${d.data};${d.pedidos};${(d.receita_centavos / 100).toFixed(2).replace('.', ',')};${d.buscas}`,
      ),
      '',
      'Oportunidades Perdidas (0 resultados);Total Buscas;Media Resultados',
      ...relatorio.buscas.top_oportunidades.map((o) => `${o.termo};${o.total_buscas};${o.media_resultados.toFixed(1)}`),
    ]

    const blob = new Blob(['\uFEFF' + linhas.join('\r\n')], { type: 'text/csv;charset=utf-8;' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `relatorio-executivo-${relatorio.periodo_dias}d.csv`
    a.click()
    URL.revokeObjectURL(url)
  }

  const gerarAnaliseIA = async () => {
    if (!relatorio || !apiKey || streamingIA) return
    setAnaliseIA('')
    setErroIA('')
    setStatusIA('Preparando diagnóstico...')
    setStreamingIA(true)

    const resumoPrompt =
      `Gere um diagnóstico executivo objetivo em tópicos (máx. 6 bullets) com ações recomendadas usando EXATAMENTE estes números fechados dos últimos ${relatorio.periodo_dias} dias:\n` +
      `- Receita confirmada: ${formatarCentavos(relatorio.vendas.receita_confirmada_centavos)} (${relatorio.vendas.pedidos_pagos} pedidos pagos)\n` +
      `- Receita pendente: ${formatarCentavos(relatorio.vendas.receita_pendente_centavos)} (${relatorio.vendas.pedidos_pendentes} pendentes)\n` +
      `- Ticket médio: ${formatarCentavos(relatorio.vendas.ticket_medio_centavos)}\n` +
      `- Por canal: ${relatorio.por_canal.map((c) => `${nomeCanalAmigavel(c.canal)}=${formatarCentavos(c.receita_confirmada_centavos)} (${c.total_pedidos} pedidos)`).join(', ') || 'nenhum'}\n` +
      `- Buscas no site: ${relatorio.buscas.total_buscas} buscas, ${relatorio.buscas.taxa_sem_resultado_pct}% sem resultado.\n` +
      `- Top oportunidades perdidas: ${relatorio.buscas.top_oportunidades.map((o) => `${o.termo} (${o.total_buscas})`).join(', ') || 'nenhuma'}.`

    const controller = new AbortController()
    abortRef.current = controller

    try {
      await streamPerguntaIA(apiKey, resumoPrompt, `relatorio-${relatorio.periodo_dias}d`, controller.signal, {
        onStatus: ({ step, tool }) => {
          setStatusIA(
            tool ? 'Consultando dados da loja...' : step === 'cache' ? 'Recuperando análise recente...' : 'Analisando indicadores...',
          )
        },
        onDelta: (delta) => {
          setStatusIA('Redigindo diagnóstico...')
          setAnaliseIA((prev) => prev + delta)
        },
        onDone: () => setStatusIA(''),
        onError: (msg) => {
          setErroIA(msg)
          setStatusIA('')
        },
      })
    } catch (err) {
      if ((err as Error).name !== 'AbortError') {
        setErroIA(err instanceof ApiError ? err.message : 'Análise automática temporariamente indisponível.')
        setStatusIA('')
      }
    } finally {
      abortRef.current = null
      setStreamingIA(false)
    }
  }

  const pararIA = () => {
    abortRef.current?.abort()
    abortRef.current = null
    setStreamingIA(false)
    setStatusIA('Análise interrompida.')
  }

  const filtroLower = buscaRapida.trim().toLowerCase()
  const maxReceitaCanal = Math.max(1, ...(relatorio?.por_canal.map((c) => c.receita_confirmada_centavos) ?? [1]))
  const serie = relatorio?.serie_diaria ?? []
  const maxReceitaDia = Math.max(1, ...serie.map((s) => s.receita_centavos))
  const maxBuscasDia = Math.max(1, ...serie.map((s) => s.buscas))

  const oportunidadesFiltradas = (relatorio?.buscas.top_oportunidades ?? []).filter(
    (t) => !filtroLower || t.termo.toLowerCase().includes(filtroLower),
  )
  const termosFiltrados = (relatorio?.buscas.top_termos ?? []).filter(
    (t) => !filtroLower || t.termo.toLowerCase().includes(filtroLower),
  )

  return (
    <div className="space-y-6">
      {/* Cabeçalho White-Label exclusivo para impressão / PDF (sem marca da GA Tech) */}
      <div className="hidden border-b border-[#CBD5E1] pb-4 print:block">
        <p className="text-xs font-medium uppercase tracking-wider text-[#475569]">Documento Executivo</p>
        <h2 className="mt-1 text-2xl font-semibold tracking-tight text-[#0F172A]">{STORE_NAME}</h2>
        <p className="mt-0.5 text-xs text-[#475569]">
          Período analisado: últimos {dias} dias &middot; Emitido em {new Date().toLocaleDateString('pt-BR')}
        </p>
      </div>

      {/* Page Header com KPIs inline */}
      <div className="flex flex-wrap items-end justify-between gap-6">
        <div>
          <h1 className="dp-print-strong text-[28px] font-semibold leading-tight tracking-[-0.02em] text-[#FAFAFA]">
            {modoRestrito && faturamentoFallback ? 'Financeiro' : 'Visão Geral'}
          </h1>
          <p className="dp-print-muted mt-1 text-sm text-[#A1A1AA]">
            {modoRestrito && faturamentoFallback
              ? 'Resumo de faturamento acumulado confirmado e volume de pedidos.'
              : `Desempenho consolidado de receita, canais e buscas nos últimos ${dias} dias.`}
          </p>
        </div>

        {relatorio && (
          <div className="flex flex-wrap items-center gap-6">
            <div>
              <p className="dp-print-muted text-[11px] font-medium uppercase tracking-[0.05em] text-[#71717A]">
                Receita Confirmada
              </p>
              <p className="dp-print-strong mt-0.5 text-2xl font-semibold text-[#FAFAFA] tabular-nums">
                {formatarCentavos(relatorio.vendas.receita_confirmada_centavos)}
              </p>
            </div>
            <div className="hidden h-9 w-px bg-[#222228] sm:block" />
            <div>
              <p className="dp-print-muted text-[11px] font-medium uppercase tracking-[0.05em] text-[#71717A]">
                Ticket Médio
              </p>
              <p className="dp-print-strong mt-0.5 text-2xl font-semibold text-[#FAFAFA] tabular-nums">
                {formatarCentavos(relatorio.vendas.ticket_medio_centavos)}
              </p>
            </div>
            <div className="hidden h-9 w-px bg-[#222228] sm:block" />
            <div>
              <p className="dp-print-muted text-[11px] font-medium uppercase tracking-[0.05em] text-[#71717A]">
                Sem Resultado
              </p>
              <p className="dp-print-strong mt-0.5 text-2xl font-semibold text-[#F87171] tabular-nums">
                {relatorio.buscas.taxa_sem_resultado_pct.toFixed(1)}%
              </p>
            </div>
          </div>
        )}

        {modoRestrito && faturamentoFallback && (
          <div className="flex flex-wrap items-center gap-6">
            <div>
              <p className="text-[11px] font-medium uppercase tracking-[0.05em] text-[#71717A]">Total Faturado</p>
              <p className="mt-0.5 text-2xl font-semibold text-[#34D399] tabular-nums">
                {formatarCentavos(faturamentoFallback.total_faturado)}
              </p>
            </div>
            <div className="hidden h-9 w-px bg-[#222228] sm:block" />
            <div>
              <p className="text-[11px] font-medium uppercase tracking-[0.05em] text-[#71717A]">Pedidos Confirmados</p>
              <p className="mt-0.5 text-2xl font-semibold text-[#FAFAFA] tabular-nums">
                {faturamentoFallback.total_pedidos}
              </p>
            </div>
          </div>
        )}
      </div>

      {/* Filter Bar com segmented control + ações */}
      <div className="no-print flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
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
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} strokeWidth={1.6} />
            Atualizar
          </button>
        </div>

        {relatorio && (
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => window.print()}
              className="dp-btn-ghost inline-flex items-center gap-1.5 px-4 py-1.5 text-xs"
            >
              <Printer className="h-3.5 w-3.5" strokeWidth={1.6} />
              Imprimir / PDF
            </button>
            <button
              type="button"
              onClick={exportarCSV}
              className="dp-btn-primary inline-flex items-center gap-1.5 px-4 py-1.5 text-xs"
            >
              <Download className="h-3.5 w-3.5" strokeWidth={1.6} />
              Exportar CSV
            </button>
          </div>
        )}
      </div>

      {erro && <div className="dp-badge-err rounded-2xl px-4 py-3 text-sm">{erro}</div>}

      {/* Fallback para perfis restritos (Financeiro / Marketing) */}
      {modoRestrito && (faturamentoFallback || tendenciasFallback) && (
        <div className="space-y-6">
          {faturamentoFallback && (
            <section className="dp-card p-6">
              <h2 className="text-base font-semibold text-[#FAFAFA]">Faturamento Acumulado Confirmado</h2>
              <p className="mt-1 text-xs text-[#A1A1AA]">
                Soma histórica de pedidos confirmados (inclui frete fixo). Pedidos cancelados e pendentes ficam de fora.
              </p>
              <div className="mt-4 grid gap-4 sm:grid-cols-2">
                <div className="dp-panel p-5">
                  <p className="text-xs text-[#A1A1AA]">Pedidos Confirmados</p>
                  <p className="mt-1.5 text-3xl font-semibold text-[#FAFAFA] tabular-nums">
                    {faturamentoFallback.total_pedidos}
                  </p>
                </div>
                <div className="dp-panel p-5">
                  <p className="text-xs text-[#A1A1AA]">Total Faturado</p>
                  <p className="mt-1.5 text-3xl font-semibold text-[#34D399] tabular-nums">
                    {formatarCentavos(faturamentoFallback.total_faturado)}
                  </p>
                </div>
              </div>
            </section>
          )}

          {tendenciasFallback && (
            <section className="dp-card overflow-hidden">
              <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[#1F1F24] px-6 py-4">
                <h2 className="text-base font-semibold text-[#FAFAFA]">Termos Mais Buscados ({dias} dias)</h2>
                <label className="flex items-center gap-2 text-xs text-[#A1A1AA]">
                  <input
                    type="checkbox"
                    checked={semResultadoFallback}
                    onChange={(e) => setSemResultadoFallback(e.target.checked)}
                    className="accent-[#9896FF]"
                  />
                  Apenas sem resultado
                </label>
              </div>
              <table className="w-full text-left text-sm">
                <thead className="border-b border-[#1F1F24]">
                  <tr>
                    <th className="dp-th px-6 py-3">Termo</th>
                    <th className="dp-th px-6 py-3 text-right">Buscas</th>
                    <th className="dp-th px-6 py-3 text-right">Média de resultados</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#1F1F24]">
                  {tendenciasFallback.tendencias.map((t) => (
                    <tr key={t.termo} className="hover:bg-[#1A1A1F]/50">
                      <td className="px-6 py-3.5 font-medium text-[#FAFAFA]">{t.termo}</td>
                      <td className="px-6 py-3.5 text-right font-mono text-[#9896FF] tabular-nums">{t.total_buscas}</td>
                      <td className="px-6 py-3.5 text-right font-mono text-[#A1A1AA] tabular-nums">
                        {t.media_resultados.toFixed(1)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </section>
          )}
        </div>
      )}

      {relatorio && (
        <>
          {/* Cards secundários de status de pedidos */}
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <div className="dp-card p-5">
              <p className="dp-print-muted text-xs text-[#A1A1AA]">Pedidos Confirmados</p>
              <p className="dp-print-strong mt-1.5 text-2xl font-semibold text-[#FAFAFA] tabular-nums">
                {relatorio.vendas.pedidos_pagos}
              </p>
              <p className="mt-1 text-xs text-[#34D399] tabular-nums">
                {formatarCentavos(relatorio.vendas.receita_confirmada_centavos)}
              </p>
            </div>
            <div className="dp-card p-5">
              <p className="dp-print-muted text-xs text-[#A1A1AA]">Aguardando Confirmação</p>
              <p className="dp-print-strong mt-1.5 text-2xl font-semibold text-[#FAFAFA] tabular-nums">
                {relatorio.vendas.pedidos_pendentes}
              </p>
              <p className="mt-1 text-xs text-[#FBBF24] tabular-nums">
                {formatarCentavos(relatorio.vendas.receita_pendente_centavos)}
              </p>
            </div>
            <div className="dp-card p-5">
              <p className="dp-print-muted text-xs text-[#A1A1AA]">Cancelados</p>
              <p className="dp-print-strong mt-1.5 text-2xl font-semibold text-[#FAFAFA] tabular-nums">
                {relatorio.vendas.pedidos_cancelados}
              </p>
              <p className="dp-print-muted mt-1 text-xs text-[#71717A] tabular-nums">
                de {relatorio.vendas.total_pedidos} pedido(s)
              </p>
            </div>
            <div className="dp-card p-5">
              <p className="dp-print-muted text-xs text-[#A1A1AA]">Buscas na Loja</p>
              <p className="dp-print-strong mt-1.5 text-2xl font-semibold text-[#FAFAFA] tabular-nums">
                {relatorio.buscas.total_buscas}
              </p>
              <p className="mt-1 text-xs text-[#F87171] tabular-nums">
                {relatorio.buscas.buscas_sem_resultado} sem resultado
              </p>
            </div>
          </div>

          {/* Vendas por Canal (Tabela Dark Pro com emblemas) */}
          <section className="dp-card overflow-hidden">
            <div className="border-b border-[#1F1F24] px-6 py-4">
              <h2 className="dp-print-strong text-base font-semibold text-[#FAFAFA]">Vendas por Canal</h2>
            </div>
            {relatorio.por_canal.length === 0 ? (
              <p className="px-6 py-8 text-sm text-[#71717A]">Nenhum pedido registrado no período.</p>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-left text-sm">
                  <thead className="border-b border-[#1F1F24]">
                    <tr>
                      <th className="dp-th px-6 py-3">Canal</th>
                      <th className="dp-th px-6 py-3 text-right">Pedidos</th>
                      <th className="dp-th px-6 py-3 text-right">Ticket Médio</th>
                      <th className="dp-th px-6 py-3 text-right">Receita Confirmada</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#1F1F24]">
                    {relatorio.por_canal.map((c) => {
                      const pct = Math.max(4, Math.round((c.receita_confirmada_centavos / maxReceitaCanal) * 100))
                      return (
                        <tr key={c.canal} className="hover:bg-[#1A1A1F]/40">
                          <td className="px-6 py-3.5">
                            <div className="flex items-center gap-3">
                              <CanalEmblema canal={c.canal} />
                              <div className="min-w-[140px]">
                                <p className="dp-print-strong font-medium text-[#FAFAFA]">{nomeCanalAmigavel(c.canal)}</p>
                                <div className="mt-1.5 h-1.5 w-32 overflow-hidden rounded-full bg-[#1F1F24]">
                                  <div className="h-full rounded-full bg-[#9896FF]" style={{ width: `${pct}%` }} />
                                </div>
                              </div>
                            </div>
                          </td>
                          <td className="dp-print-strong px-6 py-3.5 text-right font-mono text-[#FAFAFA] tabular-nums">
                            {c.total_pedidos}
                          </td>
                          <td className="dp-print-muted px-6 py-3.5 text-right font-mono text-[#A1A1AA] tabular-nums">
                            {formatarCentavos(c.ticket_medio_centavos)}
                          </td>
                          <td className="dp-print-strong px-6 py-3.5 text-right font-mono font-medium text-[#34D399] tabular-nums">
                            {formatarCentavos(c.receita_confirmada_centavos)}
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          {/* Evolução Diária SVG */}
          <section className="dp-card p-6">
            <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
              <h2 className="dp-print-strong text-base font-semibold text-[#FAFAFA]">Evolução Diária</h2>
              <div className="dp-print-muted flex items-center gap-4 text-xs text-[#A1A1AA]">
                <span className="flex items-center gap-1.5">
                  <span className="inline-block h-2.5 w-2.5 rounded-sm bg-[#34D399]" /> Receita (R$)
                </span>
                <span className="flex items-center gap-1.5">
                  <span className="inline-block h-2.5 w-2.5 rounded-full bg-[#9896FF]" /> Buscas
                </span>
              </div>
            </div>
            {serie.length > 0 && (
              <div className="overflow-x-auto">
                <svg viewBox="0 0 720 180" className="h-44 w-full min-w-[480px]">
                  <line x1="20" y1="146" x2="700" y2="146" stroke="#1F1F24" strokeWidth="1" />
                  {serie.map((item, idx) => {
                    const step = 680 / Math.max(1, serie.length)
                    const barW = Math.max(4, step * 0.55)
                    const x = 20 + idx * step
                    const barH = (item.receita_centavos / maxReceitaDia) * 120
                    const y = 145 - barH
                    return (
                      <g key={item.data}>
                        <rect x={x} y={y} width={barW} height={Math.max(2, barH)} rx={3} fill="#34D399" opacity={0.85}>
                          <title>
                            {item.data}: {formatarCentavos(item.receita_centavos)} ({item.pedidos} pedidos) | {item.buscas} buscas
                          </title>
                        </rect>
                        {(idx === 0 || idx === serie.length - 1 || idx % Math.ceil(serie.length / 6) === 0) && (
                          <text x={x} y={168} fill="#71717A" fontSize="10">
                            {item.data.slice(5)}
                          </text>
                        )}
                      </g>
                    )
                  })}
                  <polyline
                    fill="none"
                    stroke="#9896FF"
                    strokeWidth="2"
                    points={serie
                      .map((item, idx) => {
                        const step = 680 / Math.max(1, serie.length)
                        const x = 20 + idx * step + Math.max(4, step * 0.55) / 2
                        const y = 145 - (item.buscas / maxBuscasDia) * 120
                        return `${x},${y}`
                      })
                      .join(' ')}
                  />
                </svg>
              </div>
            )}
          </section>

          {/* Oportunidades Perdidas & Termos Mais Buscados */}
          <div className="grid gap-5 md:grid-cols-2">
            <section className="dp-card overflow-hidden">
              <div className="border-b border-[#1F1F24] px-6 py-4">
                <h2 className="dp-print-strong text-base font-semibold text-[#FAFAFA]">Oportunidades Perdidas</h2>
                <p className="dp-print-muted mt-0.5 text-xs text-[#71717A]">Termos buscados com 0 resultados</p>
              </div>
              {oportunidadesFiltradas.length === 0 ? (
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
                    {oportunidadesFiltradas.map((t) => (
                      <tr key={t.termo} className="hover:bg-[#1A1A1F]/40">
                        <td className="dp-print-strong px-6 py-3 font-medium text-[#FAFAFA]">{t.termo}</td>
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
                <h2 className="dp-print-strong text-base font-semibold text-[#FAFAFA]">Termos Mais Buscados</h2>
                <p className="dp-print-muted mt-0.5 text-xs text-[#71717A]">Intenção de compra na vitrine</p>
              </div>
              {termosFiltrados.length === 0 ? (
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
                    {termosFiltrados.map((t) => (
                      <tr key={t.termo} className="hover:bg-[#1A1A1F]/40">
                        <td className="px-6 py-3">
                          <p className="dp-print-strong font-medium text-[#FAFAFA]">{t.termo}</p>
                          <p className="dp-print-muted text-xs text-[#71717A] tabular-nums">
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

          {/* Diagnóstico Executivo com IA */}
          <section className="dp-card p-6">
            <div className="no-print flex flex-wrap items-center justify-between gap-3">
              <div>
                <h2 className="text-base font-semibold text-[#FAFAFA]">Diagnóstico Executivo com IA</h2>
                <p className="mt-0.5 text-xs text-[#A1A1AA]">
                  Gera recomendações estratégicas a partir dos números fechados deste período.
                </p>
              </div>
              {streamingIA ? (
                <button
                  type="button"
                  onClick={pararIA}
                  className="dp-btn-danger inline-flex items-center gap-1.5 px-4 py-2 text-xs"
                >
                  <Square className="h-3.5 w-3.5" strokeWidth={1.6} />
                  Parar
                </button>
              ) : (
                <button
                  type="button"
                  onClick={() => void gerarAnaliseIA()}
                  className="dp-btn-primary inline-flex items-center gap-1.5 px-4 py-2 text-xs"
                >
                  <Sparkles className="h-3.5 w-3.5" strokeWidth={1.6} />
                  {erroIA ? 'Tentar Novamente' : 'Gerar Diagnóstico'}
                </button>
              )}
            </div>

            {statusIA && (
              <div className="dp-badge-accent mt-4 inline-flex items-center gap-2 px-3 py-1 text-xs">
                <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-[#9896FF]" />
                {statusIA}
              </div>
            )}
            {erroIA && <div className="dp-badge-err mt-4 rounded-xl px-4 py-3 text-sm">{erroIA}</div>}
            {analiseIA && (
              <div className="dp-panel dp-print-surface mt-4 whitespace-pre-wrap p-4 text-sm leading-relaxed text-[#FAFAFA]">
                {analiseIA}
              </div>
            )}
          </section>
        </>
      )}
    </div>
  )
}
