# Spec 012 — Plano de Contingência, Fila Offline no SDK e Runbook de Produção

## 1. Objetivo
Blindar a plataforma contra indisponibilidades temporárias (queda de API, *cold start* em PaaS, perda momentânea de webhook ou incidente no banco), garantindo que o cliente **nunca perca vendas/buscas**, não veja telas quebradas e tenha procedimento rápido de recuperação.

---

## 2. Regras e Invariantes (Não Quebrar)
- **Respeitar o Monólito Modular (`cmd/api` + `internal/*`):** Manter o grafo de dependências acíclico da Spec 011.
- **Ordem do Graceful Shutdown:** Encerrar HTTP -> MCP -> `BuscaWorker` + `OutboxWorker` + `MarketplaceSyncWorker` -> fechar PostgreSQL.
- **Zero impacto na loja do cliente:** Qualquer falha de `localStorage` (ex: modo privado/quota cheia) no `loja-tracker.js` deve ser absorvida silenciosamente com `try/catch`.
- **Zero segredos versionados:** Os scripts de backup leem `DATABASE_URL` do ambiente e nunca gravam dumps dentro do Git (adicionar `backups/` ao `.gitignore`).

---

## 3. Parte 1 — Fila Offline com Retry no SDK (`api_gin/sdk/loja-tracker.js`)
- Adicionar uma fila persistente enxuta em `localStorage` (chave `gatech_sdk_queue`, limite máximo de **20 eventos**, TTL de **24 horas**):
  - Quando `POST /eventos/busca` ou `POST /eventos/pedido` falhar por erro de rede ou resposta transitória (`5xx` ou `429`), enfileirar `{ endpoint, payload, createdAt }`.
  - Se a resposta for erro permanente (`400` ou `401`), descartar sem reenviar em loop.
  - Drenar a fila automaticamente ao carregar o script, quando o navegador disparar o evento `window.addEventListener('online', ...)` e antes de novos envios, removendo cada item após retorno `2xx`.
- Atualizar teste de SDK em `api_gin/internal/app/` validando que `GET /sdk/loja-tracker.js` contém a fila offline (`gatech_sdk_queue`, `localStorage`, `online`).

---

## 4. Parte 2 — Banner de Reconexão / Cold Start no Painel (`web/`)
- No `web/src/api.ts` e `App.tsx` (seguindo `aave-pro-painel-ui` Dark Pro):
  - Detectar falhas de conexão / `503` (incluindo *cold start* do Render) sem deslogar o usuário nem perder o estado da tela.
  - Exibir um banner discreto no topo da área principal: *"Reconectando ao servidor — seus dados estão seguros. Tentando novamente..."* com botão **"Tentar agora"**.
  - Executar polling leve em `GET /health/ready` com backoff progressivo (`3s -> 6s -> 12s`) e remover o banner automaticamente assim que voltar `200 READY`.

---

## 5. Parte 3 — Worker de Reconciliação Periódica de Marketplaces (`api_gin/`)
- Em `internal/marketplaces/` e wired no `internal/app/app.go`:
  - Quando `MARKETPLACE_SYNC_INTERVAL > 0`, iniciar `MarketplaceSyncWorker` que percorre conexões ativas (ML/Shopee) no intervalo configurado, sincronizando pedidos recentes de forma idempotente por `(tenant_id, external_id)` para recuperar qualquer webhook perdido durante quedas.
  - Expor `Encerrar()` sincronizado com `sync.WaitGroup` no graceful shutdown antes de fechar o banco.
  - Adicionar teste unitário validando disparo periódico + encerramento limpo sem data race (`-race`).

---

## 6. Parte 4 — Backup Automatizado e Runbook (`scripts/`, `docs/contingencia.md`)
- Criar `scripts/backup_db.ps1` e `scripts/backup_db.sh`:
  - Executam `pg_dump --format=custom --no-owner` usando `DATABASE_URL`, salvam em `backups/backup_YYYYMMDD_HHMMSS.dump` (adicionando `backups/` ao `.gitignore`) e imprimem o comando pronto de restauração (`pg_restore`) e exemplo opcional de upload para Cloudflare R2/S3.
- Criar **`docs/contingencia.md`** (Runbook objetivo de 1 página) cobrindo:
  1. **API fora do ar / migração de emergência** (subir `api_gin/Dockerfile` em provedor reserva em < 15 min).
  2. **Banco de dados indisponível ou corrompido** (snapshot Neon + restore via `pg_restore`).
  3. **Vazamento de segredo** (procedimento exato para rotacionar `JWT_SECRET`, `WEBHOOK_SECRETS`, `TENANT_PUBLIC_KEYS` e `APP_ENCRYPTION_KEY`).
  4. **Queda ou cota do Gemini (`503`/`429`)** (confirmação de degradação graciosa + `LLM_FALLBACK_MODEL`).
  5. **Monitoramento proativo** (setup do UptimeRobot em `/health/ready`).

---

## 7. Critérios de Aceite
Validar tudo com exit code `0`:
1. `cd api_gin && go vet ./... && go build ./... && go test -race -count=1 ./...`
2. `cd web && npm run build`
3. `cd landing && npm run build`
4. `cd etl_rag && python -m py_compile chunker.py buscador.py testes_vetor.py avaliar_rag.py test_rag.py && python -m unittest test_rag.py -v`
5. Validar sintaxe de `scripts/backup_db.ps1`.