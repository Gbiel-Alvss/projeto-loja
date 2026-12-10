# Spec 004 — Streaming SSE, Painel Web e Deploy com HTTPS

## 1. Objetivo
Adicionar streaming de respostas da IA via Server-Sent Events (SSE) na API Go, construir um painel web operacional em `web/` consumindo todos os fluxos multi-tenant/RBAC e preparar a aplicação para deploy em produção com HTTPS.

---

## 2. Regras e Invariantes (Não Quebrar)
- **Compatibilidade retroativa:** Manter `POST /ia/perguntar` (resposta JSON síncrona) funcionando exatamente como hoje.
- **Isolamento Multi-Tenant:** `POST /ia/perguntar/stream` deve usar o mesmo `authRBACMiddleware` e `rateLimitMiddleware` (`tenant_id + IP`), nunca aceitando `tenant_id` do body JSON.
- **Zero segredos no front-end:** O bundle de `web/` nunca deve conter chaves de API (`GEMINI_API_KEY`, `API_AUTH_KEYS` ou `TENANT_PUBLIC_KEYS`). As chaves de sessão são informadas pelo operador na UI e mantidas apenas em `sessionStorage`.
- **Cancelamento limpo:** Se o cliente fechar a conexão SSE, `c.Request.Context().Done()` deve cancelar imediatamente a chamada ao Gemini para evitar desperdício de tokens e goroutines presas.

---

## 3. Parte 1 — Streaming SSE no Backend (`api_gin/`)

### 3.1. Configuração e CORS (`config.go`, `.env.example`, `handlers.go`)
- Adicionar `CORS_ALLOWED_ORIGINS` em `config.go` e `.env.example` (lista separada por vírgula; default em dev: `http://localhost:5173`).
- Atualizar o middleware de CORS para validar a origem contra `CORS_ALLOWED_ORIGINS` e permitir os headers `Authorization`, `Content-Type`, `X-Tenant-Key` e `X-Request-ID`.
- Garantir que `PORT` (env var padrão de PaaS) seja respeitada na subida do servidor HTTP (`:8080` como fallback).

### 3.2. Cliente Gemini com Streaming (`ai_client.go`)
- Implementar método `ChatStream(ctx context.Context, messages []Message, tools []Tool, onDelta func(string) error) (Message, error)` (ou interface equivalente):
  - Enviar `"stream": true` para `https://generativelanguage.googleapis.com/v1beta/openai/chat/completions` (`gemini-3.8-flash`).
  - Ler o stream linha a linha (`bufio.Scanner` / `bufio.Reader`), ignorando linhas vazias e processando prefixo `data: ` até `data: [DONE]`.
  - Respeitar `ctx.Done()` a cada iteração.
  - Preservar `extra_content` (`thought_signature`) e `tool_calls` caso o modelo retorne chamada de ferramenta.

### 3.3. Orquestração no Agente (`agent.go`)
- Implementar `PerguntarStream(ctx context.Context, sessionID, pergunta string, emit func(event, payload string) error) error`:
  1. Exigir `tenant_id` do contexto (`exigirTenantID(ctx)`).
  2. Consultar `SemanticCache` (chave `TenantID + SessionID + embedding`). Em caso de hit, emitir `status` (`{"step":"cache"}`), `delta` (`{"text":"<resposta>"}`) e `done` (`{"cached":true}`) e encerrar.
  3. Em cache miss, executar o ciclo de *tool calling* (mantendo o limite máximo de iterações): enquanto houver `tool_calls`, emitir `event: status` (ex: `{"step":"executando_tool","tool":"obter_faturamento"}`) sem vazar JSON bruto de ferramenta para o usuário.
  4. Na resposta final em texto, fazer streaming dos tokens via `event: delta` (`{"text":"..."}`).
  5. Ao finalizar sem erro, salvar no `SemanticCache` do tenant, persistir histórico na sessão (`(tenant_id, session_id)`) e emitir `event: done` (`{"cached":false}`).
  6. Em caso de falha, emitir `event: error` (`{"erro":"mensagem amigável"}`) sem expor stack trace, SQL ou chaves.

### 3.4. Endpoint HTTP (`handlers.go`, `main.go`, `docs/`)
- Registrar `POST /ia/perguntar/stream` protegido por `authRBACMiddleware` e `rateLimitMiddleware`.
- Definir os headers antes de escrever no stream:
  - `Content-Type: text/event-stream`
  - `Cache-Control: no-cache`
  - `Connection: keep-alive`
  - `X-Accel-Buffering: no`
- Usar `c.Stream(...)` com `c.Writer.Flush()` a cada evento emitido (`event: <nome>\ndata: <json>\n\n`).
- Regenerar Swagger (`swag init`).

### 3.5. Testes de SSE (`api_gin/`)
- Adicionar testes automatizados cobrindo:
  - `401` sem token e `429` ao exceder `RateLimiter`.
  - Resposta `200` com `Content-Type: text/event-stream` emitindo `status`, `delta` e `done` em ordem válida.
  - Cache hit isolado por `tenant_id` no streaming (tenant B não recebe resposta em cache do tenant A).
  - Cancelamento de contexto interrompendo o stream sem data race.

---

## 4. Parte 2 — Painel Web (`web/`)

### 4.1. Estrutura e Stack
- Criar aplicação em `web/` usando **React + Vite + TypeScript + Tailwind CSS**.
- Configurar variável de ambiente `VITE_API_URL` (default `http://localhost:8080`).

### 4.2. Funcionalidades da Interface
1. **Barra de Autenticação & Tenant:**
   - Campos para `Bearer Token` (`Authorization`) e `X-Tenant-Key` persistidos apenas em `sessionStorage`.
   - Botão para limpar sessão e indicador visual de status da API (`GET /health`).
2. **Aba Pedidos:**
   - Listagem paginada (`GET /pedidos`), criação (`POST /pedidos`), alteração de status (`PATCH /pedidos/:id`) e remoção (`DELETE /pedidos/:id`).
   - Formatação de valores de `int64` centavos para `R$` na exibição e conversão para centavos no envio.
   - Tratamento explícito de `401`, `403` e `404` (isolamento cross-tenant).
3. **Aba Analytics & Financeiro:**
   - Card de faturamento (`GET /faturamento`) e tabela de tendências de busca (`GET /analytics/tendencias?dias=7&limite=10`).
   - Exibição amigável quando a role da chave retornar `403 Forbidden` (ex: chave `marketing` tentando ver `/faturamento`).
4. **Aba Simulador de Busca Pública:**
   - Formulário simples que dispara `POST /eventos/busca` com `X-Tenant-Key`, exibindo `202 Accepted` ou `429 Too Many Requests` para alimentar o `BuscaWorker` em tempo real.
5. **Aba Assistente IA (Streaming SSE):**
   - Chat conectado ao `POST /ia/perguntar/stream` usando `fetch` + `ReadableStream` (para suportar header `Authorization`).
   - Renderização incremental token a token (`delta`), indicador de status de tool (`status`) e botão **Parar** usando `AbortController`.

---

## 5. Parte 3 — Preparação para Deploy com HTTPS

- **Backend (`api_gin/Dockerfile`):** revisar e garantir build multi-stage enxuto com `GIN_MODE=release` e exposição via `PORT`.
- **Front-end (`web/Dockerfile` ou build estático):** configurar build de produção (`npm run build`) pronto para hospedagem estática (Cloudflare Pages, Vercel) ou container Nginx com fallback de rota SPA.
- **Documentação (`README.md` / `docs/deploy.md`):** documentar passo a passo de deploy com PostgreSQL + `pgvector` gerenciado (ex: Railway, Render ou Fly.io), lista de variáveis de ambiente obrigatórias (`DATABASE_URL`, `GEMINI_API_KEY`, `API_AUTH_KEYS`, `TENANT_PUBLIC_KEYS`, `CORS_ALLOWED_ORIGINS`, `GIN_MODE=release`), healthcheck em `/health` e validação pós-deploy em HTTPS.

---

## 6. Critérios de Aceite
Antes de considerar a Spec 004 concluída, validar todos os comandos abaixo com exit code `0`:
1. `cd api_gin && go vet ./... && go build ./... && go test -race -count=1 ./...`
2. `cd web && npm install && npm run build`
3. `cd etl_rag && python -m py_compile chunker.py buscador.py testes_vetor.py avaliar_rag.py test_rag.py && python -m unittest test_rag.py -v`
4. Validar no `.github/workflows/ci.yml` a inclusão do build do front-end (`web/`) se aplicável.