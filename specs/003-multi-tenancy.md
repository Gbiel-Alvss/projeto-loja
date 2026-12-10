# Spec 003: Isolamento Multi-Tenant (`tenant_id`)

## Objetivo
Permitir que múltiplas lojas compartilhem a mesma API, worker, cache, servidor MCP e banco PostgreSQL/pgvector com isolamento estrito de dados entre si.

## Requisitos Funcionais (RF)

- **RF01 (Entidade Tenant):** Criar tabela `tenants` (`id`, `nome`, `ativo`, `created_at`) com um tenant padrão de migração para preservar registros legados.
- **RF02 (Resolução Segura de `tenant_id`):**
  - Nas rotas autenticadas (`/faturamento`, `/analytics/tendencias`, `/ia/perguntar`, gestão de `/pedidos`), o `tenant_id` deve ser extraído do token/API Key no middleware de RBAC e propagado pelo `context.Context` — nunca aceito via JSON ou query param enviado pelo usuário.
  - Em `POST /eventos/busca` (ingestão vinda do site da loja), exigir um identificador público da loja (ex.: header `X-Tenant-Key` validado) antes de enfileirar no `BuscaWorker`.
- **RF03 (Escopo em Consultas e Escritas):** Todas as operações de `Pedido`, `EventoBusca`, `BuscarTendencias`, `ObterFaturamento` e busca vetorial no `pgvector` devem filtrar e gravar explicitamente com `tenant_id`.
- **RF04 (Isolamento em Tools e MCP):** As ferramentas `obter_faturamento`, `obter_tendencias_busca` e consulta RAG devem ler o `tenant_id` a partir do `context.Context` da sessão/requisição, nunca permitindo que a LLM escolha ou altere o `tenant_id` via argumento da tool.
- **RF05 (Isolamento de Cache e Rate Limit):**
  - `SemanticCache` deve compor a chave usando `tenant_id` + prompt/embedding, impedindo que uma loja receba resposta cacheada de outra.
  - `RateLimiter` deve contabilizar limites por `tenant_id` (ou `tenant_id` + IP).
- **RF06 (ETL Python Multi-Tenant):** O pipeline `etl_rag/` deve exigir `tenant_id` na ingestão, gravar `tenant_id` na tabela vetorial e incluir o `tenant_id` na chave de idempotência (`SHA-256`).

## Requisitos Não Funcionais (RNF)

- **RNF01 (Defesa em Profundidade):** Todo método do `repository` ligado a dados de loja deve validar que `tenantID != ""` no contexto; se ausente, deve abortar retornando erro antes de executar qualquer SQL.
- **RNF02 (Migrations Seguras):** Criar migration `0006_multi_tenancy.up.sql` / `.down.sql` usando `CREATE TABLE IF NOT EXISTS` e `ALTER TABLE ... ADD COLUMN IF NOT EXISTS`, adicionando `tenant_id` com índice em `pedidos`, `evento_buscas` e tabela de chunks vetoriais.
- **RNF03 (Performance):** Criar índices compostos com `tenant_id` primeiro nas consultas frequentes (ex.: `(tenant_id, created_at, termo)` em `evento_buscas`).

## Critérios de Aceite (Testes Obrigatórios)

- Pedidos, faturamento, tendências de busca e chunks RAG criados pelo `tenant_a` não podem aparecer em consultas do `tenant_b` (retornando `404` em `GET/PATCH/DELETE /pedidos/:id` cruzados).
- `SemanticCache` não deve retornar hit para `tenant_b` com pergunta idêntica já feita por `tenant_a`.
- `BuscaWorker` deve persistir o `tenant_id` correto de cada evento na fila concorrente.
- `go vet ./...`, `go build ./...` e `go test -v -race -count=1 ./...` passando 100%.