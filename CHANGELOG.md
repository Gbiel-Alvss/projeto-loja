# Changelog

Todas as mudanças notáveis neste projeto serão documentadas neste arquivo.

## [2026-12-10] — Monólito Modular, Dark Pro, Landing B2B e Marca GA Tech

### Adicionado
- **Monólito Modular (Hexagonal Leve) e Prontidão de Produção — Spec 011 (`api_gin/`):**
  - Reestruturação completa de `api_gin/` em `cmd/api/main.go` + `internal/` com grafo de dependências estritamente acíclico (`internal/platform/{config,tenant,database,crypto,metrics,httpx}`, `internal/{auth,outbox,pedidos,analytics,marketplaces,ia,app}`), `migrations/embed.go` e `sdk/embed.go`.
  - Novos probes de saúde `GET /health/live` (`200 LIVE`) e `GET /health/ready` (`PingContext` 2s → `200 READY` / `503 UNAVAILABLE`), mantendo `GET /health`.
  - Pool de conexões PostgreSQL configurável (`DB_MAX_OPEN_CONNS`, `DB_MAX_IDLE_CONNS`, `DB_CONN_MAX_LIFETIME_MINUTES`) e validação *fail-fast* `ValidateRelease()` em `GIN_MODE=release` exigindo `JWT_SECRET >= 32` chars e `APP_ENCRYPTION_KEY` válida.
  - Corte rápido (*fail-fast* sem backoff) em respostas `429` de cota diária (`GenerateRequestsPerDay` / `PerDay`) no cliente Gemini, pulando direto para `LLM_FALLBACK_MODEL`.
  - `api_gin/Dockerfile` atualizado para `./cmd/api`, Swagger regenerado em `api_gin/docs/` e `AGENTS.md` atualizado.
- **Autenticação JWT, Gestão de Equipe e Credenciais Automáticas — Spec 010 (`api_gin/`, `web/`, `scripts/`):**
  - Migration `0010_usuarios` (`LOWER(email)` único), seed idempotente do admin inicial (`ADMIN_EMAIL`/`ADMIN_PASSWORD`), `POST /auth/login` (bcrypt + JWT HS256), `POST /auth/alterar-senha`, gestão de equipe (`/equipe/usuarios`) e `GET /integracoes/chaves` (preenchendo o snippet SDK automaticamente).
  - Tela de Login real no painel web, menu adaptado por cargo (`admin`, `financeiro`, `marketing`) e aba **Equipe**.
- **Conectores Oficiais Mercado Livre e Shopee — Spec 009 (`api_gin/`, `web/`):**
  - Migration `0009_marketplace_conexoes` (`marketplace_conexoes` e `marketplace_perguntas`), criptografia AES-256-GCM de tokens (`APP_ENCRYPTION_KEY`), OAuth anti-CSRF, webhooks oficiais (`orders_v2`, `questions`, Shopee HMAC) e aprovação de respostas ML assistidas por RAG sem tools financeiras.
- **Hardening, OutboxWorker, Métricas e Molde de Cliente — Spec 008 (`api_gin/`, `web/`, `scripts/`, `.github/`):**
  - Migration `0008_outbox_status`, `OutboxWorker` no graceful shutdown, headers de segurança HTTP, limite de `1 MB` em JSON (`5 MB` no CSV), `/metrics` protegido por RBAC `admin`, `/swagger/*` desabilitado em `release`, `TRUSTED_PROXIES`, TTL no `RateLimiter`, `govulncheck` + `npm audit` no CI, `VITE_DEMO_MODE` e scripts `scripts/novo_cliente.ps1` / `novo_cliente.sh`.
- **Relatório Executivo, Importação CSV e Validação Real — Spec 007 (`api_gin/`, `web/`, `etl_rag/`):**
  - Migration `0007_pedido_canal`, `POST /pedidos/importar-csv` (5 MB, int64 centavos, idempotente), `GET /analytics/relatorio`, tool `obter_relatorio_executivo`, suíte `integration_postgres_test.go` (`//go:build integration`) e Golden Dataset com 18 casos em `etl_rag/golden_dataset.json`.
- **Landing Page Comercial B2B (`landing/`) e Redesign Dark Pro (`web/`):**
  - Nova landing page em `landing/` (React + Vite + Tailwind + Framer Motion + Lucide) com estética arquitetônica clara + seções escuras de contraste, Bento Grid com visualizações reais, preview interativo Dark Pro, modal de agendamento, `Dockerfile` + `nginx.conf` e job `landing-page` no CI.
  - Redesign completo de `web/` no padrão Dark Pro (`App Shell` com sidebar fixa `232px`, topbar com busca `/` e ação rápida `+`, emblemas por canal e tabelas de alta densidade).
- **Identidade Visual GA Tech e PDF White-Label (`landing/`, `web/`):**
  - Componente vetorial `GaTechLogo.tsx`, favicons SVG (`public/favicon.svg`) e cabeçalho exclusivo de impressão (`@media print`) em `web/` usando `VITE_STORE_NAME || 'Relatório Comercial'` sem marca da GA Tech no PDF do cliente.

### Corrigido
- Preservação de `extra_content` (`thought_signature`) no streaming SSE com tool calling (`ai_client.go`) e saneamento de histórico de sessão (`mensagem_sessaos`).
- Validação/truncamento UTF-8 por runes (`utf8.RuneCountInString`) e `charset=utf-8` em toda a stack.

## [Unreleased] - 2026-12-10

### Adicionado
- **SDK JS Único do Cliente (Buscas + Pedidos) — Spec 006 (`api_gin/`, `web/`):**
  - Endpoint público `POST /eventos/pedido` protegido por `tenantKeyMiddleware` (`X-Tenant-Key`) e `rateLimitMiddleware` (`tenant_id + IP`), com `EventoPedidoRequest` validado, status forçado `"pendente_confirmacao"` no backend, idempotência por `(tenant_id, external_id)` protegendo contra downgrade de pedidos já confirmados por webhook, `OutboxEvent` (`pedido.sdk_capturado`) na mesma `db.Transaction` e invalidação de `faturamentoCache[tenantID]`.
  - Script JS único e sem dependências `api_gin/sdk/loja-tracker.js` embutido via `//go:embed` e servido em `GET /sdk/loja-tracker.js` (`application/javascript`, `Cache-Control: public, max-age=300`), expondo `window.LojaSDK.trackBusca` e `window.LojaSDK.trackPedido`, captura automática (form/URL e GA4 `window.dataLayer` `purchase`), deduplicação em `sessionStorage`, `fetch(..., { keepalive: true })` e falha silenciosa (`try/catch`).
  - Card **"Instalar no Site (SDK)"** no painel web (`web/src/components/SimuladorBuscaTab.tsx`) com tag `<script>` pronta e exemplos copiáveis, além do badge visual **`SDK • pendente_confirmacao`** em `web/src/components/PedidosTab.tsx`.
  - Suíte `api_gin/sdk_test.go` cobrindo `GET /sdk/loja-tracker.js`, `POST /eventos/pedido` (`401`, `400`, `201`, `200 duplicado`, proteção contra downgrade, isolamento multi-tenant) e preflight CORS `OPTIONS`.
- **Adaptador de Webhooks de Pedidos — Spec 005 (`api_gin/`, `web/`):**
  - Endpoint `POST /webhooks/pedidos/:provedor` (`generic`, `shopify`, `woocommerce`) autenticado via **HMAC-SHA256 em tempo constante (`hmac.Equal`)** sobre os bytes crus (`rawBody`, com limite `1 MB` via `http.MaxBytesReader`), sem `Authorization: Bearer`, com proteção opcional contra replay via `X-Webhook-Timestamp` (`±5 min`).
  - Suporte a segredos por tenant via `WEBHOOK_SECRETS` (`tenant_id:secret,...`, com fallback `WEBHOOK_SECRET` para `default`) em `config.go` e `.env.example`.
  - Padrão Adapter isolado em `webhooks.go` (`PedidoWebhookInput`, conversão monetária inteira `parseValorParaCentavos` sem `float64`, `parseWebhookGeneric`, `parseWebhookShopify`, `parseWebhookWooCommerce`).
  - Processamento transacional e idempotente por `(tenant_id, external_id)` em `repository.go` e `service.go` (`ProcessarPedidoWebhook`): grava `Pedido` + `OutboxEvent` (`pedido.criado` ou `pedido.atualizado`) na mesma `db.Transaction`, retorna `201 Created` em criações novas, `200 OK` (`duplicado` / `atualizado`) em reenvios ou mudanças de status e invalida `faturamentoCache[tenantID]` + `SemanticCache` do tenant.
  - Nova aba **Webhooks (HMAC)** no painel web (`web/src/components/SimuladorWebhookTab.tsx`) assinando payloads no navegador via Web Crypto API (`HMAC-SHA256` hex para `generic` e base64 para `shopify`/`woocommerce`), com opção de adulterar 1 byte para testar `401`.
  - Suíte `api_gin/webhook_test.go` cobrindo segurança HMAC, replay, provedores, idempotência, atualização de status, outbox, isolamento multi-tenant e 5 disparos concorrentes validados com `-race`.
- **Isolamento Multi-Tenant — Spec 003 (`api_gin/`, `etl_rag/`):**
  - Entidade `Tenant` (`models.go`), utilitários de contexto (`tenant.go`: `AuthIdentity`, `ErrTenantObrigatorio`, `exigirTenantID`) e migration `0006_multi_tenancy` (`up`/`down`) criando tabela `tenants` (com tenant `'default'`), coluna `tenant_id` em `pedidos`, `evento_buscas`, `chunk_politicas`, `mensagem_sessaos` e `outbox_events`, além de índices compostos com `tenant_id` primeiro.
  - Defesa em profundidade no `repository.go` exigindo `exigirTenantID(ctx)` antes de qualquer SQL e filtrando explicitamente por `tenant_id` (incluindo `(tenant_id, session_id)` em `mensagem_sessaos`).
  - Extração segura de `tenant_id` no `authRBACMiddleware` (`API_AUTH_KEYS` no formato `chave:tenant_id:role`) e `tenantKeyMiddleware` (`X-Tenant-Key` em `POST /eventos/busca`), isolamento no `faturamentoCache`, `SemanticCache`, `RateLimiter` (`tenant_id + IP`), `BuscaWorker` e servidor MCP (`server.WithSSEContextFunc`).
  - Suporte a `--tenant-id` obrigatório e idempotência por `SHA-256(tenant_id:texto)` em `etl_rag/chunker.py` e `etl_rag/buscador.py`.
  - Suíte `multi_tenant_test.go` e teste multi-tenant em `etl_rag/test_rag.py` cobrindo isolamento cross-tenant (`404`, cache, sessões, rate limit, worker e MCP).
- **Streaming SSE Dedicado, CORS & Identidade — Spec 004 Parte 1 (`api_gin/`):**
  - Endpoint `POST /ia/perguntar/stream` com eventos tipados (`status`, `delta`, `done`, `error`), headers `Content-Type: text/event-stream`, `Cache-Control: no-cache`, `Connection: keep-alive` e `X-Accel-Buffering: no`, `SemanticCache` isolado por tenant e cancelamento limpo via `c.Request.Context().Done()`.
  - Endpoint `GET /auth/me` retornando `tenant_id` e `role` da API Key autenticada.
  - Middleware `corsMiddleware` configurável por `CORS_ALLOWED_ORIGINS` (sem `*` em produção).
  - Suíte `sse_stream_test.go` validada com `go test -race -count=1 ./...`.
- **Painel Web Operacional — Spec 004 Parte 2 (`web/`):**
  - Aplicação React + Vite + TypeScript + Tailwind CSS com barra de sessão/tenant (`sessionStorage`, zero segredos no bundle), indicador `GET /health`, badges de identidade (`GET /auth/me`), abas de Pedidos (CRUD + paginação + teste `404` cross-tenant), Financeiro & Tendências (tratamento RBAC `403`), Simulador de Busca Pública (`POST /eventos/busca`) e Chat IA em tempo real via `fetch + ReadableStream` com botão **Parar** (`AbortController`).
- **Deploy com HTTPS & CI — Spec 004 Parte 3 (`docs/`, `web/`, `.github/workflows/ci.yml`):**
  - `web/Dockerfile` (multi-stage Node 22 → Nginx), `web/nginx.conf` (fallback SPA) e `web/.dockerignore`.
  - Guia completo de deploy em produção com HTTPS em `docs/deploy.md`.
  - Job `web-frontend` (`npm ci` + `npm run build`) adicionado ao `.github/workflows/ci.yml`.
- **Analytics de Buscas — Modelagem, Migration e Repository (`api_gin/`):**
  - Structs `EventoBusca`, `EventoBuscaRequest` (`binding:"required,max=100"`) e `TendenciaResultado` em `models.go`.
  - Migration SQL `0005_evento_buscas` (`up`/`down`) criando a tabela `evento_buscas` com índices em `termo` e `created_at`.
  - Interface `EventoBuscaRepository` e métodos `SalvarEventos` (inserção em lote) e `BuscarTendencias` (`GROUP BY termo`, `ORDER BY total_buscas DESC`, média de resultados, janela de dias, limite e filtro `semResultado`) em `repository.go`.
- **Fila Assíncrona e Worker (`api_gin/busca_worker.go`):**
  - `BuscaWorker` com canal com buffer (`1000`), normalização de termo (`TrimSpace` + `ToLower`), enfileiramento não-bloqueante (`select`/`default` com `slog.Warn` quando cheio) e persistência em lote com `context.WithTimeout` próprio.
- **Rotas HTTP, RBAC e Swagger (`api_gin/`):**
  - RBAC com `authRBACMiddleware` e `requireRoles`, suportando `API_AUTH_KEY` (`admin`), `API_KEY_MARKETING` (`marketing`), `API_KEY_FINANCEIRO` (`financeiro`) e `API_AUTH_KEYS`.
  - Rota `POST /eventos/busca` respondendo `202 Accepted` com validação de JSON e rate limiting configurável (`RATE_LIMIT_EVENTOS_PER_MIN`).
  - Rota `GET /analytics/tendencias` (`dias`, `limite` com teto `50` e `sem_resultado`) restrita aos perfis `marketing` e `admin`.
  - Anotações Swagger adicionadas e documentação regenerada em `api_gin/docs/`.
- **Agente IA e Servidor MCP (`api_gin/agent.go`, `api_gin/mcp_server.go`):**
  - Nova tool `obter_tendencias_busca` (com struct `TendenciasArgs`, padrões seguros e delegação ao `LojaService`) disponível tanto no Tool Calling do agente quanto no servidor MCP.
- **Testes Automatizados:**
  - Novos testes unitários e `httptest` em SQLite `:memory:` (`busca_repository_test.go`, `busca_worker_test.go`, `busca_handlers_test.go` e `agent_test.go`), validados com `go test -race -count=1 ./...` sem condições de corrida.

### Alterado
- Graceful shutdown em `api_gin/main.go` (`encerrarRecursos`) atualizado para fechar o canal do `BuscaWorker` e aguardar via `sync.WaitGroup` a drenagem completa dos eventos pendentes antes de fechar a conexão com o PostgreSQL.
- `api_gin/.env.example` atualizado com as novas variáveis de RBAC e rate limit de eventos.

### Corrigido
- `api_gin/ai_client.go`: adicionado retry automático com backoff em erros `429` e `503` no cliente de streaming SSE (`executarChatStreamComCliente`).
- `api_gin/handlers.go`: adicionados headers `X-Signature`, `X-Hub-Signature-256`, `X-Tenant-ID`, `X-Webhook-Signature`, `X-Webhook-Timestamp`, `X-Shopify-Hmac-Sha256` e `X-Wc-Webhook-Signature` em `Access-Control-Allow-Headers` no `corsMiddleware`.
- `api_gin/migrations/0001_initial_schema.up.sql` atualizado com `ALTER TABLE ... ADD COLUMN IF NOT EXISTS` (`external_id`, `content_hash`, `source`, `secao`) para compatibilidade com bancos PostgreSQL pré-existentes.

## [2026-12-09]

### Adicionado
- **API de Pedidos & Webhooks (`api_gin/`):**
  - Rotas `PATCH /pedidos/:id` (atualização de status) e `DELETE /pedidos/:id` (cancelamento/remoção).
  - Paginação e filtros no `GET /pedidos` (`?page=&limit=`) usando `.Limit()` e `.Offset()`.
  - Suporte a recebimento de webhooks de plataformas externas com validação de assinatura HMAC (`crypto/hmac`), adapter de payload e idempotência por ID externo.
  - Transações de banco (`db.Transaction`) e tabela `outbox` com worker (`outbox_worker.go`) para processamento confiável de eventos em segundo plano.
- **Agente de IA, Tool Calling & MCP (`api_gin/`):**
  - Novas tools `buscar_pedido_por_id`, `listar_pedidos` e `consultar_politicas` no `agent.go` e no `mcp_server.go`.
  - Suporte a histórico de conversa por `session_id` no endpoint `POST /ia/perguntar`.
  - Loop de múltiplas tool calls por turno com limite máximo de iterações.
  - Streaming de respostas em tempo real via SSE (`stream`) no `/ia/perguntar` e no `ai_client.go`.
  - Cache de resultado para `/faturamento` (invalidado em novos pedidos) e Semantic Cache para perguntas repetidas na IA.
- **Segurança, Confiabilidade & Observabilidade (`api_gin/`):**
  - Middleware de autenticação via API Key (`X-API-Key` / `Authorization: Bearer`) protegendo `/faturamento` e `/ia/perguntar`.
  - Rate limiting por cliente no endpoint `/ia/perguntar`.
  - Logs estruturados em JSON (`log/slog`) com `X-Request-ID` único por requisição propagado até o agente.
  - Propagação de `context.Context` (`c.Request.Context()`) até o GORM (`db.WithContext`) e chamadas HTTP do Gemini (`http.NewRequestWithContext`), além de retry com backoff em erros `429` e `503`.
  - Graceful shutdown com `http.Server` e `signal.NotifyContext`.
  - Métricas Prometheus em `GET /metrics` (`metrics.go`): latência HTTP por rota (`loja_http_request_duration_seconds`), erros 4xx/5xx (`loja_http_errors_total`), falhas na API da LLM (`loja_llm_api_errors_total`) e tempo de resposta do agente (`loja_agente_duration_seconds`).
  - Documentação interativa Swagger (`/swagger/index.html` e pacote `api_gin/docs/`).
- **Banco de Dados, Migrations & Infraestrutura:**
  - Migração para PostgreSQL com `pgvector` via `docker-compose.yml`, unificando dados relacionais (pedidos/outbox) e vetores do RAG.
  - Scripts SQL versionados (`api_gin/migrations/` e `migrations.go`) substituindo `AutoMigrate` em produção.
  - `api_gin/Dockerfile` multi-stage (Go 1.26 Alpine) e `.dockerignore`.
- **Pipeline ETL & Avaliação RAG (`etl_rag/`):**
  - Extração de `.pdf`, `.md` e `.txt` preservando metadados de origem (arquivo e seção).
  - Chunking semântico (`chunker.py`) priorizando quebras por parágrafos (`\n\n`) e frases antes de cortar por espaço.
  - Idempotência via hash `SHA-256` para evitar reprocessamento de embeddings sem alterações, com persistência e busca híbrida (pgvector + Full-Text Search `tsvector`).
  - Timeout explícito (`timeout=30`) nas requisições HTTP em `buscador.py` e `testes_vetor.py`.
  - Script de avaliação com Golden Dataset (`avaliar_rag.py`) medindo Hit Rate@K, MRR e rejeição fora de escopo.
- **Testes & Documentação:**
  - Suíte de testes em Go (`service_test.go`, `handlers_test.go`, `agent_test.go`, `migrations_test.go`, `pedidos_test.go`, `rag_test.go`, `session_test.go`) utilizando SQLite em memória (`:memory:`) e mocks.
  - Suíte de testes unitários em Python (`test_rag.py`) e `requirements.txt`.
  - Guias e regras para agentes (`AGENTS.md`, `.agents/`).

### Alterado
- Refatoração de `repository.go` e `service.go` para structs com injeção de dependências via `main.go`, removendo estado global.
- Conversão de valores monetários (preço, frete, faturamento) de `float64` para inteiros em centavos (`int64`).
- Atualização de `api_gin/.env.example` e `README.md`.
