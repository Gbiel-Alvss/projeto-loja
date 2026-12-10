export const API_URL = (import.meta.env.VITE_API_URL as string | undefined)?.replace(/\/+$/, '') || 'http://localhost:8080'

export interface AuthMe {
  tenant_id: string
  role: string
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
  items: ItemPedido[]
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
    headers['Content-Type'] = 'application/json'
  }

  const resp = await fetch(`${API_URL}${path}`, {
    method: options.method ?? 'GET',
    headers,
    body: options.body,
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

  return { data: parsed as T, headers: resp.headers, status: resp.status }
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
      'Content-Type': 'application/json',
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
  const decoder = new TextDecoder()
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
  if (buffer.trim()) {
    processarBloco(buffer)
  }
}
