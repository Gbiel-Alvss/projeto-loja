import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { AnimatePresence, motion, useReducedMotion } from 'framer-motion'
import {
  BarChart3,
  FileSpreadsheet,
  Inbox,
  KeyRound,
  LogOut,
  Menu,
  Plug,
  Plus,
  RefreshCw,
  Search,
  ShoppingBag,
  Sparkles,
  TrendingUp,
  Users,
  WifiOff,
  X,
} from 'lucide-react'
import { API_URL, ApiError, AuthMe, alterarSenhaUsuario, apiRequest, loginUsuario, onApiIndisponivel, verificarHealthReady } from './api'
import { ChatIATab } from './components/ChatIATab'
import { EquipeTab } from './components/EquipeTab'
import { GaTechLogo } from './components/GaTechLogo'
import { IntegracoesTab } from './components/IntegracoesTab'
import { LeadsTab } from './components/LeadsTab'
import { MarketingTab } from './components/MarketingTab'
import { PedidosTab } from './components/PedidosTab'
import { RelatorioExecutivoTab } from './components/RelatorioExecutivoTab'

type Secao = 'visao_geral' | 'pedidos' | 'ia' | 'integracoes' | 'equipe' | 'leads' | 'marketing'
type GrupoMenu = 'OPERAÇÃO' | 'INTELIGÊNCIA' | 'SISTEMA'

const STORAGE_TOKEN = 'loja_api_key'
const STORAGE_TENANT_KEY = 'loja_tenant_key'
const STORAGE_WEBHOOK_SECRET = 'loja_webhook_secret'
const DEMO_MODE = String(import.meta.env.VITE_DEMO_MODE ?? 'true').toLowerCase() !== 'false'

interface ItemMenu {
  id: Secao
  label: string
  grupo: GrupoMenu
  icone: typeof BarChart3
}

const MENU_POR_CARGO: Record<string, ItemMenu[]> = {
  admin: [
    { id: 'visao_geral', label: 'Visão Geral', grupo: 'OPERAÇÃO', icone: BarChart3 },
    { id: 'pedidos', label: 'Pedidos', grupo: 'OPERAÇÃO', icone: ShoppingBag },
    { id: 'ia', label: 'Assistente IA', grupo: 'INTELIGÊNCIA', icone: Sparkles },
    { id: 'integracoes', label: 'Integrações', grupo: 'SISTEMA', icone: Plug },
    { id: 'equipe', label: 'Equipe', grupo: 'SISTEMA', icone: Users },
  ],
  financeiro: [
    { id: 'visao_geral', label: 'Financeiro', grupo: 'OPERAÇÃO', icone: BarChart3 },
    { id: 'pedidos', label: 'Pedidos', grupo: 'OPERAÇÃO', icone: ShoppingBag },
  ],
  marketing: [{ id: 'marketing', label: 'Demanda & Buscas', grupo: 'OPERAÇÃO', icone: TrendingUp }],
}

const NOMES_CARGO: Record<string, string> = {
  admin: 'Administrador',
  financeiro: 'Financeiro',
  marketing: 'Marketing',
}

function iniciaisNome(nome: string): string {
  const partes = nome.trim().split(/\s+/).filter(Boolean)
  if (partes.length === 0) return 'US'
  if (partes.length === 1) return partes[0].slice(0, 2).toUpperCase()
  return (partes[0][0] + partes[partes.length - 1][0]).toUpperCase()
}

export default function App() {
  const reduceMotion = useReducedMotion()
  const [token, setToken] = useState(() => sessionStorage.getItem(STORAGE_TOKEN) ?? '')
  const [tenantKey, setTenantKey] = useState(() => sessionStorage.getItem(STORAGE_TENANT_KEY) ?? '')
  const [webhookSecret, setWebhookSecret] = useState(() => sessionStorage.getItem(STORAGE_WEBHOOK_SECRET) ?? '')

  const [apiOnline, setApiOnline] = useState<boolean | null>(null)
  const [reconectando, setReconectando] = useState(false)
  const [tentandoAgora, setTentandoAgora] = useState(false)
  const [identidade, setIdentidade] = useState<AuthMe | null>(null)
  const [verificandoAuth, setVerificandoAuth] = useState(Boolean(sessionStorage.getItem(STORAGE_TOKEN)))
  const [avisoSessao, setAvisoSessao] = useState('')

  // Login
  const [modoDemoKey, setModoDemoKey] = useState(false)
  const [emailLogin, setEmailLogin] = useState('')
  const [senhaLogin, setSenhaLogin] = useState('')
  const [chaveManual, setChaveManual] = useState('')
  const [erroLogin, setErroLogin] = useState('')
  const [entrando, setEntrando] = useState(false)

  // Shell & busca global
  const [secao, setSecao] = useState<Secao>('visao_geral')
  const [buscaGlobal, setBuscaGlobal] = useState('')
  const [drawerAberto, setDrawerAberto] = useState(false)
  const [menuAcaoRapida, setMenuAcaoRapida] = useState(false)
  const [acaoPedidoTrigger, setAcaoPedidoTrigger] = useState<{ tipo: 'novo' | 'csv'; seq: number } | null>(null)
  const buscaInputRef = useRef<HTMLInputElement | null>(null)

  // Modal trocar senha
  const [modalSenha, setModalSenha] = useState(false)
  const [senhaAtual, setSenhaAtual] = useState('')
  const [novaSenha, setNovaSenha] = useState('')
  const [erroSenha, setErroSenha] = useState('')
  const [sucessoSenha, setSucessoSenha] = useState('')
  const [salvandoSenha, setSalvandoSenha] = useState(false)

  // Modal chaves extras (modo demo)
  const [modalConexao, setModalConexao] = useState(false)
  const [draftTenantKey, setDraftTenantKey] = useState('')
  const [draftWebhookSecret, setDraftWebhookSecret] = useState('')

  const sair = useCallback((motivo = '') => {
    sessionStorage.removeItem(STORAGE_TOKEN)
    sessionStorage.removeItem(STORAGE_TENANT_KEY)
    sessionStorage.removeItem(STORAGE_WEBHOOK_SECRET)
    setToken('')
    setTenantKey('')
    setWebhookSecret('')
    setIdentidade(null)
    setMenuAcaoRapida(false)
    setDrawerAberto(false)
    if (motivo) setAvisoSessao(motivo)
  }, [])

  const verificarConexao = useCallback(async () => {
    const ready = await verificarHealthReady()
    setApiOnline(ready)
    if (!ready) {
      setReconectando(true)
    } else {
      setReconectando(false)
    }

    if (!token.trim()) {
      setIdentidade(null)
      setVerificandoAuth(false)
      return
    }

    setVerificandoAuth(true)
    try {
      const { data } = await apiRequest<AuthMe>('/auth/me', { apiKey: token.trim() })
      setIdentidade(data)
      setAvisoSessao('')
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        sair('Sua sessão expirou. Entre novamente para continuar.')
      } else {
        // Falha de rede / 503 (cold start): mantém token/sessão intactos e ativa reconexão
        setApiOnline(false)
        setReconectando(true)
      }
    } finally {
      setVerificandoAuth(false)
    }
  }, [token, sair])

  useEffect(() => {
    void verificarConexao()
  }, [verificarConexao])

  // Escuta falhas de rede / 503 em qualquer chamada da API sem derrubar a sessão JWT
  useEffect(() => {
    return onApiIndisponivel(() => {
      setApiOnline(false)
      setReconectando(true)
    })
  }, [])

  // Polling leve em GET /health/ready com backoff progressivo (3s -> 6s -> 12s)
  useEffect(() => {
    if (!reconectando) return
    let cancelado = false
    const delays = [3000, 6000, 12000]
    let tentativa = 0
    let timerId: number | undefined

    const tentar = async () => {
      const ready = await verificarHealthReady()
      if (cancelado) return
      if (ready) {
        setApiOnline(true)
        setReconectando(false)
        if (token.trim() && !identidade) {
          void verificarConexao()
        }
        return
      }
      const espera = delays[Math.min(tentativa, delays.length - 1)]
      tentativa++
      timerId = window.setTimeout(() => {
        void tentar()
      }, espera)
    }

    timerId = window.setTimeout(() => {
      void tentar()
    }, delays[0])

    return () => {
      cancelado = true
      if (timerId !== undefined) window.clearTimeout(timerId)
    }
  }, [reconectando, token, identidade, verificarConexao])

  const tentarReconectarAgora = async () => {
    setTentandoAgora(true)
    try {
      const ready = await verificarHealthReady()
      if (ready) {
        setApiOnline(true)
        setReconectando(false)
        if (token.trim() && !identidade) {
          await verificarConexao()
        }
      }
    } finally {
      setTentandoAgora(false)
    }
  }

  // Atalho de teclado `/` para focar busca rápida
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey) return
      const alvo = e.target as HTMLElement | null
      const tag = alvo?.tagName?.toLowerCase()
      if (tag === 'input' || tag === 'textarea' || tag === 'select' || alvo?.isContentEditable) return
      e.preventDefault()
      buscaInputRef.current?.focus()
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  const itensMenu = useMemo(() => {
    const role = (identidade?.role ?? 'admin').toLowerCase()
    const base = [...(MENU_POR_CARGO[role] ?? MENU_POR_CARGO.admin)]
    if (role === 'admin' && identidade?.is_leads_owner) {
      base.push({ id: 'leads', label: 'Leads', grupo: 'SISTEMA', icone: Inbox })
    }
    return base
  }, [identidade?.is_leads_owner, identidade?.role])

  const gruposMenu = useMemo(() => {
    const ordem: GrupoMenu[] = ['OPERAÇÃO', 'INTELIGÊNCIA', 'SISTEMA']
    return ordem
      .map((g) => ({ nome: g, itens: itensMenu.filter((i) => i.grupo === g) }))
      .filter((g) => g.itens.length > 0)
  }, [itensMenu])

  useEffect(() => {
    if (itensMenu.length > 0 && !itensMenu.some((item) => item.id === secao)) {
      setSecao(itensMenu[0].id)
    }
  }, [itensMenu, secao])

  const podeAcaoPedidos = identidade?.role === 'admin' || identidade?.role === 'financeiro'

  const dispararAcaoRapida = (tipo: 'novo' | 'csv') => {
    setMenuAcaoRapida(false)
    setSecao('pedidos')
    setAcaoPedidoTrigger((prev) => ({ tipo, seq: (prev?.seq ?? 0) + 1 }))
  }

  const fazerLogin = async (e: React.FormEvent) => {
    e.preventDefault()
    setErroLogin('')
    setAvisoSessao('')
    if (!emailLogin.trim() || !senhaLogin) {
      setErroLogin('Informe seu e-mail e sua senha.')
      return
    }
    setEntrando(true)
    try {
      const resp = await loginUsuario(emailLogin.trim(), senhaLogin)
      sessionStorage.setItem(STORAGE_TOKEN, resp.token)
      setToken(resp.token)
      setIdentidade({
        id: resp.usuario.id,
        nome: resp.usuario.nome,
        email: resp.usuario.email,
        role: resp.usuario.role,
        tenant_id: resp.usuario.tenant_id,
      })
      setSenhaLogin('')
    } catch (err) {
      setErroLogin(err instanceof ApiError ? err.message : 'Não foi possível entrar. Verifique sua conexão.')
    } finally {
      setEntrando(false)
    }
  }

  const entrarComAPIKey = async (e: React.FormEvent) => {
    e.preventDefault()
    setErroLogin('')
    const chave = chaveManual.trim()
    if (!chave) {
      setErroLogin('Informe uma chave de acesso válida.')
      return
    }
    setEntrando(true)
    try {
      const { data } = await apiRequest<AuthMe>('/auth/me', { apiKey: chave })
      sessionStorage.setItem(STORAGE_TOKEN, chave)
      setToken(chave)
      setIdentidade(data)
      setChaveManual('')
    } catch {
      setErroLogin('Chave de acesso inválida.')
    } finally {
      setEntrando(false)
    }
  }

  const salvarNovaSenha = async (e: React.FormEvent) => {
    e.preventDefault()
    setErroSenha('')
    setSucessoSenha('')
    if (novaSenha.length < 8) {
      setErroSenha('A nova senha deve ter no mínimo 8 caracteres.')
      return
    }
    setSalvandoSenha(true)
    try {
      await alterarSenhaUsuario(token.trim(), senhaAtual, novaSenha)
      setSenhaAtual('')
      setNovaSenha('')
      setSucessoSenha('Senha atualizada com sucesso.')
    } catch (err) {
      setErroSenha(err instanceof ApiError ? err.message : 'Não foi possível alterar a senha.')
    } finally {
      setSalvandoSenha(false)
    }
  }

  const salvarCredenciaisExtras = (e: React.FormEvent) => {
    e.preventDefault()
    const t = draftTenantKey.trim()
    const w = draftWebhookSecret.trim()
    sessionStorage.setItem(STORAGE_TENANT_KEY, t)
    sessionStorage.setItem(STORAGE_WEBHOOK_SECRET, w)
    setTenantKey(t)
    setWebhookSecret(w)
    setModalConexao(false)
  }

  if (verificandoAuth) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[#0A0A0C] text-sm text-[#A1A1AA]">
        Verificando sessão...
      </div>
    )
  }

  if (!identidade) {
    return (
      <div className="dp-canvas-glow flex min-h-screen items-center justify-center bg-[#0A0A0C] px-4 py-10 text-[#FAFAFA]">
        <motion.div
          initial={reduceMotion ? false : { opacity: 0, y: 12 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.3 }}
          className="dp-card w-full max-w-md space-y-6 p-8"
        >
          <div className="space-y-2 text-center">
            <div className="inline-flex items-center justify-center">
              <GaTechLogo size={30} showAccentDot showProBadge className="text-lg text-[#FAFAFA]" />
            </div>
            <h1 className="text-2xl font-semibold tracking-[-0.02em] text-[#FAFAFA]">Acesso ao Painel</h1>
            <p className="text-xs text-[#A1A1AA]">
              {modoDemoKey
                ? 'Modo demonstração — entre com uma chave de acesso.'
                : 'Entre com seu e-mail e senha corporativos.'}
            </p>
          </div>

          {avisoSessao && <div className="dp-badge-warn rounded-xl px-4 py-2.5 text-xs">{avisoSessao}</div>}
          {erroLogin && <div className="dp-badge-err rounded-xl px-4 py-2.5 text-xs">{erroLogin}</div>}

          {!modoDemoKey ? (
            <form onSubmit={fazerLogin} className="space-y-4">
              <label className="block text-xs font-medium text-[#A1A1AA]">
                E-mail
                <input
                  type="email"
                  autoComplete="email"
                  value={emailLogin}
                  onChange={(e) => setEmailLogin(e.target.value)}
                  placeholder="nome@sualoja.com.br"
                  className="dp-input mt-1.5 w-full px-4 py-2.5 text-sm"
                />
              </label>

              <label className="block text-xs font-medium text-[#A1A1AA]">
                Senha
                <input
                  type="password"
                  autoComplete="current-password"
                  value={senhaLogin}
                  onChange={(e) => setSenhaLogin(e.target.value)}
                  placeholder="Sua senha"
                  className="dp-input mt-1.5 w-full px-4 py-2.5 text-sm"
                />
              </label>

              <button type="submit" disabled={entrando} className="dp-btn-primary w-full py-2.5 text-sm">
                {entrando ? 'Entrando...' : 'Entrar'}
              </button>
            </form>
          ) : (
            <form onSubmit={entrarComAPIKey} className="space-y-4">
              <label className="block text-xs font-medium text-[#A1A1AA]">
                Chave de Acesso (API Key)
                <input
                  type="password"
                  value={chaveManual}
                  onChange={(e) => setChaveManual(e.target.value)}
                  placeholder="Cole a chave de acesso"
                  className="dp-input mt-1.5 w-full px-4 py-2.5 text-sm"
                />
              </label>

              <button type="submit" disabled={entrando} className="dp-btn-primary w-full py-2.5 text-sm">
                {entrando ? 'Validando...' : 'Entrar com Chave'}
              </button>
            </form>
          )}

          {DEMO_MODE && (
            <div className="border-t border-[#1F1F24] pt-4 text-center">
              <button
                type="button"
                onClick={() => {
                  setErroLogin('')
                  setModoDemoKey((v) => !v)
                }}
                className="text-xs font-medium text-[#9896FF] hover:underline"
              >
                {modoDemoKey ? 'Voltar para login com E-mail e Senha' : 'Acesso avançado via API Key (Modo Demo)'}
              </button>
            </div>
          )}
        </motion.div>
      </div>
    )
  }

  const nomeExibicao = identidade.nome || identidade.email || `Conta ${identidade.tenant_id}`
  const cargoExibicao = NOMES_CARGO[identidade.role] ?? identidade.role
  const iniciais = iniciaisNome(nomeExibicao)

  const renderSidebarConteudo = (fecharDrawer?: () => void) => (
    <div className="flex h-full flex-col justify-between px-3.5 py-5">
      <div className="space-y-7">
        <div className="flex items-center justify-between px-2">
          <GaTechLogo size={24} showAccentDot showProBadge className="text-base text-[#FAFAFA]" />
          {fecharDrawer && (
            <button
              type="button"
              onClick={fecharDrawer}
              className="rounded-lg p-1 text-[#A1A1AA] hover:bg-[#1B1B20] hover:text-white"
            >
              <X className="h-4 w-4" strokeWidth={1.6} />
            </button>
          )}
        </div>

        <nav className="space-y-6">
          {gruposMenu.map((grupo) => (
            <div key={grupo.nome} className="space-y-1">
              <p className="px-2.5 pb-1 text-[11px] font-medium uppercase tracking-[0.06em] text-[#71717A]">
                {grupo.nome}
              </p>
              {grupo.itens.map((item) => {
                const Icone = item.icone
                const ativo = secao === item.id
                return (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => {
                      setSecao(item.id)
                      fecharDrawer?.()
                    }}
                    className={`flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm font-medium transition ${
                      ativo
                        ? 'bg-[#1B1B20] text-[#FAFAFA]'
                        : 'text-[#A1A1AA] hover:bg-[#1B1B20]/60 hover:text-[#FAFAFA]'
                    }`}
                  >
                    <Icone className={`h-4 w-4 ${ativo ? 'text-[#9896FF]' : 'text-[#71717A]'}`} strokeWidth={1.6} />
                    <span>{item.label}</span>
                  </button>
                )
              })}
            </div>
          ))}
        </nav>
      </div>

      <div className="space-y-3 border-t border-[#1E1E22] pt-4">
        <div className="flex items-center gap-2.5 px-1.5">
          <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-[#26262C] bg-[#1A1A1F] text-xs font-semibold text-[#FAFAFA]">
            {iniciais}
          </div>
          <div className="min-w-0">
            <p className="truncate text-xs font-medium text-[#FAFAFA]" title={nomeExibicao}>
              {nomeExibicao}
            </p>
            <p className="truncate text-[11px] text-[#71717A]">
              {cargoExibicao} &middot; {identidade.tenant_id}
            </p>
          </div>
        </div>

        <div className="grid grid-cols-2 gap-1.5">
          {identidade.id !== undefined ? (
            <button
              type="button"
              onClick={() => {
                setErroSenha('')
                setSucessoSenha('')
                setModalSenha(true)
                fecharDrawer?.()
              }}
              className="dp-btn-ghost inline-flex items-center justify-center gap-1 py-1.5 text-[11px]"
            >
              <KeyRound className="h-3 w-3" strokeWidth={1.6} />
              Senha
            </button>
          ) : DEMO_MODE ? (
            <button
              type="button"
              onClick={() => {
                setDraftTenantKey(tenantKey)
                setDraftWebhookSecret(webhookSecret)
                setModalConexao(true)
                fecharDrawer?.()
              }}
              className="dp-btn-ghost inline-flex items-center justify-center gap-1 py-1.5 text-[11px]"
            >
              <KeyRound className="h-3 w-3" strokeWidth={1.6} />
              Chaves
            </button>
          ) : (
            <span />
          )}
          <button
            type="button"
            onClick={() => sair()}
            className="dp-btn-danger inline-flex items-center justify-center gap-1 py-1.5 text-[11px]"
          >
            <LogOut className="h-3 w-3" strokeWidth={1.6} />
            Sair
          </button>
        </div>
      </div>
    </div>
  )

  return (
    <div className="dp-canvas-glow flex min-h-screen bg-[#0A0A0C] text-[#FAFAFA]">
      {/* Sidebar Desktop 232px */}
      <aside className="no-print hidden w-[232px] shrink-0 border-r border-[#1E1E22] bg-[#0D0D0F] lg:block">
        {renderSidebarConteudo()}
      </aside>

      {/* Drawer Mobile */}
      <AnimatePresence>
        {drawerAberto && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            className="no-print fixed inset-0 z-50 flex bg-black/70 lg:hidden"
            onClick={() => setDrawerAberto(false)}
          >
            <motion.aside
              initial={reduceMotion ? false : { x: -240 }}
              animate={{ x: 0 }}
              exit={reduceMotion ? undefined : { x: -240 }}
              transition={{ duration: 0.2 }}
              onClick={(e) => e.stopPropagation()}
              className="w-[232px] border-r border-[#1E1E22] bg-[#0D0D0F]"
            >
              {renderSidebarConteudo(() => setDrawerAberto(false))}
            </motion.aside>
          </motion.div>
        )}
      </AnimatePresence>

      <div className="flex min-w-0 flex-1 flex-col">
        {/* Topbar 64px */}
        <header className="no-print sticky top-0 z-30 flex h-16 items-center justify-between gap-4 border-b border-[#1E1E22] bg-[#0A0A0C]/90 px-5 backdrop-blur">
          <div className="flex flex-1 items-center gap-3">
            <button
              type="button"
              onClick={() => setDrawerAberto(true)}
              aria-label="Abrir menu"
              className="rounded-lg border border-[#222228] bg-[#131316] p-2 text-[#A1A1AA] hover:text-white lg:hidden"
            >
              <Menu className="h-4 w-4" strokeWidth={1.6} />
            </button>

            <div className="relative w-full max-w-md">
              <Search
                className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[#71717A]"
                strokeWidth={1.6}
              />
              <input
                ref={buscaInputRef}
                value={buscaGlobal}
                onChange={(e) => setBuscaGlobal(e.target.value)}
                placeholder="Buscar pedidos, termos ou membros..."
                className="w-full rounded-full border border-[#222228] bg-[#131316] py-1.5 pl-10 pr-10 text-xs text-[#FAFAFA] placeholder-[#71717A] outline-none transition focus:border-[#9896FF]"
              />
              <kbd className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 rounded border border-[#26262C] bg-[#1A1A1F] px-1.5 py-0.5 font-mono text-[10px] text-[#71717A]">
                /
              </kbd>
            </div>
          </div>

          <div className="flex items-center gap-2.5">
            {podeAcaoPedidos && (
              <div className="relative">
                <button
                  type="button"
                  onClick={() => setMenuAcaoRapida((v) => !v)}
                  aria-label="Ações rápidas"
                  className="flex h-9 w-9 items-center justify-center rounded-full border border-[#26262C] bg-[#1A1A1F] text-[#FAFAFA] transition hover:border-[#9896FF]"
                >
                  <Plus className="h-4 w-4" strokeWidth={1.8} />
                </button>
                {menuAcaoRapida && (
                  <div className="absolute right-0 mt-2 w-48 rounded-xl border border-[#26262C] bg-[#131316] p-1.5">
                    <button
                      type="button"
                      onClick={() => dispararAcaoRapida('novo')}
                      className="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left text-xs text-[#FAFAFA] hover:bg-[#1A1A1F]"
                    >
                      <ShoppingBag className="h-3.5 w-3.5 text-[#9896FF]" strokeWidth={1.6} />
                      Novo Pedido
                    </button>
                    <button
                      type="button"
                      onClick={() => dispararAcaoRapida('csv')}
                      className="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left text-xs text-[#FAFAFA] hover:bg-[#1A1A1F]"
                    >
                      <FileSpreadsheet className="h-3.5 w-3.5 text-[#34D399]" strokeWidth={1.6} />
                      Importar CSV
                    </button>
                  </div>
                )}
              </div>
            )}

            <div className="inline-flex items-center gap-2 rounded-full border border-[#222228] bg-[#131316] py-1 pl-1.5 pr-3 text-xs">
              <span className="flex h-6 w-6 items-center justify-center rounded-full bg-[#1A1A1F] text-[10px] font-semibold text-[#FAFAFA]">
                {iniciais}
              </span>
              <span className="hidden max-w-[120px] truncate font-medium text-[#FAFAFA] sm:inline">
                {nomeExibicao}
              </span>
              <span
                className={`h-2 w-2 rounded-full ${
                  apiOnline === true ? 'bg-[#34D399]' : apiOnline === false ? 'bg-[#F87171]' : 'bg-[#71717A]'
                }`}
                title={apiOnline === true ? 'Online' : apiOnline === false ? 'Offline' : 'Verificando'}
              />
            </div>
          </div>
        </header>

        {/* Banner discreto de reconexão / cold start */}
        {reconectando && (
          <div className="no-print border-b border-[#FBBF24]/25 bg-[#FBBF24]/10 px-5 py-2.5">
            <div className="mx-auto flex max-w-[1240px] flex-wrap items-center justify-between gap-3 text-xs text-[#FDE68A]">
              <div className="flex items-center gap-2">
                <WifiOff className="h-3.5 w-3.5 shrink-0 text-[#FBBF24]" strokeWidth={1.7} />
                <span>Reconectando ao servidor — seus dados estão seguros. Tentando novamente...</span>
              </div>
              <button
                type="button"
                disabled={tentandoAgora}
                onClick={() => void tentarReconectarAgora()}
                className="inline-flex items-center gap-1.5 rounded-full border border-[#FBBF24]/40 bg-[#0A0A0C]/60 px-3 py-1 text-[11px] font-medium text-[#FAFAFA] transition hover:border-[#FBBF24] disabled:opacity-50"
              >
                <RefreshCw className={`h-3 w-3 ${tentandoAgora ? 'animate-spin' : ''}`} strokeWidth={1.7} />
                {tentandoAgora ? 'Verificando...' : 'Tentar agora'}
              </button>
            </div>
          </div>
        )}

        <main className="mx-auto w-full max-w-[1240px] flex-1 px-5 py-7">
          {secao === 'visao_geral' && (
            <RelatorioExecutivoTab apiKey={token.trim()} buscaRapida={buscaGlobal} />
          )}
          {secao === 'pedidos' && (
            <PedidosTab
              apiKey={token.trim()}
              webhookSecret={webhookSecret}
              buscaGlobal={buscaGlobal}
              acaoExterna={acaoPedidoTrigger}
            />
          )}
          {secao === 'ia' && <ChatIATab apiKey={token.trim()} />}
          {secao === 'integracoes' && (
            <IntegracoesTab
              apiKey={token.trim()}
              tenantKey={tenantKey.trim()}
              webhookSecret={webhookSecret}
              tenantIdPadrao={identidade.tenant_id}
              demoMode={DEMO_MODE}
            />
          )}
          {secao === 'equipe' && (
            <EquipeTab apiKey={token.trim()} usuarioAtualId={identidade.id} buscaRapida={buscaGlobal} />
          )}
          {secao === 'leads' && identidade.is_leads_owner && (
            <LeadsTab apiKey={token.trim()} buscaRapida={buscaGlobal} />
          )}
          {secao === 'marketing' && <MarketingTab apiKey={token.trim()} buscaRapida={buscaGlobal} />}
        </main>
      </div>

      {/* Modal Alterar Senha */}
      {modalSenha && (
        <div
          className="no-print fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4"
          onClick={() => setModalSenha(false)}
        >
          <form
            onSubmit={salvarNovaSenha}
            onClick={(e) => e.stopPropagation()}
            className="dp-card w-full max-w-md space-y-5 p-6"
          >
            <div className="flex items-start justify-between gap-4">
              <div>
                <p className="text-[11px] font-medium uppercase tracking-wider text-[#9896FF]">Segurança da Conta</p>
                <h2 className="mt-0.5 text-xl font-semibold text-[#FAFAFA]">Alterar Senha</h2>
              </div>
              <button type="button" onClick={() => setModalSenha(false)} className="dp-btn-ghost px-3 py-1 text-xs">
                Fechar
              </button>
            </div>

            {erroSenha && <div className="dp-badge-err rounded-xl px-4 py-2.5 text-xs">{erroSenha}</div>}
            {sucessoSenha && <div className="dp-badge-ok rounded-xl px-4 py-2.5 text-xs">{sucessoSenha}</div>}

            <div className="space-y-3.5">
              <label className="block text-xs text-[#A1A1AA]">
                Senha atual
                <input
                  type="password"
                  value={senhaAtual}
                  onChange={(e) => setSenhaAtual(e.target.value)}
                  className="dp-input mt-1.5 w-full px-4 py-2 text-sm"
                />
              </label>
              <label className="block text-xs text-[#A1A1AA]">
                Nova senha (mínimo 8 caracteres)
                <input
                  type="password"
                  value={novaSenha}
                  onChange={(e) => setNovaSenha(e.target.value)}
                  className="dp-input mt-1.5 w-full px-4 py-2 text-sm"
                />
              </label>
            </div>

            <div className="flex justify-end gap-2.5 border-t border-[#1F1F24] pt-4">
              <button type="button" onClick={() => setModalSenha(false)} className="dp-btn-ghost px-4 py-2 text-xs">
                Cancelar
              </button>
              <button type="submit" disabled={salvandoSenha} className="dp-btn-primary px-5 py-2 text-xs">
                {salvandoSenha ? 'Salvando...' : 'Atualizar Senha'}
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Modal Chaves Extras (Modo Demo) */}
      {modalConexao && (
        <div
          className="no-print fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4"
          onClick={() => setModalConexao(false)}
        >
          <form
            onSubmit={salvarCredenciaisExtras}
            onClick={(e) => e.stopPropagation()}
            className="dp-card w-full max-w-md space-y-5 p-6"
          >
            <div className="flex items-start justify-between gap-4">
              <div>
                <p className="text-[11px] font-medium uppercase tracking-wider text-[#9896FF]">Modo Demonstração</p>
                <h2 className="mt-0.5 text-xl font-semibold text-[#FAFAFA]">Chaves de Simulação</h2>
                <p className="mt-1 text-xs text-[#A1A1AA]">
                  Opcional para simuladores manuais ({API_URL.replace(/^https?:\/\//, '')}).
                </p>
              </div>
              <button type="button" onClick={() => setModalConexao(false)} className="dp-btn-ghost px-3 py-1 text-xs">
                Fechar
              </button>
            </div>

            <div className="space-y-3.5">
              <label className="block text-xs text-[#A1A1AA]">
                Chave Pública da Loja (SDK)
                <input
                  type="password"
                  value={draftTenantKey}
                  onChange={(e) => setDraftTenantKey(e.target.value)}
                  placeholder="Carregada automaticamente na aba Integrações"
                  className="dp-input mt-1.5 w-full px-4 py-2 text-sm"
                />
              </label>
              <label className="block text-xs text-[#A1A1AA]">
                Segredo de Assinatura (HMAC)
                <input
                  type="password"
                  value={draftWebhookSecret}
                  onChange={(e) => setDraftWebhookSecret(e.target.value)}
                  placeholder="Segredo HMAC"
                  className="dp-input mt-1.5 w-full px-4 py-2 text-sm"
                />
              </label>
            </div>

            <div className="flex justify-end gap-2.5 border-t border-[#1F1F24] pt-4">
              <button type="button" onClick={() => setModalConexao(false)} className="dp-btn-ghost px-4 py-2 text-xs">
                Cancelar
              </button>
              <button type="submit" className="dp-btn-primary px-5 py-2 text-xs">
                Salvar
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  )
}
