import { useCallback, useEffect, useRef, useState } from 'react'
import { AnimatePresence, motion, useReducedMotion } from 'framer-motion'
import { ArrowUpRight, CheckCircle2, Loader2, ShieldCheck, X } from 'lucide-react'

declare global {
  interface Window {
    turnstile?: {
      render: (
        container: HTMLElement,
        options: {
          sitekey: string
          theme?: 'light' | 'dark' | 'auto'
          callback?: (token: string) => void
          'expired-callback'?: () => void
          'error-callback'?: () => void
        },
      ) => string
      reset: (widgetId?: string) => void
      remove: (widgetId?: string) => void
    }
  }
}

interface Props {
  aberto: boolean
  onFechar: () => void
  apiUrl: string
  whatsappNumber: string
  turnstileSiteKey?: string
}

const CANAIS_OPCOES = ['Site Próprio', 'Mercado Livre', 'Shopee', 'Shopify', 'WooCommerce']
const REQUEST_TIMEOUT_MS = 30_000
const TURNSTILE_SCRIPT_ID = 'cf-turnstile-script'
const TURNSTILE_SCRIPT_SRC = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'

function carregarScriptTurnstile(): Promise<void> {
  if (typeof window === 'undefined') return Promise.resolve()
  if (window.turnstile) return Promise.resolve()

  return new Promise((resolve, reject) => {
    const existente = document.getElementById(TURNSTILE_SCRIPT_ID) as HTMLScriptElement | null
    if (existente) {
      if (window.turnstile) {
        resolve()
        return
      }
      existente.addEventListener('load', () => resolve(), { once: true })
      existente.addEventListener('error', () => reject(new Error('Falha ao carregar script Turnstile')), { once: true })
      return
    }

    const script = document.createElement('script')
    script.id = TURNSTILE_SCRIPT_ID
    script.src = TURNSTILE_SCRIPT_SRC
    script.async = true
    script.defer = true
    script.onload = () => resolve()
    script.onerror = () => reject(new Error('Falha ao carregar script Turnstile'))
    document.head.appendChild(script)
  })
}

export function DemoModal({ aberto, onFechar, apiUrl, whatsappNumber, turnstileSiteKey = '' }: Props) {
  const [nome, setNome] = useState('')
  const [email, setEmail] = useState('')
  const [whatsapp, setWhatsapp] = useState('')
  const [empresa, setEmpresa] = useState('')
  const [canais, setCanais] = useState<string[]>(['Site Próprio', 'Mercado Livre'])
  const [mensagem, setMensagem] = useState('')
  const [consentimentoLGPD, setConsentimentoLGPD] = useState(false)
  const [website, setWebsite] = useState('') // Honeypot anti-bot
  const [turnstileToken, setTurnstileToken] = useState('')
  const [turnstileErro, setTurnstileErro] = useState(false)
  const [enviando, setEnviando] = useState(false)
  const [enviado, setEnviado] = useState(false)
  const [mensagemRetorno, setMensagemRetorno] = useState('')
  const [erro, setErro] = useState('')
  const reduceMotion = useReducedMotion()

  const turnstileContainerRef = useRef<HTMLDivElement | null>(null)
  const turnstileWidgetIdRef = useRef<string | null>(null)
  const turnstileAtivo = Boolean(turnstileSiteKey.trim())

  const resetarTurnstile = useCallback(() => {
    setTurnstileToken('')
    if (turnstileWidgetIdRef.current && window.turnstile) {
      try {
        window.turnstile.reset(turnstileWidgetIdRef.current)
      } catch {
        // Ignora caso o widget já tenha sido desmontado
      }
    }
  }, [])

  useEffect(() => {
    if (!aberto || enviado || !turnstileAtivo) {
      if (turnstileWidgetIdRef.current && window.turnstile) {
        try {
          window.turnstile.remove(turnstileWidgetIdRef.current)
        } catch {
          // Ignora erro ao remover widget
        }
        turnstileWidgetIdRef.current = null
      }
      setTurnstileToken('')
      return
    }

    let cancelado = false
    setTurnstileErro(false)
    setTurnstileToken('')

    carregarScriptTurnstile()
      .then(() => {
        if (cancelado || !turnstileContainerRef.current || !window.turnstile) return
        if (turnstileWidgetIdRef.current) {
          try {
            window.turnstile.reset(turnstileWidgetIdRef.current)
            return
          } catch {
            turnstileWidgetIdRef.current = null
          }
        }
        turnstileWidgetIdRef.current = window.turnstile.render(turnstileContainerRef.current, {
          sitekey: turnstileSiteKey.trim(),
          theme: 'light',
          callback: (token: string) => {
            if (!cancelado) {
              setTurnstileToken(token)
              setTurnstileErro(false)
            }
          },
          'expired-callback': () => {
            if (!cancelado) setTurnstileToken('')
          },
          'error-callback': () => {
            if (!cancelado) {
              setTurnstileToken('')
              setTurnstileErro(true)
            }
          },
        })
      })
      .catch(() => {
        if (!cancelado) setTurnstileErro(true)
      })

    return () => {
      cancelado = true
      if (turnstileWidgetIdRef.current && window.turnstile) {
        try {
          window.turnstile.remove(turnstileWidgetIdRef.current)
        } catch {
          // Ignora erro ao desmontar
        }
        turnstileWidgetIdRef.current = null
      }
    }
  }, [aberto, enviado, turnstileAtivo, turnstileSiteKey])

  const toggleCanal = (canal: string) => {
    setCanais((prev) => (prev.includes(canal) ? prev.filter((c) => c !== canal) : [...prev, canal]))
  }

  const montarMensagemWhatsApp = () => {
    const listaCanais = canais.length > 0 ? canais.join(', ') : 'A definir'
    return (
      `Olá! Gostaria de agendar uma demonstração da plataforma GA Tech (implantação dedicada).\n` +
      `Nome: ${nome.trim()}\n` +
      `E-mail: ${email.trim()}\n` +
      `Loja/Site: ${empresa.trim() || 'Não informado'}\n` +
      `Canais atuais: ${listaCanais}\n` +
      `WhatsApp: ${whatsapp.trim() || 'Não informado'}`
    )
  }

  const numeroLimpo = whatsappNumber.replace(/\D/g, '')
  const urlWhatsApp = numeroLimpo
    ? `https://wa.me/${numeroLimpo}?text=${encodeURIComponent(montarMensagemWhatsApp())}`
    : ''

  const enviar = async (e: React.FormEvent) => {
    e.preventDefault()
    setErro('')

    if (nome.trim().length < 2) {
      setErro('Informe seu nome completo (mínimo 2 caracteres).')
      return
    }
    if (!email.trim() || !email.includes('@')) {
      setErro('Informe um e-mail corporativo ou pessoal válido.')
      return
    }
    if (!consentimentoLGPD) {
      setErro('Confirme o consentimento LGPD para podermos retornar seu contato.')
      return
    }
    if (turnstileAtivo && !turnstileToken) {
      setErro('Aguarde a conclusão da verificação de segurança antes de enviar.')
      return
    }

    setEnviando(true)
    const controller = new AbortController()
    const timer = window.setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS)

    try {
      const resp = await fetch(`${apiUrl}/public/leads`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json; charset=utf-8',
        },
        signal: controller.signal,
        body: JSON.stringify({
          nome: nome.trim(),
          email: email.trim(),
          whatsapp: whatsapp.trim(),
          empresa: empresa.trim(),
          canais: canais.join(', '),
          mensagem: mensagem.trim(),
          origem: 'landing',
          consentimento_lgpd: true,
          website,
          ...(turnstileAtivo ? { turnstile_token: turnstileToken } : {}),
        }),
      })

      let dados: { error?: string; mensagem?: string } = {}
      try {
        dados = (await resp.json()) as { error?: string; mensagem?: string }
      } catch {
        // Ignora corpo não-JSON em erro inesperado
      }

      if (!resp.ok) {
        if (resp.status === 429) {
          setErro('Muitas tentativas em sequência. Aguarde alguns minutos e tente novamente.')
        } else {
          setErro(dados.error || 'Não foi possível enviar sua solicitação agora. Tente novamente em instantes.')
        }
        resetarTurnstile()
        return
      }

      setMensagemRetorno(
        dados.mensagem || 'Recebemos seus dados. Nossa equipe entrará em contato para agendar a demonstração.',
      )
      setEnviado(true)
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') {
        setErro('O servidor demorou mais que o esperado para responder. Tente enviar novamente em alguns segundos.')
      } else {
        setErro('Não foi possível conectar ao servidor no momento. Verifique sua conexão e tente novamente.')
      }
      resetarTurnstile()
    } finally {
      window.clearTimeout(timer)
      setEnviando(false)
    }
  }

  const resetarEFechar = () => {
    if (enviando) return
    setEnviado(false)
    setErro('')
    resetarTurnstile()
    onFechar()
  }

  const podeEnviar = !enviando && (!turnstileAtivo || Boolean(turnstileToken))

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
            className="max-h-[92vh] w-full max-w-lg overflow-y-auto rounded-2xl border border-[#E4E4E7] bg-white p-6 sm:p-8"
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
                disabled={enviando}
                aria-label="Fechar modal"
                className="rounded-full border border-[#E4E4E7] p-2 text-[#52525B] transition hover:border-[#0B0B0D] hover:text-[#0B0B0D] disabled:opacity-40"
              >
                <X className="h-4 w-4" strokeWidth={1.5} />
              </button>
            </div>

            {enviado ? (
              <div className="mt-6 space-y-5">
                <div className="rounded-xl border border-[#E4E4E7] bg-[#F7F7F8] p-5">
                  <div className="flex items-center gap-2 text-sm font-semibold text-[#0B0B0D]">
                    <CheckCircle2 className="h-4 w-4 text-[#0F766E]" strokeWidth={1.7} />
                    Solicitação registrada com sucesso
                  </div>
                  <p className="mt-2 text-sm text-[#52525B]">{mensagemRetorno}</p>
                  <p className="mt-2 text-xs text-[#71717A]">
                    Retorno para <strong>{email}</strong>
                    {whatsapp.trim() ? ` · ${whatsapp.trim()}` : ''}.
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
                      Agilizar pelo WhatsApp
                      <ArrowUpRight className="h-4 w-4" strokeWidth={1.6} />
                    </a>
                  )}
                </div>
              </div>
            ) : (
              <form onSubmit={(e) => void enviar(e)} className="mt-6 space-y-4">
                {erro && (
                  <div className="rounded-xl border border-red-200 bg-red-50 px-4 py-2.5 text-xs text-red-700">
                    {erro}
                  </div>
                )}

                {/* Honeypot anti-bot: invisível para humanos */}
                <input
                  type="text"
                  name="website"
                  value={website}
                  onChange={(e) => setWebsite(e.target.value)}
                  tabIndex={-1}
                  autoComplete="off"
                  aria-hidden="true"
                  className="pointer-events-none fixed -left-[9999px] top-0 h-0 w-0 opacity-0"
                />

                <div className="grid gap-4 sm:grid-cols-2">
                  <div>
                    <label className="block text-xs font-medium text-[#52525B]">Seu nome *</label>
                    <input
                      value={nome}
                      onChange={(e) => setNome(e.target.value)}
                      maxLength={120}
                      required
                      disabled={enviando}
                      placeholder="Ex: Rafael Mendes"
                      className="mt-1.5 w-full rounded-xl border border-[#E4E4E7] bg-[#F7F7F8] px-3.5 py-2.5 text-sm text-[#0B0B0D] outline-none transition focus:border-[#0B0B0D] focus:bg-white disabled:opacity-60"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-[#52525B]">E-mail *</label>
                    <input
                      type="email"
                      value={email}
                      onChange={(e) => setEmail(e.target.value)}
                      maxLength={160}
                      required
                      disabled={enviando}
                      placeholder="voce@sualoja.com.br"
                      className="mt-1.5 w-full rounded-xl border border-[#E4E4E7] bg-[#F7F7F8] px-3.5 py-2.5 text-sm text-[#0B0B0D] outline-none transition focus:border-[#0B0B0D] focus:bg-white disabled:opacity-60"
                    />
                  </div>
                </div>

                <div className="grid gap-4 sm:grid-cols-2">
                  <div>
                    <label className="block text-xs font-medium text-[#52525B]">WhatsApp</label>
                    <input
                      value={whatsapp}
                      onChange={(e) => setWhatsapp(e.target.value)}
                      maxLength={30}
                      disabled={enviando}
                      placeholder="(11) 99999-9999"
                      className="mt-1.5 w-full rounded-xl border border-[#E4E4E7] bg-[#F7F7F8] px-3.5 py-2.5 text-sm text-[#0B0B0D] outline-none transition focus:border-[#0B0B0D] focus:bg-white disabled:opacity-60"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-[#52525B]">Nome da loja ou site</label>
                    <input
                      value={empresa}
                      onChange={(e) => setEmpresa(e.target.value)}
                      maxLength={200}
                      disabled={enviando}
                      placeholder="Ex: lojaexemplo.com.br"
                      className="mt-1.5 w-full rounded-xl border border-[#E4E4E7] bg-[#F7F7F8] px-3.5 py-2.5 text-sm text-[#0B0B0D] outline-none transition focus:border-[#0B0B0D] focus:bg-white disabled:opacity-60"
                    />
                  </div>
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
                          disabled={enviando}
                          onClick={() => toggleCanal(canal)}
                          className={`rounded-full px-3.5 py-1.5 text-xs font-medium transition disabled:opacity-60 ${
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
                  <label className="block text-xs font-medium text-[#52525B]">Mensagem (opcional)</label>
                  <textarea
                    rows={2}
                    value={mensagem}
                    onChange={(e) => setMensagem(e.target.value)}
                    maxLength={1000}
                    disabled={enviando}
                    placeholder="Conte brevemente seu volume ou principal gargalo hoje..."
                    className="mt-1.5 w-full rounded-xl border border-[#E4E4E7] bg-[#F7F7F8] px-3.5 py-2 text-sm text-[#0B0B0D] outline-none transition focus:border-[#0B0B0D] focus:bg-white disabled:opacity-60"
                  />
                </div>

                <label className="flex cursor-pointer items-start gap-2.5 rounded-xl border border-[#E4E4E7] bg-[#FAFAFA] p-3 text-xs leading-relaxed text-[#52525B]">
                  <input
                    type="checkbox"
                    checked={consentimentoLGPD}
                    onChange={(e) => setConsentimentoLGPD(e.target.checked)}
                    disabled={enviando}
                    className="mt-0.5 h-4 w-4 shrink-0 rounded border-[#D4D4D8] accent-[#0B0B0D]"
                  />
                  <span>
                    Concordo com o uso destes dados exclusivamente para retorno comercial e agendamento da
                    demonstração, conforme a LGPD.
                  </span>
                </label>

                {turnstileAtivo && (
                  <div className="space-y-1.5">
                    <div ref={turnstileContainerRef} className="min-h-[65px]" />
                    {!turnstileToken && !turnstileErro && (
                      <p className="inline-flex items-center gap-1.5 text-[11px] text-[#71717A]">
                        <ShieldCheck className="h-3.5 w-3.5 text-[#2563EB]" strokeWidth={1.7} />
                        Conclua a verificação de segurança acima para habilitar o envio.
                      </p>
                    )}
                    {turnstileErro && (
                      <p className="text-xs text-red-700">
                        Não foi possível carregar a verificação de segurança. Recarregue a página e tente novamente.
                      </p>
                    )}
                  </div>
                )}

                {enviando && (
                  <p className="text-xs text-[#71717A]">
                    Enviando sua solicitação... Isso pode levar alguns segundos se o servidor estiver iniciando.
                  </p>
                )}

                <div className="flex justify-end gap-3 pt-1">
                  <button
                    type="button"
                    onClick={resetarEFechar}
                    disabled={enviando}
                    className="rounded-full border border-[#E4E4E7] px-5 py-2.5 text-sm font-medium text-[#52525B] transition hover:border-[#0B0B0D] hover:text-[#0B0B0D] disabled:opacity-50"
                  >
                    Cancelar
                  </button>
                  <button
                    type="submit"
                    disabled={!podeEnviar}
                    className="inline-flex items-center gap-2 rounded-full bg-[#0B0B0D] px-6 py-2.5 text-sm font-medium text-white transition hover:bg-[#27272A] disabled:cursor-not-allowed disabled:opacity-50"
                  >
                    {enviando && <Loader2 className="h-4 w-4 animate-spin" strokeWidth={1.8} />}
                    {enviando ? 'Enviando...' : 'Solicitar Demonstração'}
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
