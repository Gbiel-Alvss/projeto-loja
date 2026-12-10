# AGENTS.md — Guia de Engenharia do `projeto_loja`

## Visão Geral
Plataforma multi-tenant de gestão de pedidos, analytics de busca, conectores oficiais de marketplaces e assistente de IA (Tool Calling + RAG híbrido + MCP) composta por:
- `api_gin/`: Monólito Modular (Hexagonal Leve) em Go (`cmd/api/` + `internal/`), usando Gin, GORM, PostgreSQL/pgvector, SSE e Swagger.
- `web/`: Painel operacional Dark Pro em React + Vite + TypeScript + Tailwind CSS (`lucide-react`, `framer-motion`).
- `landing/`: Landing page institucional comercial B2B em React + Vite + TypeScript + Tailwind CSS.
- `etl_rag/`: Pipeline ETL e busca híbrida (vetorial + FTS) em Python 3.12+.
- `specs/`: Especificações técnicas das features (`002` até `011-monolito-modular-producao.md`).
- `.github/workflows/ci.yml`: Pipeline de CI (`go vet`, `go build`, `govulncheck`, `go test -race`, `web`, `landing`, `py_compile`, `unittest`).

## Estrutura de Arquivos
### `api_gin/` (Monólito Modular — DAG Acíclico)
- `cmd/api/main.go`: Bootstrap mínimo com anotações Swagger chamando `internal/app.Run()`.
- `migrations/`: Migrations SQL (`0001_initial_schema` até `0010_usuarios`) embutidas via `embed.go` (`migrations.FS`).
- `sdk/`: Snippet JavaScript `loja-tracker.js` embutido via `embed.go` (`sdk.TrackerJS`).
- `docs/`: Documentação Swagger/OpenAPI gerada (`swag init -g cmd/api/main.go -o docs --parseDependency --parseInternal`).
- `internal/platform/`: Base transversal (nunca importa módulos de domínio):
  - `config/`: `LoadConfig`, pool vars (`DB_MAX_OPEN_CONNS`, `DB_MAX_IDLE_CONNS`, `DB_CONN_MAX_LIFETIME_MINUTES`), `LLM_FALLBACK_MODEL` e `ValidateRelease()` (*fail-fast* em `GIN_MODE=release` exigindo `JWT_SECRET >= 32` chars e `APP_ENCRYPTION_KEY` válida).
  - `tenant/`: `AuthIdentity`, `DefaultTenantID`, `ErrTenantObrigatorio`, `ContextoComTenantID`, `TenantIDDoContexto`, `ExigirTenantID`.
  - `database/`: `IniciarBanco` com pool configurado (`SetMaxOpenConns`/`SetMaxIdleConns`/`SetConnMaxLifetime`), `PingContext`, `AplicarMigracoes`, `ReverterUltimaMigracao` e `FecharBanco`.
  - `crypto/`: `EncryptToken`/`DecryptToken` (AES-256-GCM) e `DecodificarChaveAES`.
  - `metrics/`: Contadores `sync/atomic` e histogramas Prometheus (`/metrics`).
  - `httpx/`: `SecurityHeadersMiddleware`, `CORSMiddleware`, `MaxBodyBytesMiddleware`, `RequestLoggerMiddleware`, `RateLimiter` (isolado por `tenant_id + IP` com eviction por TTL) e `PostJSONComRetry`.
- `internal/auth/`: `Usuario`, login JWT HS256 (`POST /auth/login`), `bcrypt`, troca de senha, gestão de equipe (`/equipe/usuarios`), `/integracoes/chaves`, `RBACMiddleware`, `TenantKeyMiddleware` e `RequireRoles`.
- `internal/outbox/`: `OutboxEvent`, `RegistrarEventoTx`, `Repository` e `Worker` assíncrono com retries e métricas.
- `internal/pedidos/`: CRUD de pedidos, `faturamentoCache` isolado por tenant, Webhooks HMAC (`generic`/`shopify`/`woocommerce`), importação CSV (5 MB, int64 centavos) e captura via SDK (`/eventos/pedido`).
- `internal/analytics/`: `BuscaWorker` assíncrono em canal com buffer, tendências de busca (`/analytics/tendencias`) e Relatório Executivo consolidado (`/analytics/relatorio`).
- `internal/marketplaces/`: OAuth anti-CSRF (Mercado Livre e Shopee), webhooks oficiais e perguntas de anúncios ML — depende apenas das interfaces `PedidoIngestor` e `SugestorPerguntaIA`.
- `internal/ia/`: `ai_client.go` (preserva `extra_content`/`thought_signature` e faz *fail-fast* sem backoff em `429` com `GenerateRequestsPerDay`/`PerDay` pulando para `LLM_FALLBACK_MODEL`), `agent.go` + `SemanticCache` isolado por tenant, RAG híbrido (`rag.go`), servidor MCP (`:8081`, `mcp.go`) e handlers SSE (`handler.go`) — depende apenas da porta `LojaToolsPort` (nunca importa `gorm.DB`).
- `internal/app/`: *Composition Root* (`app.go`, `adapters.go`) conectando todos os módulos, expondo `/health`, `/health/live` e `/health/ready` (`PingContext` 2s), orquestrando graceful shutdown (`HTTP -> MCP -> BuscaWorker + OutboxWorker -> PostgreSQL`) e abrigando a suíte de testes HTTP/E2E e `integration_postgres_test.go` (`//go:build integration`).

### `etl_rag/`
- `chunker.py`: Extração de PDF/MD/TXT, chunking com overlap, `--tenant-id` obrigatório e idempotência via `SHA-256(tenant_id:texto)`.
- `buscador.py`: Busca híbrida (`pgvector` com `gemini-embedding-001` de 3072 dimensões + FTS) filtrada estritamente por `--tenant-id`.
- `testes_vetor.py`, `avaliar_rag.py` e `golden_dataset.json`: Scripts e dataset de avaliação do RAG.
- `test_rag.py`: Testes unitários em `unittest` incluindo isolamento multi-tenant.

## Convenções de Desenvolvimento
- Sempre propague `context.Context` até os repositórios e chame `tenant.ExigirTenantID(ctx)` antes de qualquer query SQL.
- Mantenha o grafo de imports acíclico: `internal/platform/*` não importa domínios; `internal/ia` não importa `gorm.DB`; apenas `internal/app` conecta módulos concretos.
- Nunca retorne erro de banco diretamente para o LLM — retorne JSON estruturado (`{"erro": "..."}`).
- Após alterar handlers ou DTOs HTTP em `api_gin/`, regenere o Swagger (`swag init -g cmd/api/main.go -o docs --parseDependency --parseInternal`).
- Antes de concluir qualquer alteração, execute e valide todos os checks abaixo.

## Comandos de Validação
```bash
# Go (dentro de api_gin/)
go vet ./...
go build ./...
go test -race -count=1 ./...

# Front-end (web/ e landing/)
npm run build

# Python (dentro de etl_rag/)
python -m py_compile chunker.py buscador.py testes_vetor.py avaliar_rag.py test_rag.py
python -m unittest test_rag.py -v
```
