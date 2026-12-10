package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestMultiTenant_RepositoryRejeitaSemTenantID(t *testing.T) {
	env := setupTestEnv(t)
	ctxSemTenant := context.Background()

	if err := env.repo.SalvarPedido(ctxSemTenant, &Pedido{Cliente: "Sem Tenant", Itens: []Item{{Nome: "Mouse", Preco: 5000}}}); !errors.Is(err, ErrTenantObrigatorio) {
		t.Fatalf("esperava ErrTenantObrigatorio em SalvarPedido, obteve: %v", err)
	}
	if _, _, err := env.repo.ListarPedidosPaginados(ctxSemTenant, FiltroPedidos{Page: 1, Limit: 10}); !errors.Is(err, ErrTenantObrigatorio) {
		t.Fatalf("esperava ErrTenantObrigatorio em ListarPedidosPaginados, obteve: %v", err)
	}
	if _, err := env.repo.AtualizarStatusPedido(ctxSemTenant, 1, "ENVIADO"); !errors.Is(err, ErrTenantObrigatorio) {
		t.Fatalf("esperava ErrTenantObrigatorio em AtualizarStatusPedido, obteve: %v", err)
	}
	if err := env.repo.RemoverPedido(ctxSemTenant, 1); !errors.Is(err, ErrTenantObrigatorio) {
		t.Fatalf("esperava ErrTenantObrigatorio em RemoverPedido, obteve: %v", err)
	}
	if err := env.repo.SalvarChunksPoliticas(ctxSemTenant, []ChunkPolitica{{ID: "c1", Texto: "x"}}); !errors.Is(err, ErrTenantObrigatorio) {
		t.Fatalf("esperava ErrTenantObrigatorio em SalvarChunksPoliticas, obteve: %v", err)
	}
	if _, err := env.repo.CarregarIndicePoliticas(ctxSemTenant, ""); !errors.Is(err, ErrTenantObrigatorio) {
		t.Fatalf("esperava ErrTenantObrigatorio em CarregarIndicePoliticas, obteve: %v", err)
	}
	if _, err := env.repo.ListarMensagensSessao(ctxSemTenant, "sess-1", 10); !errors.Is(err, ErrTenantObrigatorio) {
		t.Fatalf("esperava ErrTenantObrigatorio em ListarMensagensSessao, obteve: %v", err)
	}
	if err := env.repo.SalvarTurnoSessao(ctxSemTenant, "sess-1", "oi", "ola"); !errors.Is(err, ErrTenantObrigatorio) {
		t.Fatalf("esperava ErrTenantObrigatorio em SalvarTurnoSessao, obteve: %v", err)
	}
	if err := env.repo.SalvarEventos(ctxSemTenant, []EventoBusca{{Termo: "mouse"}}); !errors.Is(err, ErrTenantObrigatorio) {
		t.Fatalf("esperava ErrTenantObrigatorio em SalvarEventos, obteve: %v", err)
	}
	if _, err := env.repo.BuscarTendencias(ctxSemTenant, 7, 10, false); !errors.Is(err, ErrTenantObrigatorio) {
		t.Fatalf("esperava ErrTenantObrigatorio em BuscarTendencias, obteve: %v", err)
	}
	if pedidos := env.repo.ListarPedidos(ctxSemTenant); len(pedidos) != 0 {
		t.Fatalf("esperava lista vazia sem tenant_id, obteve %d", len(pedidos))
	}
	if _, ok := env.repo.BuscarPedidoPorID(ctxSemTenant, 1); ok {
		t.Fatalf("não esperava encontrar pedido sem tenant_id")
	}
}

func TestMultiTenant_IsolamentoPedidosFaturamentoERAG(t *testing.T) {
	env := setupTestEnv(t)

	identities := map[string]AuthIdentity{
		"key-a-admin": {TenantID: "tenant_a", Role: "admin"},
		"key-b-admin": {TenantID: "tenant_b", Role: "admin"},
	}
	publicKeys := map[string]string{
		"pub-a": "tenant_a",
		"pub-b": "tenant_b",
	}
	router := setupRouterComIdentidades(env.handler, identities, publicKeys, testWebhookSecret, env.limiter, NovoRateLimiter(60, time.Minute))

	// 1. Tenant A cria pedido via POST /pedidos
	bodyPedido := `{"cliente":"Cliente Loja A","items":[{"nome":"Teclado","preco":200}]}`
	reqCriar := httptest.NewRequest(http.MethodPost, "/pedidos", strings.NewReader(bodyPedido))
	reqCriar.Header.Set("Content-Type", "application/json")
	reqCriar.Header.Set("X-API-Key", "key-a-admin")
	reqCriar.Header.Set("X-Signature", assinarBodyHMAC(bodyPedido, testWebhookSecret))
	wCriar := httptest.NewRecorder()
	router.ServeHTTP(wCriar, reqCriar)
	if wCriar.Code != http.StatusCreated {
		t.Fatalf("esperava 201 para tenant_a, obteve %d: %s", wCriar.Code, wCriar.Body.String())
	}

	var recibo ReciboResposta
	if err := json.Unmarshal(wCriar.Body.Bytes(), &recibo); err != nil {
		t.Fatalf("erro ao decodificar recibo: %v", err)
	}
	idStr := strconv.FormatInt(recibo.ID, 10)

	// 2. Tenant B não vê o pedido em GET /pedidos
	reqListarB := httptest.NewRequest(http.MethodGet, "/pedidos", nil)
	reqListarB.Header.Set("X-API-Key", "key-b-admin")
	wListarB := httptest.NewRecorder()
	router.ServeHTTP(wListarB, reqListarB)
	if wListarB.Code != http.StatusOK || strings.Contains(wListarB.Body.String(), "Cliente Loja A") {
		t.Fatalf("tenant_b não deveria ver pedido do tenant_a: status=%d body=%s", wListarB.Code, wListarB.Body.String())
	}

	// 3. Tenant B recebe 404 em GET /pedidos?id=..., PATCH /pedidos/:id e DELETE /pedidos/:id cruzados
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/pedidos?id=" + idStr, ""},
		{http.MethodPatch, "/pedidos/" + idStr, `{"status":"ENVIADO"}`},
		{http.MethodDelete, "/pedidos/" + idStr, ""},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("X-API-Key", "key-b-admin")
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("esperava 404 cruzado em %s %s para tenant_b, obteve %d: %s", tc.method, tc.path, w.Code, w.Body.String())
		}
	}

	// 4. Faturamento isolado por tenant (incluindo cache)
	reqFatA := httptest.NewRequest(http.MethodGet, "/faturamento", nil)
	reqFatA.Header.Set("X-API-Key", "key-a-admin")
	wFatA := httptest.NewRecorder()
	router.ServeHTTP(wFatA, reqFatA)
	var fatA FaturamentoResponse
	_ = json.Unmarshal(wFatA.Body.Bytes(), &fatA)
	if fatA.TotalPedidos != 1 || fatA.TotalFaturado != 21500 {
		t.Fatalf("faturamento inesperado para tenant_a: %+v", fatA)
	}

	reqFatB := httptest.NewRequest(http.MethodGet, "/faturamento", nil)
	reqFatB.Header.Set("X-API-Key", "key-b-admin")
	wFatB := httptest.NewRecorder()
	router.ServeHTTP(wFatB, reqFatB)
	var fatB FaturamentoResponse
	_ = json.Unmarshal(wFatB.Body.Bytes(), &fatB)
	if fatB.TotalPedidos != 0 || fatB.TotalFaturado != 0 {
		t.Fatalf("tenant_b deveria ter faturamento zerado, obteve: %+v", fatB)
	}

	// 5. Chunks RAG isolados por tenant no banco
	ctxA := contextoComTenantID(context.Background(), "tenant_a")
	ctxB := contextoComTenantID(context.Background(), "tenant_b")
	if err := env.repo.SalvarChunksPoliticas(ctxA, []ChunkPolitica{
		{ID: "chunk-a-1", Texto: "Troca em 30 dias na Loja A", Source: "a.md", Embedding: []float64{1, 0}},
	}); err != nil {
		t.Fatalf("erro ao salvar chunk tenant_a: %v", err)
	}
	if err := env.repo.SalvarChunksPoliticas(ctxB, []ChunkPolitica{
		{ID: "chunk-b-1", Texto: "Troca em 7 dias na Loja B", Source: "b.md", Embedding: []float64{1, 0}},
	}); err != nil {
		t.Fatalf("erro ao salvar chunk tenant_b: %v", err)
	}

	chunksA, err := env.service.CarregarIndicePoliticas(ctxA, "")
	if err != nil || len(chunksA) != 1 || chunksA[0].ID != "chunk-a-1" {
		t.Fatalf("chunks inesperados para tenant_a: %+v err=%v", chunksA, err)
	}
	chunksB, err := env.service.CarregarIndicePoliticas(ctxB, "")
	if err != nil || len(chunksB) != 1 || chunksB[0].ID != "chunk-b-1" {
		t.Fatalf("chunks inesperados para tenant_b: %+v err=%v", chunksB, err)
	}
}

func TestMultiTenant_BuscaWorkerTendenciasERateLimit(t *testing.T) {
	env := setupTestEnv(t)
	worker := env.service.BuscaWorker()
	worker.SetFlushInterval(10 * time.Minute)
	worker.Iniciar()

	identities := map[string]AuthIdentity{
		"key-a-mkt": {TenantID: "tenant_a", Role: "marketing"},
		"key-b-mkt": {TenantID: "tenant_b", Role: "marketing"},
	}
	publicKeys := map[string]string{
		"pub-a": "tenant_a",
		"pub-b": "tenant_b",
	}
	// Limite de 1 req/min por tenant+IP para provar isolamento do RateLimiter
	eventosLimiter := NovoRateLimiter(1, time.Minute)
	router := setupRouterComIdentidades(env.handler, identities, publicKeys, testWebhookSecret, env.limiter, eventosLimiter)

	// Sem X-Tenant-Key -> 401
	reqSemKey := httptest.NewRequest(http.MethodPost, "/eventos/busca", strings.NewReader(`{"termo":"cadeira"}`))
	reqSemKey.Header.Set("Content-Type", "application/json")
	wSemKey := httptest.NewRecorder()
	router.ServeHTTP(wSemKey, reqSemKey)
	if wSemKey.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 sem X-Tenant-Key, obteve %d", wSemKey.Code)
	}

	// Tenant A envia evento (mesmo IP 10.1.1.1) -> 202
	reqA1 := httptest.NewRequest(http.MethodPost, "/eventos/busca", bytes.NewBufferString(`{"termo":"Cadeira Loja A","resultados_encontrados":0}`))
	reqA1.Header.Set("Content-Type", "application/json")
	reqA1.Header.Set("X-Tenant-Key", "pub-a")
	reqA1.RemoteAddr = "10.1.1.1:5000"
	wA1 := httptest.NewRecorder()
	router.ServeHTTP(wA1, reqA1)
	if wA1.Code != http.StatusAccepted {
		t.Fatalf("esperava 202 para tenant_a, obteve %d", wA1.Code)
	}

	// 2a requisição de Tenant A no mesmo IP -> 429
	reqA2 := httptest.NewRequest(http.MethodPost, "/eventos/busca", bytes.NewBufferString(`{"termo":"Outro Termo","resultados_encontrados":0}`))
	reqA2.Header.Set("Content-Type", "application/json")
	reqA2.Header.Set("X-Tenant-Key", "pub-a")
	reqA2.RemoteAddr = "10.1.1.1:5000"
	wA2 := httptest.NewRecorder()
	router.ServeHTTP(wA2, reqA2)
	if wA2.Code != http.StatusTooManyRequests {
		t.Fatalf("esperava 429 para 2a req do tenant_a, obteve %d", wA2.Code)
	}

	// Tenant B no MESMO IP ainda consegue enviar -> 202 (RateLimiter isolado por tenant)
	reqB1 := httptest.NewRequest(http.MethodPost, "/eventos/busca", bytes.NewBufferString(`{"termo":"Monitor Loja B","resultados_encontrados":0}`))
	reqB1.Header.Set("Content-Type", "application/json")
	reqB1.Header.Set("X-Tenant-Key", "pub-b")
	reqB1.RemoteAddr = "10.1.1.1:5000"
	wB1 := httptest.NewRecorder()
	router.ServeHTTP(wB1, reqB1)
	if wB1.Code != http.StatusAccepted {
		t.Fatalf("esperava 202 para tenant_b no mesmo IP, obteve %d", wB1.Code)
	}

	worker.Encerrar()

	// Tendências de tenant_a não devem conter termo do tenant_b
	reqTendA := httptest.NewRequest(http.MethodGet, "/analytics/tendencias?sem_resultado=true", nil)
	reqTendA.Header.Set("X-API-Key", "key-a-mkt")
	wTendA := httptest.NewRecorder()
	router.ServeHTTP(wTendA, reqTendA)
	if wTendA.Code != http.StatusOK || !strings.Contains(wTendA.Body.String(), "cadeira loja a") || strings.Contains(wTendA.Body.String(), "monitor loja b") {
		t.Fatalf("tendências vazaram entre tenants para tenant_a: status=%d body=%s", wTendA.Code, wTendA.Body.String())
	}

	reqTendB := httptest.NewRequest(http.MethodGet, "/analytics/tendencias?sem_resultado=true", nil)
	reqTendB.Header.Set("X-API-Key", "key-b-mkt")
	wTendB := httptest.NewRecorder()
	router.ServeHTTP(wTendB, reqTendB)
	if wTendB.Code != http.StatusOK || !strings.Contains(wTendB.Body.String(), "monitor loja b") || strings.Contains(wTendB.Body.String(), "cadeira loja a") {
		t.Fatalf("tendências vazaram entre tenants para tenant_b: status=%d body=%s", wTendB.Code, wTendB.Body.String())
	}
}

func TestMultiTenant_SemanticCacheEMCPIsolados(t *testing.T) {
	// 1. SemanticCache isolado por tenant
	cache := NovoSemanticCache(0.90, 10*time.Minute, 10)
	vetor := []float64{1, 0, 0}
	cache.Salvar("tenant_a", "sess-1", "Qual o faturamento?", vetor, "Faturamento Loja A: R$ 500,00")

	if resp, _, hit := cache.Buscar("tenant_b", "sess-1", vetor); hit {
		t.Fatalf("tenant_b não deveria receber cache hit do tenant_a, obteve: %q", resp)
	}
	if resp, _, hit := cache.Buscar("tenant_a", "sess-1", vetor); !hit || !strings.Contains(resp, "Loja A") {
		t.Fatalf("esperava cache hit para tenant_a, obteve hit=%v resp=%q", hit, resp)
	}

	// LimparTenant("tenant_b") não remove entrada do tenant_a
	cache.LimparTenant("tenant_b")
	if _, _, hit := cache.Buscar("tenant_a", "sess-1", vetor); !hit {
		t.Fatalf("LimparTenant de tenant_b não deveria afetar tenant_a")
	}

	// 2. MCP tools respeitam tenant do contexto e bloqueiam sem tenant
	env := setupTestEnv(t)
	ctxA := contextoComTenantID(context.Background(), "tenant_a")
	ctxB := contextoComTenantID(context.Background(), "tenant_b")

	if _, err := env.service.ProcessarPedido(ctxA, Pedido{
		Cliente: "Cliente A",
		Itens:   []Item{{Nome: "Item A", Preco: 10000}},
	}); err != nil {
		t.Fatalf("erro ao criar pedido tenant_a: %v", err)
	}

	s := construirServidorMCP(env.app.IAPort, env.agente.GerarEmbeddingFn)
	toolFat := s.GetTool("obter_faturamento")

	// Sem tenant no contexto -> erro estruturado
	resSemTenant, err := toolFat.Handler(context.Background(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "obter_faturamento"},
	})
	if err != nil || resSemTenant == nil || len(resSemTenant.Content) == 0 {
		t.Fatalf("esperava resposta estruturada de erro sem tenant no MCP")
	}

	// Com tenant_b -> faturamento zerado (não vê pedido de tenant_a)
	resB, err := toolFat.Handler(ctxB, mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "obter_faturamento"},
	})
	if err != nil || resB == nil || len(resB.Content) == 0 {
		t.Fatalf("erro inesperado no MCP para tenant_b: %v", err)
	}
	textoB, _ := json.Marshal(resB.Content[0])
	if !strings.Contains(string(textoB), `\"total_pedidos\":0`) {
		t.Fatalf("esperava total_pedidos=0 para tenant_b no MCP, obteve: %s", string(textoB))
	}
}

func TestMultiTenant_HistoricoSessaoMesmoSessionIDNaoColide(t *testing.T) {
	env := setupTestEnv(t)
	ctxA := contextoComTenantID(context.Background(), "tenant_a")
	ctxB := contextoComTenantID(context.Background(), "tenant_b")

	const mesmoSessionID = "sessao-1"

	if err := env.service.SalvarHistoricoSessao(ctxA, mesmoSessionID, "Meu nome é Alice da Loja A", "Olá Alice!"); err != nil {
		t.Fatalf("erro ao salvar sessão tenant_a: %v", err)
	}
	if err := env.service.SalvarHistoricoSessao(ctxB, mesmoSessionID, "Meu nome é Bruno da Loja B", "Olá Bruno!"); err != nil {
		t.Fatalf("erro ao salvar sessão tenant_b: %v", err)
	}

	histA, err := env.service.CarregarHistoricoSessao(ctxA, mesmoSessionID)
	if err != nil {
		t.Fatalf("erro ao carregar sessão tenant_a: %v", err)
	}
	if len(histA) != 2 || !strings.Contains(histA[0].Content, "Alice") || strings.Contains(histA[0].Content, "Bruno") {
		t.Fatalf("histórico de tenant_a colidiu ou está incorreto: %+v", histA)
	}

	histB, err := env.service.CarregarHistoricoSessao(ctxB, mesmoSessionID)
	if err != nil {
		t.Fatalf("erro ao carregar sessão tenant_b: %v", err)
	}
	if len(histB) != 2 || !strings.Contains(histB[0].Content, "Bruno") || strings.Contains(histB[0].Content, "Alice") {
		t.Fatalf("histórico de tenant_b colidiu ou está incorreto: %+v", histB)
	}
}
