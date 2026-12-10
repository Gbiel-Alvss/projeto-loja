import { useState } from 'react'
import { AnimatePresence, motion, useReducedMotion } from 'framer-motion'
import { ArrowUpRight, CheckCircle2, X } from 'lucide-react'

interface Props {
  aberto: boolean
  onFechar: () => void
  whatsappNumber: string
}

const CANAIS_OPCOES = ['Site Próprio', 'Mercado Livre', 'Shopee', 'Shopify', 'WooCommerce']

export function DemoModal({ aberto, onFechar, whatsappNumber }: Props) {
  const [nome, setNome] = useState('')
  const [loja, setLoja] = useState('')
  const [contato, setContato] = useState('')
  const [canais, setCanais] = useState<string[]>(['Site Próprio', 'Mercado Livre'])
  const [enviado, setEnviado] = useState(false)
  const [erro, setErro] = useState('')
  const reduceMotion = useReducedMotion()

  const toggleCanal = (canal: string) => {
    setCanais((prev) => (prev.includes(canal) ? prev.filter((c) => c !== canal) : [...prev, canal]))
  }

  const montarMensagem = () => {
    const listaCanais = canais.length > 0 ? canais.join(', ') : 'A definir'
    return (
      `Olá! Gostaria de agendar uma demonstração da plataforma GA Tech (implantação dedicada).\n` +
      `Nome: ${nome.trim()}\n` +
      `Loja/Site: ${loja.trim()}\n` +
      `Canais atuais: ${listaCanais}\n` +
      `Contato: ${contato.trim()}`
    )
  }

  const numeroLimpo = whatsappNumber.replace(/\D/g, '')
  const urlWhatsApp = numeroLimpo
    ? `https://wa.me/${numeroLimpo}?text=${encodeURIComponent(montarMensagem())}`
    : ''

  const enviar = (e: React.FormEvent) => {
    e.preventDefault()
    setErro('')
    if (!nome.trim() || !loja.trim() || !contato.trim()) {
      setErro('Preencha seu nome, o endereço da loja e um WhatsApp ou e-mail para retorno.')
      return
    }
    setEnviado(true)
  }

  const resetarEFechar = () => {
    setEnviado(false)
    setErro('')
    onFechar()
  }

  return (
    <AnimatePresence>
      {aberto && (
        <motion.div
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: reduceMotion ? 0 : 0.2 }}
          className="fixed inset-0 z-50 flex items-center justify-center bg-[#0B0B0D]/60 p-4 backdrop-blur-xs"
          onClick={resetarEFechar}
        >
          <motion.div
            initial={reduceMotion ? { opacity: 1 } : { opacity: 0, y: 16 }}
            animate={{ opacity: 1, y: 0 }}
            exit={reduceMotion ? { opacity: 0 } : { opacity: 0, y: 12 }}
            transition={{ duration: 0.3, ease: [0.16, 1, 0.3, 1] }}
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-lg rounded-2xl border border-[#E4E4E7] bg-white p-6 sm:p-8"
          >
            <div className="flex items-start justify-between gap-4">
              <div>
                <p className="text-xs font-semibold uppercase tracking-wider text-[#2563EB]">
                  GA Tech &middot; Implantação Dedicada
                </p>
                <h2 className="mt-1 text-2xl font-semibold tracking-[-0.02em] text-[#0B0B0D]">
                  Agendar Demonstração
                </h2>
                <p className="mt-1 text-sm text-[#52525B]">
                  Apresentamos o painel rodando com foco nos canais da sua operação.
                </p>
              </div>
              <button
                type="button"
                onClick={resetarEFechar}
                aria-label="Fechar modal"
                className="rounded-full border border-[#E4E4E7] p-2 text-[#52525B] transition hover:border-[#0B0B0D] hover:text-[#0B0B0D]"
              >
                <X className="h-4 w-4" strokeWidth={1.5} />
              </button>
            </div>

            {enviado ? (
              <div className="mt-6 space-y-5">
                <div className="rounded-xl border border-[#E4E4E7] bg-[#F7F7F8] p-5">
                  <div className="flex items-center gap-2 text-sm font-semibold text-[#0B0B0D]">
                    <CheckCircle2 className="h-4 w-4 text-[#0F766E]" strokeWidth={1.7} />
                    Solicitação pronta para envio
                  </div>
                  <p className="mt-2 text-sm text-[#52525B]">
                    Recebemos os dados de <strong>{loja}</strong>. Nossa equipe entrará em contato via{' '}
                    <strong>{contato}</strong> para agendar a apresentação técnica e comercial.
                  </p>
                </div>

                <div className="flex flex-wrap items-center justify-end gap-3">
                  <button
                    type="button"
                    onClick={resetarEFechar}
                    className="rounded-full border border-[#E4E4E7] px-5 py-2.5 text-sm font-medium text-[#0B0B0D] transition hover:border-[#0B0B0D]"
                  >
                    Concluir
                  </button>
                  {urlWhatsApp && (
                    <a
                      href={urlWhatsApp}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="inline-flex items-center gap-1.5 rounded-full bg-[#0B0B0D] px-5 py-2.5 text-sm font-medium text-white transition hover:bg-[#27272A]"
                    >
                      Enviar pelo WhatsApp
                      <ArrowUpRight className="h-4 w-4" strokeWidth={1.6} />
                    </a>
                  )}
                </div>
              </div>
            ) : (
              <form onSubmit={enviar} className="mt-6 space-y-4">
                {erro && (
                  <div className="rounded-xl border border-red-200 bg-red-50 px-4 py-2.5 text-xs text-red-700">
                    {erro}
                  </div>
                )}

                <div>
                  <label className="block text-xs font-medium text-[#52525B]">Seu nome</label>
                  <input
                    value={nome}
                    onChange={(e) => setNome(e.target.value)}
                    placeholder="Ex: Rafael Mendes"
                    className="mt-1.5 w-full rounded-xl border border-[#E4E4E7] bg-[#F7F7F8] px-4 py-2.5 text-sm text-[#0B0B0D] outline-none transition focus:border-[#0B0B0D] focus:bg-white"
                  />
                </div>

                <div>
                  <label className="block text-xs font-medium text-[#52525B]">Nome da loja ou site</label>
                  <input
                    value={loja}
                    onChange={(e) => setLoja(e.target.value)}
                    placeholder="Ex: lojaexemplo.com.br"
                    className="mt-1.5 w-full rounded-xl border border-[#E4E4E7] bg-[#F7F7F8] px-4 py-2.5 text-sm text-[#0B0B0D] outline-none transition focus:border-[#0B0B0D] focus:bg-white"
                  />
                </div>

                <div>
                  <label className="block text-xs font-medium text-[#52525B]">Canais em que vende hoje</label>
                  <div className="mt-2 flex flex-wrap gap-2">
                    {CANAIS_OPCOES.map((canal) => {
                      const ativo = canais.includes(canal)
                      return (
                        <button
                          key={canal}
                          type="button"
                          onClick={() => toggleCanal(canal)}
                          className={`rounded-full px-3.5 py-1.5 text-xs font-medium transition ${
                            ativo
                              ? 'border border-[#0B0B0D] bg-[#0B0B0D] text-white'
                              : 'border border-[#E4E4E7] bg-white text-[#52525B] hover:border-[#0B0B0D] hover:text-[#0B0B0D]'
                          }`}
                        >
                          {canal}
                        </button>
                      )
                    })}
                  </div>
                </div>

                <div>
                  <label className="block text-xs font-medium text-[#52525B]">WhatsApp ou E-mail</label>
                  <input
                    value={contato}
                    onChange={(e) => setContato(e.target.value)}
                    placeholder="(11) 99999-9999 ou voce@sualoja.com.br"
                    className="mt-1.5 w-full rounded-xl border border-[#E4E4E7] bg-[#F7F7F8] px-4 py-2.5 text-sm text-[#0B0B0D] outline-none transition focus:border-[#0B0B0D] focus:bg-white"
                  />
                </div>

                <div className="flex justify-end gap-3 pt-2">
                  <button
                    type="button"
                    onClick={resetarEFechar}
                    className="rounded-full border border-[#E4E4E7] px-5 py-2.5 text-sm font-medium text-[#52525B] transition hover:border-[#0B0B0D] hover:text-[#0B0B0D]"
                  >
                    Cancelar
                  </button>
                  <button
                    type="submit"
                    className="rounded-full bg-[#0B0B0D] px-6 py-2.5 text-sm font-medium text-white transition hover:bg-[#27272A]"
                  >
                    Solicitar Demonstração
                  </button>
                </div>
              </form>
            )}
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  )
}
