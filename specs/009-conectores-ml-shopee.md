# Spec 009 — Conectores Automáticos de Marketplaces (Mercado Livre & Shopee)

## 1. Objetivo
Automatizar a entrada de pedidos do **Mercado Livre** e da **Shopee** via OAuth + Webhooks oficiais (eliminando a necessidade de importar CSV manualmente no dia a dia) e adicionar o fluxo de **Sugestão de Respostas com IA** para perguntas de anúncios no Mercado Livre — tudo 100% testável localmente com servidores HTTP mockados antes da homologação de produção.

---

## 2. Regras de Segurança e Invariantes (Não Quebrar)
- **Tokens criptografados em repouso:** `access_token` e `refresh_token` devem ser criptografados com **AES-256-GCM** usando `APP_ENCRYPTION_KEY` antes de gravar no PostgreSQL. Nunca retornar nem logar tokens em texto puro.
- **Anti-CSRF no OAuth:** O parâmetro `state` da URL de autorização deve ser assinado com HMAC (contendo `tenant_id` + timestamp de expiração, ex: 10 min) e validado em tempo constante no callback.
- **Isolamento Multi-Tenant:** Webhooks oficiais de marketplace nunca confiam em `tenant_id` vindo do payload — o `tenant_id` é resolvido no banco pelo `seller_id` (`user_id` no ML / `shop_id` na Shopee) da tabela `marketplace_conexoes`.
- **Segurança no RAG de Perguntas ML:** A geração de sugestão de resposta para perguntas de anúncios **nunca** pode ter acesso a tools financeiras ou administrativas (`obter_faturamento`, `obter_relatorio_executivo`); usar exclusivamente contexto de políticas/catálogo do tenant.
- **Idempotência e Centavos:** Pedidos vindos de ML e Shopee entram no mesmo fluxo transacional idempotente por `(tenant_id, external_id)` com `int64` centavos e `canal` preenchido como `"mercado_livre"` ou `"shopee"`.

---

## 3. Parte 1 — Migrations e Criptografia (`api_gin/`)

### 3.1. Migration `0009_marketplace_conexoes` (`.up.sql` / `.down.sql`)
- Tabela `marketplace_conexoes`:
  - `id`, `tenant_id`, `provedor` (`mercado_livre` | `shopee`), `seller_id`, `access_token_enc`, `refresh_token_enc`, `expires_at`, `ativo`, `created_at`, `updated_at`.
  - Índice único `(tenant_id, provedor)` e índice `(provedor, seller_id)` para lookup rápido nos webhooks.
- Tabela `marketplace_perguntas`:
  - `id`, `tenant_id`, `provedor`, `external_question_id`, `item_id`, `pergunta`, `sugestao_ia`, `resposta_final`, `status` (`pendente` | `respondida` | `descartada`), `created_at`, `respondida_em`.
  - Índice único `(tenant_id, provedor, external_question_id)`.

### 3.2. Criptografia (`crypto_tokens.go`) e Config (`config.go`, `.env.example`)
- Adicionar variáveis em `config.go` e `.env.example`:
  - `APP_ENCRYPTION_KEY` (32 bytes em hex/base64 para AES-256-GCM)
  - `ML_CLIENT_ID`, `ML_CLIENT_SECRET`, `ML_REDIRECT_URI`, `ML_API_BASE_URL` (padrão `https://api.mercadolibre.com`)
  - `SHOPEE_PARTNER_ID`, `SHOPEE_PARTNER_KEY`, `SHOPEE_REDIRECT_URI`, `SHOPEE_API_BASE_URL`
  - `MARKETPLACE_SYNC_INTERVAL` (opcional, padrão `0` = desabilitado até ativar)
- Implementar `EncryptToken` / `DecryptToken` (AES-256-GCM com nonce aleatório por criptografia).

---

## 4. Parte 2 — OAuth, Clientes HTTP e Webhooks (`api_gin/marketplaces.go`)

### 4.1. Fluxo OAuth e Gestão de Conexões (`admin`)
- `GET /integracoes/marketplace/:provedor/oauth-url`: retorna `{"url": "..."}` com `state` assinado contendo `tenant_id` e expiração.
- `GET /integracoes/marketplace/:provedor/callback`: valida `state` (rejeita expirado/adulterado com `400`/`401`), troca `code` por tokens via cliente HTTP injetável, criptografa e salva em `marketplace_conexoes`.
- `GET /integracoes/marketplace/status`: retorna lista de provedores com `{provedor, conectado, seller_id, expires_at}` (sem tokens!).
- `POST /integracoes/marketplace/:provedor/sincronizar`: busca pedidos recentes do tenant na API do marketplace (renovando o token automaticamente se expirado) e grava idempotentemente.

### 4.2. Webhooks Oficiais de Marketplaces
- **`POST /webhooks/marketplace/mercado_livre`:**
  - Recebe notificação (`topic`, `resource`, `user_id`), resolve `tenant_id` via `seller_id = user_id`.
  - Se `topic == "orders_v2"`: busca detalhes do pedido via `MLClient`, converte total para `int64` centavos e grava via `ProcessarPedidoWebhook` (`canal = "mercado_livre"`).
  - Se `topic == "questions"`: busca texto da pergunta, gera `sugestao_ia` usando apenas o RAG de políticas do tenant (sem tools financeiras; se a IA retornar `503`, salva a pergunta mesmo assim com `sugestao_ia = ""`) e persiste em `marketplace_perguntas`.
- **`POST /webhooks/marketplace/shopee`:**
  - Valida assinatura HMAC-SHA256 da Shopee em tempo constante (`hmac.Equal`) sobre `rawBody`, resolve `tenant_id` via `shop_id`, consulta detalhes do pedido via `ShopeeClient` e grava via `ProcessarPedidoWebhook` (`canal = "shopee"`).

### 4.3. Aprovação de Perguntas do Mercado Livre
- `GET /marketplace/perguntas` (`admin` ou `marketing`): lista perguntas pendentes/respondidas do tenant.
- `POST /marketplace/perguntas/:id/aprovar` (`admin` ou `marketing`): permite editar a `resposta_final`, envia para a API do ML (ou mock) e marca `status = "respondida"`.
- Regenerar Swagger em `api_gin/docs/`.

---

## 5. Parte 3 — Painel Web (`web/`)
- Na aba **Integrações**:
  - Cards **"Mercado Livre"** e **"Shopee"** exibindo status (`Conectado` / `Não conectado`), `seller_id`, botão **"Conectar Conta"** (abre fluxo OAuth) e botão **"Sincronizar Pedidos"**.
  - Bloco **"Perguntas de Anúncios (Mercado Livre)"**: lista perguntas pendentes com a sugestão pré-preenchida pela IA em campo editável e botão **"Aprovar e Responder"**.

---

## 6. Testes e Critérios de Aceite (`api_gin/marketplace_test.go`)
1. **Criptografia:** round-trip AES-256-GCM e rejeição com chave incorreta.
2. **OAuth & Anti-CSRF:** `state` válido vincula ao `tenant_id` correto e salva tokens criptografados; `state` adulterado ou expirado é rejeitado.
3. **Webhooks com `httptest.NewServer` (sem chamadas reais):**
   - ML `orders_v2`: cria pedido com `canal = "mercado_livre"` e ignora reenvio duplicado (`200`).
   - ML `questions`: persiste pergunta isolada por tenant com sugestão RAG (e sobrevive a falha `503` da IA salvando a pergunta).
   - Shopee: rejeita HMAC inválido (`401`) e importa pedido com `canal = "shopee"` com HMAC válido.
4. **Isolamento Multi-Tenant:** `tenant_b` não vê conexões nem perguntas de `tenant_a`.
5. **Validação completa:**
   - `cd api_gin && go vet ./... && go build ./... && go test -race -count=1 ./...`
   - `cd web && npm run build`
   - `cd etl_rag && python -m py_compile chunker.py buscador.py testes_vetor.py avaliar_rag.py test_rag.py && python -m unittest test_rag.py -v`