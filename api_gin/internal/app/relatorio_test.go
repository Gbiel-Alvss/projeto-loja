package app

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

func criarRequisicaoCSV(t *testing.T, canal, conteudoCSV, apiKey string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("canal", canal); err != nil {
		t.Fatalf("erro ao escrever campo canal: %v", err)
	}
	part, err := writer.CreateFormFile("arquivo", "pedidos.csv")
	if err != nil {
		t.Fatalf("erro ao criar form file: %v", err)
	}
	if _, err := part.Write([]byte(conteudoCSV)); err != nil {
		t.Fatalf("erro ao escrever CSV: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("erro ao fechar multipart: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/pedidos/importar-csv", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	return req
}

func TestRelatorio_RBACEImportacaoCSVIdempotente(t *testing.T) {
	env := setupTestEnv(t)

	identities := map[string]AuthIdentity{
		"key-a-adm": {TenantID: "tenant_a", Role: "admin"},
		"key-a-fin": {TenantID: "tenant_a", Role: "financeiro"},
		"key-a-mkt": {TenantID: "tenant_a", Role: "marketing"},
		"key-b-adm": {TenantID: "tenant_b", Role: "admin"},
	}
	router := setupRouterCompleto(
		env.handler,
		identities,
		map[string]string{"pub-a": "tenant_a", "pub-b": "tenant_b"},
		testWebhookSecret,
		map[string]string{"tenant_a": "secret-a", "tenant_b": "secret-b"},
		env.limiter,
		NovoRateLimiter(60, time.Minute),
	)

	// 1. RBAC em GET /analytics/relatorio: 401 sem token, 403 marketing/financeiro, 200 admin
	reqSem := httptest.NewRequest(http.MethodGet, "/analytics/relatorio", nil)
	wSem := httptest.NewRecorder()
	router.ServeHTTP(wSem, reqSem)
	if wSem.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 sem token em /analytics/relatorio, obteve %d", wSem.Code)
	}

	for _, key := range []string{"key-a-mkt", "key-a-fin"} {
		req := httptest.NewRequest(http.MethodGet, "/analytics/relatorio", nil)
		req.Header.Set("X-API-Key", key)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("esperava 403 em /analytics/relatorio para %s, obteve %d", key, w.Code)
		}
	}

	// Relatório vazio (0 pedidos pagos) não deve dividir por zero
	reqVazio := httptest.NewRequest(http.MethodGet, "/analytics/relatorio?dias=7", nil)
	reqVazio.Header.Set("X-API-Key", "key-a-adm")
	wVazio := httptest.NewRecorder()
	router.ServeHTTP(wVazio, reqVazio)
	if wVazio.Code != http.StatusOK {
		t.Fatalf("esperava 200 para admin em /analytics/relatorio vazio, obteve %d: %s", wVazio.Code, wVazio.Body.String())
	}
	var relVazio RelatorioExecutivoResponse
	if err := json.Unmarshal(wVazio.Body.Bytes(), &relVazio); err != nil {
		t.Fatalf("JSON inválido no relatório vazio: %v", err)
	}
	if relVazio.Vendas.TicketMedioCentavos != 0 || relVazio.Buscas.TaxaSemResultadoPct != 0 || len(relVazio.SerieDiaria) != 7 {
		t.Fatalf("relatório vazio inesperado: %+v", relVazio)
	}

	// Query param inválido -> 400
	reqDiasInv := httptest.NewRequest(http.MethodGet, "/analytics/relatorio?dias=120", nil)
	reqDiasInv.Header.Set("X-API-Key", "key-a-adm")
	wDiasInv := httptest.NewRecorder()
	router.ServeHTTP(wDiasInv, reqDiasInv)
	if wDiasInv.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 para dias=120, obteve %d", wDiasInv.Code)
	}

	// 2. RBAC em POST /pedidos/importar-csv: 403 marketing, 200 financeiro
	csvML := "numero_pedido;cliente;produto;quantidade;valor_total;status\n" +
		"ML-100;Ana;Mouse Gamer;1;199,90;pago\n" +
		"ML-101;Bruno;Teclado;1;300.10;cancelado\n" +
		"ML-INV;Caio;Erro;1;abc;pago\n"

	wMkt := httptest.NewRecorder()
	router.ServeHTTP(wMkt, criarRequisicaoCSV(t, "mercado_livre", csvML, "key-a-mkt"))
	if wMkt.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para marketing em /pedidos/importar-csv, obteve %d", wMkt.Code)
	}

	// 1a importação por financeiro (ponto e vírgula + vírgula decimal "199,90" -> 19990 centavos)
	wFin1 := httptest.NewRecorder()
	router.ServeHTTP(wFin1, criarRequisicaoCSV(t, "mercado_livre", csvML, "key-a-fin"))
	if wFin1.Code != http.StatusOK {
		t.Fatalf("esperava 200 na importação CSV, obteve %d: %s", wFin1.Code, wFin1.Body.String())
	}
	var resCSV1 ImportarCSVResponse
	if err := json.Unmarshal(wFin1.Body.Bytes(), &resCSV1); err != nil {
		t.Fatalf("JSON inválido na resposta CSV: %v", err)
	}
	if resCSV1.Importados != 2 || resCSV1.Duplicados != 0 || len(resCSV1.Erros) != 1 {
		t.Fatalf("resumo CSV inesperado: %+v", resCSV1)
	}

	// 2a importação do mesmo CSV -> idempotente (0 importados, 2 duplicados)
	wFin2 := httptest.NewRecorder()
	router.ServeHTTP(wFin2, criarRequisicaoCSV(t, "mercado_livre", csvML, "key-a-fin"))
	var resCSV2 ImportarCSVResponse
	_ = json.Unmarshal(wFin2.Body.Bytes(), &resCSV2)
	if resCSV2.Importados != 0 || resCSV2.Duplicados != 2 {
		t.Fatalf("esperava idempotência no reenvio CSV, obteve %+v", resCSV2)
	}

	// CSV com vírgula para Shopee no tenant_b (isolamento multi-tenant)
	csvShopee := "order_id,cliente,produto,valor,status\nML-100,Daniel,Headset,500.00,pago\n"
	wB := httptest.NewRecorder()
	router.ServeHTTP(wB, criarRequisicaoCSV(t, "shopee", csvShopee, "key-b-adm"))
	var resB ImportarCSVResponse
	_ = json.Unmarshal(wB.Body.Bytes(), &resB)
	if wB.Code != http.StatusOK || resB.Importados != 1 {
		t.Fatalf("esperava 1 importado isolado em tenant_b, obteve code=%d resp=%+v", wB.Code, resB)
	}
}

func TestRelatorio_PrecisaoPorCanalMultiTenantEToolIA(t *testing.T) {
	env := setupTestEnv(t)
	ctxA := contextoComTenantID(context.Background(), "tenant_a")
	ctxB := contextoComTenantID(context.Background(), "tenant_b")

	// Tenant A:
	// 1. Pedido pago via Mercado Livre (CSV): 19990 centavos
	if _, _, err := env.service.ImportarPedidosCSV(ctxA, "mercado_livre", []linhaPedidoCSV{
		{ExternalID: "ML-1", Cliente: "Ana", Produto: "Mouse", Quantidade: 1, ValorCentavos: 19990, Status: "CONFIRMADO"},
	}); err != nil {
		t.Fatalf("erro CSV tenant_a: %v", err)
	}
	// 2. Pedido pago via Shopify (Webhook): 30010 centavos
	if _, _, err := env.service.ProcessarPedidoWebhook(ctxA, PedidoWebhookInput{
		ExternalID: "shopify-1", Cliente: "Lucas", Produto: "Monitor", Quantidade: 1, ValorCentavos: 30010, Status: "CONFIRMADO", Provedor: "shopify",
	}); err != nil {
		t.Fatalf("erro webhook tenant_a: %v", err)
	}
	// 3. Pedido pendente via SDK: 15000 centavos
	valSDK := int64(15000)
	if _, _, err := env.service.ProcessarPedidoSDK(ctxA, EventoPedidoRequest{
		ExternalID: "SDK-1", Cliente: "Maria", Produto: "Fone", Quantidade: 1, ValorCentavos: &valSDK,
	}); err != nil {
		t.Fatalf("erro SDK tenant_a: %v", err)
	}
	// 4. Buscas no tenant_a: 4 buscas, sendo 1 sem resultado (25%)
	agora := time.Now().UTC()
	if err := env.repo.SalvarEventos(ctxA, []EventoBusca{
		{TenantID: "tenant_a", Termo: "teclado", ResultadosEncontrados: 10, CreatedAt: agora},
		{TenantID: "tenant_a", Termo: "teclado", ResultadosEncontrados: 8, CreatedAt: agora},
		{TenantID: "tenant_a", Termo: "mouse", ResultadosEncontrados: 5, CreatedAt: agora},
		{TenantID: "tenant_a", Termo: "cadeira gamer", ResultadosEncontrados: 0, CreatedAt: agora},
	}); err != nil {
		t.Fatalf("erro ao salvar buscas tenant_a: %v", err)
	}

	// Tenant B: pedido gigante que NÃO pode vazar para o relatório de tenant_a
	if _, _, err := env.service.ImportarPedidosCSV(ctxB, "shopee", []linhaPedidoCSV{
		{ExternalID: "SH-999", Cliente: "Outro", Produto: "TV", Quantidade: 1, ValorCentavos: 999900, Status: "CONFIRMADO"},
	}); err != nil {
		t.Fatalf("erro CSV tenant_b: %v", err)
	}

	relA, err := env.service.GerarRelatorioExecutivo(ctxA, 30)
	if err != nil {
		t.Fatalf("erro ao gerar relatório tenant_a: %v", err)
	}

	// Verificações exatas em int64 centavos:
	// Pagos: 19990 + 30010 = 50000 (2 pedidos -> ticket médio = 25000)
	// Pendentes: 15000 (1 pedido)
	if relA.Vendas.TotalPedidos != 3 || relA.Vendas.PedidosPagos != 2 || relA.Vendas.PedidosPendentes != 1 {
		t.Fatalf("contagem de vendas inesperada: %+v", relA.Vendas)
	}
	if relA.Vendas.ReceitaConfirmadaCentavos != 50000 || relA.Vendas.ReceitaPendenteCentavos != 15000 || relA.Vendas.TicketMedioCentavos != 25000 {
		t.Fatalf("valores financeiros inesperados: %+v", relA.Vendas)
	}
	if len(relA.PorCanal) != 3 {
		t.Fatalf("esperava 3 canais (shopify, mercado_livre, sdk), obteve %+v", relA.PorCanal)
	}
	if relA.PorCanal[0].Canal != "shopify" || relA.PorCanal[0].ReceitaConfirmadaCentavos != 30010 {
		t.Fatalf("primeiro canal esperado shopify (30010), obteve %+v", relA.PorCanal[0])
	}
	if relA.Buscas.TotalBuscas != 4 || relA.Buscas.BuscasSemResultado != 1 || relA.Buscas.TaxaSemResultadoPct != 25 {
		t.Fatalf("resumo de buscas inesperado: %+v", relA.Buscas)
	}

	// Valida tool obter_relatorio_executivo no Agente IA e no Servidor MCP
	toolJSON := env.agente.ExecutarTool(ctxA, "obter_relatorio_executivo", `{"dias":30}`)
	if !strings.Contains(toolJSON, `"receita_confirmada_centavos":50000`) || strings.Contains(toolJSON, `999900`) {
		t.Fatalf("retorno da tool obter_relatorio_executivo inesperado: %s", toolJSON)
	}

	s := construirServidorMCP(env.app.IAPort, env.agente.GerarEmbeddingFn)
	toolMCP := s.GetTool("obter_relatorio_executivo")
	if toolMCP == nil {
		t.Fatalf("esperava tool obter_relatorio_executivo registrada no servidor MCP")
	}
	resMCP, err := toolMCP.Handler(ctxA, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "obter_relatorio_executivo",
			Arguments: map[string]any{"dias": float64(30)},
		},
	})
	if err != nil || resMCP == nil || len(resMCP.Content) == 0 {
		t.Fatalf("erro inesperado no handler MCP obter_relatorio_executivo: res=%+v err=%v", resMCP, err)
	}
}
