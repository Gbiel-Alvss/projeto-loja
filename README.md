# projeto_loja

API REST multi-tenant em Go (Gin, GORM, PostgreSQL + `pgvector`) integrada a um servidor MCP, worker assíncrono de eventos de busca e pipeline de ETL/RAG em Python usando Gemini.

## Arquitetura e Recursos

- **API REST (`api_gin/`, porta `:8080`):** CRUD de pedidos, cálculo de faturamento com cache por tenant, ingestão assíncrona de eventos de busca (`BuscaWorker`), analytics de tendências, rate limiting por `tenant_id + IP` e documentação Swagger.
- **Isolamento Multi-Tenant (Spec 003):** `tenant_id` extraído exclusivamente de `API_AUTH_KEYS` (`chave:tenant_id:role`) ou `X-Tenant-Key`, guard obrigatório em todas as queries do repositório, caches isolados por tenant e resposta `404` em acessos cross-tenant.
- **Agente IA & MCP (`:8081`):** Tool calling com `gemini-3.8-flash`, `SemanticCache` isolado por tenant/sessão e servidor MCP SSE expondo tools como `obter_faturamento` e `obter_tendencias_busca`.
- **Pipeline ETL & RAG (`etl_rag/`):** Chunking semântico idempotente por tenant (`SHA-256(tenant_id:texto)`) e embeddings de 3072 dimensões via `gemini-embedding-001`.

## Pré-requisitos

- Go 1.24+ (testado com `golang:1.26` para `-race`)
- Python 3.12+
- Docker e Docker Compose (PostgreSQL + `pgvector`)
- Chave de API do Google AI Studio (`GEMINI_API_KEY`)

## Configuração (`.env`)

Copie `api_gin/.env.example` para `api_gin/.env` e configure as variáveis:

```env
DATABASE_URL=postgres://postgres:postgres@localhost:5432/projeto_loja?sslmode=disable
GEMINI_API_KEY=sua-chave-gemini
API_AUTH_KEY=chave-admin
WEBHOOK_SECRET=seu-segredo-hmac

# Formato: chave:tenant_id:role (separadas por vírgula)
API_AUTH_KEYS=chave-admin:default:admin,chave-mkt:default:marketing,chave-fin:default:financeiro

# Chave pública do tenant para ingestão em POST /eventos/busca (header X-Tenant-Key)
TENANT_PUBLIC_KEY=sua-chave-publica-tenant
# Para múltiplos tenants: TENANT_PUBLIC_KEYS=chave1:tenant_a,chave2:tenant_b
```

## Como Rodar

1. Suba o banco PostgreSQL com `pgvector`:
   ```bash
   docker compose up -d
   ```

2. Execute o pipeline ETL (opcional, para indexar documentos de políticas por tenant):
   ```bash
   cd etl_rag
   pip install -r requirements.txt
   python buscador.py --tenant-id default
   ```

3. Suba a API Go (as migrations SQL são aplicadas automaticamente no boot):
   ```bash
   cd api_gin
   go run .
   ```

## Endpoints Principais

| Método | Rota | Porta | Descrição |
| --- | --- | --- | --- |
| `GET` | `/health` | `8080` | Verifica se a API está ativa. |
| `GET` | `/metrics` | `8080` | Métricas Prometheus (latência HTTP, erros 4xx/5xx, erros LLM, tempo do agente). |
| `GET` | `/swagger/index.html` | `8080` | Documentação interativa OpenAPI/Swagger. |
| `POST` | `/pedidos` | `8080` | Cria um novo pedido com validação HMAC e idempotência por `external_id` (autenticada). |
| `GET` | `/pedidos?page=1&limit=20` | `8080` | Lista pedidos do tenant com paginação e filtros (autenticada). |
| `PATCH` | `/pedidos/:id` | `8080` | Atualiza status de um pedido do tenant (autenticada). |
| `DELETE` | `/pedidos/:id` | `8080` | Remove um pedido do tenant (autenticada). |
| `GET` | `/faturamento` | `8080` | Retorna totais de pedidos e faturamento do tenant (`financeiro` ou `admin`). |
| `POST` | `/eventos/busca` | `8080` | Enfileira evento de busca de forma assíncrona (`202 Accepted`, requer `X-Tenant-Key` + rate limit). |
| `GET` | `/analytics/tendencias` | `8080` | Consulta termos mais buscados do tenant (`marketing` ou `admin`). |
| `POST` | `/ia/perguntar` | `8080` | Consulta o agente de IA com Tool Calling, RAG e streaming SSE (`admin` + rate limit). |
| `GET` | `/sse` | `8081` | Canal SSE/HTTP do servidor MCP. |

## Testes e Validação

```bash
# Go (dentro de api_gin/)
go vet ./...
go build ./...
go test -v -race -count=1 ./...

# Front-end (dentro de web/)
npm ci
npm run build

# Python (dentro de etl_rag/)
python -m py_compile chunker.py buscador.py testes_vetor.py avaliar_rag.py test_rag.py
python -m unittest test_rag.py -v
```

## Deploy em Produção (HTTPS)

Consulte o guia completo em [docs/deploy.md](docs/deploy.md) com o passo a passo para PostgreSQL + `pgvector`, container Docker da API (`api_gin/Dockerfile`), hospedagem estática/container do painel (`web/Dockerfile`), variáveis obrigatórias e validação pós-deploy em HTTPS.
