Salve o conteúdo abaixo em **`specs/011-monolito-modular-producao.md`**:

```markdown
# Spec 011 — Monólito Modular (Hexagonal Leve) e Prontidão de Produção

## 1. Objetivo
Refatorar `api_gin/` de um único `package main` para um **Monólito Modular por domínio (`cmd/api/` + `internal/`)** com fronteiras acíclicas via interfaces, adicionando `/health/live`, `/health/ready`, configuração de pool do PostgreSQL, *fail-fast* em `release` e corte rápido de retry para `429` de cota diária na IA — **sem alterar nenhum contrato HTTP existente**.

---

## 2. Regras e Invariantes (Não Quebrar)
- **Zero quebra de contrato HTTP:** Todas as rotas, status codes (`200`, `201`, `202`, `400`, `401`, `403`, `404`, `413`, `429`), headers de segurança, SSE, MCP (`:8081`), SDK (`/sdk/loja-tracker.js`) e compatibilidade com `web/` devem permanecer 100% idênticos.
- **Grafo de dependências sem ciclos (DAG):**
  - `internal/platform/*` não importa nenhum módulo de domínio.
  - Nenhum módulo de domínio importa `internal/httpapi` nem `cmd/api`.
  - `internal/ia` depende apenas de **interfaces** (Portas) para consultar faturamento, tendências, relatório e RAG — nunca de `gorm.DB` diretamente.
  - `internal/app` / `cmd/api/main.go` é o único *Composition Root* que instancia e conecta todos os módulos concretos.
- **Ordem do Graceful Shutdown preservada:** Encerrar HTTP server -> MCP server -> `BuscaWorker` + `OutboxWorker` -> fechar PostgreSQL.

---

## 3. Parte 1 — Estrutura de Diretórios (`api_gin/`)

```text
api_gin/
├── cmd/api/
│   └── main.go                 # Bootstrap mínimo chamando internal/app
├── docs/                       # Swagger regenerado apontando para cmd/api/main.go
├── migrations/                 # 0001..0010 (mantidas no mesmo caminho ou embutidas via go:embed)
└── internal/
    ├── platform/
    │   ├── config/             # LoadConfig + ValidateRelease (fail-fast)
    │   ├── tenant/             # AuthIdentity, contextoComTenantID, ExigirTenantID, ErrTenantObrigatorio
    │   ├── database/           # Conexão Postgres/SQLite + Pool (MaxOpen, MaxIdle, ConnMaxLifetime) + Migrations
    │   ├── crypto/             # EncryptToken/DecryptToken (AES-256-GCM)
    │   ├── metrics/            # Contadores sync/atomic
    │   └── httpx/              # securityHeaders, CORS, RateLimiter (TTL), MaxBodyBytes
    ├── auth/                   # Usuarios, Login JWT (HS256), bcrypt, Equipe, API_AUTH_KEYS, middlewares RBAC/TenantKey
    ├── pedidos/                # CRUD Pedidos, faturamentoCache, Webhooks HMAC, Importação CSV, SDK EventoPedido
    ├── analytics/              # BuscaWorker, Tendências de Busca, Relatório Executivo Híbrido
    ├── outbox/                 # OutboxWorker e repositório de outbox_events
    ├── marketplaces/           # OAuth ML/Shopee, Webhooks oficiais, Perguntas ML (dependendo de interfaces)
    ├── ia/                     # ai_client (com fail-fast em 429 diário), agent, SemanticCache, mcp_server
    └── app/                    # Composition Root (wiring de router Gin, rotas, SDK embed, health, shutdown)

```

*(Nota: o pacote `internal/app` pode conter o wiring do router e testes end-to-end/HTTP/integração, enquanto cada módulo em `internal/<domínio>` mantém seus próprios testes unitários focados.)*

---

## 4. Parte 2 — Melhorias de Produção

### 4.1. Healthchecks (`/health`, `/health/live`, `/health/ready`)

* Manter `GET /health` (`200 {"status":"UP"}`) por compatibilidade.
* Adicionar `GET /health/live` (`200 {"status":"LIVE"}`).
* Adicionar `GET /health/ready`: executa `sqlDB.PingContext(ctx)` com timeout de `2s`; retorna `200 {"status":"READY"}` se o banco responder ou `503 Service Unavailable {"status":"UNAVAILABLE"}` se o banco estiver fora do ar.

### 4.2. Pool do PostgreSQL e Fail-Fast em `release` (`internal/platform/config`, `database`)

* Adicionar em `config` e `.env.example`:
* `DB_MAX_OPEN_CONNS` (padrão `25`)
* `DB_MAX_IDLE_CONNS` (padrão `10`)
* `DB_CONN_MAX_LIFETIME_MINUTES` (padrão `30`)


* Em `GIN_MODE=release`, validar no startup e abortar com erro claro se `JWT_SECRET` tiver menos de 32 caracteres ou se `APP_ENCRYPTION_KEY` estiver ausente/inválida.

### 4.3. Fail-Fast em `429` de Cota Diária (`internal/ia`)

* No cliente Gemini (`ai_client`), quando a resposta for `429` e o corpo indicar esgotamento de cota diária (`PerDay` ou `GenerateRequestsPerDay`), **não** esperar backoff exponencial de dezenas de segundos: pular direto para `LLM_FALLBACK_MODEL` (se configurado) ou retornar o erro imediatamente.

---

## 5. Parte 3 — Atualização de Build, Docker, Docs e CI

* Atualizar `api_gin/Dockerfile` para compilar `./cmd/api` (`go build -o /app/server ./cmd/api`).
* Regenerar Swagger (`swag init -g cmd/api/main.go -o docs --parseDependency --parseInternal` ou equivalente sem erro).
* Atualizar `AGENTS.md` com a nova árvore `cmd/` + `internal/`.
* Garantir que `.github/workflows/ci.yml` continue passando com `go vet ./...`, `go build ./...`, `govulncheck ./...` e `go test -race -count=1 ./...` (e manter `//go:build integration` funcionando contra o Postgres).

---

## 6. Critérios de Aceite

1. Novos testes cobrindo:
* `GET /health/live` (`200`) e `GET /health/ready` (`200` conectado / `503` com banco fechado).
* `ValidateRelease` rejeitando `JWT_SECRET` curto em modo `release`.
* `ai_client` falhando rápido (sem dormir backoff) em `429` contendo `GenerateRequestsPerDay`.


2. Toda a suíte existente migrada e passando sem race:
* `cd api_gin && go vet ./... && go build ./... && go test -race -count=1 ./...`
* `cd web && npm run build`
* `cd landing && npm run build`
* `cd etl_rag && python -m py_compile chunker.py buscador.py testes_vetor.py avaliar_rag.py test_rag.py && python -m unittest test_rag.py -v`



```

