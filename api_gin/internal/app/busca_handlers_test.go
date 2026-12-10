package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHandlers_EventosBusca_AceitoValidacaoERateLimit(t *testing.T) {
	env := setupTestEnv(t)
	worker := env.service.BuscaWorker()
	worker.SetFlushInterval(10 * time.Minute)
	worker.Iniciar()

	keyRoles := map[string]string{
		testAPIAuthKey:   "admin",
		"key-marketing":  "marketing",
		"key-financeiro": "financeiro",
	}
	eventosLimiter := NovoRateLimiter(2, time.Minute)
	router := setupRouterComRBAC(env.handler, keyRoles, testWebhookSecret, env.limiter, eventosLimiter)

	// 1. Payload inválido (termo > 100 chars) -> 400
	termoLongo := strings.Repeat("a", 101)
	bodyInvalido, _ := json.Marshal(map[string]any{
		"termo":                  termoLongo,
		"resultados_encontrados": 1,
	})
	reqInv := httptest.NewRequest(http.MethodPost, "/eventos/busca", bytes.NewReader(bodyInvalido))
	reqInv.Header.Set("Content-Type", "application/json")
	reqInv.Header.Set("X-Tenant-Key", defaultTenantPublicKey)
	reqInv.RemoteAddr = "10.0.0.10:1234"
	wInv := httptest.NewRecorder()
	router.ServeHTTP(wInv, reqInv)
	if wInv.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 para termo > 100 chars, obteve %d: %s", wInv.Code, wInv.Body.String())
	}

	// 2. Payload válido -> 202 Accepted
	bodyValido := `{"termo":"  Fone Bluetooth  ","resultados_encontrados":0,"categoria":"audio"}`
	reqOk := httptest.NewRequest(http.MethodPost, "/eventos/busca", strings.NewReader(bodyValido))
	reqOk.Header.Set("Content-Type", "application/json")
	reqOk.Header.Set("X-Tenant-Key", defaultTenantPublicKey)
	reqOk.RemoteAddr = "10.0.0.10:1234"
	wOk := httptest.NewRecorder()
	router.ServeHTTP(wOk, reqOk)
	if wOk.Code != http.StatusAccepted {
		t.Fatalf("esperava 202 Accepted, obteve %d: %s", wOk.Code, wOk.Body.String())
	}

	// 3. Terceira requisição do mesmo IP (limite=2) -> 429 Too Many Requests
	reqLimit := httptest.NewRequest(http.MethodPost, "/eventos/busca", strings.NewReader(bodyValido))
	reqLimit.Header.Set("Content-Type", "application/json")
	reqLimit.Header.Set("X-Tenant-Key", defaultTenantPublicKey)
	reqLimit.RemoteAddr = "10.0.0.10:1234"
	wLimit := httptest.NewRecorder()
	router.ServeHTTP(wLimit, reqLimit)
	if wLimit.Code != http.StatusTooManyRequests {
		t.Fatalf("esperava 429 Too Many Requests, obteve %d: %s", wLimit.Code, wLimit.Body.String())
	}

	// Drena fila e verifica persistência no banco
	worker.Encerrar()
	tendencias, err := env.repo.BuscarTendencias(contextoComTenantID(reqOk.Context(), defaultTenantID), 7, 10, true)
	if err != nil {
		t.Fatalf("erro ao consultar tendências: %v", err)
	}
	if len(tendencias) != 1 || tendencias[0].Termo != "fone bluetooth" || tendencias[0].TotalBuscas != 1 {
		t.Fatalf("esperava 1 busca normalizada 'fone bluetooth', obteve %+v", tendencias)
	}
}

func TestHandlers_AnalyticsTendencias_RBACEQueryParams(t *testing.T) {
	env := setupTestEnv(t)

	// Popula dados diretamente no repositório
	agora := time.Now()
	if err := env.repo.SalvarEventos(contextoComTenantID(t.Context(), defaultTenantID), []EventoBusca{
		{Termo: "notebook gamer", ResultadosEncontrados: 12, CreatedAt: agora.Add(-1 * time.Hour)},
		{Termo: "notebook gamer", ResultadosEncontrados: 8, CreatedAt: agora.Add(-2 * time.Hour)},
		{Termo: "ssd 4tb", ResultadosEncontrados: 0, CreatedAt: agora.Add(-30 * time.Minute)},
	}); err != nil {
		t.Fatalf("falha ao popular eventos: %v", err)
	}

	keyRoles := map[string]string{
		testAPIAuthKey:   "admin",
		"key-marketing":  "marketing",
		"key-financeiro": "financeiro",
	}
	router := setupRouterComRBAC(env.handler, keyRoles, testWebhookSecret, env.limiter, NovoRateLimiter(60, time.Minute))

	// 1. Sem token -> 401
	reqSemToken := httptest.NewRequest(http.MethodGet, "/analytics/tendencias", nil)
	wSemToken := httptest.NewRecorder()
	router.ServeHTTP(wSemToken, reqSemToken)
	if wSemToken.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 sem token, obteve %d: %s", wSemToken.Code, wSemToken.Body.String())
	}

	// 2. Perfil financeiro -> 403
	reqFin := httptest.NewRequest(http.MethodGet, "/analytics/tendencias", nil)
	reqFin.Header.Set("X-API-Key", "key-financeiro")
	wFin := httptest.NewRecorder()
	router.ServeHTTP(wFin, reqFin)
	if wFin.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para perfil financeiro, obteve %d: %s", wFin.Code, wFin.Body.String())
	}

	// 3. Perfil marketing com limite acima do teto (100 -> 50) e sem_resultado=true -> 200
	reqMkt := httptest.NewRequest(http.MethodGet, "/analytics/tendencias?dias=7&limite=100&sem_resultado=true", nil)
	reqMkt.Header.Set("X-API-Key", "key-marketing")
	wMkt := httptest.NewRecorder()
	router.ServeHTTP(wMkt, reqMkt)
	if wMkt.Code != http.StatusOK {
		t.Fatalf("esperava 200 para perfil marketing, obteve %d: %s", wMkt.Code, wMkt.Body.String())
	}

	var resp struct {
		Dias         int                  `json:"dias"`
		Limite       int                  `json:"limite"`
		SemResultado bool                 `json:"sem_resultado"`
		Tendencias   []TendenciaResultado `json:"tendencias"`
	}
	if err := json.Unmarshal(wMkt.Body.Bytes(), &resp); err != nil {
		t.Fatalf("erro ao decodificar resposta: %v", err)
	}
	if resp.Dias != 7 || resp.Limite != 50 || !resp.SemResultado {
		t.Fatalf("parâmetros inesperados na resposta: %+v", resp)
	}
	if len(resp.Tendencias) != 1 || resp.Tendencias[0].Termo != "ssd 4tb" {
		t.Fatalf("esperava apenas 'ssd 4tb' sem resultado, obteve %+v", resp.Tendencias)
	}

	// 4. Perfil admin (padrões dias=7, limite=10, sem_resultado=false) -> 200
	reqAdmin := httptest.NewRequest(http.MethodGet, "/analytics/tendencias", nil)
	reqAdmin.Header.Set("Authorization", "Bearer "+testAPIAuthKey)
	wAdmin := httptest.NewRecorder()
	router.ServeHTTP(wAdmin, reqAdmin)
	if wAdmin.Code != http.StatusOK {
		t.Fatalf("esperava 200 para perfil admin, obteve %d: %s", wAdmin.Code, wAdmin.Body.String())
	}

	// 5. Query params inválidos -> 400
	for _, rotaInvalida := range []string{
		"/analytics/tendencias?dias=0",
		"/analytics/tendencias?limite=-5",
		"/analytics/tendencias?sem_resultado=talvez",
	} {
		reqInv := httptest.NewRequest(http.MethodGet, rotaInvalida, nil)
		reqInv.Header.Set("X-API-Key", "key-marketing")
		wInv := httptest.NewRecorder()
		router.ServeHTTP(wInv, reqInv)
		if wInv.Code != http.StatusBadRequest {
			t.Fatalf("esperava 400 para %s, obteve %d: %s", rotaInvalida, wInv.Code, wInv.Body.String())
		}
	}

	// 6. RBAC cruzado: marketing bloqueado em /faturamento (403) e financeiro permitido (200)
	reqMktFat := httptest.NewRequest(http.MethodGet, "/faturamento", nil)
	reqMktFat.Header.Set("X-API-Key", "key-marketing")
	wMktFat := httptest.NewRecorder()
	router.ServeHTTP(wMktFat, reqMktFat)
	if wMktFat.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para marketing em /faturamento, obteve %d", wMktFat.Code)
	}

	reqFinFat := httptest.NewRequest(http.MethodGet, "/faturamento", nil)
	reqFinFat.Header.Set("X-API-Key", "key-financeiro")
	wFinFat := httptest.NewRecorder()
	router.ServeHTTP(wFinFat, reqFinFat)
	if wFinFat.Code != http.StatusOK {
		t.Fatalf("esperava 200 para financeiro em /faturamento, obteve %d", wFinFat.Code)
	}
}
