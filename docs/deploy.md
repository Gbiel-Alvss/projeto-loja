# Guia de Deploy em Produção com HTTPS

Este guia descreve como publicar o backend Go (`api_gin/`), o banco PostgreSQL com `pgvector` e o painel web (`web/`) em produção com HTTPS automático na borda.

---

## 1. Banco de Dados (PostgreSQL + `pgvector`)

Provisione uma instância gerenciada de **PostgreSQL 16+** com suporte à extensão `pgvector` (ex.: Railway Postgres + pgvector, Render Postgres, Supabase ou Neon).

- Copie a string de conexão (`DATABASE_URL`), preferencialmente com `sslmode=require` em produção.
- As migrations SQL em `api_gin/migrations/` (`0001_initial_schema` até `0006_multi_tenancy`) são aplicadas automaticamente de forma idempotente no boot da API Go.

---

## 2. Backend Go (`api_gin/`)

O [Dockerfile](../api_gin/Dockerfile) usa build multi-stage (`golang:1.26-alpine` → `gcr.io/distroless/static-debian12:nonroot`) com `GIN_MODE=release` e respeita a variável `PORT` injetada pelo PaaS.

### Opções de PaaS com HTTPS automático
- **Railway:** Conecte o repositório, defina *Root Directory* como `api_gin` e deixe o Railway detectar `api_gin/Dockerfile`.
- **Render (Web Service Docker):** Conecte o repositório, *Root Directory* `api_gin`, *Dockerfile Path* `./Dockerfile` e *Health Check Path* `/health`.
- **Fly.io:** Execute `fly launch` dentro de `api_gin/` configurando `http_checks` apontando para `/health`.

### Variáveis de Ambiente Obrigatórias (somente no painel do provedor)

| Variável | Exemplo / Descrição |
| --- | --- |
| `GIN_MODE` | `release` |
| `PORT` | Injetada automaticamente pelo PaaS (fallback `8080`) |
| `DATABASE_URL` | `postgres://user:pass@host:5432/projeto_loja?sslmode=require` |
| `GEMINI_API_KEY` | Chave da Google AI Studio |
| `API_AUTH_KEY` | Chave admin principal do tenant `default` |
| `API_AUTH_KEYS` | `chave-a-adm:tenant_a:admin,chave-a-mkt:tenant_a:marketing,chave-b-adm:tenant_b:admin` |
| `TENANT_PUBLIC_KEYS` | `pub-key-a:tenant_a,pub-key-b:tenant_b` |
| `WEBHOOK_SECRET` | Segredo HMAC-SHA256 para validação de `POST /pedidos` |
| `CORS_ALLOWED_ORIGINS` | URL HTTPS exata do painel web (ex.: `https://painel.seudominio.com`) — nunca use `*` |
| `RATE_LIMIT_IA_PER_MIN` | Ex.: `20` |
| `RATE_LIMIT_EVENTOS_PER_MIN` | Ex.: `120` |

> **Atenção para Streaming SSE:** o endpoint `POST /ia/perguntar/stream` já envia `X-Accel-Buffering: no`, `Cache-Control: no-cache` e `Content-Type: text/event-stream` para evitar buffering em proxies reversos HTTPS.

---

## 3. Front-end (`web/`)

O painel web não contém nenhum segredo no bundle (`API Key`, `X-Tenant-Key` e `Webhook Secret` são informados na UI e armazenados apenas em `sessionStorage`).

### Opção A — Hospedagem Estática (Cloudflare Pages ou Vercel)
- **Root Directory:** `web`
- **Build Command:** `npm run build`
- **Output Directory:** `dist`
- **Variável de ambiente de build:**
  - `VITE_API_URL=https://sua-api.up.railway.app` (URL HTTPS pública do backend)

### Opção B — Container Docker (Railway / Render)
- Use [web/Dockerfile](../web/Dockerfile) (multi-stage Node 22 → Nginx com fallback SPA em [web/nginx.conf](../web/nginx.conf)).
- Passe o build arg `VITE_API_URL=https://sua-api.up.railway.app`.

---

## 4. Checklist de Validação Pós-Deploy (HTTPS)

1. **Healthcheck:**
   ```bash
   curl -i https://sua-api.exemplo.com/health
   # Esperado: 200 OK {"status":"UP"}
   ```
2. **Identidade & RBAC:**
   ```bash
   curl -i -H "Authorization: Bearer SUA_CHAVE" https://sua-api.exemplo.com/auth/me
   # Esperado: 200 OK {"role":"admin","tenant_id":"default"}
   ```
3. **Streaming SSE em HTTPS:**
   ```bash
   curl -N -X POST https://sua-api.exemplo.com/ia/perguntar/stream \
     -H "Authorization: Bearer SUA_CHAVE" \
     -H "Content-Type: application/json" \
     -d '{"pergunta":"Qual o faturamento atual?"}'
   # Esperado: Content-Type: text/event-stream com eventos status, delta e done
   ```
4. **Painel Web:**
   - Acesse a URL HTTPS do front-end, confirme o selo **API Online**, informe sua API Key na barra superior e verifique os badges `tenant` e `role`, além do chat SSE renderizando token a token.
