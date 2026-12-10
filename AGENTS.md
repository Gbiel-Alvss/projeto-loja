# AGENTS.md

Instruções obrigatórias para agentes de IA que alteram este repositório (`projeto_loja`).

## Visão Geral

- `api_gin/`: API REST em Go (`Gin` + `GORM` + `PostgreSQL/pgvector`), worker assíncrono de busca (`BuscaWorker`), RBAC (`admin`, `marketing`, `financeiro`), integração LLM com Tool Calling, servidor MCP (SSE/HTTP) e documentação Swagger (`api_gin/docs/`).
- `etl_rag/`: Pipeline ETL em Python 3 para extração de PDF/Markdown/TXT, chunking semântico, deduplicação por `SHA-256` e embeddings (`gemini-embedding-001`) no `pgvector`.
- `specs/`: Especificações técnicas de funcionalidades. Leia a spec correspondente antes de implementar novas features.

## Regras Críticas de Arquitetura (Não Quebrar)

1. **Injeção de Dependência:** Não introduza variáveis globais para banco, cache, worker ou serviços. Instancie via structs/interfaces e injete no `main.go`.
2. **Separação de Camadas:**
   - `handlers`: Apenas HTTP (`Gin`), bind/validação (`binding`), propagação de `c.Request.Context()`, RBAC e anotações Swagger.
   - `service`: Regras de negócio puras em Go (valores monetários em `int64` centavos). **Nunca** importe `net/http`, `gin` ou `encoding/json` nesta camada.
   - `repository`: Único acesso ao `*gorm.DB` (PostgreSQL/`pgvector`), usando `db.WithContext(ctx)`, paginação (`Limit`/`Offset`) e `Scan` para projeções analíticas (`TendenciaResultado`).
   - `ai_client`: Apenas transporte HTTP para a LLM com `http.NewRequestWithContext`, timeout, `defer resp.Body.Close()` e retry com backoff.
   - `agent` & `mcp_server`: Loop de Tool Calling com limite de iterações; toda tool com parâmetros (ex.: `obter_tendencias_busca`) deve fazer `json.Unmarshal` de `Arguments` com validação e defaults seguros.
3. **Ordem do Graceful Shutdown (`main.go`):**
   - **Nunca** inverta a ordem de desligamento: primeiro pare o servidor HTTP, depois chame `Encerrar()` no `BuscaWorker` (drenando toda a fila em buffer para o banco), e **somente por último** feche a conexão com o PostgreSQL.
4. **Comportamento do `BuscaWorker`:**
   - O enfileiramento em `POST /eventos/busca` **nunca pode bloquear** a requisição HTTP: mantenha `select` com `default` descartando sob pico com `slog.Warn`.
   - Normalize `Termo` (`TrimSpace` + `ToLower`) e descarte termos vazios ou envios pós-shutdown com segurança (sem panic em canal fechado).
5. **RBAC e Contratos de Rota:**
   - Preserve o isolamento de papéis: `/faturamento` aceita apenas `financeiro` e `admin`; `/analytics/tendencias` aceita apenas `marketing` e `admin`; rotas sem token válido retornam `401`, papel sem permissão retorna `403`.
   - `POST /eventos/busca` deve responder `202 Accepted` (com `max=100` em `termo` e `RateLimiter` ativo).
6. **Migrations e Swagger:**
   - Nunca altere migrations já aplicadas sem compatibilidade (`ADD COLUMN IF NOT EXISTS` / `CREATE TABLE IF NOT EXISTS`). Novas alterações de schema exigem nova migration sequencial (`0006_...`).
   - Ao alterar rotas, parâmetros ou DTOs nos handlers, regenere os arquivos do Swagger em `api_gin/docs/`.

## Validação Obrigatória Após Qualquer Edição

Nenhum agente pode dar uma tarefa como concluída sem executar e passar sem erros em:

```powershell
# Na pasta api_gin/
go vet ./...
go build ./...
go test -v -race -count=1 ./...

# Na pasta etl_rag/
py -m py_compile *.py
Nunca remova nem quebre testes existentes em busca_worker_test.go, busca_repository_test.go, busca_handlers_test.go e agent_test.go.

Testes unitários/handlers não devem depender de container externo nem alterar o banco de desenvolvimento (use SQLite :memory: ou mocks).