# Spec 013 — RAG Inteligente de Catálogo Multi-Canal, Regras da Loja e Compliance

## 1. Objetivo

Eliminar a necessidade de o lojista cadastrar ou atualizar manualmente fichas técnicas, PDFs ou FAQs a cada produto novo, mantendo a arquitetura **desacoplada por canal** dentro do monolito modular (`cmd/api` + `internal/*`).

Quando chega uma dúvida sobre um produto, o motor de IA combina automaticamente três fontes em tempo real:

1. **Ficha técnica ao vivo do produto** buscada via API pelo `item_id` (com cache isolado por tenant de 30 minutos).
2. **Regras curtas da loja** preenchidas uma única vez pelo admin/marketing no painel.
3. **Autoaprendizado no `pgvector`** alimentado pelas respostas aprovadas (ou editadas) pelo próprio lojista.

Antes de qualquer resposta chegar ao comprador ou ao operador, um **guardrail determinístico em Go** valida regras de compliance do marketplace (bloqueando links externos, telefones, e-mails e convites para fechar fora da plataforma).

---

## 2. Matriz de Suporte por Canal

| Canal | Fluxo de Perguntas | Busca de Produto (`item_id`) | Publicação da Resposta |
| :--- | :--- | :--- | :--- |
| **Mercado Livre** | Automático via webhook `/questions` (Spec 009) | `GET /items/{item_id}` + `/description` | 1 clique no painel (API oficial ML) |
| **Shopee** | Modo **Copiloto** no painel (Chat API encerrada para novos apps terceiros pela Shopee) | `v2.product.get_item_base_info` + `v2.product.get_model_list` | Copiar e colar no Chat da Shopee |
| **Shopify / WooCommerce / Loja Própria (futuro)** | Webhook, widget ou WhatsApp | Novo adapter implementando `BuscadorProdutoPort` | Conforme canal |

---

## 3. Arquitetura e DAG Acíclico (Zero `gorm` em `internal/ia`)

O pacote `internal/ia` **não pode** importar `gorm.io/gorm` nem depender diretamente de `internal/marketplaces`. Toda integração externa acontece via interfaces (Ports) injetadas em `internal/app`.

### 3.1. Contratos de Domínio (`internal/ia/ports.go`)

```go
type AtributoProduto struct {
    Nome  string `json:"nome"`
    Valor string `json:"valor"`
}

type VariacaoProduto struct {
    Nome    string `json:"nome"`
    Estoque int    `json:"estoque"`
    SKU     string `json:"sku,omitempty"`
}

type ProdutoContexto struct {
    Canal         string            `json:"canal"` // "mercadolivre", "shopee", "shopify", etc.
    ItemID        string            `json:"item_id"`
    Titulo        string            `json:"titulo"`
    PrecoCentavos int64             `json:"preco_centavos"`
    Estoque       int               `json:"estoque"`
    Status        string            `json:"status"`
    Condicao      string            `json:"condicao,omitempty"`
    Garantia      string            `json:"garantia,omitempty"`
    Descricao     string            `json:"descricao,omitempty"`
    Atributos     []AtributoProduto `json:"atributos,omitempty"`
    Variacoes     []VariacaoProduto `json:"variacoes,omitempty"`
}

type BuscadorProdutoPort interface {
    BuscarProduto(ctx context.Context, tenantID, canal, itemID string) (*ProdutoContexto, error)
}

type RegrasLoja struct {
    TenantID           string    `json:"-"`
    PrazoPostagem      string    `json:"prazo_postagem"`
    EmiteNotaFiscal    string    `json:"emite_nota_fiscal"`
    HorarioAtendimento string    `json:"horario_atendimento"`
    GarantiaLoja       string    `json:"garantia_loja"`
    RetiradaLocal      string    `json:"retirada_local"`
    TomDeVoz           string    `json:"tom_de_voz"` // ex: "direto e cordial"
    ObservacoesExtras  string    `json:"observacoes_extras"`
    AtualizadoEm       time.Time `json:"atualizado_em"`
}

type RegrasLojaPort interface {
    ObterRegras(ctx context.Context, tenantID string) (*RegrasLoja, error)
    SalvarRegras(ctx context.Context, tenantID string, regras RegrasLoja) (*RegrasLoja, error)
}

type RespostaAprendida struct {
    Canal    string  `json:"canal"`
    ItemID   string  `json:"item_id"`
    Pergunta string  `json:"pergunta"`
    Resposta string  `json:"resposta"`
    Score    float64 `json:"score"`
}

type ConhecimentoAprendidoPort interface {
    SalvarRespostaAprovada(ctx context.Context, tenantID, canal, itemID, pergunta, resposta string) error
    BuscarSimilares(ctx context.Context, tenantID, canal, itemID, pergunta string, limite int) ([]RespostaAprendida, error)
}
```

### 3.2. Roteador de Catálogo e Cache (`internal/marketplaces/catalogo_router.go`)

- Implementa `BuscadorProdutoPort` roteando pelo campo `canal`:
  - `"mercadolivre"` -> `BuscadorProdutoML` (chama `GET /items/{item_id}` e `GET /items/{item_id}/description` usando o token OAuth descriptografado do tenant via AES-256-GCM).
  - `"shopee"` -> `BuscadorProdutoShopee` (chama `v2.product.get_item_base_info` e, quando `has_model == true`, `v2.product.get_model_list` com assinatura HMAC-SHA256 da Shopee).
  - Canal não registrado -> retorna erro tipado `ErrCanalNaoSuportado` (sem derrubar o fluxo; a IA ainda responde usando regras da loja + histórico se houver, marcando aviso de produto não encontrado).
- **Cache em memória com TTL de 30 minutos:**
  - Chave estritamente isolada por tenant: `fmt.Sprintf("%s:%s:%s", tenantID, canal, itemID)`.
  - Limpeza periódica de entradas expiradas (mesmo padrão de eviction do `RateLimiter`).
  - Timeout curto por chamada externa (`5s`) para nunca travar a fila de perguntas nem o painel.

---

## 4. Persistência e Migrations

### 4.1. Migration `0011_regras_loja`

Criar tabela `regras_loja` no PostgreSQL:

- `tenant_id TEXT PRIMARY KEY`
- `prazo_postagem TEXT NOT NULL DEFAULT ''`
- `emite_nota_fiscal TEXT NOT NULL DEFAULT ''`
- `horario_atendimento TEXT NOT NULL DEFAULT ''`
- `garantia_loja TEXT NOT NULL DEFAULT ''`
- `retirada_local TEXT NOT NULL DEFAULT ''`
- `tom_de_voz TEXT NOT NULL DEFAULT 'direto, educado e objetivo'`
- `observacoes_extras TEXT NOT NULL DEFAULT ''`
- `atualizado_em TIMESTAMPTZ NOT NULL DEFAULT NOW()`

Validação na camada HTTP: cada campo curto tem limite máximo de `300` caracteres (`observacoes_extras` até `2000` caracteres) para evitar *prompt bloat* e abuso de tokens.

### 4.2. Autoaprendizado no `pgvector`

Aproveitar a tabela de documentos/embeddings existente (ou criar tabela dedicada `respostas_aprendidas` com coluna `embedding vector(768)` + `tenant_id`, `canal`, `item_id`, `hash_conteudo` UNIQUE):

- **Deduplicação:** `SHA-256(tenant_id + ":" + canal + ":" + item_id + ":" + pergunta_normalizada)`.
- **Gatilho:**
  1. Ao aprovar/publicar uma resposta no fluxo do Mercado Livre (`POST /marketplaces/perguntas/:id/aprovar`).
  2. Ao clicar em **"Aprovar e aprender"** no modo Copiloto (`POST /ia/copiloto-resposta/aprovar`).
- **Ranqueamento na busca:** priorizar resultados do **mesmo `(tenant_id, canal, item_id)`** com similaridade mínima configurável (ex: `>= 0.78`), complementando com até 2 exemplos gerais da mesma loja (`tenant_id`) quando não houver histórico específico do item.
- **Execução segura:** indexação roda de forma assíncrona com timeout (`10s`); falha na geração de embedding **nunca** bloqueia o envio da resposta aprovada pelo operador (apenas registra log estruturado).

---

## 5. Prompt de Atendimento e Guardrail de Compliance

### 5.1. Regra de Ouro do System Prompt (`internal/ia/atendimento_prompt.go`)

- Usar **exclusivamente** os dados fornecidos em: `[PRODUTO]`, `[REGRAS_DA_LOJA]` e `[RESPOSTAS_ANTERIORES_DA_LOJA]`.
- **Nunca** inventar medidas, voltagem, compatibilidade, prazo de entrega dos Correios/transportadora ou política de devolução do marketplace.
- Se a informação não estiver no contexto, orientar uma resposta honesta e curta (ex: sugerir que o vendedor confirme antes de aprovar, marcando `confianca: "baixa"`).
- **Sem acesso a tools financeiras:** o agente de atendimento ao comprador jamais recebe tools de faturamento, pedidos de outros clientes ou relatório executivo.

### 5.2. Guardrail Determinístico (`internal/ia/compliance.go`)

Função pura `SanitizarComplianceMarketplace(canal, texto string) ResultadoCompliance`:

```go
type ResultadoCompliance struct {
    TextoFinal         string   `json:"texto_final"`
    ComplianceAjustado bool     `json:"compliance_ajustado"`
    Motivos            []string `json:"motivos,omitempty"`
}
```

Regras aplicadas pós-LLM para canais de marketplace (`mercadolivre`, `shopee`):

1. **Links e domínios:** bloqueia/remove `http://`, `https://`, `www.`, `wa.me`, `bit.ly`, `t.me`, e domínios soltos (`.com`, `.com.br`, `.net`, `.shop`).
2. **Telefones e WhatsApp:** detecta padrões brasileiros com/sem DDD (incluindo variações com espaço, ponto, hífen ou parênteses, ex: `(11) 99999-9999`, `11 98888 7777`).
3. **E-mails e redes sociais:** remove endereços `usuario@dominio` e handles `@perfil` acompanhados de menções a Instagram/WhatsApp/TikTok.
4. **Convite para venda externa:** detecta expressões explícitas como `"chama no zap"`, `"no whatsapp"`, `"por fora"`, `"site próprio"`, `"instagram"`.

Se `ComplianceAjustado == true`, a resposta **nunca** pode ser enviada automaticamente; o painel destaca um alerta discreto mostrando o motivo do ajuste para o operador revisar antes de aprovar.

---

## 6. Endpoints HTTP

Todos exigem JWT válido + isolamento estrito por `tenant_id` (nunca aceito via body/query).

| Método | Rota | RBAC | Descrição |
| :--- | :--- | :--- | :--- |
| `GET` | `/ia/regras-loja` | `admin`, `marketing`, `financeiro` | Retorna as regras cadastradas da loja (ou defaults vazios) |
| `PUT` | `/ia/regras-loja` | `admin`, `marketing` | Cria/atualiza as regras da loja (payload limitado a 1 MB) |
| `POST` | `/ia/copiloto-resposta` | `admin`, `marketing` | Gera sugestão de resposta para qualquer canal (`canal`, `item_id`, `pergunta`) usando `BuscadorProdutoPort` + Regras + RAG + Compliance |
| `POST` | `/ia/copiloto-resposta/aprovar` | `admin`, `marketing` | Salva a resposta final (editada ou não) no autoaprendizado `pgvector` |

**Fluxo existente atualizado:**
- O webhook de perguntas do Mercado Livre (`Spec 009`) passa a chamar o mesmo serviço unificado `GerarSugestaoAtendimento(ctx, tenantID, "mercadolivre", itemID, pergunta)` em vez de uma lógica isolada para ML.

---

## 7. Interface no Painel Web (`web/` — Dark Pro)

1. **Seção "Regras da IA" (acessível a `admin` e `marketing`):**
   - Formulário compacto em 2 colunas com os 7 campos curtos (`Prazo de postagem`, `Nota Fiscal`, `Horário de atendimento`, `Garantia`, `Retirada local`, `Tom de voz`, `Observações extras`) + botão salvar com feedback imediato.
   - Texto auxiliar explicando que a ficha técnica dos produtos é puxada automaticamente pelo anúncio — o lojista só preenche regras gerais da loja.
2. **Fila de Perguntas (Mercado Livre):**
   - Cada pergunta exibe o **resumo do produto** carregado automaticamente (título, preço, estoque) ao lado da resposta sugerida pela IA, badge de confiança e alerta caso o guardrail de compliance tenha atuado.
3. **Card "Copiloto de Respostas" (Shopee e outros canais):**
   - Seletor de canal (`Shopee`, `Mercado Livre`, `Loja Própria`), campo `item_id` (opcional para loja própria), campo para colar a dúvida do cliente, botão **"Gerar resposta"**, área editável com botão **"Copiar e ensinar IA"** (copia para a área de transferência e chama `/ia/copiloto-resposta/aprovar`).

---

## 8. Critérios de Aceite e Validação

- [ ] `internal/ia` compila sem importar `gorm.io/gorm` nem `internal/marketplaces` (DAG acíclico preservado).
- [ ] `CatalogoRouter` busca produto no Mercado Livre e na Shopee usando adapters separados atrás de `BuscadorProdutoPort`.
- [ ] Cache de 30 minutos isola estritamente `(tenant_id, canal, item_id)` — teste unitário garante que Tenant A nunca recebe dado em cache do Tenant B.
- [ ] `SanitizarComplianceMarketplace` tem suíte de testes cobrindo links, telefones com/sem máscara, e-mails, menções a WhatsApp/Instagram e textos técnicos legítimos (medidas como `110v/220v`, `30x40cm`, códigos de modelo não podem gerar falso positivo).
- [ ] `GET/PUT /ia/regras-loja` valida RBAC (`financeiro` recebe `403` no `PUT`) e limites de tamanho.
- [ ] Resposta aprovada no ML ou no Copiloto é indexada no `pgvector` com `tenant_id` e recuperada em perguntas subsequentes.
- [ ] `go vet ./...`, `go build ./...`, `go test -race -count=1 ./...` em `api_gin/` e `npm run build` em `web/` passam sem erros.
