# Spec 005 — Adaptador de Webhooks de Pedidos (HMAC + Idempotência + Outbox)

## 1. Objetivo
Permitir a entrada e atualização automática de pedidos vindos de plataformas de e-commerce (`generic`, `shopify`, `woocommerce`) através de webhooks autenticados com **HMAC-SHA256**, processamento **idempotente** por `(tenant_id, external_id)` e gravação transacional com `outbox_events` — além de um simulador de disparo assinado no painel `web/`.

---

## 2. Regras e Invariantes (Não Quebrar)
- **Validação em bytes crus (`rawBody`):** A assinatura HMAC deve ser calculada exatamente sobre os bytes recebidos no corpo HTTP antes de qualquer parse JSON (usando `http.MaxBytesReader`, ex: 1 MB, para evitar abuso de memória).
- **Comparação em tempo constante:** Sempre usar `hmac.Equal` na verificação da assinatura. Nunca logar segredos de webhook ou assinaturas brutas.
- **Isolamento Multi-Tenant:** `tenant_id` nunca vem do payload JSON do pedido. Ele é resolvido a partir da configuração de segredos do tenant (`WEBHOOK_SECRETS`) + header `X-Tenant-ID` (com fallback `'default'` se configurado), validado pela assinatura HMAC daquele tenant e propagado via `contextoComTenantID`.
- **Idempotência amigável a retries:** Reenvios do mesmo `(tenant_id, external_id)` sem mudança de estado devem retornar **`200 OK`** (`{"status":"duplicado"}`) sem duplicar registros nem retornar `4xx/5xx`.
- **Dinheiro em `int64` centavos:** Valores decimais enviados por plataformas externas (ex: `"199.90"`) devem ser convertidos para `int64` centavos sem usar `float64` para soma/armazenamento.

---

## 3. Parte 1 — Configuração e Middleware HMAC (`api_gin/`)

### 3.1. Configuração (`config.go`, `.env.example`)
- Adicionar `WEBHOOK_SECRETS` no formato `tenant_id:secret` separados por vírgula (e opcionalmente `WEBHOOK_SECRET` como fallback para o tenant `default`).
- Expor helper no `Config` para resolver o segredo de um `tenant_id` em memória.

### 3.2. Middleware e Adapters (`webhooks.go`, `handlers.go`, `main.go`)
- Registrar rota:
  - `POST /webhooks/pedidos/:provedor` (protegida por `webhookHMACMiddleware` e `rateLimitMiddleware` por `tenant_id + IP`).
- Provedores suportados inicialmente:
  - `generic`: valida header `X-Webhook-Signature` (HMAC-SHA256 em hex, aceitando prefixo opcional `sha256=`).
  - `shopify`: valida header `X-Shopify-Hmac-Sha256` (HMAC-SHA256 em base64).
  - `woocommerce`: valida header `X-Wc-Webhook-Signature` (HMAC-SHA256 em base64).
  - Qualquer outro provedor retorna `400 Bad Request`.
- Criar DTO canônico interno `PedidoWebhookInput`:
  - `ExternalID string` (obrigatório, não vazio)
  - `Cliente string`
  - `Produto string`
  - `Quantidade int`
  - `ValorCentavos int64` (obrigatório, `>= 0`)
  - `Status string`
  - `Provedor string`
- Criar funções adapter puras (`parseWebhookGeneric`, `parseWebhookShopify`, `parseWebhookWooCommerce`) que traduzem o payload de cada plataforma para `PedidoWebhookInput`.

---

## 4. Parte 2 — Transação Atômica, Idempotência e Outbox (`repository.go`, `service.go`)

### 4.1. `repository.go`
- Implementar `ProcessarPedidoWebhook(ctx context.Context, input PedidoWebhookInput) (Pedido, bool, error)` (retornando o pedido e `duplicado bool`):
  1. Chamar `exigirTenantID(ctx)` antes de qualquer query SQL.
  2. Abrir `db.Transaction(func(tx *gorm.DB) error { ... })`:
     - Consultar pedido existente por `(tenant_id, external_id)`.
     - **Se não existir:** inserir `Pedido` (com `TenantID` e `ExternalID`) e inserir `OutboxEvent` (`tenant_id`, `event_type: "pedido.criado"`, `payload` JSON) na mesma transação.
     - **Se já existir com o mesmo `Status`:** não criar novo pedido nem novo `OutboxEvent`; retornar `duplicado = true`.
     - **Se já existir com `Status` diferente:** atualizar o `Status` do pedido e inserir `OutboxEvent` (`event_type: "pedido.atualizado"`) na mesma transação.
- Garantir tratamento seguro caso duas requisições concorrentes cheguem ao mesmo tempo no mesmo `(tenant_id, external_id)` (aproveitando constraint/índice único de `(tenant_id, external_id)`).

### 4.2. `service.go` & `handlers.go`
- No `service.go`, chamar `repo.ProcessarPedidoWebhook(ctx, input)` e, quando `duplicado == false`, invalidar `faturamentoCache[tenantID]`.
- No handler:
  - Retornar **`201 Created`** quando um pedido novo for criado.
  - Retornar **`200 OK`** quando for atualização de status ou evento duplicado (`{"status":"duplicado", "pedido": ...}`).
- Regenerar documentação Swagger em `api_gin/docs/`.

---

## 5. Parte 3 — Simulador de Webhook Assinado no Painel Web (`web/`)
- Aproveitar o campo **Webhook Secret HMAC** já presente na barra de sessão de `web/` para adicionar um **Simulador de Webhook** (na aba **Pedidos** ou aba própria):
  - Selecionar provedor (`generic`, `shopify`, `woocommerce`), `external_id`, cliente, produto, valor e status.
  - Calcular a assinatura HMAC-SHA256 no navegador via **Web Crypto API** (`window.crypto.subtle.sign('HMAC', ...)` — hex para `generic`, base64 para `shopify`/`woocommerce`), sem dependências externas.
  - Enviar `POST /webhooks/pedidos/:provedor` com `X-Tenant-ID` e o header de assinatura correspondente, exibindo o retorno (`201 Created`, `200 duplicado`, `401 assinatura inválida`) e atualizando a listagem de pedidos.

---

## 6. Testes e Critérios de Aceite (`api_gin/webhook_test.go`)
1. **Segurança HMAC:**
   - Rejeitar com `401` quando header de assinatura estiver ausente, inválido ou quando 1 byte do JSON for alterado após a assinatura.
   - Validar assinatura hex (`generic`) e base64 (`shopify` / `woocommerce`).
2. **Idempotência e Outbox:**
   - Disparar o mesmo `external_id` duas vezes -> 1ª retorna `201` (cria 1 `Pedido` e 1 `OutboxEvent`), 2ª retorna `200` com `"duplicado"` (sem duplicar linhas).
   - Disparar atualização de status no mesmo `external_id` -> atualiza pedido, cria `OutboxEvent` `"pedido.atualizado"` e invalida `faturamentoCache` do tenant.
3. **Isolamento Multi-Tenant e Concorrência:**
   - Mesmo `external_id` em `tenant_a` e `tenant_b` deve criar 1 pedido isolado em cada tenant.
   - Disparos concorrentes no mesmo `(tenant_id, external_id)` não podem gerar data race nem erro não tratado.
4. **Validação Final:**
   - `cd api_gin && go vet ./... && go build ./... && go test -race -count=1 ./...`
   - `cd web && npm run build`
   - `cd etl_rag && python -m py_compile chunker.py buscador.py testes_vetor.py avaliar_rag.py test_rag.py && python -m unittest test_rag.py -v`