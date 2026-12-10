# Spec 007 — Relatório Executivo Híbrido, Canais e Importação CSV (ML/Shopee)

## 1. Objetivo
Transformar os dados de pedidos (webhooks, SDK e importação de planilhas de marketplace) e buscas (`BuscaWorker`) em um **Relatório Executivo** consolidado por canal: o backend Go agrega 100% das métricas exatas, o painel `web/` renderiza KPIs, receita por canal, gráfico diário e exportação CSV/PDF, e a IA gera o diagnóstico executivo sobre os números fechados.

---

## 2. Regras e Invariantes (Não Quebrar)
- **RBAC estrito:** `GET /analytics/relatorio` exige role **`admin`** (`403 Forbidden` para `marketing` e `financeiro`). `POST /pedidos/importar-csv` exige `admin` ou `financeiro` (`403` para `marketing`).
- **Isolamento Multi-Tenant:** Chamar `exigirTenantID(ctx)` antes de qualquer query SQL; todas as agregações, importações e séries diárias devem filtrar/gravar estritamente por `tenant_id`.
- **Dinheiro em `int64` centavos:** Todos os valores (incluindo parsing de CSV com vírgula ou ponto, ex: `"199,90"` ou `"199.90"`) devem ser convertidos para `int64` centavos sem usar `float64` para armazenamento/soma.
- **Idempotência na importação:** Reenviar o mesmo CSV (mesmo `(tenant_id, external_id)`) nunca duplica pedidos.
- **Independência de falha da IA:** O relatório completo (KPIs, canais, gráfico, tabelas, CSV e PDF) deve funcionar 100% mesmo se a API do Gemini retornar `503`.

---

## 3. Parte 1 — Canal nos Pedidos e Importação CSV (`api_gin/`)

### 3.1. Migration e Model (`0007_pedido_canal`, `models.go`, `webhooks.go`)
- Criar migration `0007_pedido_canal.up.sql` / `.down.sql` adicionando coluna `canal VARCHAR(50) NOT NULL DEFAULT 'manual'` em `pedidos` (com índice composto `(tenant_id, canal, created_at)`).
- Atualizar struct `Pedido` com campo `Canal string`.
- Preencher `Canal` automaticamente na origem:
  - `POST /pedidos` -> `"manual"` (ou valor validado de lista permitida se enviado)
  - `POST /eventos/pedido` (Spec 006) -> `"sdk"`
  - `POST /webhooks/pedidos/:provedor` (Spec 005) -> nome do provedor (`"generic"`, `"shopify"`, `"woocommerce"`)
  - `POST /pedidos/importar-csv` -> canal escolhido (`"mercado_livre"`, `"shopee"`, `"outro"`)

### 3.2. Importação de CSV para Marketplaces (`POST /pedidos/importar-csv`)
- Aceitar upload `multipart/form-data` (limite de tamanho seguro, ex: `5 MB`, campo `arquivo` e `canal` obrigatório entre `mercado_livre`, `shopee`, `outro`).
- Suportar separador `,` ou `;` (comum no Excel em português) e cabeçalhos flexíveis/mapeáveis para:
  - `external_id` (ex: `external_id`, `id_pedido`, `order_id`, `numero_pedido`)
  - `cliente`
  - `produto`
  - `quantidade`
  - `valor` (ex: `valor`, `valor_total`, `total`, aceitando `"199,90"` ou `"199.90"`)
  - `status` (normalizado para `pago`, `pendente`, `cancelado`, default `pago` se exportação de venda concluída)
- Processar dentro de `db.Transaction` (ou lote transacional) com a mesma lógica idempotente por `(tenant_id, external_id)`, invalidar `faturamentoCache[tenantID]` e retornar resumo JSON:
  - `{"importados": N, "duplicados": M, "erros": [{"linha": X, "motivo": "..."}]}`

---

## 4. Parte 2 — Agregação e Endpoint do Relatório (`api_gin/`)

### 4.1. Modelos (`models.go`)
- `RelatorioExecutivoResponse`: `PeriodoDias`, `Vendas` (`RelatorioVendasResumo`), `PorCanal` (`[]RelatorioCanalResumo`), `Buscas` (`RelatorioBuscasResumo`), `SerieDiaria` (`[]RelatorioSerieDiariaItem`).
- `RelatorioVendasResumo`: `TotalPedidos`, `PedidosPagos`, `PedidosPendentes`, `PedidosCancelados`, `ReceitaConfirmadaCentavos`, `ReceitaPendenteCentavos`, `TicketMedioCentavos`.
- `RelatorioCanalResumo`: `Canal`, `TotalPedidos`, `ReceitaConfirmadaCentavos`, `TicketMedioCentavos`.
- `RelatorioBuscasResumo`: `TotalBuscas`, `BuscasSemResultado`, `TaxaSemResultadoPct` (`float64` arredondado em 2 casas), `TopTermos` (`[]TendenciaResultado`), `TopOportunidades` (`[]TendenciaResultado` com `sem_resultado = true`).
- `RelatorioSerieDiariaItem`: `Data` (`YYYY-MM-DD`), `Pedidos`, `ReceitaCentavos`, `Buscas`.

### 4.2. Repository, Service, Handler e Tool (`repository.go`, `service.go`, `handlers.go`, `agent.go`, `mcp_server.go`)
- Implementar `GerarRelatorioExecutivo(ctx context.Context, dias int) (RelatorioExecutivoResponse, error)` (clamp `dias` entre `1` e `90`, padrão `30`, retornando `400` se query param inválido).
- Registrar `GET /analytics/relatorio` protegido por `authRBACMiddleware` (role `admin`) + `rateLimitMiddleware`.
- Registrar tool `obter_relatorio_executivo` apenas no catálogo **Admin** (`agent.go` e `mcp_server.go`).
- Regenerar Swagger em `api_gin/docs/`.

---

## 5. Parte 3 — Aba "Relatório Executivo" + Importador CSV no Painel Web (`web/`)
- Na aba **Pedidos** (ou card dedicado): incluir modal/card **"Importar CSV (Mercado Livre / Shopee)"** com seletor de canal, upload do `.csv` e exibição do resumo (`importados`, `duplicados`, `erros`).
- Criar aba **Relatório Executivo** (com tratamento `403` para não-admin):
  1. **Filtro de período:** `7d`, `15d`, `30d`, `90d`.
  2. **4 Cards de KPI:** Receita Confirmada (`R$`), Receita Pendente (`R$`), Ticket Médio (`R$`) e Taxa de Buscas Sem Resultado (`%`).
  3. **Bloco "Vendas por Canal":** barras/tabela comparando `Site (SDK)`, `Shopify`, `WooCommerce`, `Mercado Livre`, `Shopee` e `Manual`.
  4. **Gráfico de Evolução Diária:** componente SVG responsivo (sem biblioteca pesada) com receita/pedidos e buscas por dia.
  5. **Blocos de Buscas:** *Oportunidades Perdidas* (0 resultados) e *Termos Mais Buscados*, com nota informativa clara: *"Dados de busca capturados no site próprio via SDK"*.
  6. **Exportação:**
     - **Exportar CSV** (UTF-8 com BOM `\uFEFF`).
     - **Imprimir / Salvar PDF** (`window.print()` com `@media print` ocultando menus e barra de sessão).
  7. **Diagnóstico Executivo com IA (Opcional sob demanda):**
     - Botão **"Gerar Análise com IA"** enviando os KPIs fechados (incluindo receita por canal) para `POST /ia/perguntar/stream`.
     - Se falhar (`503`), exibe aviso isolado nesse card com botão **Tentar Novamente**, sem afetar o restante do relatório.

---

## 6. Testes e Critérios de Aceite (`api_gin/relatorio_test.go`)
1. **RBAC:** `401` sem token; `403` em `/analytics/relatorio` para `marketing` e `financeiro`; `200` para `admin`. `403` em `/pedidos/importar-csv` para `marketing`.
2. **Importação CSV:** parsing com `,` e `;`, conversão de `"199,90"` para `19990` centavos, idempotência no reenvio do mesmo CSV e isolamento por `tenant_id`.
3. **Precisão do Relatório:** `receita_confirmada_centavos`, `receita_pendente_centavos`, `ticket_medio_centavos` (com `0` pedidos pagos sem divisão por zero), `PorCanal`, `taxa_sem_resultado_pct` e `serie_diaria`.
4. **Isolamento Multi-Tenant:** dados de `tenant_b` nunca entram no relatório de `tenant_a`.
5. **Tool `obter_relatorio_executivo`:** validar chamada no agente/MCP com JSON estruturado.
6. **Validação completa:**
   - `cd api_gin && go vet ./... && go build ./... && go test -race -count=1 ./...`
   - `cd web && npm run build`
   - `cd etl_rag && python -m py_compile chunker.py buscador.py testes_vetor.py avaliar_rag.py test_rag.py && python -m unittest test_rag.py -v`