package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSSEStream_AuthRateLimitEHeaders(t *testing.T) {
	env := setupTestEnv(t)
	env.agente.gerarEmbedding = func(context.Context, string) ([]float64, error) {
		return nil, nil
	}
	env.agente.enviarChatStream = func(_ context.Context, _ ChatRequest, onDelta func(string) error) (Message, error) {
		_ = onDelta("Oi!")
		return Message{Role: "assistant", Content: "Oi!"}, nil
	}

	identities := map[string]AuthIdentity{
		"key-a-admin": {TenantID: "tenant_a", Role: "admin"},
	}
	iaLimiter := NovoRateLimiter(1, time.Minute)
	router := setupRouterComIdentidades(env.handler, identities, map[string]string{"pub-a": "tenant_a"}, testWebhookSecret, iaLimiter, NovoRateLimiter(60, time.Minute), "http://localhost:5173")

	// 1. Sem token -> 401
	reqSem := httptest.NewRequest(http.MethodPost, "/ia/perguntar/stream", strings.NewReader(`{"pergunta":"Oi"}`))
	reqSem.Header.Set("Content-Type", "application/json")
	wSem := httptest.NewRecorder()
	router.ServeHTTP(wSem, reqSem)
	if wSem.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 sem token, obteve %d", wSem.Code)
	}

	// 2. Com token válido -> 200 + headers SSE obrigatórios
	reqOk := httptest.NewRequest(http.MethodPost, "/ia/perguntar/stream", strings.NewReader(`{"pergunta":"Oi"}`))
	reqOk.Header.Set("Content-Type", "application/json")
	reqOk.Header.Set("Authorization", "Bearer key-a-admin")
	reqOk.RemoteAddr = "10.2.2.2:4000"
	wOk := httptest.NewRecorder()
	router.ServeHTTP(wOk, reqOk)
	if wOk.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d: %s", wOk.Code, wOk.Body.String())
	}
	if ct := wOk.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("Content-Type inesperado: %q", ct)
	}
	if wOk.Header().Get("X-Accel-Buffering") != "no" || wOk.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("headers SSE de proxy ausentes: X-Accel-Buffering=%q Cache-Control=%q",
			wOk.Header().Get("X-Accel-Buffering"), wOk.Header().Get("Cache-Control"))
	}

	// 3. 2a requisição no mesmo tenant+IP (limite=1) -> 429
	req429 := httptest.NewRequest(http.MethodPost, "/ia/perguntar/stream", strings.NewReader(`{"pergunta":"Oi de novo"}`))
	req429.Header.Set("Content-Type", "application/json")
	req429.Header.Set("Authorization", "Bearer key-a-admin")
	req429.RemoteAddr = "10.2.2.2:4000"
	w429 := httptest.NewRecorder()
	router.ServeHTTP(w429, req429)
	if w429.Code != http.StatusTooManyRequests {
		t.Fatalf("esperava 429 ao exceder rate limit, obteve %d", w429.Code)
	}
}

func TestSSEStream_ToolCallingStatusDeltaDoneEOrdem(t *testing.T) {
	env := setupTestEnv(t)
	criarPedidoTeste(t, env.service, "Lucas", []Item{{Nome: "Teclado", Preco: 30000}})

	env.agente.gerarEmbedding = func(context.Context, string) ([]float64, error) {
		return nil, nil
	}

	chamadas := 0
	env.agente.enviarChatStream = func(_ context.Context, _ ChatRequest, onDelta func(string) error) (Message, error) {
		chamadas++
		if chamadas == 1 {
			return Message{
				Role: "assistant",
				ToolCalls: []ToolCall{{
					ID:   "call_fat_1",
					Type: "function",
					Function: FunctionCall{
						Name:      "obter_faturamento",
						Arguments: "{}",
					},
				}},
			}, nil
		}
		_ = onDelta("Faturamento ")
		_ = onDelta("R$ 315,00.")
		return Message{Role: "assistant", Content: "Faturamento R$ 315,00."}, nil
	}

	req := httptest.NewRequest(http.MethodPost, "/ia/perguntar/stream", strings.NewReader(`{"pergunta":"Qual o faturamento?"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testAPIAuthKey)
	w := httptest.NewRecorder()
	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d: %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	idxStatus := strings.Index(body, "event: status\ndata: {\"step\":\"executando_tool\",\"tool\":\"obter_faturamento\"}")
	idxDelta1 := strings.Index(body, "event: delta\ndata: {\"text\":\"Faturamento \"}")
	idxDelta2 := strings.Index(body, "event: delta\ndata: {\"text\":\"R$ 315,00.\"}")
	idxDone := strings.Index(body, "event: done\ndata: {\"cached\":false}")

	if idxStatus < 0 || idxDelta1 < 0 || idxDelta2 < 0 || idxDone < 0 {
		t.Fatalf("eventos SSE esperados ausentes no corpo:\n%s", body)
	}
	if !(idxStatus < idxDelta1 && idxDelta1 < idxDelta2 && idxDelta2 < idxDone) {
		t.Fatalf("ordem dos eventos SSE inválida: status=%d delta1=%d delta2=%d done=%d", idxStatus, idxDelta1, idxDelta2, idxDone)
	}
}

func TestSSEStream_CacheHitIsoladoPorTenant(t *testing.T) {
	env := setupTestEnv(t)

	identities := map[string]AuthIdentity{
		"key-a": {TenantID: "tenant_a", Role: "admin"},
		"key-b": {TenantID: "tenant_b", Role: "admin"},
	}
	router := setupRouterComIdentidades(env.handler, identities, map[string]string{"pub-a": "tenant_a"}, testWebhookSecret, NovoRateLimiter(20, time.Minute), NovoRateLimiter(60, time.Minute))

	env.agente.gerarEmbedding = func(context.Context, string) ([]float64, error) {
		return []float64{1, 0, 0}, nil
	}

	chamadasLLM := 0
	env.agente.enviarChatStream = func(ctx context.Context, _ ChatRequest, onDelta func(string) error) (Message, error) {
		chamadasLLM++
		resp := "Resposta exclusiva de " + tenantIDDoContexto(ctx)
		_ = onDelta(resp)
		return Message{Role: "assistant", Content: resp}, nil
	}

	// 1. Tenant A (miss -> cached:false)
	reqA1 := httptest.NewRequest(http.MethodPost, "/ia/perguntar/stream", strings.NewReader(`{"pergunta":"Qual o prazo?","session_id":"s1"}`))
	reqA1.Header.Set("Content-Type", "application/json")
	reqA1.Header.Set("X-API-Key", "key-a")
	wA1 := httptest.NewRecorder()
	router.ServeHTTP(wA1, reqA1)
	if !strings.Contains(wA1.Body.String(), `"cached":false`) || !strings.Contains(wA1.Body.String(), "tenant_a") {
		t.Fatalf("1a resposta tenant_a inesperada: %s", wA1.Body.String())
	}

	// 2. Tenant A repete (hit -> status cache + delta + cached:true sem chamar LLM)
	reqA2 := httptest.NewRequest(http.MethodPost, "/ia/perguntar/stream", strings.NewReader(`{"pergunta":"Qual o prazo?","session_id":"s1"}`))
	reqA2.Header.Set("Content-Type", "application/json")
	reqA2.Header.Set("X-API-Key", "key-a")
	wA2 := httptest.NewRecorder()
	router.ServeHTTP(wA2, reqA2)
	if !strings.Contains(wA2.Body.String(), `"step":"cache"`) || !strings.Contains(wA2.Body.String(), `"cached":true`) {
		t.Fatalf("esperava cache hit no stream para tenant_a: %s", wA2.Body.String())
	}
	if chamadasLLM != 1 {
		t.Fatalf("esperava 1 chamada à LLM após cache hit, obteve %d", chamadasLLM)
	}

	// 3. Tenant B faz mesma pergunta e mesma sessão (miss -> NÃO recebe cache de tenant_a)
	reqB := httptest.NewRequest(http.MethodPost, "/ia/perguntar/stream", strings.NewReader(`{"pergunta":"Qual o prazo?","session_id":"s1"}`))
	reqB.Header.Set("Content-Type", "application/json")
	reqB.Header.Set("X-API-Key", "key-b")
	wB := httptest.NewRecorder()
	router.ServeHTTP(wB, reqB)
	if !strings.Contains(wB.Body.String(), `"cached":false`) || !strings.Contains(wB.Body.String(), "tenant_b") || strings.Contains(wB.Body.String(), "tenant_a") {
		t.Fatalf("tenant_b vazou cache ou retornou resposta incorreta: %s", wB.Body.String())
	}
	if chamadasLLM != 2 {
		t.Fatalf("esperava 2 chamadas à LLM após miss de tenant_b, obteve %d", chamadasLLM)
	}
}

func TestSSEStream_CancelamentoContextoEErroAmigavel(t *testing.T) {
	env := setupTestEnv(t)
	env.agente.gerarEmbedding = func(context.Context, string) ([]float64, error) {
		return nil, nil
	}

	// 1. Cancelamento de contexto interrompe o stream imediatamente
	ctx, cancel := context.WithCancel(context.Background())
	env.agente.enviarChatStream = func(reqCtx context.Context, _ ChatRequest, onDelta func(string) error) (Message, error) {
		_ = onDelta("parte 1")
		cancel()
		<-reqCtx.Done()
		return Message{}, reqCtx.Err()
	}

	reqCancel := httptest.NewRequest(http.MethodPost, "/ia/perguntar/stream", strings.NewReader(`{"pergunta":"Texto longo"}`)).WithContext(ctx)
	reqCancel.Header.Set("Content-Type", "application/json")
	reqCancel.Header.Set("X-API-Key", testAPIAuthKey)
	wCancel := httptest.NewRecorder()
	env.router.ServeHTTP(wCancel, reqCancel)
	if wCancel.Code != http.StatusOK {
		t.Fatalf("esperava 200 no início do stream, obteve %d", wCancel.Code)
	}

	// 2. Erro interno da LLM emite event: error neutro sem vazar detalhes
	env.agente.enviarChatStream = func(context.Context, ChatRequest, func(string) error) (Message, error) {
		return Message{}, errors.New("segredo_interno_api_google_503")
	}

	reqErr := httptest.NewRequest(http.MethodPost, "/ia/perguntar/stream", strings.NewReader(`{"pergunta":"Falha"}`))
	reqErr.Header.Set("Content-Type", "application/json")
	reqErr.Header.Set("X-API-Key", testAPIAuthKey)
	wErr := httptest.NewRecorder()
	env.router.ServeHTTP(wErr, reqErr)
	bodyErr := wErr.Body.String()
	if !strings.Contains(bodyErr, "event: error\ndata: {\"erro\":\"Falha ao consultar IA\"}") {
		t.Fatalf("esperava evento SSE de erro amigável, obteve: %s", bodyErr)
	}
	if strings.Contains(bodyErr, "segredo_interno_api_google_503") {
		t.Fatalf("vazou detalhe interno no stream SSE: %s", bodyErr)
	}
}

func TestCORS_MiddlewarePermiteOrigemAutorizadaEBloqueiaNaoAutorizada(t *testing.T) {
	env := setupTestEnv(t)

	// Origem permitida (default http://localhost:5173)
	reqOk := httptest.NewRequest(http.MethodOptions, "/health", nil)
	reqOk.Header.Set("Origin", "http://localhost:5173")
	wOk := httptest.NewRecorder()
	env.router.ServeHTTP(wOk, reqOk)
	if wOk.Code != http.StatusNoContent || wOk.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Fatalf("esperava 204 e ACAO para origem permitida, obteve code=%d acao=%q", wOk.Code, wOk.Header().Get("Access-Control-Allow-Origin"))
	}

	// Origem não autorizada -> 403 e sem ACAO
	reqDeny := httptest.NewRequest(http.MethodOptions, "/health", nil)
	reqDeny.Header.Set("Origin", "https://malicioso.example")
	wDeny := httptest.NewRecorder()
	env.router.ServeHTTP(wDeny, reqDeny)
	if wDeny.Code != http.StatusForbidden || wDeny.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("esperava 403 sem ACAO para origem bloqueada, obteve code=%d acao=%q", wDeny.Code, wDeny.Header().Get("Access-Control-Allow-Origin"))
	}
}
