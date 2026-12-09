# Changelog

Todas as mudanças notáveis neste projeto serão documentadas neste arquivo.

## [Unreleased] - 2026-12-09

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
