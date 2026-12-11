import { useState } from 'react'
import { motion, useReducedMotion } from 'framer-motion'
import {
  ArrowRight,
  ArrowUpRight,
  Boxes,
  CheckCircle2,
  Code2,
  Database,
  FileSpreadsheet,
  Layers,
  Lock,
  MessageSquareText,
  SearchX,
  Server,
  ShieldCheck,
  Sparkles,
  Store,
  Users,
} from 'lucide-react'
import { DemoModal } from './components/DemoModal'
import { GaTechLogo } from './components/GaTechLogo'
import { PanelPreview } from './components/PanelPreview'

const API_URL = ((import.meta.env.VITE_API_URL as string | undefined)?.trim() || 'http://localhost:8080').replace(/\/+$/, '')
const APP_URL = (import.meta.env.VITE_APP_URL as string | undefined)?.trim() || 'http://localhost:5173'
const WHATSAPP_NUMBER = (import.meta.env.VITE_WHATSAPP_NUMBER as string | undefined)?.trim() || ''
const TURNSTILE_SITE_KEY = (import.meta.env.VITE_TURNSTILE_SITE_KEY as string | undefined)?.trim() || ''

const INTEGRACOES = [
  {
    nome: 'Mercado Livre',
    tag: 'OAuth Oficial',
    detalhe: 'Pedidos automáticos e sugestões de resposta para perguntas de anúncios.',
    icone: Boxes,
    corIcone: 'bg-[#FEF3C7] text-[#B45309] border-[#FDE68A]',
    corTag: 'bg-[#FFFBEB] text-[#B45309] border-[#FDE68A]',
  },
  {
    nome: 'Shopee',
    tag: 'Tempo Real',
    detalhe: 'Sincronização de pedidos confirmados e atualizações de status em tempo real.',
    icone: Store,
    corIcone: 'bg-[#FFEDD5] text-[#C2410C] border-[#FED7AA]',
    corTag: 'bg-[#FFF7ED] text-[#C2410C] border-[#FED7AA]',
  },
  {
    nome: 'Shopify',
    tag: 'Tempo Real',
    detalhe: 'Recebimento assinado de vendas e conciliação direta em centavos.',
    icone: Store,
    corIcone: 'bg-[#DCFCE7] text-[#15803D] border-[#BBF7D0]',
    corTag: 'bg-[#F0FDF4] text-[#15803D] border-[#BBF7D0]',
  },
  {
    nome: 'WooCommerce',
    tag: 'Nativo',
    detalhe: 'Conexão direta da loja WordPress sem plugins pesados no checkout.',
    icone: Layers,
    corIcone: 'bg-[#F3E8FF] text-[#7E22CE] border-[#E9D5FF]',
    corTag: 'bg-[#FAF5FF] text-[#7E22CE] border-[#E9D5FF]',
  },
  {
    nome: 'Site Próprio (SDK)',
    tag: '1 Linha',
    detalhe: 'Script leve no cabeçalho que captura buscas sem resultado e vendas.',
    icone: Code2,
    corIcone: 'bg-[#DBEAFE] text-[#1D4ED8] border-[#BFDBFE]',
    corTag: 'bg-[#EFF6FF] text-[#1D4ED8] border-[#BFDBFE]',
  },
  {
    nome: 'Importação CSV',
    tag: 'Sem duplicar',
    detalhe: 'Suba planilhas de canais legados sem risco de duplicar pedidos.',
    icone: FileSpreadsheet,
    corIcone: 'bg-[#F4F4F5] text-[#27272A] border-[#E4E4E7]',
    corTag: 'bg-[#F4F4F5] text-[#52525B] border-[#E4E4E7]',
  },
]

const DIFERENCIAIS_DEDICADOS = [
  {
    titulo: 'Controle Total dos Dados',
    texto:
      'Banco de dados próprio e isolado para a sua operação. Seus pedidos, histórico de buscas e políticas nunca se misturam com os de outros lojistas.',
    icone: Database,
    corIcone: 'text-[#9896FF]',
  },
  {
    titulo: 'Perfis por Equipe',
    texto:
      'Acessos separados para Dono/Diretoria, Financeiro e Marketing. Cada área enxerga exatamente os indicadores e ações do seu escopo.',
    icone: Users,
    corIcone: 'text-[#34D399]',
  },
  {
    titulo: 'Segurança Criptográfica',
    texto:
      'Webhooks validados com HMAC em tempo constante, tokens de marketplace criptografados em AES-256-GCM e sessões protegidas com JWT.',
    icone: Lock,
    corIcone: 'text-[#9896FF]',
  },
  {
    titulo: 'Instalação Rápida em Container',
    texto:
      'Arquitetura empacotada para subir em minutos na infraestrutura escolhida, com HTTPS automático, monitoramento de saúde e zero retrabalho.',
    icone: Server,
    corIcone: 'text-[#34D399]',
  },
]

const PASSOS_IMPLANTACAO = [
  {
    numero: '01',
    titulo: 'Ambiente dedicado no ar',
    descricao:
      'Provisionamos a instância exclusiva da sua loja com banco próprio, chaves criptográficas exclusivas e domínio protegido com HTTPS.',
  },
  {
    numero: '02',
    titulo: 'Conexão de loja e marketplaces',
    descricao:
      'Conectamos Mercado Livre, Shopee, Shopify ou WooCommerce e inserimos o script leve de 1 linha no seu site para capturar buscas e pedidos.',
  },
  {
    numero: '03',
    titulo: 'Equipe operando com relatórios e IA',
    descricao:
      'Cadastramos os acessos de Diretoria, Financeiro e Marketing e indexamos suas políticas para diagnósticos e respostas assistidas.',
  },
]

export default function App() {
  const [modalAberto, setModalAberto] = useState(false)
  const reduceMotion = useReducedMotion()

  const fadeUp = reduceMotion
    ? {}
    : {
        initial: { opacity: 0, y: 16 },
        whileInView: { opacity: 1, y: 0 },
        viewport: { once: true, margin: '-60px' },
        transition: { duration: 0.45, ease: [0.16, 1, 0.3, 1] as const },
      }

  return (
    <div className="min-h-screen bg-white text-[#0B0B0D]">
      {/* Navbar fixa */}
      <header className="sticky top-0 z-40 border-b border-[#E4E4E7] bg-white/90 backdrop-blur">
        <div className="mx-auto flex max-w-[1200px] items-center justify-between gap-4 px-5 py-4">
          <a href="#" className="text-base text-[#0B0B0D]">
            <GaTechLogo size={26} />
          </a>

          <nav className="hidden items-center gap-8 text-sm text-[#52525B] md:flex">
            <a href="#como-funciona" className="transition hover:text-[#0B0B0D]">
              Como Funciona
            </a>
            <a href="#integracoes" className="transition hover:text-[#0B0B0D]">
              Integrações
            </a>
            <a href="#seguranca" className="transition hover:text-[#0B0B0D]">
              Segurança
            </a>
            <a href="#relatorio" className="transition hover:text-[#0B0B0D]">
              Relatório
            </a>
          </nav>

          <div className="flex items-center gap-2.5">
            <a
              href={APP_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="hidden rounded-full border border-[#E4E4E7] px-4 py-2 text-xs font-medium text-[#0B0B0D] transition hover:border-[#0B0B0D] sm:inline-flex sm:items-center sm:gap-1"
            >
              Acessar Painel
              <ArrowUpRight className="h-3.5 w-3.5" strokeWidth={1.5} />
            </a>
            <button
              type="button"
              onClick={() => setModalAberto(true)}
              className="rounded-full bg-[#0B0B0D] px-5 py-2 text-xs font-medium text-white transition hover:bg-[#27272A]"
            >
              Agendar Demonstração
            </button>
          </div>
        </div>
      </header>

      <main>
        {/* Hero com grid arquitetônico + halo suave atrás do mockup */}
        <section className="relative overflow-hidden border-b border-[#E4E4E7]">
          <div className="arch-grid pointer-events-none absolute inset-0" aria-hidden="true" />
          <div
            className="pointer-events-none absolute left-1/2 top-[340px] h-[440px] w-[780px] -translate-x-1/2 rounded-full opacity-25 blur-3xl"
            style={{
              background: 'radial-gradient(circle, rgba(37,99,235,0.45) 0%, rgba(152,150,255,0.35) 45%, transparent 75%)',
            }}
            aria-hidden="true"
          />

          <div className="relative mx-auto max-w-[1200px] px-5 py-20 lg:py-24">
            <motion.div
              initial={reduceMotion ? false : { opacity: 0, y: 16 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: 0.45, ease: [0.16, 1, 0.3, 1] }}
              className="max-w-4xl"
            >
              <div className="inline-flex items-center gap-2 rounded-full border border-[#E4E4E7] bg-white px-3.5 py-1 text-xs font-medium text-[#52525B]">
                <span className="h-1.5 w-1.5 rounded-full bg-[#2563EB]" />
                Implantação Dedicada para Operações de E-commerce
              </div>

              <h1 className="mt-6 max-w-[920px] text-[38px] font-semibold leading-[1.06] tracking-[-0.03em] text-[#0B0B0D] sm:text-[52px] lg:text-[60px]">
                Inteligência comercial e automação rodando na estrutura do seu{' '}
                <span className="whitespace-nowrap">e-commerce.</span>
              </h1>

              <p className="mt-6 max-w-2xl text-base leading-relaxed text-[#52525B] sm:text-lg">
                Centralize vendas do site próprio e dos marketplaces sem planilhas manuais, descubra o que os clientes
                procuram e não encontram na sua vitrine e decida com relatório executivo e assistente de IA.
              </p>

              <div className="mt-8 flex flex-wrap items-center gap-3">
                <button
                  type="button"
                  onClick={() => setModalAberto(true)}
                  className="inline-flex items-center gap-2 rounded-full bg-[#0B0B0D] px-6 py-3 text-sm font-medium text-white transition hover:bg-[#27272A]"
                >
                  Agendar Demonstração
                  <ArrowRight className="h-4 w-4" strokeWidth={1.6} />
                </button>
                <a
                  href="#como-funciona"
                  className="inline-flex items-center gap-2 rounded-full border border-[#E4E4E7] bg-white px-6 py-3 text-sm font-medium text-[#0B0B0D] transition hover:border-[#0B0B0D]"
                >
                  Ver arquitetura
                </a>
              </div>

              {/* Barra compacta de 3 garantias técnicas */}
              <div className="mt-8 flex flex-wrap items-center gap-x-6 gap-y-2 border-t border-[#E4E4E7] pt-5 text-xs font-medium text-[#52525B]">
                <span className="inline-flex items-center gap-1.5">
                  <CheckCircle2 className="h-3.5 w-3.5 text-[#2563EB]" strokeWidth={1.8} />
                  Precisão 100% em centavos
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <CheckCircle2 className="h-3.5 w-3.5 text-[#2563EB]" strokeWidth={1.8} />
                  Isolamento estrito por loja
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <CheckCircle2 className="h-3.5 w-3.5 text-[#2563EB]" strokeWidth={1.8} />
                  Servidor dedicado com HTTPS
                </span>
              </div>
            </motion.div>

            {/* Preview interativo Midnight Vault */}
            <motion.div
              initial={reduceMotion ? false : { opacity: 0, y: 20 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: 0.55, delay: 0.1, ease: [0.16, 1, 0.3, 1] }}
              className="mt-12"
            >
              <PanelPreview />
            </motion.div>
          </div>
        </section>

        {/* Faixa de Ecossistema / Integrações com identidade por canal */}
        <section id="integracoes" className="border-b border-[#E4E4E7] bg-[#F7F7F8]">
          <div className="mx-auto max-w-[1200px] px-5 py-20 lg:py-24">
            <motion.div {...fadeUp} className="max-w-2xl">
              <p className="text-xs font-semibold uppercase tracking-wider text-[#2563EB]">Ecossistema Conectado</p>
              <h2 className="mt-2 text-3xl font-semibold tracking-[-0.02em] text-[#0B0B0D] sm:text-4xl">
                Todos os canais da sua operação no mesmo painel.
              </h2>
              <p className="mt-3 text-sm leading-relaxed text-[#52525B] sm:text-base">
                Conecte plataformas de loja virtual, marketplaces líderes e vendas avulsas sem alterar o fluxo atual de
                expedição.
              </p>
            </motion.div>

            <div className="mt-10 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {INTEGRACOES.map((item) => {
                const Icone = item.icone
                return (
                  <motion.div
                    key={item.nome}
                    {...fadeUp}
                    className="flex items-start gap-4 rounded-xl border border-[#E4E4E7] bg-white p-5 transition hover:border-[#D4D4D8]"
                  >
                    <div
                      className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border ${item.corIcone}`}
                    >
                      <Icone className="h-5 w-5" strokeWidth={1.6} />
                    </div>
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <h3 className="text-sm font-semibold text-[#0B0B0D]">{item.nome}</h3>
                        <span className={`rounded-full border px-2 py-0.5 text-[10px] font-semibold ${item.corTag}`}>
                          {item.tag}
                        </span>
                      </div>
                      <p className="mt-1.5 text-xs leading-relaxed text-[#52525B]">{item.detalhe}</p>
                    </div>
                  </motion.div>
                )
              })}
            </div>
          </div>
        </section>

        {/* Bento Grid assimétrico com mini-visualizações reais */}
        <section id="relatorio" className="border-b border-[#E4E4E7] bg-white">
          <div className="mx-auto max-w-[1200px] px-5 py-24 lg:py-28">
            <motion.div {...fadeUp} className="max-w-2xl">
              <p className="text-xs font-semibold uppercase tracking-wider text-[#2563EB]">Pilares Operacionais</p>
              <h2 className="mt-2 text-3xl font-semibold tracking-[-0.02em] text-[#0B0B0D] sm:text-4xl">
                Menos fechamento manual. Mais clareza sobre receita e demanda.
              </h2>
            </motion.div>

            <div className="mt-12 grid gap-5 lg:grid-cols-2">
              {/* Card 1 (span 2): Diagrama visual de entrada unificada */}
              <motion.article
                {...fadeUp}
                className="rounded-2xl border border-[#E4E4E7] bg-[#F7F7F8] p-7 lg:col-span-2 lg:p-9"
              >
                <div className="grid items-center gap-8 lg:grid-cols-12">
                  <div className="lg:col-span-5">
                    <div className="inline-flex items-center gap-1.5 rounded-full border border-[#E4E4E7] bg-white px-3 py-1 text-[11px] font-semibold text-[#0B0B0D]">
                      <ShieldCheck className="h-3.5 w-3.5 text-[#2563EB]" strokeWidth={1.7} />
                      Ingestão Confiável
                    </div>
                    <h3 className="mt-4 text-2xl font-semibold tracking-[-0.02em] text-[#0B0B0D]">
                      Vendas unificadas sem planilha manual
                    </h3>
                    <p className="mt-3 text-sm leading-relaxed text-[#52525B]">
                      Pedidos do Mercado Livre, Shopee, Shopify e WooCommerce entram automaticamente com autenticação
                      criptográfica e proteção contra duplicidade — cada centavo contabilizado uma única vez.
                    </p>
                  </div>

                  {/* Mini-diagrama visual de fluxo */}
                  <div className="rounded-xl border border-[#E4E4E7] bg-white p-5 lg:col-span-7">
                    <div className="grid items-center gap-4 sm:grid-cols-3">
                      <div className="space-y-2">
                        <p className="text-[10px] font-semibold uppercase tracking-wider text-[#52525B]">Canais</p>
                        <div className="flex flex-wrap gap-1.5 sm:flex-col">
                          <span className="inline-flex items-center gap-1.5 rounded-lg border border-[#FDE68A] bg-[#FFFBEB] px-2.5 py-1 text-xs font-medium text-[#B45309]">
                            <span className="h-1.5 w-1.5 rounded-full bg-[#D97706]" /> Mercado Livre
                          </span>
                          <span className="inline-flex items-center gap-1.5 rounded-lg border border-[#FED7AA] bg-[#FFF7ED] px-2.5 py-1 text-xs font-medium text-[#C2410C]">
                            <span className="h-1.5 w-1.5 rounded-full bg-[#EA580C]" /> Shopee
                          </span>
                          <span className="inline-flex items-center gap-1.5 rounded-lg border border-[#BBF7D0] bg-[#F0FDF4] px-2.5 py-1 text-xs font-medium text-[#15803D]">
                            <span className="h-1.5 w-1.5 rounded-full bg-[#16A34A]" /> Shopify
                          </span>
                          <span className="inline-flex items-center gap-1.5 rounded-lg border border-[#E9D5FF] bg-[#FAF5FF] px-2.5 py-1 text-xs font-medium text-[#7E22CE]">
                            <span className="h-1.5 w-1.5 rounded-full bg-[#9333EA]" /> WooCommerce
                          </span>
                        </div>
                      </div>

                      <div className="flex flex-col items-center justify-center rounded-xl border border-dashed border-[#D4D4D8] bg-[#F7F7F8] p-4 text-center">
                        <Lock className="h-4 w-4 text-[#2563EB]" strokeWidth={1.7} />
                        <p className="mt-2 text-xs font-semibold text-[#0B0B0D]">Validação &amp; Controle</p>
                        <p className="mt-1 text-[11px] text-[#52525B]">Assinatura + ID único</p>
                      </div>

                      <div className="rounded-xl border border-[#1F1F24] bg-[#131316] p-4 text-[#FAFAFA]">
                        <p className="text-[10px] font-semibold uppercase tracking-wider text-[#9896FF]">
                          Receita Consolidada
                        </p>
                        <p className="mt-2 text-2xl font-semibold tracking-tight tabular-nums">R$ 194.680</p>
                        <p className="mt-1 text-[11px] font-medium text-[#34D399]">0 pedidos duplicados</p>
                      </div>
                    </div>
                  </div>
                </div>
              </motion.article>

              {/* Card 2: Mini-tabela visual de Oportunidades Perdidas */}
              <motion.article
                {...fadeUp}
                className="flex flex-col justify-between rounded-2xl border border-[#E4E4E7] bg-white p-7"
              >
                <div>
                  <div className="inline-flex items-center gap-1.5 rounded-full border border-[#E4E4E7] bg-[#F7F7F8] px-3 py-1 text-[11px] font-semibold text-[#0B0B0D]">
                    <SearchX className="h-3.5 w-3.5 text-[#DC2626]" strokeWidth={1.7} />
                    Radar de Demanda
                  </div>
                  <h3 className="mt-4 text-xl font-semibold tracking-[-0.02em] text-[#0B0B0D]">
                    Descubra o que seu cliente procura e não encontra
                  </h3>
                  <p className="mt-2.5 text-sm leading-relaxed text-[#52525B]">
                    O SDK leve captura pesquisas sem travar o site e mostra exatamente onde você está perdendo venda por
                    falta de estoque ou cadastro.
                  </p>
                </div>

                {/* Mini-tabela visual */}
                <div className="mt-6 rounded-xl border border-[#E4E4E7] bg-[#F7F7F8] p-4">
                  <div className="mb-2.5 flex items-center justify-between text-[11px] font-semibold text-[#52525B]">
                    <span>Termo buscado (0 resultados)</span>
                    <span>Volume</span>
                  </div>
                  <div className="space-y-3">
                    {[
                      { termo: 'teclado mecânico abnt2', qtd: 168, pct: 92 },
                      { termo: 'cadeira ergonômica mesh', qtd: 114, pct: 64 },
                      { termo: 'headset usb cancelamento', qtd: 87, pct: 48 },
                    ].map((row) => (
                      <div key={row.termo} className="space-y-1">
                        <div className="flex items-center justify-between text-xs">
                          <span className="font-medium text-[#0B0B0D]">{row.termo}</span>
                          <span className="font-mono text-[#DC2626] tabular-nums">{row.qtd} buscas</span>
                        </div>
                        <div className="h-1.5 w-full overflow-hidden rounded-full bg-[#E4E4E7]">
                          <div className="h-full rounded-full bg-[#0B0B0D]" style={{ width: `${row.pct}%` }} />
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              </motion.article>

              {/* Card 3 (superfície escura Dark Pro): Diagnóstico Executivo + Perguntas ML */}
              <motion.article
                {...fadeUp}
                className="flex flex-col justify-between rounded-2xl border border-[#1F1F24] bg-[#0D0D0F] p-7 text-[#FAFAFA]"
              >
                <div>
                  <div className="inline-flex items-center gap-1.5 rounded-full border border-[#9896FF]/30 bg-[#9896FF]/10 px-3 py-1 text-[11px] font-semibold text-[#9896FF]">
                    <Sparkles className="h-3.5 w-3.5" strokeWidth={1.7} />
                    IA Aplicada à Operação
                  </div>
                  <h3 className="mt-4 text-xl font-semibold tracking-[-0.02em] text-[#FAFAFA]">
                    Relatório Executivo + Perguntas ML
                  </h3>
                  <p className="mt-2.5 text-sm leading-relaxed text-[#A1A1AA]">
                    Fechamento exato em centavos pronto para PDF/CSV, aliado a diagnósticos estratégicos e sugestões de
                    resposta baseadas nas políticas oficiais da loja.
                  </p>
                </div>

                {/* Mini-preview de pergunta ML + sugestão IA */}
                <div className="mt-6 space-y-3 rounded-xl border border-[#1F1F24] bg-[#131316] p-4">
                  <div className="flex items-center justify-between text-[11px]">
                    <span className="inline-flex items-center gap-2 font-medium text-[#A1A1AA]">
                      <span className="inline-flex h-5 w-5 items-center justify-center rounded-full border border-[#FACC15]/30 bg-[#FACC15]/15 text-[9px] font-semibold text-[#FACC15]">
                        ML
                      </span>
                      <MessageSquareText className="h-3.5 w-3.5 text-[#9896FF]" strokeWidth={1.6} />
                      Anúncio Mercado Livre
                    </span>
                    <span className="rounded-full border border-[#34D399]/30 bg-[#34D399]/10 px-2.5 py-0.5 text-[10px] font-medium text-[#34D399]">
                      Sugestão pronta
                    </span>
                  </div>
                  <p className="text-xs font-medium text-[#FAFAFA]">
                    &ldquo;Se eu comprar hoje e não servir, qual o prazo de troca?&rdquo;
                  </p>
                  <div className="rounded-lg border border-[#1F1F24] bg-[#0A0A0C] p-3 text-xs leading-relaxed text-[#E4E4E7]">
                    Olá! Você tem até <strong className="text-[#FAFAFA]">30 dias corridos</strong> após o recebimento
                    para solicitar troca ou devolução sem sinais de uso.
                  </div>
                </div>
              </motion.article>
            </div>
          </div>
        </section>

        {/* Faixa full-width escura (#0A0A0C): Infraestrutura dedicada */}
        <section id="seguranca" className="border-b border-[#1F1F24] bg-[#0A0A0C] text-white">
          <div className="mx-auto max-w-[1200px] px-5 py-24 lg:py-28">
            <motion.div {...fadeUp} className="max-w-3xl">
              <p className="text-xs font-semibold uppercase tracking-wider text-[#9896FF]">Arquitetura Sob Medida</p>
              <h2 className="mt-2 text-3xl font-semibold tracking-[-0.02em] text-white sm:text-4xl">
                Infraestrutura dedicada para a sua operação.
              </h2>
              <p className="mt-3 text-sm leading-relaxed text-[#9194A1] sm:text-base">
                Sem planos engessados nem compartilhamento de banco com concorrentes. A plataforma é entregue e
                configurada exclusivamente para a governança da sua operação.
              </p>
            </motion.div>

            <div className="mt-12 grid gap-5 sm:grid-cols-2">
              {DIFERENCIAIS_DEDICADOS.map((item) => {
                const Icone = item.icone
                return (
                  <motion.div
                    key={item.titulo}
                    {...fadeUp}
                    className="rounded-2xl border border-[#1F1F24] bg-[#131316] p-7 transition hover:border-[#2E3038]"
                  >
                    <div className="flex h-10 w-10 items-center justify-center rounded-lg border border-[#1F1F24] bg-[#0A0A0C]">
                      <Icone className={`h-5 w-5 ${item.corIcone}`} strokeWidth={1.6} />
                    </div>
                    <h3 className="mt-5 text-lg font-semibold tracking-[-0.01em] text-white">{item.titulo}</h3>
                    <p className="mt-2 text-sm leading-relaxed text-[#9194A1]">{item.texto}</p>
                  </motion.div>
                )
              })}
            </div>
          </div>
        </section>

        {/* Como funciona a implantação */}
        <section id="como-funciona" className="border-b border-[#E4E4E7] bg-white">
          <div className="mx-auto max-w-[1200px] px-5 py-24 lg:py-28">
            <motion.div {...fadeUp} className="max-w-2xl">
              <p className="text-xs font-semibold uppercase tracking-wider text-[#2563EB]">Processo de Entrega</p>
              <h2 className="mt-2 text-3xl font-semibold tracking-[-0.02em] text-[#0B0B0D] sm:text-4xl">
                Como funciona a implantação
              </h2>
            </motion.div>

            <div className="mt-12 grid gap-6 md:grid-cols-3">
              {PASSOS_IMPLANTACAO.map((passo) => (
                <motion.div
                  key={passo.numero}
                  {...fadeUp}
                  className="rounded-2xl border border-[#E4E4E7] bg-[#F7F7F8] p-7"
                >
                  <span className="inline-flex h-8 w-8 items-center justify-center rounded-full border border-[#E4E4E7] bg-white font-mono text-xs font-semibold text-[#2563EB] tabular-nums">
                    {passo.numero}
                  </span>
                  <h3 className="mt-5 text-lg font-semibold tracking-[-0.01em] text-[#0B0B0D]">{passo.titulo}</h3>
                  <p className="mt-2.5 text-sm leading-relaxed text-[#52525B]">{passo.descricao}</p>
                </motion.div>
              ))}
            </div>
          </div>
        </section>

        {/* CTA Final escuro de alto contraste */}
        <section className="bg-[#F7F7F8]">
          <div className="mx-auto max-w-[1200px] px-5 py-20 lg:py-24">
            <motion.div
              {...fadeUp}
              className="relative overflow-hidden rounded-2xl border border-[#1F1F24] bg-[#0B0B0F] p-8 text-white sm:p-12"
            >
              <div
                className="pointer-events-none absolute -right-24 -top-24 h-80 w-80 rounded-full opacity-30 blur-3xl"
                style={{
                  background: 'radial-gradient(circle, rgba(152,150,255,0.55) 0%, rgba(37,99,235,0.3) 50%, transparent 75%)',
                }}
                aria-hidden="true"
              />

              <div className="relative flex flex-col items-start justify-between gap-8 lg:flex-row lg:items-center">
                <div className="max-w-xl">
                  <p className="text-xs font-semibold uppercase tracking-wider text-[#9896FF]">Próximo Passo</p>
                  <h2 className="mt-2 text-3xl font-semibold tracking-[-0.02em] text-white">
                    Veja a plataforma operando com os números do seu e-commerce.
                  </h2>
                  <p className="mt-3 text-sm leading-relaxed text-[#9194A1]">
                    Agende uma demonstração técnica e comercial para avaliar a implantação dedicada nos seus canais de
                    venda.
                  </p>
                </div>

                <div className="flex flex-wrap items-center gap-3">
                  <button
                    type="button"
                    onClick={() => setModalAberto(true)}
                    className="inline-flex items-center gap-2 rounded-full bg-white px-6 py-3 text-sm font-medium text-[#0B0B0D] transition hover:opacity-90"
                  >
                    Agendar Demonstração
                    <ArrowRight className="h-4 w-4" strokeWidth={1.6} />
                  </button>
                  <a
                    href={APP_URL}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="inline-flex items-center gap-1.5 rounded-full border border-[#2E3038] px-5 py-3 text-sm font-medium text-white transition hover:border-white"
                  >
                    Acessar Painel
                    <ArrowUpRight className="h-4 w-4" strokeWidth={1.5} />
                  </a>
                </div>
              </div>
            </motion.div>
          </div>
        </section>
      </main>

      {/* Footer enxuto */}
      <footer className="border-t border-[#E4E4E7] bg-white">
        <div className="mx-auto flex max-w-[1200px] flex-wrap items-center justify-between gap-4 px-5 py-8 text-xs text-[#52525B]">
          <div className="flex items-center gap-2 font-medium text-[#0B0B0D]">
            <GaTechLogo size={20} className="text-[#0B0B0D]" />
            <span className="text-[#52525B]">&mdash; Implantação Dedicada para E-commerce</span>
          </div>
          <div className="flex flex-wrap items-center gap-6">
            <a href="#como-funciona" className="hover:text-[#0B0B0D]">
              Como Funciona
            </a>
            <a href="#integracoes" className="hover:text-[#0B0B0D]">
              Integrações
            </a>
            <a href="#seguranca" className="hover:text-[#0B0B0D]">
              Segurança
            </a>
            <a href={APP_URL} target="_blank" rel="noopener noreferrer" className="hover:text-[#0B0B0D]">
              Acessar Painel
            </a>
          </div>
        </div>
      </footer>

      <DemoModal
        aberto={modalAberto}
        onFechar={() => setModalAberto(false)}
        apiUrl={API_URL}
        whatsappNumber={WHATSAPP_NUMBER}
        turnstileSiteKey={TURNSTILE_SITE_KEY}
      />
    </div>
  )
}
