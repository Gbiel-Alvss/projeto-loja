# AGENTS.md — Guia de Engenharia do `projeto_loja`

## Visão Geral
Plataforma multi-tenant de gestão de pedidos, analytics de busca e assistente de IA (Tool Calling + RAG híbrido + MCP) composta por:
- `api_gin/`: API REST e servidor MCP em Go (Gin, GORM, PostgreSQL/pgvector, Swagger).
- `etl_rag/`: Pipeline ETL e busca híbrida (vetorial + FTS) em Python 3.12+.
- `specs/`: Especificações técnicas das features (`002-tendencias-busca.md`, `003-multi-tenancy.md`).
- `.github/workflows/ci.yml`: Pipeline de CI (`go vet`, `go build`, `go test -race`, `py_compile`).

## Estrutura de Arquivos
### `api_gin/`
- `main.go`: Bootstrap, injeção de dependências, rotas HTTP (`:8080`), servidor MCP (`:8081`) e graceful shutdown (drena `BuscaWorker` antes de fechar o banco).
- `config.go`: Carregamento de variáveis de ambiente (`API_AUTH_KEYS` no formato `chave:tenant_id:role`, `TENANT_PUBLIC_KEY` / `TENANT_PUBLIC_KEYS`, `GEMINI_API_KEY`, `DATABASE_URL`).
- `tenant.go`: `AuthIdentity`, `defaultTenantID`, `ErrTenantObrigatorio`, `contextoComTenantID`, `tenantIDDoContexto` e `exigirTenantID`.
- `models.go`: Structs de domínio e HTTP (`Tenant`, `Pedido`, `EventoBusca`, `EventoBuscaRequest`, `TendenciaResultado`), com `TenantID` marcado como `json:"-"` nas structs de entrada/saída HTTP e valores monetários em `int64` (centavos).
- `repository.go`: Persistência GORM/SQL com `exigirTenantID(ctx)` obrigatório antes de qualquer SQL e filtro explícito por `tenant_id` em pedidos, outbox, sessões, RAG/FTS e tendências.
- `service.go`: Regras de negócio e `faturamentoCache` isolado por `tenant_id` (`map[string]FaturamentoResponse`).
- `handlers.go`: Handlers Gin, `authRBACMiddleware`, `tenantKeyMiddleware` (validação em tempo constante de `X-Tenant-Key`) e `rateLimitMiddleware` (isolado por `tenant_id + IP`).
- `busca_worker.go`: Worker assíncrono em canal com buffer; descarta eventos sem `TenantID` com `slog.Warn` e preserva `TenantID` no flush em lote.
- `ai_client.go`: Cliente OpenAI-compatible para `gemini-3.8-flash`, preservando `extra_content` (`thought_signature`) em chamadas multi-turno.
- `agent.go`: Orquestração do agente IA, `SemanticCache` indexado por `TenantID + SessionID + embedding` (`LimparTenant`) e tools lendo `tenant_id` apenas do `context.Context`.
- `mcp_server.go`: Servidor MCP SSE/HTTP (`:8081`) usando `server.WithSSEContextFunc` para extrair `tenant_id` da API Key HTTP.
- `migrations/`: Migrations SQL (`0001_initial_schema` até `0006_multi_tenancy`, criando tabela `tenants` com tenant `'default'`, `tenant_id` nas tabelas de negócio e índices compostos com `tenant_id` primeiro).
- `docs/`: Documentação Swagger/OpenAPI gerada (`docs.go`, `swagger.json`, `swagger.yaml`).
- `*_test.go`: Suíte unitária e de integração em SQLite `:memory:`, incluindo `multi_tenant_test.go`, `busca_worker_test.go`, `busca_repository_test.go`, `busca_handlers_test.go` e `agent_test.go`.

### `etl_rag/`
- `chunker.py`: Extração de PDF/MD/TXT, chunking com overlap, `--tenant-id` obrigatório e idempotência via `SHA-256(tenant_id:texto)`.
- `buscador.py`: Busca híbrida (`pgvector` com `gemini-embedding-001` de 3072 dimensões + FTS) filtrada estritamente por `--tenant-id`.
- `testes_vetor.py` e `avaliar_rag.py`: Scripts auxiliares de verificação e avaliação do RAG.
- `test_rag.py`: Testes unitários em `unittest` incluindo isolamento multi-tenant.

## Convenções de Desenvolvimento
- Sempre propague `context.Context` até o `repository.go`.
- Nunca retorne erro de banco diretamente para o LLM — retorne JSON estruturado (`{"erro": "..."}`).
- Após alterar handlers ou DTOs HTTP em `api_gin/`, regenere o Swagger (`swag init`).
- Antes de concluir qualquer alteração, execute e valide todos os checks abaixo.

## Comandos de Validação
```bash
# Go (dentro de api_gin/)
go vet ./...
go build ./...
go test -race -count=1 ./...

# Python (dentro de etl_rag/)
python -m py_compile chunker.py buscador.py testes_vetor.py avaliar_rag.py test_rag.py
python -m unittest test_rag.py -v