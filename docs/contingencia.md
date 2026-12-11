# Runbook de Contingência e Recuperação — GA Tech

Guia operacional de resposta rápida para incidentes em produção (Meta de RTO < 15 min).

---

## 1. API fora do ar ou migração de emergência (< 15 min)
- **Sintoma:** `GET /health/ready` retorna `503` ou timeout; painel exibe banner *"Reconectando ao servidor"*.
- **Proteção automática já ativa:**
  - `loja-tracker.js` enfileira buscas e pedidos em `localStorage` (`gatech_sdk_queue`, até 20 itens / 24h) e drena assim que a API voltar.
  - Webhooks de marketplaces retentam entregas e o `MarketplaceSyncWorker` (`MARKETPLACE_SYNC_INTERVAL`) reconcilia pedidos perdidos de forma idempotente por `(tenant_id, external_id)`.
- **Ação de recuperação (subir em provedor reserva — Render, Fly.io ou Railway):**
  1. Aponte o serviço Docker para `api_gin/Dockerfile` (compila `./cmd/api`).
  2. Configure as mesmas variáveis de ambiente (`DATABASE_URL`, `GIN_MODE=release`, `JWT_SECRET`, `APP_ENCRYPTION_KEY`, `GEMINI_API_KEY`, `API_AUTH_KEY`, `API_AUTH_KEYS`, `TENANT_PUBLIC_KEYS`, `WEBHOOK_SECRET`, `WEBHOOK_SECRETS`, `CORS_ALLOWED_ORIGINS`).
  3. Valide `GET https://<nova-url>/health/ready` (`200 {"status":"READY"}`).
  4. Atualize `VITE_API_URL` no painel `web/` (Vercel/Cloudflare Pages) ou redirecione o DNS do domínio da API.

---

## 2. Banco de dados indisponível ou corrompido
- **Opção A — Point-in-Time Recovery (Neon / provedor gerenciado):**
  1. Crie um *branch* ou *restore point* anterior ao incidente no painel do Neon.
  2. Atualize `DATABASE_URL` na API e reinicie o serviço.
  3. Confirme `GET /health/ready` → `200 READY`.
- **Opção B — Restore via `pg_restore` a partir de backup lógico:**
  1. Gere backups periódicos com `./scripts/backup_db.sh` (Linux/macOS) ou `.\scripts\backup_db.ps1` (Windows).
  2. Para restaurar em um banco limpo:
     ```bash
     pg_restore --clean --if-exists --no-owner --dbname="$DATABASE_URL" backups/backup_YYYYMMDD_HHMMSS.dump
     ```
  3. Suba a API: as migrations (`0001..0010`) são idempotentes e validam o schema automaticamente no startup.

---

## 3. Vazamento de segredo (Rotação de Credenciais)
1. **`JWT_SECRET` (mín. 32 chars em `release`):** gere nova chave aleatória (`openssl rand -hex 32`), atualize a env e reinicie a API. Todos os JWTs antigos são invalidados imediatamente (usuários fazem novo login).
2. **`WEBHOOK_SECRETS` / `WEBHOOK_SECRET`:** atualize o segredo no provedor (Shopify/WooCommerce/generic) e na env da API; reinicie.
3. **`TENANT_PUBLIC_KEYS`:** troque o par `nova_chave:tenant_id` na env, reinicie e atualize `data-tenant-key` na tag `<script>` do site do cliente.
4. **`APP_ENCRYPTION_KEY` (32 bytes AES-256-GCM):** usada para criptografar tokens OAuth de Mercado Livre/Shopee. Ao rotacionar, atualize a chave na env, reinicie a API e peça ao cliente para clicar em **Reconectar Conta** na aba Integrações (os novos tokens serão salvos com a nova chave).

---

## 4. Queda ou cota do Gemini (`503` / `429`)
- **Comportamento esperado:**
  - Pedidos, webhooks, CSV, faturamento, tendências de busca e relatório executivo **continuam 100% operacionais** (degradação graciosa).
  - Em `429` de cota diária (`GenerateRequestsPerDay`/`PerDay`), a API faz *fail-fast* sem backoff e redireciona automaticamente para `LLM_FALLBACK_MODEL`.
- **Ação:** configure `LLM_FALLBACK_MODEL=gemini-2.5-flash-lite` (ou outro modelo disponível) nas variáveis de ambiente e reinicie se ainda não estiver definido.

---

## 5. Monitoramento Proativo (UptimeRobot)
- Crie um monitor **HTTP(s)** no UptimeRobot apontando para:
  - **URL:** `https://<api-url>/health/ready`
  - **Intervalo:** `5 minutos`
  - **Keyword esperada:** `READY`
  - **Alertas:** e-mail + WhatsApp/Telegram/Slack da equipe GA Tech.
- Opcionalmente, mantenha um segundo monitor em `/health/live` para distinguir queda de processo HTTP de indisponibilidade do PostgreSQL.
