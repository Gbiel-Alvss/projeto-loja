A skill **test-runner** já foi atualizada com as novas verificações de Docker/Postgres, testes unitários/HTTP e pipeline Python.

Abaixo estão os arquivos completos e atualizados para você salvar no seu repositório:

---

### 1. `AGENTS.md` (raiz do projeto)

```markdown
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

```

* Ao testar endpoints manualmente no PowerShell, prefira `Invoke-RestMethod` ou `Invoke-WebRequest` com aspas simples no `-Body`.
* Testes unitários de `service` e `handlers` devem usar SQLite em memória (`:memory:`) ou mocks injetados para não alterar o banco de desenvolvimento.

```

---

### 2. `.agents/rules.md` (ou `RULES.md`)

```markdown
# Regras de Segurança do Projeto

## 1. Segredos e Variáveis de Ambiente
- Nunca escreva chaves de API (`GEMINI_API_KEY`), `DATABASE_URL`, tokens ou senhas no código-fonte.
- Mantenha `.env`, `*.db`, volumes locais e arquivos de IDE (`.idea/`, `.vscode/`) no `.gitignore`.
- Documente novas variáveis apenas no `.env.example` com valores vazios ou fictícios.
- Valide todas as variáveis obrigatórias no boot (`config.go`), abortando a inicialização caso alguma falte.

## 2. Autenticação, Rate Limit e Erros
- Exija autenticação (API Key ou JWT) nas rotas `/faturamento` e `/ia/perguntar`.
- Aplique rate limiting em `/ia/perguntar` para evitar abuso de cota da LLM.
- Nunca retorne `err.Error()` cru de banco, rede ou provedor de IA ao cliente em erros `500`; registre nos logs estruturados (`log/slog`) com `Request-ID` e devolva mensagem genérica ao cliente.
- Nunca registre segredos ou cabeçalhos `Authorization` nos logs.

## 3. Validação de Entrada e Banco de Dados
- Valide todo payload de entrada com struct tags (`binding:"required"`).
- Converta e valide parâmetros de rota/query (`id`, `page`, `limit`) antes de consultar o banco.
- Use exclusivamente queries parametrizadas do GORM com `WithContext(ctx)`; nunca concatene entrada do usuário em SQL.
- Oculte campos internos de banco das respostas JSON com `json:"-"`.
- Armazene e calcule valores financeiros em `int64` (centavos).

## 4. Rede, Contexto e Ciclo de Vida
- Propague `context.Context` até todas as chamadas externas (`http.NewRequestWithContext`) e queries (`db.WithContext`).
- Defina `Timeout` explícito em todo cliente HTTP (Go e `requests` no Python) e feche sempre `resp.Body.Close()`.
- Use graceful shutdown no servidor HTTP para não interromper requisições nem corromper conexões ao desligar.

## 5. Agentes de IA, Tool Calling e MCP
- Exponha apenas ferramentas estritamente necessárias ao escopo da loja no `agent` e no `mcp_server`.
- Mantenha limite máximo de iterações no loop de Tool Calling do agente.
- Proíba ferramentas que executem comandos de sistema operacional ou acessem arquivos arbitrários.

```

---

### 3. `README.md` (raiz do projeto)

```markdown
# API de Pedidos, Agente IA (Tool Calling), MCP & Pipeline RAG

Sistema de gestão de pedidos e faturamento em Go (**Gin** + **GORM** + **PostgreSQL/pgvector**), integrado a um agente de LLM com **Tool Calling**, um servidor **MCP (Model Context Protocol)** sobre SSE/HTTP e um pipeline ETL/RAG em **Python**.

## Arquitetura

- **API Go (`api_gin/`):** Estruturada com injeção de dependência entre `handlers`, `service`, `repository`, `ai_client`, `agent` e `mcp_server`. Inclui valores financeiros em centavos (`int64`), propagação de `context.Context`, logs estruturados (`log/slog`), `Request-ID`, rate limiting, autenticação, retry com backoff, graceful shutdown, Swagger e testes automatizados (`testing` e `httptest`).
- **Pipeline ETL/RAG (`etl_rag/`):** Scripts em Python para extração de PDF, Markdown e TXT, chunking por parágrafos/frases com overlap, deduplicação por hash `SHA-256` e geração de embeddings (`gemini-embedding-001`) persistidos no `pgvector`.

## Pré-requisitos

- Docker e Docker Compose
- Go 1.21+
- Python 3.12+
- Chave de API do Google Gemini (`GEMINI_API_KEY`)

## Como Rodar

1. Clone o repositório e crie o `.env` a partir do `.env.example`:
   ```env
   GEMINI_API_KEY=sua_chave_aqui
   DATABASE_URL=postgres://postgres:postgres@localhost:5432/loja?sslmode=disable
   API_AUTH_KEY=sua_chave_interna
   PORT=8080

```

2. Suba o banco PostgreSQL com `pgvector`:
```bash
docker compose up -d

```


3. Execute o pipeline ETL (opcional, para carregar documentos de políticas):
```bash
cd etl_rag
pip install -r requirements.txt
python chunker.py

```


4. Suba a API Go:
```bash
cd api_gin
go mod tidy
go run .

```



## Endpoints Principais

| Método | Rota | Porta | Descrição |
| --- | --- | --- | --- |
| `GET` | `/health` | `8080` | Verifica se a API está ativa. |
| `GET` | `/swagger/index.html` | `8080` | Documentação interativa OpenAPI/Swagger. |
| `POST` | `/pedidos` | `8080` | Cria um novo pedido com itens e calcula o frete. |
| `GET` | `/pedidos?page=1&limit=20` | `8080` | Lista pedidos com paginação e filtros. |
| `GET` | `/pedidos/:id` | `8080` | Busca um pedido específico pelo ID. |
| `PATCH` | `/pedidos/:id` | `8080` | Atualiza dados/status de um pedido. |
| `DELETE` | `/pedidos/:id` | `8080` | Cancela/remove um pedido. |
| `GET` | `/faturamento` | `8080` | Retorna totais de pedidos e faturamento (protegida). |
| `POST` | `/ia/perguntar` | `8080` | Consulta o agente de IA com Tool Calling e RAG (protegida + rate limit). |
| `GET` | `/sse` | `8081` | Canal SSE/HTTP do servidor MCP. |

## Testes

```bash
# Testes Go com detector de concorrência
cd api_gin
go test -v -race ./...

# Validação Python
cd etl_rag
python -m py_compile *.py
pytest -v

```

```

http://googleusercontent.com/action_card_content/58c0f8bd-09e2-480d-a64b-2123f3f8c3dd

```