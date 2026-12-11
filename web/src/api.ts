export const API_URL = (import.meta.env.VITE_API_URL as string | undefined)?.replace(/\/+$/, '') || 'http://localhost:8080'

type IndisponivelListener = () => void
const indisponivelListeners = new Set<IndisponivelListener>()

export function onApiIndisponivel(listener: IndisponivelListener): () => void {
  indisponivelListeners.add(listener)
  return () => {
    indisponivelListeners.delete(listener)
  }
}

function notificarApiIndisponivel() {
  indisponivelListeners.forEach((fn) => {
    try {
      fn()
    } catch {
      // ignora erro de listener
    }
  })
}

export async function verificarHealthReady(): Promise<boolean> {
  try {
    const resp = await fetch(`${API_URL}/health/ready`, { method: 'GET' })
    return resp.ok
  } catch {
    return false
  }
}

export interface AuthMe {
  id?: number
  tenant_id: string
  role: string
  nome?: string
  email?: string
  is_leads_owner?: boolean
}

export type LeadStatus = 'novo' | 'em_contato' | 'qualificado' | 'convertido' | 'descartado'

export interface Lead {
  id: number
  nome: string
  email: string
  whatsapp: string
  empresa: string
  canais: string
  mensagem: string
  status: LeadStatus | string
  origem: string
  consentimento_lgpd: boolean
  consentido_em: string
  criado_em: string
}

export interface ListarLeadsResponse {
  leads: Lead[]
  total: number
  page: number
  limit: number
  total_pages: number
}

export interface UsuarioEquipe {
  id: number
  nome: string
  email: string
  role: 'admin' | 'financeiro' | 'marketing' | string
  ativo: boolean
  created_at?: string
}

export interface LoginResponse {
  token: string
  expires_in: number
  usuario: {
    id: number
    nome: string
    email: string
    role: string
    tenant_id: string
  }
}

export interface IntegracoesChavesResponse {
  tenant_id: string
  tenant_public_key: string
  webhook_secret_mascarado: string
  webhook_secret_configurado: boolean
}

export interface ItemPedido {
  nome: string
  preco: number
}

export interface Pedido {
  pedido_id: number
  external_id?: string
  cliente: string
  status: string
  canal?: string
  created_at?: string
  items: ItemPedido[]
}

export interface ImportarCSVErroItem {
  linha: number
  motivo: string
}

export interface ImportarCSVResponse {
  importados: number
  duplicados: number
  erros: ImportarCSVErroItem[]
}

export interface RelatorioVendasResumo {
  total_pedidos: number
  pedidos_pagos: number
  pedidos_pendentes: number
  pedidos_cancelados: number
  receita_confirmada_centavos: number
  receita_pendente_centavos: number
  ticket_medio_centavos: number
}

export interface RelatorioCanalResumo {
  canal: string
  total_pedidos: number
  receita_confirmada_centavos: number
  ticket_medio_centavos: number
}

export interface RelatorioBuscasResumo {
  total_buscas: number
  buscas_sem_resultado: number
  taxa_sem_resultado_pct: number
  top_termos: TendenciaResultado[]
  top_oportunidades: TendenciaResultado[]
}

export interface RelatorioSerieDiariaItem {
  data: string
  pedidos: number
  receita_centavos: number
  buscas: number
}

export interface RelatorioExecutivoResponse {
  periodo_dias: number
  vendas: RelatorioVendasResumo
  por_canal: RelatorioCanalResumo[]
  buscas: RelatorioBuscasResumo
  serie_diaria: RelatorioSerieDiariaItem[]
}

export interface FaturamentoResponse {
  total_pedidos: number
  total_faturado: number
}

export interface TendenciaResultado {
  termo: string
  total_buscas: number
  media_resultados: number
}

export interface TendenciasResponse {
  dias: number
  limite: number
  sem_resultado: boolean
  tendencias: TendenciaResultado[]
}

export interface MarketplaceStatusItem {
  provedor: 'mercado_livre' | 'shopee' | string
  conectado: boolean
  seller_id?: string
  expires_at?: string
}

export interface MarketplacePergunta {
  id: number
  provedor: string
  external_question_id: string
  item_id: string
  pergunta: string
  sugestao_ia: string
  resposta_final: string
  status: string
  confianca?: string
  compliance_ajustado?: boolean
  compliance_motivos?: string
  produto_resumo?: string
  created_at: string
  respondida_em?: string
}

export interface RegrasLoja {
  prazo_postagem: string
  emite_nota_fiscal: string
  horario_atendimento: string
  garantia_loja: string
  retirada_local: string
  tom_de_voz: string
  observacoes_extras: string
  atualizado_em?: string
}

export interface ProdutoContexto {
  canal: string
  item_id: string
  titulo: string
  preco_centavos: number
  estoque: number
  status: string
  condicao?: string
  garantia?: string
}

export interface ResultadoAtendimento {
  canal: string
  item_id?: string
  resposta_sugerida: string
  confianca: 'alta' | 'media' | 'baixa' | string
  compliance_ajustado: boolean
  compliance_motivos?: string[]
  produto_encontrado: boolean
  produto?: ProdutoContexto
  aviso?: string
  exemplos_usados: number
}

export interface MarketplaceSyncResponse {
  provedor: string
  importados: number
  atualizados: number
  duplicados: number
}

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

export function formatarCentavos(centavos: number): string {
  return (centavos / 100).toLocaleString('pt-BR', {
    style: 'currency',
    currency: 'BRL',
  })
}

export async function assinarHMAC(body: string, secret: string): Promise<string> {
  const enc = new TextEncoder()
  const key = await crypto.subtle.importKey(
    'raw',
    enc.encode(secret),
    { name: 'HMAC', hash: 'SHA-256' },
    false,
    ['sign'],
  )
  const sig = await crypto.subtle.sign('HMAC', key, enc.encode(body))
  return Array.from(new Uint8Array(sig))
    .map((b) => b.toString(16).padStart(2, '0'))
    .join('')
}

export async function assinarHMACBase64(body: string, secret: string): Promise<string> {
  const enc = new TextEncoder()
  const key = await crypto.subtle.importKey(
    'raw',
    enc.encode(secret),
    { name: 'HMAC', hash: 'SHA-256' },
    false,
    ['sign'],
  )
  const sig = await crypto.subtle.sign('HMAC', key, enc.encode(body))
  let binary = ''
  for (const byte of new Uint8Array(sig)) {
    binary += String.fromCharCode(byte)
  }
  return btoa(binary)
}

export async function apiRequest<T>(
  path: string,
  options: {
    method?: string
    apiKey?: string
    tenantKey?: string
    body?: string
    extraHeaders?: Record<string, string>
  } = {},
): Promise<{ data: T; headers: Headers; status: number }> {
  const headers: Record<string, string> = {
    ...(options.extraHeaders ?? {}),
  }
  if (options.apiKey) {
    headers['Authorization'] = `Bearer ${options.apiKey}`
  }
  if (options.tenantKey) {
    headers['X-Tenant-Key'] = options.tenantKey
  }
  if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json; charset=utf-8'
  }

  let resp: Response
  try {
    resp = await fetch(`${API_URL}${path}`, {
      method: options.method ?? 'GET',
      headers,
      body: options.body,
    })
  } catch (err) {
    notificarApiIndisponivel()
    throw err
  }

  if (resp.status === 503) {
    notificarApiIndisponivel()
  }

  const text = await resp.text()
  let parsed: unknown = null
  if (text) {
    try {
      parsed = JSON.parse(text)
    } catch {
      parsed = text
    }
  }

  if (!resp.ok) {
    const errMsg =
      typeof parsed === 'object' && parsed !== null && 'error' in parsed
        ? String((parsed as { error: unknown }).error)
        : `Erro HTTP ${resp.status}`
    throw new ApiError(resp.status, errMsg)
  }

  return { data: parsed as T, headers: resp.headers, status: resp.status }
}

export async function importarPedidosCSV(
  apiKey: string,
  canal: string,
  arquivo: File,
): Promise<ImportarCSVResponse> {
  const form = new FormData()
  form.append('canal', canal)
  form.append('arquivo', arquivo)

  const resp = await fetch(`${API_URL}/pedidos/importar-csv`, {
    method: 'POST',
    headers: {
      Authorization: `Bearer ${apiKey}`,
    },
    body: form,
  })

  const text = await resp.text()
  let parsed: unknown = null
  if (text) {
    try {
      parsed = JSON.parse(text)
    } catch {
      parsed = text
    }
  }
  if (!resp.ok) {
    const errMsg =
      typeof parsed === 'object' && parsed !== null && 'error' in parsed
        ? String((parsed as { error: unknown }).error)
        : `Erro HTTP ${resp.status}`
    throw new ApiError(resp.status, errMsg)
  }
  return parsed as ImportarCSVResponse
}

export async function listarStatusMarketplaces(apiKey: string): Promise<MarketplaceStatusItem[]> {
  const { data } = await apiRequest<MarketplaceStatusItem[]>('/integracoes/marketplace/status', { apiKey })
  return Array.isArray(data) ? data : []
}

export async function obterURLOAuthMarketplace(apiKey: string, provedor: string): Promise<{ url: string; state: string }> {
  const { data } = await apiRequest<{ url: string; state: string }>(`/integracoes/marketplace/${provedor}/oauth-url`, { apiKey })
  return data
}

export async function sincronizarMarketplace(apiKey: string, provedor: string): Promise<MarketplaceSyncResponse> {
  const { data } = await apiRequest<MarketplaceSyncResponse>(`/integracoes/marketplace/${provedor}/sincronizar`, {
    method: 'POST',
    apiKey,
  })
  return data
}

export async function listarPerguntasMarketplace(apiKey: string, status = ''): Promise<MarketplacePergunta[]> {
  const qs = status ? `?status=${encodeURIComponent(status)}` : ''
  const { data } = await apiRequest<MarketplacePergunta[]>(`/marketplace/perguntas${qs}`, { apiKey })
  return Array.isArray(data) ? data : []
}

export async function aprovarPerguntaMarketplace(
  apiKey: string,
  id: number,
  respostaFinal: string,
): Promise<MarketplacePergunta> {
  const { data } = await apiRequest<MarketplacePergunta>(`/marketplace/perguntas/${id}/aprovar`, {
    method: 'POST',
    apiKey,
    body: JSON.stringify({ resposta_final: respostaFinal }),
  })
  return data
}

export async function loginUsuario(email: string, senha: string): Promise<LoginResponse> {
  const { data } = await apiRequest<LoginResponse>('/auth/login', {
    method: 'POST',
    body: JSON.stringify({ email, senha }),
  })
  return data
}

export async function alterarSenhaUsuario(apiKey: string, senhaAtual: string, novaSenha: string): Promise<void> {
  await apiRequest('/auth/alterar-senha', {
    method: 'POST',
    apiKey,
    body: JSON.stringify({ senha_atual: senhaAtual, nova_senha: novaSenha }),
  })
}

export async function listarUsuariosEquipe(apiKey: string): Promise<UsuarioEquipe[]> {
  const { data } = await apiRequest<UsuarioEquipe[]>('/equipe/usuarios', { apiKey })
  return Array.isArray(data) ? data : []
}

export async function criarUsuarioEquipe(
  apiKey: string,
  payload: { nome: string; email: string; senha: string; role: string },
): Promise<UsuarioEquipe> {
  const { data } = await apiRequest<UsuarioEquipe>('/equipe/usuarios', {
    method: 'POST',
    apiKey,
    body: JSON.stringify(payload),
  })
  return data
}

export async function atualizarUsuarioEquipe(
  apiKey: string,
  id: number,
  payload: { ativo?: boolean; role?: string },
): Promise<UsuarioEquipe> {
  const { data } = await apiRequest<UsuarioEquipe>(`/equipe/usuarios/${id}`, {
    method: 'PATCH',
    apiKey,
    body: JSON.stringify(payload),
  })
  return data
}

export async function obterChavesIntegracao(apiKey: string): Promise<IntegracoesChavesResponse> {
  const { data } = await apiRequest<IntegracoesChavesResponse>('/integracoes/chaves', { apiKey })
  return data
}

export async function obterRegrasLoja(apiKey: string): Promise<RegrasLoja> {
  const { data } = await apiRequest<RegrasLoja>('/ia/regras-loja', { apiKey })
  return data
}

export async function salvarRegrasLoja(apiKey: string, regras: RegrasLoja): Promise<RegrasLoja> {
  const { data } = await apiRequest<RegrasLoja>('/ia/regras-loja', {
    method: 'PUT',
    apiKey,
    body: JSON.stringify(regras),
  })
  return data
}

export async function gerarCopilotoResposta(
  apiKey: string,
  payload: { canal: string; item_id?: string; pergunta: string },
): Promise<ResultadoAtendimento> {
  const { data } = await apiRequest<ResultadoAtendimento>('/ia/copiloto-resposta', {
    method: 'POST',
    apiKey,
    body: JSON.stringify(payload),
  })
  return data
}

export async function aprovarCopilotoResposta(
  apiKey: string,
  payload: { canal: string; item_id?: string; pergunta: string; resposta: string },
): Promise<{ status: string; compliance_ajustado: boolean; resposta_final: string }> {
  const { data } = await apiRequest<{ status: string; compliance_ajustado: boolean; resposta_final: string }>(
    '/ia/copiloto-resposta/aprovar',
    {
      method: 'POST',
      apiKey,
      body: JSON.stringify(payload),
    },
  )
  return data
}

export interface SSEHandlers {
  onStatus?: (data: { step?: string; tool?: string }) => void
  onDelta?: (text: string) => void
  onDone?: (data: { cached?: boolean }) => void
  onError?: (erro: string) => void
}

export async function streamPerguntaIA(
  apiKey: string,
  pergunta: string,
  sessionId: string,
  signal: AbortSignal,
  handlers: SSEHandlers,
): Promise<void> {
  const resp = await fetch(`${API_URL}/ia/perguntar/stream`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json; charset=utf-8',
      Authorization: `Bearer ${apiKey}`,
    },
    body: JSON.stringify({
      pergunta,
      session_id: sessionId || undefined,
    }),
    signal,
  })

  if (!resp.ok) {
    let msg = `Erro HTTP ${resp.status}`
    try {
      const json = (await resp.json()) as { error?: string }
      if (json.error) msg = json.error
    } catch {
      // ignora erro de parse
    }
    throw new ApiError(resp.status, msg)
  }

  if (!resp.body) {
    throw new Error('Navegador não suporta ReadableStream na resposta.')
  }

  const reader = resp.body.getReader()
  const decoder = new TextDecoder('utf-8')
  let buffer = ''

  const processarBloco = (bloco: string) => {
    let eventName = 'message'
    const dataLines: string[] = []
    for (const rawLine of bloco.split(/\r?\n/)) {
      if (rawLine.startsWith('event:')) {
        eventName = rawLine.slice('event:'.length).trim()
      } else if (rawLine.startsWith('data:')) {
        dataLines.push(rawLine.slice('data:'.length).trim())
      }
    }
    if (dataLines.length === 0) return
    const rawData = dataLines.join('\n')
    let parsed: Record<string, unknown> = {}
    try {
      parsed = JSON.parse(rawData) as Record<string, unknown>
    } catch {
      parsed = { text: rawData }
    }

    if (eventName === 'status') {
      handlers.onStatus?.({
        step: typeof parsed.step === 'string' ? parsed.step : undefined,
        tool: typeof parsed.tool === 'string' ? parsed.tool : undefined,
      })
    } else if (eventName === 'delta') {
      handlers.onDelta?.(typeof parsed.text === 'string' ? parsed.text : rawData)
    } else if (eventName === 'done') {
      handlers.onDone?.({ cached: Boolean(parsed.cached) })
    } else if (eventName === 'error') {
      handlers.onError?.(typeof parsed.erro === 'string' ? parsed.erro : 'Falha ao consultar IA')
    }
  }

  while (true) {
    const { value, done } = await reader.read()
    if (done) break
    buffer += decoder.decode(value, { stream: true })
    const partes = buffer.split(/\r?\n\r?\n/)
    buffer = partes.pop() ?? ''
    for (const bloco of partes) {
      if (bloco.trim()) processarBloco(bloco)
    }
  }
  buffer += decoder.decode()
  if (buffer.trim()) {
    processarBloco(buffer)
  }
}

export async function listarLeadsAdmin(
  apiKey: string,
  params: { status?: string; page?: number; limit?: number } = {},
): Promise<ListarLeadsResponse> {
  const qs = new URLSearchParams()
  if (params.status) qs.set('status', params.status)
  if (params.page) qs.set('page', String(params.page))
  if (params.limit) qs.set('limit', String(params.limit))
  const suffix = qs.toString() ? `?${qs.toString()}` : ''
  const { data } = await apiRequest<ListarLeadsResponse>(`/admin/leads${suffix}`, { apiKey })
  return data
}

export async function atualizarStatusLeadAdmin(apiKey: string, id: number, status: LeadStatus): Promise<Lead> {
  const { data } = await apiRequest<Lead>(`/admin/leads/${id}/status`, {
    method: 'PATCH',
    apiKey,
    body: JSON.stringify({ status }),
  })
  return data
}
