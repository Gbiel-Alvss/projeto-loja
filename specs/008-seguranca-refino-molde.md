# Spec 008 — Segurança (Hardening), Refino (Outbox Worker) e Molde (Onboarding)

## 1. Objetivo
Endurecer a API para exposição em produção, eliminar pendências acumuladas na tabela `outbox_events` com um worker dedicado e empacotar o produto (painel em modo produção + script de onboarding) para implantar rápido e com segurança em novos clientes.

---

## 2. Regras e Invariantes (Não Quebrar)
- **SSE protegido contra timeout:** Ao configurar timeouts no `http.Server` (`ReadHeaderTimeout`, `IdleTimeout`), **não** aplicar `WriteTimeout` curto global que corte conexões longas de streaming em `POST /ia/perguntar/stream` e `GET /sse`.
- **Ordem do Graceful Shutdown:** Em `main.go`, encerrar `BuscaWorker` **e** `OutboxWorker` antes de fechar a conexão com o PostgreSQL.
- **Zero segredos versionados:** O script de onboarding gera `.env` localmente para cada cliente usando aleatoriedade criptográfica e nunca commita chaves reais no repositório.

---

## 3. Parte 1 — Segurança e Hardening (`api_gin/`, `.github/workflows/ci.yml`)

### 3.1. Headers de Segurança e Limite de Payload (`handlers.go`, `main.go`)
- Criar `securityHeadersMiddleware` aplicando em todas as respostas HTTP:
  - `X-Content-Type-Options: nosniff`
  - `X-Frame-Options: DENY`
  - `Referrer-Policy: strict-origin-when-cross-origin`
  - `Permissions-Policy: geolocation=(), microphone=(), camera=()`
- Configurar `http.Server` explícito em `main.go` (em vez de `router.Run()` direto) com `ReadHeaderTimeout: 10 * time.Second` e `IdleTimeout: 60 * time.Second`.
- Aplicar limite de corpo de `1 MB` (`http.MaxBytesReader`) nas rotas JSON padrão (preservando o limite de `5 MB` em `POST /pedidos/importar-csv`), retornando `413 Request Entity Too Large` se excedido.

### 3.2. Scanner de Vulnerabilidades na CI (`.github/workflows/ci.yml`)
- No job Go: adicionar `govulncheck ./...` (`golang.org/x/vuln/cmd/govulncheck`).
- No job `web-frontend`: adicionar `npm audit --omit=dev --audit-level=high` (ou etapa dedicada sem quebrar por avisos baixos).

---

## 4. Parte 2 — Refino: Outbox Worker e Métricas (`api_gin/`)

### 4.1. `outbox_worker.go` + Migration `0008_outbox_status` (se necessário)
- Garantir colunas de controle na tabela `outbox_events` (`status VARCHAR(20) NOT NULL DEFAULT 'pendente'`, `tentativas INT NOT NULL DEFAULT 0`, `ultimo_erro TEXT`, `processado_em TIMESTAMP`).
- Criar `OutboxWorker` com loop controlado por `context.Context` + ticker configurável (`OUTBOX_POLL_INTERVAL`, padrão `5s`) e método `Encerrar()` para shutdown limpo:
  - Busca lote de eventos `'pendente'` (ordenado por criação), preservando `tenant_id`.
  - Executa o processador/dispatcher injetado (padrão: log estruturado `slog.Info` de evento publicado; extensível para webhook de saída).
  - Em sucesso: atualiza `status = 'processado'` e `processado_em`.
  - Em erro: incrementa `tentativas`, grava `ultimo_erro` e marca `status = 'falhou'` ao atingir `OUTBOX_MAX_TENTATIVAS` (padrão `5`).

### 4.2. Observabilidade Operacional (`GET /metrics` ou `GET /health/metrics`)
- Expor endpoint de métricas operacionais (usando contadores `sync/atomic` sem expor dados sensíveis nem `tenant_id`s privados):
  - total de webhooks processados / duplicados,
  - total de retries `429`/`503` na IA,
  - tamanho atual do buffer do `BuscaWorker`,
  - quantidade de eventos `pendente` / `falhou` no `OutboxWorker`.

---

## 5. Parte 3 — Molde para Entrega ao Cliente (`web/`, `scripts/`)

### 5.1. Modo Produção vs. Demo no Painel Web (`web/`)
- Adicionar suporte a `VITE_DEMO_MODE` (padrão `"true"` em dev; `"false"` em produção):
  - Quando `VITE_DEMO_MODE=false`, ocultar as abas de simulação interna (**Simulador de Busca** e **Webhooks HMAC**), mantendo apenas a operação real do lojista (**Pedidos + Importar CSV**, **Relatório Executivo**, **Financeiro & Tendências**, **Chat IA** e **Instalar SDK**).

### 5.2. Script de Onboarding de Novo Cliente (`scripts/novo_cliente.ps1` e `scripts/novo_cliente.sh`)
- Script interativo/parametrizado que:
  1. Recebe o nome/identificador da loja (padrão `default` para instância dedicada).
  2. Gera chaves aleatórias criptograficamente seguras (`API_AUTH_KEYS` para `admin`, `marketing`, `financeiro`, `TENANT_PUBLIC_KEYS` e `WEBHOOK_SECRETS`).
  3. Cria o arquivo `.env.<cliente>` (sem sobrescrever arquivos existentes sem flag explícita).
  4. Exibe o passo a passo pronto para subir o ambiente (`docker compose up -d`) e rodar a carga inicial de políticas (`python chunker.py --tenant-id ...`).

---

## 6. Testes e Critérios de Aceite (`api_gin/hardening_test.go`)
1. **Segurança HTTP:** validar presença dos headers (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`) e retorno `413` para payload JSON > 1 MB (mantendo `/pedidos/importar-csv` aceitando até 5 MB).
2. **OutboxWorker:** validar processamento de evento `'pendente'` -> `'processado'`, incremento de `tentativas` e transição para `'falhou'` após erro repetido, além de shutdown limpo sem data race (`-race`).
3. **Métricas:** validar retorno de `GET /metrics` com contadores consistentes.
4. **Validação final:**
   - `cd api_gin && go vet ./... && go build ./... && go test -race -count=1 ./...`
   - `cd web && npm run build`
   - `cd etl_rag && python -m py_compile chunker.py buscador.py testes_vetor.py avaliar_rag.py test_rag.py && python -m unittest test_rag.py -v`