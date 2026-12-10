Ah, agora fechou 100% — você quer o **snippet único** no site do cliente capturando **as pesquisas E os pedidos** (só deixando o chat público com IA para depois).

Abaixo está a **`specs/006-loja-sdk-tracker.md`** completa já unificando as duas capturas em um único `<script>` (`GET /sdk/loja-tracker.js`):

```markdown
# Spec 006 — SDK JS Único do Cliente (Buscas + Pedidos)

## 1. Objetivo
Disponibilizar um único snippet JavaScript leve (`GET /sdk/loja-tracker.js`, embutido via `//go:embed`), sem dependências externas, para o site do e-commerce enviar **buscas de visitantes** (`POST /eventos/busca`) e **pedidos da página de confirmação** (`POST /eventos/pedido`) usando apenas a chave pública `X-Tenant-Key`.

---

## 2. Regras de Segurança e Invariantes (Não Quebrar)
- **Chave única de ingestão (`X-Tenant-Key`):** O snippet nunca carrega `API_AUTH_KEYS` nem `WEBHOOK_SECRETS`. A `X-Tenant-Key` só permite gravar eventos (`POST /eventos/busca` e `POST /eventos/pedido`), sem acesso de leitura, edição ou exclusão.
- **Status forçado no backend:** Todo pedido recebido via `POST /eventos/pedido` nasce obrigatoriamente com `Status = "pendente_confirmacao"`, ignorando qualquer campo `status` enviado no JSON pelo navegador.
- **Proteção contra downgrade de webhook:** Se já existir um pedido com o mesmo `(tenant_id, external_id)` (ex: já confirmado como `"pago"` via Webhook HMAC da Spec 005), o `POST /eventos/pedido` deve retornar `200 OK` (`{"status":"duplicado"}`) sem alterar o pedido existente.
- **Resiliência na loja do cliente:** Qualquer falha de rede, `401` ou `429` deve falhar silenciosamente (`try/catch`), sem travar o `submit` ou a página de checkout.

---

## 3. Parte 1 — Endpoint Público de Ingestão de Pedidos (`api_gin/`)

### 3.1. Rota `POST /eventos/pedido` (`handlers.go`, `main.go`)
- Protegida por `tenantKeyMiddleware` (`X-Tenant-Key` validada em tempo constante) e `rateLimitMiddleware` (`tenant_id + IP`).
- DTO de entrada (`EventoPedidoRequest`):
  - `ExternalID string` (`binding:"required,max=120"`)
  - `Cliente string` (`binding:"required,max=150"`)
  - `Produto string` (`binding:"required,max=200"`)
  - `Quantidade int` (`binding:"required,min=1"`)
  - `ValorCentavos int64` (`binding:"required,min=0"`)
- **Service & Repository (`service.go`, `repository.go`):**
  - Chamar `exigirTenantID(ctx)`.
  - Executar em `db.Transaction` com idempotência por `(tenant_id, external_id)`:
    - Se não existir: criar `Pedido` com `Status = "pendente_confirmacao"` e registrar `OutboxEvent` (`event_type: "pedido.sdk_capturado"`), invalidar `faturamentoCache[tenantID]` e retornar `201 Created`.
    - Se já existir: retornar `200 OK` (`{"status":"duplicado"}`) sem alterar status nem duplicar `OutboxEvent`.
- Regenerar Swagger em `api_gin/docs/`.

---

## 4. Parte 2 — Script `api_gin/sdk/loja-tracker.js` e Rota `GET /sdk/loja-tracker.js`

### 4.1. Configuração via atributos da tag `<script>`
- `data-tenant-key` (obrigatório; se ausente, o SDK não envia requisições).
- `data-api-url` (opcional; fallback automático para a `origin` do `src` do script).
- `data-search-form` / `data-search-input` / `data-results-count` / `data-query-param` (opcionais; fallback para seletores comuns e query params `q,s,termo,query,search`).
- `data-auto-datalayer` (opcional, padrão `"true"`): se `window.dataLayer` contiver evento GA4 `purchase` (`ecommerce.transaction_id`, `value`, `items`), captura automaticamente o pedido sem exigir código extra da loja.

### 4.2. Comportamento e API Pública (`window.LojaSDK`)
- **Envio de buscas (`trackBusca(termo, totalResultados)`):**
  - Captura automática no `submit` do formulário de busca, na leitura da URL da página de resultados e via chamada explícita `window.LojaSDK.trackBusca(...)`.
  - Faz `trim()` + corte em `100` caracteres e usa `fetch(..., { keepalive: true })` com header `X-Tenant-Key`.
  - Anti-duplicação em `sessionStorage` (evita reenvio do mesmo termo em janela < 2s).
- **Envio de pedidos (`trackPedido(dados)`):**
  - Aceita `{ external_id, cliente, produto, quantidade, valor_centavos }` (ou `valor` numérico convertido via `Math.round(valor * 100)`).
  - Deduplica por `external_id` em `sessionStorage` para não reenviar se o comprador atualizar (F5) a página de "Obrigado".
  - Dispara `POST /eventos/pedido` com `keepalive: true` e `X-Tenant-Key`.
- **Servindo o SDK (`handlers.go`, `main.go`):**
  - `GET /sdk/loja-tracker.js` usando `//go:embed sdk/loja-tracker.js`, com `Content-Type: application/javascript; charset=utf-8` e `Cache-Control: public, max-age=300`.
  - Garantir `corsMiddleware` liberando `OPTIONS` e `POST` com `X-Tenant-Key` e `Content-Type` para as origens configuradas em `CORS_ALLOWED_ORIGINS`.

---

## 5. Parte 3 — Gerador de Instalação no Painel Web (`web/`)
- Adicionar um card **"Instalar no Site (SDK)"** (na aba de Busca ou Pedidos) exibindo a tag pronta com a `X-Tenant-Key` ativa na sessão:
```html
<script
  src="https://SUA_API/sdk/loja-tracker.js"
  data-tenant-key="SUA_CHAVE_PUBLICA"
  defer>
</script>

```

* Mostrar os dois exemplos prontos para copiar:
* `window.LojaSDK.trackBusca("tenis corrida", 12)`
* `window.LojaSDK.trackPedido({ external_id: "PED-1042", cliente: "Maria", produto: "Tênis", quantidade: 1, valor_centavos: 29990 })`


* Indicar visualmente nos pedidos capturados pelo SDK o status `"pendente_confirmacao"`.

---

## 6. Testes e Critérios de Aceite (`api_gin/sdk_test.go`)

1. `GET /sdk/loja-tracker.js` retorna `200 OK`, `Content-Type` `application/javascript` e contém `X-Tenant-Key`, `keepalive`, `trackBusca` e `trackPedido`.
2. `POST /eventos/pedido`:
* `401` sem `X-Tenant-Key` ou com chave inválida.
* `400` sem `external_id` ou com `valor_centavos < 0` / `quantidade < 1`.
* `201` criando pedido com status forçado `"pendente_confirmacao"` (mesmo se o payload tentar enviar `"status": "pago"`).
* `200` idempotente em reenvio do mesmo `external_id`, e não sobrescreve pedido já `"pago"` vindo de webhook.
* Isolamento multi-tenant (`tenant_a` não interfere no `external_id` do `tenant_b`).


3. Preflight `OPTIONS /eventos/pedido` e `OPTIONS /eventos/busca` liberam `X-Tenant-Key` e `Content-Type`.
4. Validação final:
* `cd api_gin && go vet ./... && go build ./... && go test -race -count=1 ./...`
* `cd web && npm run build`
* `cd etl_rag && python -m py_compile chunker.py buscador.py testes_vetor.py avaliar_rag.py test_rag.py && python -m unittest test_rag.py -v`



