import { useCallback, useEffect, useState } from 'react'
import {
  AlertTriangle,
  Check,
  Code2,
  Copy,
  ExternalLink,
  FlaskConical,
  Link2,
  MessageSquare,
  Package,
  RefreshCw,
  Send,
  Sparkles,
  Store,
} from 'lucide-react'
import {
  API_URL,
  ApiError,
  MarketplacePergunta,
  MarketplaceStatusItem,
  aprovarPerguntaMarketplace,
  formatarCentavos,
  listarPerguntasMarketplace,
  listarStatusMarketplaces,
  obterChavesIntegracao,
  obterURLOAuthMarketplace,
  sincronizarMarketplace,
} from '../api'
import { CanalEmblema } from './CanalEmblema'
import { RegrasECopilotoPanel } from './RegrasECopilotoPanel'
import { SimuladorBuscaTab } from './SimuladorBuscaTab'
import { SimuladorWebhookTab } from './SimuladorWebhookTab'

interface Props {
  apiKey: string
  tenantKey: string
  webhookSecret: string
  tenantIdPadrao: string
  demoMode: boolean
  onAbrirConexao?: () => void
}

type SubAba = 'canais' | 'copiloto' | 'sdk' | 'laboratorio'

function parseProdutoResumo(raw?: string): { titulo?: string; preco_centavos?: number; estoque?: number } | null {
  if (!raw) return null
  try {
    return JSON.parse(raw) as { titulo?: string; preco_centavos?: number; estoque?: number }
  } catch {
    return null
  }
}

const CATALOGO_MARKETPLACES: { id: 'mercado_livre' | 'shopee'; nome: string; descricao: string }[] = [
  {
    id: 'mercado_livre',
    nome: 'Mercado Livre',
    descricao: 'Importação automática de pedidos e sugestões de resposta para perguntas de anúncios.',
  },
  {
    id: 'shopee',
    nome: 'Shopee',
    descricao: 'Sincronização automática de pedidos confirmados e atualizações de status da sua loja.',
  },
]

export function IntegracoesTab({ apiKey, tenantKey, webhookSecret, tenantIdPadrao, demoMode, onAbrirConexao }: Props) {
  const [subAba, setSubAba] = useState<SubAba>('canais')
  const [copiado, setCopiado] = useState('')

  const [statusList, setStatusList] = useState<MarketplaceStatusItem[]>([])
  const [perguntas, setPerguntas] = useState<MarketplacePergunta[]>([])
  const [rascunhos, setRascunhos] = useState<Record<number, string>>({})
  const [tenantKeyAuto, setTenantKeyAuto] = useState('')
  const [webhookMascarado, setWebhookMascarado] = useState('')
  const [carregando, setCarregando] = useState(false)
  const [sincronizando, setSincronizando] = useState('')
  const [aprovandoId, setAprovandoId] = useState<number | null>(null)
  const [aviso, setAviso] = useState('')
  const [erro, setErro] = useState('')

  const carregarMarketplaces = useCallback(async () => {
    if (!apiKey) {
      setStatusList([])
      setPerguntas([])
      return
    }
    setCarregando(true)
    setErro('')
    try {
      const [st, pergs] = await Promise.all([
        listarStatusMarketplaces(apiKey),
        listarPerguntasMarketplace(apiKey),
      ])
      setStatusList(st)
      setPerguntas(pergs)
      try {
        const chaves = await obterChavesIntegracao(apiKey)
        if (chaves.tenant_public_key) setTenantKeyAuto(chaves.tenant_public_key)
        if (chaves.webhook_secret_mascarado) setWebhookMascarado(chaves.webhook_secret_mascarado)
      } catch {
        // perfis não-admin não acessam /integracoes/chaves
      }
      setRascunhos((prev) => {
        const next = { ...prev }
        for (const p of pergs) {
          if (next[p.id] === undefined) {
            next[p.id] = p.resposta_final || p.sugestao_ia || ''
          }
        }
        return next
      })
    } catch (e) {
      if (e instanceof ApiError && e.status === 403) {
        setErro('Seu perfil atual não possui permissão para gerenciar integrações de marketplaces.')
      } else {
        setErro(e instanceof ApiError ? e.message : 'Não foi possível carregar o status das integrações.')
      }
    } finally {
      setCarregando(false)
    }
  }, [apiKey])

  useEffect(() => {
    void carregarMarketplaces()
  }, [carregarMarketplaces])

  const conectarConta = async (provedor: string) => {
    if (!apiKey) {
      onAbrirConexao?.()
      return
    }
    setErro('')
    setAviso('')
    try {
      const { url } = await obterURLOAuthMarketplace(apiKey, provedor)
      window.open(url, '_blank', 'noopener,noreferrer')
      setAviso('Autorização iniciada em nova aba. Após concluir, clique em Atualizar.')
    } catch (e) {
      setErro(e instanceof ApiError ? e.message : 'Não foi possível iniciar a conexão com o marketplace.')
    }
  }

  const sincronizar = async (provedor: string) => {
    if (!apiKey) return
    setErro('')
    setAviso('')
    setSincronizando(provedor)
    try {
      const res = await sincronizarMarketplace(apiKey, provedor)
      setAviso(
        `Sincronização concluída: ${res.importados} novo(s), ${res.atualizados} atualizado(s), ${res.duplicados} já existente(s).`,
      )
    } catch (e) {
      setErro(e instanceof ApiError ? e.message : 'Falha ao sincronizar pedidos.')
    } finally {
      setSincronizando('')
    }
  }

  const aprovarPergunta = async (id: number) => {
    const texto = (rascunhos[id] ?? '').trim()
    if (!texto) {
      setErro('Escreva ou revise a resposta antes de aprovar.')
      return
    }
    setErro('')
    setAviso('')
    setAprovandoId(id)
    try {
      const atualizada = await aprovarPerguntaMarketplace(apiKey, id, texto)
      setPerguntas((prev) => prev.map((p) => (p.id === id ? atualizada : p)))
      setAviso('Resposta publicada no Mercado Livre com sucesso.')
    } catch (e) {
      setErro(e instanceof ApiError ? e.message : 'Não foi possível publicar a resposta.')
    } finally {
      setAprovandoId(null)
    }
  }

  const chaveSnippet = tenantKeyAuto.trim() || tenantKey.trim() || 'SUA_CHAVE_PUBLICA'
  const snippetScript = `<script\n  src="${API_URL}/sdk/loja-tracker.js"\n  data-tenant-key="${chaveSnippet}"\n  defer>\n</script>`
  const exemploBusca = `window.LojaSDK.trackBusca("tenis corrida", 12)`
  const exemploPedido = `window.LojaSDK.trackPedido({ external_id: "PED-1042", cliente: "Maria", produto: "Tênis", quantidade: 1, valor_centavos: 29990 })`

  const copiarTexto = async (id: string, texto: string) => {
    try {
      await navigator.clipboard.writeText(texto)
      setCopiado(id)
      setTimeout(() => setCopiado(''), 2000)
    } catch {
      // ignora se clipboard não estiver disponível
    }
  }

  const statusPorProvedor = (id: string) => statusList.find((s) => s.provedor === id)
  const conectadosCount = statusList.filter((s) => s.conectado).length
  const pendentesCount = perguntas.filter((p) => p.status !== 'respondida').length

  return (
    <div className="space-y-6">
      {/* Header com KPIs inline */}
      <div className="flex flex-wrap items-end justify-between gap-6">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight text-[#FAFAFA]">Integrações</h1>
          <p className="mt-1 text-sm text-[#A1A1AA]">
            Conecte Mercado Livre, Shopee e o script da sua loja própria para consolidar vendas e buscas.
          </p>
        </div>

        {apiKey && (
          <div className="flex flex-wrap items-center gap-6">
            <div>
              <p className="text-[11px] font-medium uppercase tracking-wider text-[#71717A]">Canais ativos</p>
              <p className="mt-0.5 text-xl font-semibold text-[#FAFAFA] tabular-nums">
                {conectadosCount}/{CATALOGO_MARKETPLACES.length}
              </p>
            </div>
            <div className="h-8 w-px bg-[#1F1F24]" />
            <div>
              <p className="text-[11px] font-medium uppercase tracking-wider text-[#71717A]">Perguntas pendentes</p>
              <p className="mt-0.5 text-xl font-semibold text-[#FAFAFA] tabular-nums">{pendentesCount}</p>
            </div>
          </div>
        )}
      </div>

      {/* Segmented Control */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex items-center gap-1 rounded-xl border border-[#1F1F24] bg-[#131316] p-1">
          <button
            type="button"
            onClick={() => setSubAba('canais')}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-medium transition ${
              subAba === 'canais' ? 'bg-[#27272C] text-[#FAFAFA]' : 'text-[#A1A1AA] hover:text-[#FAFAFA]'
            }`}
          >
            <Store className="h-3.5 w-3.5" strokeWidth={1.6} />
            Marketplaces &amp; Perguntas
          </button>
          <button
            type="button"
            onClick={() => setSubAba('copiloto')}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-medium transition ${
              subAba === 'copiloto' ? 'bg-[#27272C] text-[#FAFAFA]' : 'text-[#A1A1AA] hover:text-[#FAFAFA]'
            }`}
          >
            <Sparkles className="h-3.5 w-3.5" strokeWidth={1.6} />
            Regras da IA &amp; Copiloto
          </button>
          <button
            type="button"
            onClick={() => setSubAba('sdk')}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-medium transition ${
              subAba === 'sdk' ? 'bg-[#27272C] text-[#FAFAFA]' : 'text-[#A1A1AA] hover:text-[#FAFAFA]'
            }`}
          >
            <Code2 className="h-3.5 w-3.5" strokeWidth={1.6} />
            Instalação no Site (SDK)
          </button>
          {demoMode && (
            <button
              type="button"
              onClick={() => setSubAba('laboratorio')}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-medium transition ${
                subAba === 'laboratorio' ? 'bg-[#27272C] text-[#FAFAFA]' : 'text-[#A1A1AA] hover:text-[#FAFAFA]'
              }`}
            >
              <FlaskConical className="h-3.5 w-3.5" strokeWidth={1.6} />
              Laboratório de Testes
            </button>
          )}
        </div>

        {subAba === 'canais' && apiKey && (
          <button
            type="button"
            onClick={() => void carregarMarketplaces()}
            disabled={carregando}
            className="dp-btn-ghost inline-flex items-center gap-1.5 px-3.5 py-1.5 text-xs"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${carregando ? 'animate-spin' : ''}`} strokeWidth={1.6} />
            {carregando ? 'Atualizando...' : 'Atualizar'}
          </button>
        )}
      </div>

      {subAba === 'canais' && (
        <div className="space-y-6">
          {!apiKey ? (
            <div className="dp-card flex flex-col items-center justify-center gap-4 px-6 py-14 text-center">
              <div className="flex h-11 w-11 items-center justify-center rounded-xl border border-[#27272C] bg-[#1A1A1F] text-[#9896FF]">
                <Link2 className="h-5 w-5" strokeWidth={1.6} />
              </div>
              <h2 className="text-xl font-semibold tracking-tight text-[#FAFAFA]">
                Conecte sua loja para vincular marketplaces
              </h2>
              <p className="max-w-md text-sm text-[#A1A1AA]">
                Informe sua chave de acesso para conectar contas do Mercado Livre e Shopee e responder perguntas de
                anúncios.
              </p>
              {onAbrirConexao && (
                <button type="button" onClick={onAbrirConexao} className="dp-btn-primary mt-1 px-5 py-2 text-sm">
                  Configurar Conexão
                </button>
              )}
            </div>
          ) : (
            <>
              {erro && <div className="dp-badge-err rounded-xl px-4 py-3 text-sm">{erro}</div>}
              {aviso && <div className="dp-badge-ok rounded-xl px-4 py-3 text-sm">{aviso}</div>}

              <div className="grid gap-4 md:grid-cols-2">
                {CATALOGO_MARKETPLACES.map((mp) => {
                  const st = statusPorProvedor(mp.id)
                  const conectado = Boolean(st?.conectado)
                  return (
                    <section key={mp.id} className="dp-card flex flex-col justify-between gap-5 p-5">
                      <div className="space-y-3">
                        <div className="flex items-center justify-between gap-2">
                          <div className="flex items-center gap-3">
                            <CanalEmblema canal={mp.id} />
                            <div>
                              <h3 className="text-base font-semibold text-[#FAFAFA]">{mp.nome}</h3>
                              {conectado && st?.seller_id ? (
                                <p className="font-mono text-xs text-[#9896FF] tabular-nums">
                                  Conta #{st.seller_id}
                                </p>
                              ) : (
                                <p className="text-xs text-[#71717A]">Integração oficial via OAuth</p>
                              )}
                            </div>
                          </div>
                          <span
                            className={`inline-flex items-center gap-1.5 px-2.5 py-0.5 text-xs font-medium ${
                              conectado ? 'dp-badge-ok' : 'dp-badge-neutral'
                            }`}
                          >
                            <span
                              className={`h-1.5 w-1.5 rounded-full ${conectado ? 'bg-[#34D399]' : 'bg-[#71717A]'}`}
                            />
                            {conectado ? 'Conectado' : 'Não conectado'}
                          </span>
                        </div>
                        <p className="text-xs leading-relaxed text-[#A1A1AA]">{mp.descricao}</p>
                      </div>

                      <div className="flex flex-wrap items-center gap-2.5 border-t border-[#1F1F24] pt-4">
                        <button
                          type="button"
                          onClick={() => void conectarConta(mp.id)}
                          className={`inline-flex items-center gap-1.5 px-4 py-1.5 text-xs ${
                            conectado ? 'dp-btn-ghost' : 'dp-btn-primary'
                          }`}
                        >
                          <ExternalLink className="h-3.5 w-3.5" strokeWidth={1.6} />
                          {conectado ? 'Reconectar Conta' : 'Conectar Conta'}
                        </button>
                        <button
                          type="button"
                          disabled={!conectado || sincronizando === mp.id}
                          onClick={() => void sincronizar(mp.id)}
                          className="dp-btn-ghost inline-flex items-center gap-1.5 px-4 py-1.5 text-xs"
                        >
                          <RefreshCw
                            className={`h-3.5 w-3.5 ${sincronizando === mp.id ? 'animate-spin' : ''}`}
                            strokeWidth={1.6}
                          />
                          {sincronizando === mp.id ? 'Sincronizando...' : 'Sincronizar Pedidos'}
                        </button>
                      </div>
                    </section>
                  )
                })}
              </div>

              <section className="dp-card space-y-4 p-6">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div>
                    <div className="flex items-center gap-2">
                      <MessageSquare className="h-4 w-4 text-[#9896FF]" strokeWidth={1.6} />
                      <h2 className="text-base font-semibold text-[#FAFAFA]">
                        Perguntas de Anúncios (Mercado Livre)
                      </h2>
                    </div>
                    <p className="mt-1 text-xs text-[#A1A1AA]">
                      Revise ou edite a sugestão preparada com base nas políticas da sua loja e publique com um clique.
                    </p>
                  </div>
                </div>

                {perguntas.length === 0 ? (
                  <p className="py-6 text-sm text-[#71717A]">
                    Nenhuma pergunta recebida até o momento. Assim que um comprador perguntar em um anúncio, ela
                    aparecerá aqui.
                  </p>
                ) : (
                  <div className="space-y-4">
                    {perguntas.map((p) => {
                      const respondida = p.status === 'respondida'
                      const prod = parseProdutoResumo(p.produto_resumo)
                      return (
                        <div key={p.id} className="dp-panel space-y-3 p-4">
                          <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="font-mono text-[#A1A1AA] tabular-nums">
                                Anúncio {p.item_id || p.external_question_id}
                              </span>
                              {prod?.titulo && (
                                <span className="inline-flex items-center gap-1.5 rounded-full border border-[#27272C] bg-[#131316] px-2.5 py-0.5 text-[11px] text-[#FAFAFA]">
                                  <Package className="h-3 w-3 text-[#9896FF]" strokeWidth={1.6} />
                                  <span className="max-w-[220px] truncate">{prod.titulo}</span>
                                  {typeof prod.preco_centavos === 'number' && prod.preco_centavos > 0 && (
                                    <span className="font-mono text-[#34D399] tabular-nums">
                                      {formatarCentavos(prod.preco_centavos)}
                                    </span>
                                  )}
                                  {typeof prod.estoque === 'number' && (
                                    <span className="text-[#71717A] tabular-nums">Est.: {prod.estoque}</span>
                                  )}
                                </span>
                              )}
                            </div>

                            <div className="flex items-center gap-2">
                              {p.confianca && (
                                <span
                                  className={`px-2 py-0.5 text-[11px] font-medium ${
                                    p.confianca === 'alta'
                                      ? 'dp-badge-ok'
                                      : p.confianca === 'baixa'
                                        ? 'dp-badge-warn'
                                        : 'dp-badge-accent'
                                  }`}
                                >
                                  Confiança: {p.confianca}
                                </span>
                              )}
                              <span
                                className={`px-2.5 py-0.5 font-medium ${respondida ? 'dp-badge-ok' : 'dp-badge-warn'}`}
                              >
                                {respondida ? 'Respondida' : 'Aguardando aprovação'}
                              </span>
                            </div>
                          </div>

                          {p.compliance_ajustado && (
                            <div className="dp-badge-warn flex items-start gap-2 rounded-xl px-3 py-2 text-xs">
                              <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" strokeWidth={1.7} />
                              <span>
                                <strong>Compliance ajustado:</strong>{' '}
                                {p.compliance_motivos || 'conteúdo externo removido'}. Revise antes de aprovar.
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
                            className="dp-input w-full p-3 text-sm disabled:opacity-60"
                          />

                          {!respondida && (
                            <div className="flex justify-end">
                              <button
                                type="button"
                                disabled={aprovandoId === p.id}
                                onClick={() => void aprovarPergunta(p.id)}
                                className="dp-btn-primary inline-flex items-center gap-1.5 px-4 py-1.5 text-xs"
                              >
                                <Send className="h-3.5 w-3.5" strokeWidth={1.6} />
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
            </>
          )}
        </div>
      )}

      {subAba === 'copiloto' && apiKey && <RegrasECopilotoPanel apiKey={apiKey} />}

      {subAba === 'sdk' && (
        <section className="dp-card space-y-5 p-6">
          <div>
            <h2 className="text-base font-semibold text-[#FAFAFA]">Instalação no Site (SDK)</h2>
            <p className="mt-1 text-xs leading-relaxed text-[#A1A1AA]">
              Cole o trecho abaixo no cabeçalho (<code className="text-[#FAFAFA]">&lt;head&gt;</code>) da sua loja para
              registrar buscas de visitantes e pedidos automaticamente.
              {webhookMascarado && (
                <span className="ml-2 font-mono text-[#9896FF]">Segredo de integração ativo ({webhookMascarado})</span>
              )}
            </p>
          </div>

          <div className="space-y-2">
            <div className="flex items-center justify-between text-xs text-[#A1A1AA]">
              <span>Código de instalação</span>
              <button
                type="button"
                onClick={() => void copiarTexto('script', snippetScript)}
                className="dp-btn-primary inline-flex items-center gap-1.5 px-3.5 py-1 text-xs"
              >
                {copiado === 'script' ? (
                  <>
                    <Check className="h-3.5 w-3.5" strokeWidth={1.8} />
                    Copiado
                  </>
                ) : (
                  <>
                    <Copy className="h-3.5 w-3.5" strokeWidth={1.6} />
                    Copiar código
                  </>
                )}
              </button>
            </div>
            <pre className="dp-panel overflow-x-auto p-4 font-mono text-xs text-[#E4E4E7]">{snippetScript}</pre>
          </div>

          <div className="grid gap-4 md:grid-cols-2">
            <div className="space-y-2">
              <div className="flex items-center justify-between text-xs text-[#A1A1AA]">
                <span>Registrar busca no catálogo</span>
                <button
                  type="button"
                  onClick={() => void copiarTexto('busca', exemploBusca)}
                  className="dp-btn-ghost inline-flex items-center gap-1 px-3 py-0.5 text-xs"
                >
                  {copiado === 'busca' ? (
                    <Check className="h-3 w-3 text-[#34D399]" strokeWidth={1.8} />
                  ) : (
                    <Copy className="h-3 w-3" strokeWidth={1.6} />
                  )}
                  {copiado === 'busca' ? 'Copiado' : 'Copiar'}
                </button>
              </div>
              <pre className="dp-panel overflow-x-auto p-3.5 font-mono text-xs text-[#E4E4E7]">{exemploBusca}</pre>
            </div>

            <div className="space-y-2">
              <div className="flex items-center justify-between text-xs text-[#A1A1AA]">
                <span>Registrar pedido (página de confirmação)</span>
                <button
                  type="button"
                  onClick={() => void copiarTexto('pedido', exemploPedido)}
                  className="dp-btn-ghost inline-flex items-center gap-1 px-3 py-0.5 text-xs"
                >
                  {copiado === 'pedido' ? (
                    <Check className="h-3 w-3 text-[#34D399]" strokeWidth={1.8} />
                  ) : (
                    <Copy className="h-3 w-3" strokeWidth={1.6} />
                  )}
                  {copiado === 'pedido' ? 'Copiado' : 'Copiar'}
                </button>
              </div>
              <pre className="dp-panel overflow-x-auto p-3.5 font-mono text-xs text-[#E4E4E7]">{exemploPedido}</pre>
            </div>
          </div>
        </section>
      )}

      {demoMode && subAba === 'laboratorio' && (
        <div className="space-y-6">
          <SimuladorBuscaTab tenantKey={tenantKey} ocultarCardSDK />
          <SimuladorWebhookTab webhookSecret={webhookSecret} tenantIdPadrao={tenantIdPadrao} />
        </div>
      )}
    </div>
  )
}
