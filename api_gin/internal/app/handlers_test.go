package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/server"
)

func TestHandlers_Health(t *testing.T) {
	env := setupTestEnv(t)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d", w.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if body["status"] != "UP" {
		t.Fatalf("esperava status UP, obteve %+v", body)
	}
}

func TestHandlers_CriarPedido_SucessoEValidacao(t *testing.T) {
	env := setupTestEnv(t)

	payloadValido := `{"cliente":"Lucas Lima","items":[{"nome":"Teclado","preco":350.00},{"nome":"Mouse","preco":150.00}]}`
	req := httptest.NewRequest(http.MethodPost, "/pedidos", bytes.NewBufferString(payloadValido))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testAPIAuthKey)
	req.Header.Set("X-Signature", assinarBodyHMAC(payloadValido, testWebhookSecret))
	w := httptest.NewRecorder()
	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("esperava 201, obteve %d: %s", w.Code, w.Body.String())
	}

	var recibo ReciboResposta
	if err := json.Unmarshal(w.Body.Bytes(), &recibo); err != nil {
		t.Fatalf("erro ao decodificar recibo: %v", err)
	}
	if recibo.ID <= 0 || recibo.Status != "CONFIRMADO" || recibo.TotalItems != 50000 || recibo.Frete != 1500 || recibo.TotalFinal != 51500 {
		t.Fatalf("recibo inesperado: %+v", recibo)
	}

	// Conversão decimal precisa (19.99 + 0.01 = 2000 centavos + 1500 frete = 3500 centavos)
	payloadDecimal := `{"cliente":"Maria","items":[{"nome":"Cabo","preco":19.99},{"nome":"Capa","preco":0.01}]}`
	reqDec := httptest.NewRequest(http.MethodPost, "/pedidos", bytes.NewBufferString(payloadDecimal))
	reqDec.Header.Set("Content-Type", "application/json")
	reqDec.Header.Set("X-API-Key", testAPIAuthKey)
	reqDec.Header.Set("X-Signature", assinarBodyHMAC(payloadDecimal, testWebhookSecret))
	wDec := httptest.NewRecorder()
	env.router.ServeHTTP(wDec, reqDec)
	if wDec.Code != http.StatusCreated {
		t.Fatalf("esperava 201 para payload decimal, obteve %d: %s", wDec.Code, wDec.Body.String())
	}
	var reciboDec ReciboResposta
	_ = json.Unmarshal(wDec.Body.Bytes(), &reciboDec)
	if reciboDec.TotalItems != 2000 || reciboDec.TotalFinal != 3500 {
		t.Fatalf("conversão centavos inesperada: %+v", reciboDec)
	}

	invalidos := []string{
		`{}`,
		`{"cliente":"Sem Itens"}`,
		`{"cliente":"Lista Vazia","items":[]}`,
		`{"cliente":"Item Sem Preco","items":[{"nome":"Teclado"}]}`,
		`{"cliente":"Preco Zero","items":[{"nome":"Teclado","preco":0}]}`,
		`{"cliente":"Preco Negativo","items":[{"nome":"Teclado","preco":-10.5}]}`,
		`{json_quebrado`,
	}
	for _, corpo := range invalidos {
		reqInv := httptest.NewRequest(http.MethodPost, "/pedidos", bytes.NewBufferString(corpo))
		reqInv.Header.Set("Content-Type", "application/json")
		reqInv.Header.Set("X-API-Key", testAPIAuthKey)
		reqInv.Header.Set("X-Signature", assinarBodyHMAC(corpo, testWebhookSecret))
		wInv := httptest.NewRecorder()
		env.router.ServeHTTP(wInv, reqInv)

		if wInv.Code != http.StatusBadRequest {
			t.Fatalf("para payload %s esperava 400, obteve %d: %s", corpo, wInv.Code, wInv.Body.String())
		}
	}
}

func TestHandlers_ListarEBuscarPedidos(t *testing.T) {
	env := setupTestEnv(t)

	reqVazio := httptest.NewRequest(http.MethodGet, "/pedidos", nil)
	reqVazio.Header.Set("X-API-Key", testAPIAuthKey)
	wVazio := httptest.NewRecorder()
	env.router.ServeHTTP(wVazio, reqVazio)
	if wVazio.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d", wVazio.Code)
	}

	criado := criarPedidoTeste(t, env.service, "Ana", []Item{{Nome: "Fone", Preco: 120}})

	reqLista := httptest.NewRequest(http.MethodGet, "/pedidos", nil)
	reqLista.Header.Set("X-API-Key", testAPIAuthKey)
	wLista := httptest.NewRecorder()
	env.router.ServeHTTP(wLista, reqLista)
	if wLista.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d", wLista.Code)
	}
	var lista []Pedido
	if err := json.Unmarshal(wLista.Body.Bytes(), &lista); err != nil {
		t.Fatalf("erro ao decodificar lista: %v", err)
	}
	if len(lista) != 1 || lista[0].ID != criado.ID || lista[0].Status != "CONFIRMADO" {
		t.Fatalf("lista inesperada: %+v", lista)
	}

	reqID := httptest.NewRequest(http.MethodGet, "/pedidos?id="+strconv.FormatInt(criado.ID, 10), nil)
	reqID.Header.Set("X-API-Key", testAPIAuthKey)
	wID := httptest.NewRecorder()
	env.router.ServeHTTP(wID, reqID)
	if wID.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d", wID.Code)
	}

	for _, idInv := range []string{"abc", "0", "-3"} {
		reqBad := httptest.NewRequest(http.MethodGet, "/pedidos?id="+idInv, nil)
		reqBad.Header.Set("X-API-Key", testAPIAuthKey)
		wBad := httptest.NewRecorder()
		env.router.ServeHTTP(wBad, reqBad)
		if wBad.Code != http.StatusBadRequest {
			t.Fatalf("para id=%s esperava 400, obteve %d", idInv, wBad.Code)
		}
	}

	req404 := httptest.NewRequest(http.MethodGet, "/pedidos?id=999", nil)
	req404.Header.Set("X-API-Key", testAPIAuthKey)
	w404 := httptest.NewRecorder()
	env.router.ServeHTTP(w404, req404)
	if w404.Code != http.StatusNotFound {
		t.Fatalf("esperava 404, obteve %d", w404.Code)
	}
}

func TestHandlers_PerguntarIA_ValidacaoEErroNeutro500(t *testing.T) {
	env := setupTestEnv(t)

	reqBad := httptest.NewRequest(http.MethodPost, "/ia/perguntar", bytes.NewBufferString(`{}`))
	reqBad.Header.Set("Content-Type", "application/json")
	reqBad.Header.Set("X-API-Key", testAPIAuthKey)
	wBad := httptest.NewRecorder()
	env.router.ServeHTTP(wBad, reqBad)
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400, obteve %d", wBad.Code)
	}

	env.agente.EnviarChatFn = func(context.Context, ChatRequest) (ChatResponde, error) {
		return ChatResponde{}, errors.New("segredo_interno_api_google_timeout")
	}

	req500 := httptest.NewRequest(http.MethodPost, "/ia/perguntar", bytes.NewBufferString(`{"pergunta":"Oi"}`))
	req500.Header.Set("Content-Type", "application/json")
	req500.Header.Set("X-API-Key", testAPIAuthKey)
	w500 := httptest.NewRecorder()
	env.router.ServeHTTP(w500, req500)

	if w500.Code != http.StatusInternalServerError {
		t.Fatalf("esperava 500, obteve %d", w500.Code)
	}
	if strings.Contains(w500.Body.String(), "segredo_interno_api_google_timeout") {
		t.Fatalf("erro interno vazou na resposta HTTP 500: %s", w500.Body.String())
	}
}

func TestHandlers_LoggerJSONComNivelEContexto(t *testing.T) {
	env := setupTestEnv(t)

	var buf bytes.Buffer
	origLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(origLogger) })

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("X-Request-ID", "req-teste-123")
	w := httptest.NewRecorder()
	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d", w.Code)
	}

	var logEntry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &logEntry); err != nil {
		t.Fatalf("esperava log em JSON válido, obteve %q: %v", buf.String(), err)
	}
	if logEntry["level"] != "INFO" {
		t.Fatalf("esperava level INFO, obteve %v", logEntry["level"])
	}
	if logEntry["request_id"] != "req-teste-123" || logEntry["method"] != "GET" || logEntry["path"] != "/health" {
		t.Fatalf("contexto da requisição ausente no log: %+v", logEntry)
	}
}

func TestHandlers_AuthMiddleware_BloqueiaSemOuComChaveInvalida(t *testing.T) {
	env := setupTestEnv(t)

	rotasProtegidas := []struct {
		metodo string
		path   string
		body   string
	}{
		{http.MethodGet, "/faturamento", ""},
		{http.MethodPost, "/ia/perguntar", `{"pergunta":"Oi"}`},
	}

	for _, rota := range rotasProtegidas {
		// Sem header
		reqSem := httptest.NewRequest(rota.metodo, rota.path, bytes.NewBufferString(rota.body))
		if rota.body != "" {
			reqSem.Header.Set("Content-Type", "application/json")
		}
		wSem := httptest.NewRecorder()
		env.router.ServeHTTP(wSem, reqSem)
		if wSem.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s sem chave: esperava 401, obteve %d", rota.metodo, rota.path, wSem.Code)
		}

		// Chave inválida via X-API-Key
		reqErrado := httptest.NewRequest(rota.metodo, rota.path, bytes.NewBufferString(rota.body))
		reqErrado.Header.Set("X-API-Key", "chave-errada")
		wErrado := httptest.NewRecorder()
		env.router.ServeHTTP(wErrado, reqErrado)
		if wErrado.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s com chave inválida: esperava 401, obteve %d", rota.metodo, rota.path, wErrado.Code)
		}

		// Chave inválida via Bearer
		reqBearerErrado := httptest.NewRequest(rota.metodo, rota.path, bytes.NewBufferString(rota.body))
		reqBearerErrado.Header.Set("Authorization", "Bearer chave-errada")
		wBearerErrado := httptest.NewRecorder()
		env.router.ServeHTTP(wBearerErrado, reqBearerErrado)
		if wBearerErrado.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s com Bearer inválido: esperava 401, obteve %d", rota.metodo, rota.path, wBearerErrado.Code)
		}
	}
}

func TestHandlers_AuthMiddleware_PermiteComXAPIKeyEBearer(t *testing.T) {
	env := setupTestEnv(t)
	criarPedidoTeste(t, env.service, "Lucas", []Item{{Nome: "Teclado", Preco: 35000}})

	// GET /faturamento com X-API-Key
	req1 := httptest.NewRequest(http.MethodGet, "/faturamento", nil)
	req1.Header.Set("X-API-Key", testAPIAuthKey)
	w1 := httptest.NewRecorder()
	env.router.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Fatalf("GET /faturamento com X-API-Key esperava 200, obteve %d: %s", w1.Code, w1.Body.String())
	}
	var fat FaturamentoResponse
	if err := json.Unmarshal(w1.Body.Bytes(), &fat); err != nil {
		t.Fatalf("JSON inválido em /faturamento: %v", err)
	}
	if fat.TotalPedidos != 1 || fat.TotalFaturado != 36500 {
		t.Fatalf("faturamento inesperado: %+v", fat)
	}

	// GET /faturamento com Authorization: Bearer
	req2 := httptest.NewRequest(http.MethodGet, "/faturamento", nil)
	req2.Header.Set("Authorization", "Bearer "+testAPIAuthKey)
	w2 := httptest.NewRecorder()
	env.router.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("GET /faturamento com Bearer esperava 200, obteve %d", w2.Code)
	}

	// Rotas públicas continuam acessíveis sem chave
	for _, path := range []string{"/health"} {
		reqPub := httptest.NewRequest(http.MethodGet, path, nil)
		wPub := httptest.NewRecorder()
		env.router.ServeHTTP(wPub, reqPub)
		if wPub.Code != http.StatusOK {
			t.Fatalf("rota pública %s esperava 200 sem chave, obteve %d", path, wPub.Code)
		}
	}
}

func TestHandlers_ContextoCanceladoPropagaParaAgente(t *testing.T) {
	env := setupTestEnv(t)

	type ctxKey string
	const chaveTeste ctxKey = "rastreamento"

	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), chaveTeste, "ok"))
	var valorRecebido any
	var errCtxAposCancelar error

	env.agente.EnviarChatFn = func(reqCtx context.Context, _ ChatRequest) (ChatResponde, error) {
		valorRecebido = reqCtx.Value(chaveTeste)
		cancel()
		errCtxAposCancelar = reqCtx.Err()
		return ChatResponde{}, errCtxAposCancelar
	}

	req := httptest.NewRequest(http.MethodPost, "/ia/perguntar", bytes.NewBufferString(`{"pergunta":"Oi"}`)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testAPIAuthKey)
	w := httptest.NewRecorder()
	env.router.ServeHTTP(w, req)

	if valorRecebido != "ok" {
		t.Fatalf("esperava valor do contexto da requisição no agente, obteve %v", valorRecebido)
	}
	if !errors.Is(errCtxAposCancelar, context.Canceled) {
		t.Fatalf("esperava context.Canceled propagado para o agente, obteve %v", errCtxAposCancelar)
	}
}

func TestMain_EncerrarRecursosFechaBancoEServidores(t *testing.T) {
	env := setupTestEnv(t)

	srv := &http.Server{Handler: env.router}
	sse := server.NewSSEServer(construirServidorMCP(env.app.IAPort, env.agente.GerarEmbeddingFn))
	buscaWorker := env.service.BuscaWorker()
	buscaWorker.Iniciar()
	if !env.service.RegistrarBusca(EventoBusca{TenantID: defaultTenantID, Termo: "  Mouse Gamer  ", ResultadosEncontrados: 4}) {
		t.Fatalf("esperava enfileirar evento de busca antes do shutdown")
	}

	outboxWorker := NovoOutboxWorker(env.repo)
	outboxWorker.Iniciar(context.Background())

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	encerrarRecursos(ctx, srv, sse, buscaWorker, outboxWorker, env.db)

	sqlDB, err := env.db.DB()
	if err != nil {
		t.Fatalf("erro ao obter sql.DB: %v", err)
	}
	if err := sqlDB.Ping(); err == nil {
		t.Fatalf("esperava erro no Ping após fechar o banco no graceful shutdown")
	}
}

func TestRateLimiter_JanelaDeslizante(t *testing.T) {
	agora := time.Date(2026, 12, 9, 17, 0, 0, 0, time.UTC)
	limiter := NovoRateLimiter(2, time.Minute)
	limiter.SetClock(func() time.Time { return agora })

	if ok, _ := limiter.Permitir("10.0.0.1"); !ok {
		t.Fatalf("esperava 1a requisição permitida")
	}
	if ok, _ := limiter.Permitir("10.0.0.1"); !ok {
		t.Fatalf("esperava 2a requisição permitida")
	}
	if ok, retry := limiter.Permitir("10.0.0.1"); ok || retry <= 0 {
		t.Fatalf("esperava 3a requisição bloqueada com retry > 0, obteve ok=%v retry=%v", ok, retry)
	}

	// Outro cliente não é afetado
	if ok, _ := limiter.Permitir("10.0.0.2"); !ok {
		t.Fatalf("esperava outro cliente permitido")
	}

	// Avança além da janela de 1 minuto
	agora = agora.Add(61 * time.Second)
	if ok, _ := limiter.Permitir("10.0.0.1"); !ok {
		t.Fatalf("esperava liberação após expirar a janela de 1 minuto")
	}
}

func TestHandlers_RateLimitIA_Retorna429(t *testing.T) {
	env := setupTestEnv(t)
	env.agente.EnviarChatFn = func(context.Context, ChatRequest) (ChatResponde, error) {
		return ChatResponde{
			Choices: []Choice{{Message: Message{Role: "assistant", Content: "Ok"}}},
		}, nil
	}

	limiter := NovoRateLimiter(2, time.Minute)
	router := setupRouter(env.handler, testAPIAuthKey, testWebhookSecret, limiter)

	for i := 1; i <= 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/ia/perguntar", bytes.NewBufferString(`{"pergunta":"Oi"}`))
		req.RemoteAddr = "192.0.2.10:1234"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-API-Key", testAPIAuthKey)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("requisição %d esperava 200, obteve %d: %s", i, w.Code, w.Body.String())
		}
	}

	// 3a requisição do mesmo IP dentro de 1 minuto -> 429 Too Many Requests
	req3 := httptest.NewRequest(http.MethodPost, "/ia/perguntar", bytes.NewBufferString(`{"pergunta":"Oi"}`))
	req3.RemoteAddr = "192.0.2.10:1234"
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("X-API-Key", testAPIAuthKey)
	w3 := httptest.NewRecorder()
	router.ServeHTTP(w3, req3)

	if w3.Code != http.StatusTooManyRequests {
		t.Fatalf("esperava 429 na 3a requisição, obteve %d: %s", w3.Code, w3.Body.String())
	}
	if w3.Header().Get("Retry-After") == "" {
		t.Fatalf("esperava header Retry-After na resposta 429")
	}
}

func TestHandlers_ListarPedidosPaginacaoEFiltros(t *testing.T) {
	env := setupTestEnv(t)
	criarPedidoTeste(t, env.service, "Lucas", []Item{{Nome: "Item1", Preco: 1000}})
	criarPedidoTeste(t, env.service, "Ana", []Item{{Nome: "Item2", Preco: 2000}})
	criarPedidoTeste(t, env.service, "Lucas Silva", []Item{{Nome: "Item3", Preco: 3000}})
	p4 := criarPedidoTeste(t, env.service, "Maria", []Item{{Nome: "Item4", Preco: 4000}})
	criarPedidoTeste(t, env.service, "Pedro", []Item{{Nome: "Item5", Preco: 5000}})

	if _, err := env.service.AtualizarStatusPedido(contextoComTenantID(context.Background(), defaultTenantID), p4.ID, "CANCELADO"); err != nil {
		t.Fatalf("erro ao cancelar pedido: %v", err)
	}

	// Paginação: page=2, limit=2 -> retorna 2 registros de um total de 5
	reqPag := httptest.NewRequest(http.MethodGet, "/pedidos?page=2&limit=2", nil)
	reqPag.Header.Set("X-API-Key", testAPIAuthKey)
	wPag := httptest.NewRecorder()
	env.router.ServeHTTP(wPag, reqPag)
	if wPag.Code != http.StatusOK {
		t.Fatalf("esperava 200 na paginação, obteve %d: %s", wPag.Code, wPag.Body.String())
	}
	var pag []Pedido
	if err := json.Unmarshal(wPag.Body.Bytes(), &pag); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if len(pag) != 2 || pag[0].Cliente != "Lucas Silva" || pag[1].Cliente != "Maria" {
		t.Fatalf("página 2 inesperada: %+v", pag)
	}
	if wPag.Header().Get("X-Total-Count") != "5" || wPag.Header().Get("X-Page") != "2" || wPag.Header().Get("X-Limit") != "2" {
		t.Fatalf("headers de paginação inesperados: total=%s page=%s limit=%s",
			wPag.Header().Get("X-Total-Count"), wPag.Header().Get("X-Page"), wPag.Header().Get("X-Limit"))
	}

	// Filtro por status
	reqStatus := httptest.NewRequest(http.MethodGet, "/pedidos?status=cancelado", nil)
	reqStatus.Header.Set("X-API-Key", testAPIAuthKey)
	wStatus := httptest.NewRecorder()
	env.router.ServeHTTP(wStatus, reqStatus)
	if wStatus.Code != http.StatusOK {
		t.Fatalf("esperava 200 no filtro de status, obteve %d", wStatus.Code)
	}
	var cancelados []Pedido
	_ = json.Unmarshal(wStatus.Body.Bytes(), &cancelados)
	if len(cancelados) != 1 || cancelados[0].Cliente != "Maria" {
		t.Fatalf("filtro por status inesperado: %+v", cancelados)
	}

	// Filtro por cliente (case-insensitive)
	reqCliente := httptest.NewRequest(http.MethodGet, "/pedidos?cliente=lucas", nil)
	reqCliente.Header.Set("X-API-Key", testAPIAuthKey)
	wCliente := httptest.NewRecorder()
	env.router.ServeHTTP(wCliente, reqCliente)
	if wCliente.Code != http.StatusOK {
		t.Fatalf("esperava 200 no filtro de cliente, obteve %d", wCliente.Code)
	}
	var porCliente []Pedido
	_ = json.Unmarshal(wCliente.Body.Bytes(), &porCliente)
	if len(porCliente) != 2 {
		t.Fatalf("esperava 2 pedidos para cliente=lucas, obteve %d", len(porCliente))
	}

	// Parâmetros inválidos -> 400
	for _, query := range []string{"page=0", "limit=-1", "page=abc", "status=INVALIDO"} {
		reqInv := httptest.NewRequest(http.MethodGet, "/pedidos?"+query, nil)
		reqInv.Header.Set("X-API-Key", testAPIAuthKey)
		wInv := httptest.NewRecorder()
		env.router.ServeHTTP(wInv, reqInv)
		if wInv.Code != http.StatusBadRequest {
			t.Fatalf("para %s esperava 400, obteve %d", query, wInv.Code)
		}
	}
}

func TestHandlers_RequestIDPropagaDoMiddlewareAteAgente(t *testing.T) {
	env := setupTestEnv(t)

	var buf bytes.Buffer
	origLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(origLogger) })

	chamadas := 0
	env.agente.EnviarChatFn = func(_ context.Context, _ ChatRequest) (ChatResponde, error) {
		chamadas++
		if chamadas == 1 {
			return ChatResponde{
				Choices: []Choice{{
					Message: Message{
						Role: "assistant",
						ToolCalls: []ToolCall{{
							ID:   "call_trace",
							Type: "function",
							Function: FunctionCall{
								Name:      "listar_pedidos",
								Arguments: "{}",
							},
						}},
					},
				}},
			}, nil
		}
		return ChatResponde{
			Choices: []Choice{{Message: Message{Role: "assistant", Content: "Pronto"}}},
		}, nil
	}

	req := httptest.NewRequest(http.MethodPost, "/ia/perguntar", bytes.NewBufferString(`{"pergunta":"Listar"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testAPIAuthKey)
	req.Header.Set("X-Request-ID", "trace-e2e-999")
	w := httptest.NewRecorder()
	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d: %s", w.Code, w.Body.String())
	}

	linhas := strings.Split(strings.TrimSpace(buf.String()), "\n")
	encontrouToolLog := false
	encontrouHTTPLog := false
	for _, linha := range linhas {
		var entry map[string]any
		if err := json.Unmarshal([]byte(linha), &entry); err != nil {
			t.Fatalf("log inválido: %q (%v)", linha, err)
		}
		if entry["request_id"] != "trace-e2e-999" {
			continue
		}
		if entry["msg"] == "executando tool" && entry["tool"] == "listar_pedidos" {
			encontrouToolLog = true
		}
		if entry["msg"] == "requisição HTTP finalizada" {
			encontrouHTTPLog = true
		}
	}

	if !encontrouToolLog || !encontrouHTTPLog {
		t.Fatalf("esperava request_id nos logs do agente e do HTTP (tool=%v http=%v)\nlogs:\n%s",
			encontrouToolLog, encontrouHTTPLog, buf.String())
	}
}

func TestHandlers_SwaggerUI(t *testing.T) {
	env := setupTestEnv(t)

	reqUI := httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil)
	wUI := httptest.NewRecorder()
	env.router.ServeHTTP(wUI, reqUI)
	if wUI.Code != http.StatusOK {
		t.Fatalf("GET /swagger/index.html esperava 200, obteve %d", wUI.Code)
	}

	reqSpec := httptest.NewRequest(http.MethodGet, "/swagger/doc.json", nil)
	wSpec := httptest.NewRecorder()
	env.router.ServeHTTP(wSpec, reqSpec)
	if wSpec.Code != http.StatusOK {
		t.Fatalf("GET /swagger/doc.json esperava 200, obteve %d", wSpec.Code)
	}

	specBody := wSpec.Body.String()
	for _, rota := range []string{"/pedidos", "/faturamento", "/ia/perguntar"} {
		if !strings.Contains(specBody, rota) {
			t.Fatalf("esperava rota %s no swagger/doc.json", rota)
		}
	}
}

func TestHandlers_CriarPedido_HMACInvalidoOuAusente(t *testing.T) {
	env := setupTestEnv(t)
	payload := `{"cliente":"Lucas Lima","items":[{"nome":"Teclado","preco":350.00}]}`

	// 1. Sem header de assinatura -> 401
	reqSem := httptest.NewRequest(http.MethodPost, "/pedidos", bytes.NewBufferString(payload))
	reqSem.Header.Set("Content-Type", "application/json")
	reqSem.Header.Set("X-API-Key", testAPIAuthKey)
	wSem := httptest.NewRecorder()
	env.router.ServeHTTP(wSem, reqSem)
	if wSem.Code != http.StatusUnauthorized {
		t.Fatalf("sem assinatura esperava 401, obteve %d", wSem.Code)
	}

	// 2. Assinatura inválida / corpo adulterado -> 401
	reqAdulterado := httptest.NewRequest(http.MethodPost, "/pedidos", bytes.NewBufferString(`{"cliente":"Forjado","items":[{"nome":"Teclado","preco":1}]}`))
	reqAdulterado.Header.Set("Content-Type", "application/json")
	reqAdulterado.Header.Set("X-API-Key", testAPIAuthKey)
	reqAdulterado.Header.Set("X-Signature", assinarBodyHMAC(payload, testWebhookSecret))
	wAdulterado := httptest.NewRecorder()
	env.router.ServeHTTP(wAdulterado, reqAdulterado)
	if wAdulterado.Code != http.StatusUnauthorized {
		t.Fatalf("corpo adulterado esperava 401, obteve %d", wAdulterado.Code)
	}

	// 3. Formato não-hex -> 401
	reqHex := httptest.NewRequest(http.MethodPost, "/pedidos", bytes.NewBufferString(payload))
	reqHex.Header.Set("Content-Type", "application/json")
	reqHex.Header.Set("X-API-Key", testAPIAuthKey)
	reqHex.Header.Set("X-Signature", "nao-e-hex")
	wHex := httptest.NewRecorder()
	env.router.ServeHTTP(wHex, reqHex)
	if wHex.Code != http.StatusUnauthorized {
		t.Fatalf("hex inválido esperava 401, obteve %d", wHex.Code)
	}

	// 4. X-Hub-Signature-256 com prefixo sha256= válido -> 201
	reqHub := httptest.NewRequest(http.MethodPost, "/pedidos", bytes.NewBufferString(payload))
	reqHub.Header.Set("Content-Type", "application/json")
	reqHub.Header.Set("X-API-Key", testAPIAuthKey)
	reqHub.Header.Set("X-Hub-Signature-256", "sha256="+assinarBodyHMAC(payload, testWebhookSecret))
	wHub := httptest.NewRecorder()
	env.router.ServeHTTP(wHub, reqHub)
	if wHub.Code != http.StatusCreated {
		t.Fatalf("X-Hub-Signature-256 válido esperava 201, obteve %d: %s", wHub.Code, wHub.Body.String())
	}
}

func TestHandlers_CriarPedido_WebhookDuplicadoIdempotente(t *testing.T) {
	env := setupTestEnv(t)
	payload := `{"external_id":"shopify-999","cliente":"Lucas Lima","items":[{"nome":"Teclado","preco":350.00}]}`
	assinatura := assinarBodyHMAC(payload, testWebhookSecret)

	var ids []int64
	for i := 1; i <= 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/pedidos", bytes.NewBufferString(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-API-Key", testAPIAuthKey)
		req.Header.Set("X-Signature", assinatura)
		w := httptest.NewRecorder()
		env.router.ServeHTTP(w, req)

		if w.Code != http.StatusCreated {
			t.Fatalf("tentativa %d esperava 201, obteve %d: %s", i, w.Code, w.Body.String())
		}
		var recibo ReciboResposta
		if err := json.Unmarshal(w.Body.Bytes(), &recibo); err != nil {
			t.Fatalf("JSON inválido: %v", err)
		}
		ids = append(ids, recibo.ID)
	}

	if ids[0] != ids[1] {
		t.Fatalf("esperava mesmo pedido_id para webhook duplicado, obteve %v", ids)
	}

	pedidos := env.service.ListarPedidos(contextoComTenantID(context.Background(), defaultTenantID))
	if len(pedidos) != 1 {
		t.Fatalf("esperava apenas 1 pedido no banco após webhook repetido, obteve %d", len(pedidos))
	}
}

func TestHandlers_PerguntarIA_StreamingSSE(t *testing.T) {
	env := setupTestEnv(t)

	env.agente.EnviarChatStream = func(_ context.Context, req ChatRequest, onDelta func(string) error) (Message, error) {
		if !req.Stream {
			t.Fatalf("esperava req.Stream=true")
		}
		_ = onDelta("Prazo de ")
		_ = onDelta("30 dias.")
		return Message{Role: "assistant", Content: "Prazo de 30 dias."}, nil
	}

	req := httptest.NewRequest(http.MethodPost, "/ia/perguntar?stream=true", bytes.NewBufferString(`{"pergunta":"Qual o prazo?"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testAPIAuthKey)
	w := httptest.NewRecorder()
	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("esperava 200 no streaming SSE, obteve %d: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("esperava Content-Type text/event-stream, obteve %q", w.Header().Get("Content-Type"))
	}

	corpo := w.Body.String()
	for _, esperado := range []string{"Prazo de ", "30 dias.", "[DONE]"} {
		if !strings.Contains(corpo, esperado) {
			t.Fatalf("esperava %q no stream SSE, obteve:\n%s", esperado, corpo)
		}
	}
}

func TestHandlers_MetricsPrometheus(t *testing.T) {
	env := setupTestEnv(t)

	// Gera uma requisição 200 e uma 400
	env.router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health", nil))
	env.router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/pedidos?id=abc", nil))

	// Gera métrica do agente e erro de LLM
	env.agente.EnviarChatFn = func(context.Context, ChatRequest) (ChatResponde, error) {
		return ChatResponde{Choices: []Choice{{Message: Message{Role: "assistant", Content: "Ok"}}}}, nil
	}
	_, _ = env.agente.Executar(context.Background(), "Oi", "")
	appMetrics.ObservarErroLLM("http", "503")

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("X-API-Key", testAPIAuthKey)
	w := httptest.NewRecorder()
	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("GET /metrics esperava 200, obteve %d", w.Code)
	}

	corpo := w.Body.String()
	for _, metrica := range []string{
		"loja_http_request_duration_seconds",
		"loja_http_errors_total",
		"loja_llm_api_errors_total",
		"loja_agente_duration_seconds",
	} {
		if !strings.Contains(corpo, metrica) {
			t.Fatalf("esperava métrica %s em /metrics", metrica)
		}
	}
}
