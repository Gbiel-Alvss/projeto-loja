import { useState } from 'react'
import { AnimatePresence, motion, useReducedMotion } from 'framer-motion'
import { CheckCircle2, Sparkles } from 'lucide-react'
import { GaTechLogo } from './GaTechLogo'

type Periodo = '7d' | '30d' | '90d'

interface CanalMock {
  sigla: string
  nome: string
  valor: string
  pct: number
  corBadge: string
  corBarra: string
}

const DADOS_PERIODO: Record<
  Periodo,
  {
    receita: string
    pedidos: string
    ticket: string
    taxaSemRes: string
    canais: CanalMock[]
    oportunidades: { termo: string; buscas: number }[]
    diagnostico: string[]
  }
> = {
  '7d': {
    receita: 'R$ 48.920,00',
    pedidos: '164 pedidos confirmados',
    ticket: 'R$ 298,29',
    taxaSemRes: '11,4%',
    canais: [
      {
        sigla: 'ML',
        nome: 'Mercado Livre',
        valor: 'R$ 21.400,00',
        pct: 88,
        corBadge: 'bg-[#FACC15]/15 text-[#FACC15] border-[#FACC15]/30',
        corBarra: 'bg-[#FACC15]',
      },
      {
        sigla: 'SDK',
        nome: 'Site Próprio',
        valor: 'R$ 15.820,00',
        pct: 66,
        corBadge: 'bg-[#9896FF]/15 text-[#9896FF] border-[#9896FF]/30',
        corBarra: 'bg-[#9896FF]',
      },
      {
        sigla: 'SH',
        nome: 'Shopee',
        valor: 'R$ 11.700,00',
        pct: 48,
        corBadge: 'bg-[#FB923C]/15 text-[#FB923C] border-[#FB923C]/30',
        corBarra: 'bg-[#FB923C]',
      },
    ],
    oportunidades: [
      { termo: 'teclado mecânico abnt2', buscas: 42 },
      { termo: 'suporte monitor articulado', buscas: 29 },
      { termo: 'mouse vertical sem fio', buscas: 18 },
    ],
    diagnostico: [
      'Mercado Livre concentra 43,7% da receita semanal com ticket estável.',
      '42 buscas sem resultado por "teclado mecânico abnt2" indicam ruptura ou falta de cadastro imediato.',
      'Reposição dos 3 termos de busca zerada pode destravar R$ 9.800+ em receita incremental.',
    ],
  },
  '30d': {
    receita: 'R$ 194.680,00',
    pedidos: '642 pedidos confirmados',
    ticket: 'R$ 303,24',
    taxaSemRes: '12,8%',
    canais: [
      {
        sigla: 'ML',
        nome: 'Mercado Livre',
        valor: 'R$ 86.200,00',
        pct: 92,
        corBadge: 'bg-[#FACC15]/15 text-[#FACC15] border-[#FACC15]/30',
        corBarra: 'bg-[#FACC15]',
      },
      {
        sigla: 'SDK',
        nome: 'Site Próprio',
        valor: 'R$ 64.980,00',
        pct: 70,
        corBadge: 'bg-[#9896FF]/15 text-[#9896FF] border-[#9896FF]/30',
        corBarra: 'bg-[#9896FF]',
      },
      {
        sigla: 'SH',
        nome: 'Shopee',
        valor: 'R$ 43.500,00',
        pct: 46,
        corBadge: 'bg-[#FB923C]/15 text-[#FB923C] border-[#FB923C]/30',
        corBarra: 'bg-[#FB923C]',
      },
    ],
    oportunidades: [
      { termo: 'teclado mecânico abnt2', buscas: 168 },
      { termo: 'cadeira ergonômica mesh', buscas: 114 },
      { termo: 'headset usb cancelamento ruído', buscas: 87 },
    ],
    diagnostico: [
      'Site Próprio atingiu 33,4% da receita mensal com maior margem líquida por pedido.',
      '12,8% das buscas no site retornam 0 resultados — priorizar cadastro de "teclado mecânico abnt2" (168 buscas).',
      'Ativar respostas assistidas nas perguntas do Mercado Livre reduz tempo de pré-venda em até 60%.',
    ],
  },
  '90d': {
    receita: 'R$ 568.450,00',
    pedidos: '1.894 pedidos confirmados',
    ticket: 'R$ 300,13',
    taxaSemRes: '10,9%',
    canais: [
      {
        sigla: 'ML',
        nome: 'Mercado Livre',
        valor: 'R$ 254.900,00',
        pct: 94,
        corBadge: 'bg-[#FACC15]/15 text-[#FACC15] border-[#FACC15]/30',
        corBarra: 'bg-[#FACC15]',
      },
      {
        sigla: 'SDK',
        nome: 'Site Próprio',
        valor: 'R$ 189.250,00',
        pct: 71,
        corBadge: 'bg-[#9896FF]/15 text-[#9896FF] border-[#9896FF]/30',
        corBarra: 'bg-[#9896FF]',
      },
      {
        sigla: 'SH',
        nome: 'Shopee',
        valor: 'R$ 124.300,00',
        pct: 47,
        corBadge: 'bg-[#FB923C]/15 text-[#FB923C] border-[#FB923C]/30',
        corBarra: 'bg-[#FB923C]',
      },
    ],
    oportunidades: [
      { termo: 'teclado mecânico abnt2', buscas: 482 },
      { termo: 'cadeira ergonômica mesh', buscas: 339 },
      { termo: 'hub usb-c 4k hdmi', buscas: 215 },
    ],
    diagnostico: [
      'Crescimento consistente nos 3 canais sem divergência de centavos entre pedidos e fechamento.',
      'Os 3 termos sem resultado somam 1.036 buscas qualificadas no trimestre.',
      'Recomenda-se campanha de estoque para linha ergonômica e periféricos ABNT2 no próximo ciclo.',
    ],
  },
}

export function PanelPreview() {
  const [periodo, setPeriodo] = useState<Periodo>('30d')
  const [mostrarIA, setMostrarIA] = useState(false)
  const reduceMotion = useReducedMotion()
  const dados = DADOS_PERIODO[periodo]

  return (
    <div className="overflow-hidden rounded-2xl border border-[#1F1F24] bg-[#0A0A0C] text-[#FAFAFA]">
      {/* Barra superior Dark Pro */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[#1F1F24] bg-[#0D0D0F] px-5 py-3.5">
        <div className="flex items-center gap-3">
          <div className="flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-full bg-[#27272C]" />
            <span className="h-2.5 w-2.5 rounded-full bg-[#27272C]" />
            <span className="h-2.5 w-2.5 rounded-full bg-[#27272C]" />
          </div>
          <div className="flex items-center gap-2">
            <GaTechLogo size={20} showAccentDot showProBadge className="text-xs text-[#FAFAFA]" />
            <span className="hidden text-xs text-[#71717A] sm:inline">&middot; Visão Geral</span>
          </div>
        </div>

        <div className="inline-flex items-center gap-1 rounded-lg border border-[#1F1F24] bg-[#131316] p-0.5">
          {(['7d', '30d', '90d'] as Periodo[]).map((p) => (
            <button
              key={p}
              type="button"
              onClick={() => setPeriodo(p)}
              className={`rounded-md px-3 py-1 text-[11px] font-medium tabular-nums transition ${
                periodo === p ? 'bg-[#27272C] text-[#FAFAFA]' : 'text-[#A1A1AA] hover:text-[#FAFAFA]'
              }`}
            >
              {p}
            </button>
          ))}
        </div>
      </div>

      {/* Corpo do mockup Dark Pro */}
      <div className="space-y-4 p-5">
        {/* KPIs */}
        <div className="grid gap-3 sm:grid-cols-3">
          <div className="rounded-xl border border-[#1F1F24] bg-[#131316] p-4">
            <p className="text-[11px] font-medium uppercase tracking-wider text-[#71717A]">
              Receita Confirmada ({periodo})
            </p>
            <p className="mt-1.5 text-2xl font-semibold tracking-tight text-[#FAFAFA] tabular-nums">
              {dados.receita}
            </p>
            <p className="mt-1 text-[11px] font-medium text-[#34D399] tabular-nums">{dados.pedidos}</p>
          </div>

          <div className="rounded-xl border border-[#1F1F24] bg-[#131316] p-4">
            <p className="text-[11px] font-medium uppercase tracking-wider text-[#71717A]">Ticket Médio</p>
            <p className="mt-1.5 text-2xl font-semibold tracking-tight text-[#FAFAFA] tabular-nums">{dados.ticket}</p>
            <p className="mt-1 text-[11px] text-[#A1A1AA]">Cálculo exato em centavos</p>
          </div>

          <div className="rounded-xl border border-[#1F1F24] bg-[#131316] p-4">
            <p className="text-[11px] font-medium uppercase tracking-wider text-[#71717A]">Buscas Sem Resultado</p>
            <p className="mt-1.5 text-2xl font-semibold tracking-tight text-[#FAFAFA] tabular-nums">
              {dados.taxaSemRes}
            </p>
            <p className="mt-1 text-[11px] font-medium text-[#F87171]">Demanda não atendida</p>
          </div>
        </div>

        {/* Canais + Oportunidades */}
        <div className="grid gap-4 md:grid-cols-2">
          <div className="rounded-xl border border-[#1F1F24] bg-[#131316] p-4">
            <p className="text-[11px] font-semibold uppercase tracking-wider text-[#71717A]">Vendas por Canal</p>
            <div className="mt-3.5 space-y-3">
              {dados.canais.map((c) => (
                <div key={c.nome} className="space-y-1.5">
                  <div className="flex items-center justify-between text-xs">
                    <span className="inline-flex items-center gap-2 font-medium text-[#FAFAFA]">
                      <span
                        className={`inline-flex h-6 w-6 items-center justify-center rounded-full border text-[10px] font-semibold ${c.corBadge}`}
                      >
                        {c.sigla}
                      </span>
                      {c.nome}
                    </span>
                    <span className="font-mono text-[#A1A1AA] tabular-nums">{c.valor}</span>
                  </div>
                  <div className="h-1.5 w-full overflow-hidden rounded-full bg-[#1A1A1F]">
                    <motion.div
                      className={`h-full rounded-full ${c.corBarra}`}
                      initial={false}
                      animate={{ width: `${c.pct}%` }}
                      transition={reduceMotion ? { duration: 0 } : { duration: 0.4, ease: [0.16, 1, 0.3, 1] }}
                    />
                  </div>
                </div>
              ))}
            </div>
          </div>

          <div className="rounded-xl border border-[#1F1F24] bg-[#131316] p-4">
            <p className="text-[11px] font-semibold uppercase tracking-wider text-[#71717A]">
              Oportunidades Perdidas (0 resultados)
            </p>
            <ul className="mt-3 divide-y divide-[#1F1F24] text-xs">
              {dados.oportunidades.map((o) => (
                <li key={o.termo} className="flex items-center justify-between py-2.5">
                  <span className="font-medium text-[#FAFAFA]">{o.termo}</span>
                  <span className="rounded-full border border-[#F87171]/25 bg-[#F87171]/10 px-2.5 py-0.5 font-mono text-[11px] text-[#F87171] tabular-nums">
                    {o.buscas} buscas
                  </span>
                </li>
              ))}
            </ul>
          </div>
        </div>

        {/* Barra de Diagnóstico IA interativa */}
        <div className="rounded-xl border border-[#1F1F24] bg-[#131316] p-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <p className="text-[11px] font-semibold uppercase tracking-wider text-[#9896FF]">
                Consultoria Assistida
              </p>
              <p className="mt-0.5 text-xs text-[#A1A1AA]">
                Leitura estratégica automática sobre os números fechados do período.
              </p>
            </div>
            <button
              type="button"
              onClick={() => setMostrarIA((v) => !v)}
              className="inline-flex items-center gap-1.5 rounded-lg bg-[#FAFAFA] px-4 py-1.5 text-xs font-semibold text-[#0A0A0C] transition hover:bg-[#E4E4E7]"
            >
              <Sparkles className="h-3.5 w-3.5 text-[#0A0A0C]" strokeWidth={1.7} />
              {mostrarIA ? 'Ocultar Diagnóstico' : 'Simular Diagnóstico IA'}
            </button>
          </div>

          <AnimatePresence initial={false}>
            {mostrarIA && (
              <motion.div
                initial={reduceMotion ? { opacity: 1 } : { opacity: 0, height: 0 }}
                animate={{ opacity: 1, height: 'auto' }}
                exit={reduceMotion ? { opacity: 0 } : { opacity: 0, height: 0 }}
                transition={{ duration: 0.3, ease: [0.16, 1, 0.3, 1] }}
                className="overflow-hidden"
              >
                <ul className="mt-3.5 space-y-2 rounded-lg border border-[#1F1F24] bg-[#0D0D0F] p-3.5 text-xs leading-relaxed text-[#E4E4E7]">
                  {dados.diagnostico.map((linha) => (
                    <li key={linha} className="flex items-start gap-2">
                      <CheckCircle2 className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#34D399]" strokeWidth={1.7} />
                      <span>{linha}</span>
                    </li>
                  ))}
                </ul>
              </motion.div>
            )}
          </AnimatePresence>
        </div>
      </div>
    </div>
  )
}
