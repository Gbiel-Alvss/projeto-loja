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
      <section className="rounded-xl border border-slate-800 bg-slate-900/70 p-5">
        <div className="mb-4 flex items-center justify-between">
          <h2 className="text-sm font-semibold uppercase tracking-wider text-slate-300">Financeiro (GET /faturamento)</h2>
          <button
            type="button"
            onClick={() => void carregar()}
            className="rounded-lg border border-slate-700 px-3 py-1 text-xs text-slate-200 hover:bg-slate-800"
          >
            Recarregar
          </button>
        </div>

        {erroFat ? (
          <div className="rounded-lg border border-amber-800 bg-amber-950/50 px-4 py-3 text-sm text-amber-200">{erroFat}</div>
        ) : faturamento ? (
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="rounded-lg border border-slate-800 bg-slate-950 p-4">
              <p className="text-xs text-slate-400">Pedidos Ativos</p>
              <p className="mt-1 text-2xl font-bold text-slate-100">{faturamento.total_pedidos}</p>
            </div>
            <div className="rounded-lg border border-slate-800 bg-slate-950 p-4">
              <p className="text-xs text-slate-400">Faturamento Total</p>
              <p className="mt-1 text-2xl font-bold text-emerald-400">{formatarCentavos(faturamento.total_faturado)}</p>
            </div>
          </div>
        ) : null}
      </section>

      <section className="rounded-xl border border-slate-800 bg-slate-900/70 p-5">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <h2 className="text-sm font-semibold uppercase tracking-wider text-slate-300">
            Tendências de Busca (GET /analytics/tendencias)
          </h2>
          <div className="flex flex-wrap items-center gap-3 text-xs">
            <label className="flex items-center gap-1.5 text-slate-300">
              Dias:
              <input
                type="number"
                min={1}
                value={dias}
                onChange={(e) => setDias(Number(e.target.value) || 7)}
                className="w-16 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-100"
              />
            </label>
            <label className="flex items-center gap-1.5 text-slate-300">
              Limite:
              <input
                type="number"
                min={1}
                max={50}
                value={limite}
                onChange={(e) => setLimite(Math.min(50, Number(e.target.value) || 10))}
                className="w-16 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-100"
              />
            </label>
            <label className="flex items-center gap-1.5 text-slate-300">
              <input
                type="checkbox"
                checked={semResultado}
                onChange={(e) => setSemResultado(e.target.checked)}
                className="accent-indigo-500"
              />
              Apenas sem resultado
            </label>
          </div>
        </div>

        {erroTend ? (
          <div className="rounded-lg border border-amber-800 bg-amber-950/50 px-4 py-3 text-sm text-amber-200">{erroTend}</div>
        ) : tendencias && tendencias.tendencias.length > 0 ? (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-slate-800 text-xs uppercase text-slate-400">
                <tr>
                  <th className="px-3 py-2">Termo</th>
                  <th className="px-3 py-2">Total de Buscas</th>
                  <th className="px-3 py-2">Média de Resultados</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800">
                {tendencias.tendencias.map((t) => (
                  <tr key={t.termo}>
                    <td className="px-3 py-2 font-medium text-slate-100">{t.termo}</td>
                    <td className="px-3 py-2 font-mono text-indigo-300">{t.total_buscas}</td>
                    <td className="px-3 py-2 font-mono text-slate-300">{t.media_resultados.toFixed(1)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <p className="text-sm text-slate-400">Nenhuma tendência registrada no período para este tenant.</p>
        )}
      </section>
    </div>
  )
}
