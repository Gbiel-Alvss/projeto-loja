# AGENTS.md

Instruções para agentes de IA que trabalham neste repositório (`projeto_loja`).

## Visão Geral do Repositório

Monorepo composto por:

- `api_gin/`: API REST em Go (`Gin` + `GORM` + `PostgreSQL/pgvector`), integração com LLM via Tool Calling, servidor MCP sobre SSE/HTTP e documentação Swagger.
- `etl_rag/`: Pipeline ETL em Python 3 para extração de PDF/Markdown/TXT, chunking semântico por parágrafos/frases, controle de idempotência por `SHA-256` e geração de embeddings (`gemini-embedding-001`) para busca vetorial.
- `docker-compose.yml` / `Dockerfile`: Infraestrutura containerizada com PostgreSQL (`pgvector`) e build multi-stage da API Go.

## Arquitetura e Convenções (`api_gin/`)

Respeite a separação de responsabilidades e injeção de dependências:

- **Injeção de Dependência:** Não use variáveis globais para banco ou serviços. Instancie `Repository`, `Service` e `Handler` via structs/receivers e injete no `main.go`.
- **Camada de Dados (`repository`):** Única camada autorizada a usar `*gorm.DB` (PostgreSQL/`pgvector`), sempre propagando `context.Context` via `db.WithContext(ctx)` e usando paginação (`Limit`/`Offset`) em listagens.
- **Regras de Negócio (`service`):** Lógica pura em Go (valores monetários em `int64` centavos, validações de domínio). **Não** importe `net/http`, `gin` ou `encoding/json` nesta camada.
- **Camada HTTP (`handlers`):** Bind/validação (`binding`), propagação de `c.Request.Context()`, middlewares de autenticação, rate limiting e `X-Request-ID`, além de anotações Swagger.
- **Cliente LLM (`ai_client`):** Transporte HTTP de saída com `http.NewRequestWithContext`, `Timeout` explícito, `defer resp.Body.Close()` e retry com backoff em erros `429`/`503`.
- **Agente (`agent`) & MCP (`mcp_server`):** Loop de múltiplas ferramentas com limite máximo de iterações no agente e exposição padronizada via SSE/HTTP (`:8081`).
- **Lifecycle (`main.go`):** Fail-fast de configuração, logs estruturados (`log/slog`) e graceful shutdown com `http.Server` e `signal.NotifyContext`.

## Segurança Obrigatória

- Nunca exponha `GEMINI_API_KEY`, `DATABASE_URL`, chaves de autenticação ou `err.Error()` internos em respostas HTTP `500`.
- Nunca remova `.env`, `*.db` ou volumes de banco do `.gitignore`.
- Proteja rotas administrativas/custosas (`/faturamento`, `/ia/perguntar`) com middleware de autenticação e rate limiting.

## Comandos de Validação

Valide qualquer alteração antes de finalizar:

```powershell
# Infraestrutura (se testar integração)
docker compose up -d

# Na pasta api_gin/
go vet ./...
go build ./...
go test -v -race ./...

# Na pasta etl_rag/
py -m py_compile *.py
pytest -v

Ao testar endpoints manualmente no PowerShell, prefira Invoke-RestMethod ou Invoke-WebRequest com aspas simples no -Body.

Testes unitários de service e handlers devem usar SQLite em memória (:memory:) ou mocks injetados para não alterar o banco de desenvolvimento.