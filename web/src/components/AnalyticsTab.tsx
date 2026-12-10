import { useCallback, useEffect, useState } from 'react'
import { ApiError, FaturamentoResponse, TendenciasResponse, apiRequest, formatarCentavos } from '../api'

interface Props {
  apiKey: string
}

export function AnalyticsTab({ apiKey }: Props) {
  const [faturamento, setFaturamento] = useState<FaturamentoResponse | null>(null)
  const [erroFat, setErroFat] = useState('')

  const [tendencias, setTendencias] = useState<TendenciasResponse | null>(null)
  const [erroTend, setErroTend] = useState('')
  const [dias, setDias] = useState(7)
  const [limite, setLimite] = useState(10)
  const [semResultado, setSemResultado] = useState(false)

  const carregar = useCallback(async () => {
    if (!apiKey) {
      setErroFat('Informe a API Key para consultar faturamento.')
      setErroTend('Informe a API Key para consultar tendências.')
      return
    }

    setErroFat('')
    try {
      const { data } = await apiRequest<FaturamentoResponse>('/faturamento', { apiKey })
      setFaturamento(data)
    } catch (e) {
      setFaturamento(null)
      if (e instanceof ApiError && e.status === 403) {
        setErroFat('403 Forbidden — Seu perfil atual não tem permissão para acessar /faturamento (requer financeiro ou admin).')
      } else {
        setErroFat(e instanceof ApiError ? `[${e.status}] ${e.message}` : 'Erro ao consultar faturamento')
      }
    }

    setErroTend('')
    try {
      const params = new URLSearchParams({
        dias: String(dias),
        limite: String(limite),
        sem_resultado: String(semResultado),
      })
      const { data } = await apiRequest<TendenciasResponse>(`/analytics/tendencias?${params.toString()}`, { apiKey })
      setTendencias(data)
    } catch (e) {
      setTendencias(null)
      if (e instanceof ApiError && e.status === 403) {
        setErroTend('403 Forbidden — Seu perfil atual não tem permissão para acessar /analytics/tendencias (requer marketing ou admin).')
      } else {
        setErroTend(e instanceof ApiError ? `[${e.status}] ${e.message}` : 'Erro ao consultar tendências')
      }
    }
  }, [apiKey, dias, limite, semResultado])

  useEffect(() => {
    void carregar()
  }, [carregar])

  return (
    <div className="space-y-6">
      <section className="mv-card p-5">
        <div className="mb-5 flex items-end justify-between gap-3">
          <div>
            <p className="mv-eyebrow">Receita Consolidada</p>
            <h2 className="mt-0.5 text-base font-medium text-[#e2e3e9]">Financeiro (GET /faturamento)</h2>
          </div>
          <button type="button" onClick={() => void carregar()} className="mv-btn-primary px-4 py-1.5 text-xs">
            Recarregar
          </button>
        </div>

        {erroFat ? (
          <div className="mv-badge-err rounded-[10px] px-4 py-3 text-sm">{erroFat}</div>
        ) : faturamento ? (
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="mv-panel p-5">
              <p className="text-xs font-medium text-[#9194a1]">Pedidos Ativos</p>
              <p className="font-display mt-2 text-[36px] font-normal leading-none text-[#e2e3e9] tabular-nums">
                {faturamento.total_pedidos}
              </p>
            </div>
            <div className="mv-panel p-5">
              <p className="text-xs font-medium text-[#9194a1]">Faturamento Total</p>
              <p className="font-display mt-2 text-[36px] font-normal leading-none text-[#e2e3e9] tabular-nums">
                {formatarCentavos(faturamento.total_faturado)}
              </p>
            </div>
          </div>
        ) : null}
      </section>

      <section className="mv-card p-5">
        <div className="mb-5 flex flex-wrap items-end justify-between gap-3">
          <div>
            <p className="mv-eyebrow">Inteligência de Catálogo</p>
            <h2 className="mt-0.5 text-base font-medium text-[#e2e3e9]">
              Tendências de Busca (GET /analytics/tendencias)
            </h2>
          </div>
          <div className="flex flex-wrap items-center gap-3 text-xs text-[#9194a1]">
            <label className="flex items-center gap-2">
              Dias
              <input
                type="number"
                min={1}
                value={dias}
                onChange={(e) => setDias(Number(e.target.value) || 7)}
                className="mv-input w-16 px-3 py-1 text-center text-xs tabular-nums"
              />
            </label>
            <label className="flex items-center gap-2">
              Limite
              <input
                type="number"
                min={1}
                max={50}
                value={limite}
                onChange={(e) => setLimite(Math.min(50, Number(e.target.value) || 10))}
                className="mv-input w-16 px-3 py-1 text-center text-xs tabular-nums"
              />
            </label>
            <label className="flex items-center gap-2 text-[#e2e3e9]">
              <input
                type="checkbox"
                checked={semResultado}
                onChange={(e) => setSemResultado(e.target.checked)}
                className="accent-[#cc9166]"
              />
              Apenas sem resultado
            </label>
          </div>
        </div>

        {erroTend ? (
          <div className="mv-badge-err rounded-[10px] px-4 py-3 text-sm">{erroTend}</div>
        ) : tendencias && tendencias.tendencias.length > 0 ? (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-[#1c1d22] text-[13px] font-medium text-[#9194a1]">
                <tr>
                  <th className="px-3 py-3">Termo</th>
                  <th className="px-3 py-3 text-right">Total de Buscas</th>
                  <th className="px-3 py-3 text-right">Média de Resultados</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#1c1d22]">
                {tendencias.tendencias.map((t) => (
                  <tr key={t.termo} className="transition hover:bg-[#121317]/60">
                    <td className="px-3 py-3 font-medium text-[#e2e3e9]">{t.termo}</td>
                    <td className="px-3 py-3 text-right font-mono text-[#cc9166] tabular-nums">{t.total_buscas}</td>
                    <td className="px-3 py-3 text-right font-mono text-[#9194a1] tabular-nums">
                      {t.media_resultados.toFixed(1)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <p className="text-sm text-[#777a88]">Nenhuma tendência registrada no período para este tenant.</p>
        )}
      </section>
    </div>
  )
}
