package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSDK_EventoPedido_AuthValidacaoIdempotenciaEProtecaoDowngrade(t *testing.T) {
	env := setupTestEnv(t)

	router := setupRouterCompleto(
		env.handler,
		map[string]AuthIdentity{
			"key-a": {TenantID: "tenant_a", Role: "admin"},
			"key-b": {TenantID: "tenant_b", Role: "admin"},
		},
		map[string]string{
			"pub-a": "tenant_a",
			"pub-b": "tenant_b",
		},
		testWebhookSecret,
		map[string]string{
			"tenant_a": "secret-a",
			"tenant_b": "secret-b",
		},
		env.limiter,
		NovoRateLimiter(60, time.Minute),
		"http://localhost:5173",
	)

	// 1. Sem X-Tenant-Key ou chave inválida -> 401
	for _, key := range []string{"", "chave-invalida"} {
		req := httptest.NewRequest(http.MethodPost, "/eventos/pedido", strings.NewReader(`{"external_id":"PED-1","cliente":"Ana","produto":"Tenis","quantidade":1,"valor_centavos":10000}`))
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("X-Tenant-Key", key)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("para key=%q esperava 401, obteve %d", key, w.Code)
		}
	}

	// 2. Validação 400 (sem external_id, quantidade < 1, valor_centavos < 0)
	for _, bodyInv := range []string{
		`{"cliente":"Ana","produto":"Tenis","quantidade":1,"valor_centavos":10000}`,
		`{"external_id":"PED-2","cliente":"Ana","produto":"Tenis","quantidade":0,"valor_centavos":10000}`,
		`{"external_id":"PED-3","cliente":"Ana","produto":"Tenis","quantidade":1,"valor_centavos":-5}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/eventos/pedido", strings.NewReader(bodyInv))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Tenant-Key", "pub-a")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("para payload inválido %s esperava 400, obteve %d: %s", bodyInv, w.Code, w.Body.String())
		}
	}

	// 3. 201 Created com status forçado "pendente_confirmacao" (mesmo tentando enviar status "pago" no JSON)
	bodyValido := `{"external_id":"PED-1042","cliente":"Maria","produto":"Tênis Corrida","quantidade":1,"valor_centavos":29990,"status":"pago"}`
	req1 := httptest.NewRequest(http.MethodPost, "/eventos/pedido", strings.NewReader(bodyValido))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-Tenant-Key", "pub-a")
	w1 := httptest.NewRecorder()
	router.ServeHTTP(w1, req1)
	if w1.Code != http.StatusCreated {
		t.Fatalf("esperava 201 Created, obteve %d: %s", w1.Code, w1.Body.String())
	}

	var resp1 struct {
		Status string `json:"status"`
		Pedido Pedido `json:"pedido"`
	}
	if err := json.Unmarshal(w1.Body.Bytes(), &resp1); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if resp1.Status != "criado" || resp1.Pedido.Status != "pendente_confirmacao" {
		t.Fatalf("esperava status 'criado' e pedido.status 'pendente_confirmacao', obteve %+v", resp1)
	}

	var outboxCount int64
	env.db.Model(&OutboxEvent{}).Where("tenant_id = ? AND event_type = ?", "tenant_a", "pedido.sdk_capturado").Count(&outboxCount)
	if outboxCount != 1 {
		t.Fatalf("esperava 1 OutboxEvent pedido.sdk_capturado, obteve %d", outboxCount)
	}

	// 4. Reenvio do mesmo external_id -> 200 duplicado sem duplicar OutboxEvent
	req2 := httptest.NewRequest(http.MethodPost, "/eventos/pedido", strings.NewReader(bodyValido))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Tenant-Key", "pub-a")
	w2 := httptest.NewRecorder()
	router.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK || !strings.Contains(w2.Body.String(), `"status":"duplicado"`) {
		t.Fatalf("esperava 200 duplicado, obteve %d: %s", w2.Code, w2.Body.String())
	}
	env.db.Model(&OutboxEvent{}).Where("tenant_id = ? AND event_type = ?", "tenant_a", "pedido.sdk_capturado").Count(&outboxCount)
	if outboxCount != 1 {
		t.Fatalf("não esperava duplicar OutboxEvent no reenvio, obteve %d", outboxCount)
	}

	// 5. Proteção contra downgrade: pedido já CONFIRMADO via webhook não volta para pendente_confirmacao
	whBody := `{"external_id":"PED-WEBHOOK-99","cliente":"Lucas","produto":"Teclado","valor":"350.00","status":"paid"}`
	reqWH := httptest.NewRequest(http.MethodPost, "/webhooks/pedidos/generic", strings.NewReader(whBody))
	reqWH.Header.Set("X-Tenant-ID", "tenant_a")
	reqWH.Header.Set("X-Webhook-Signature", assinarHMACHex(whBody, "secret-a"))
	wWH := httptest.NewRecorder()
	router.ServeHTTP(wWH, reqWH)
	if wWH.Code != http.StatusCreated {
		t.Fatalf("webhook setup falhou: %d %s", wWH.Code, wWH.Body.String())
	}

	sdkDowngrade := `{"external_id":"PED-WEBHOOK-99","cliente":"Lucas","produto":"Teclado","quantidade":1,"valor_centavos":35000}`
	reqDown := httptest.NewRequest(http.MethodPost, "/eventos/pedido", strings.NewReader(sdkDowngrade))
	reqDown.Header.Set("Content-Type", "application/json")
	reqDown.Header.Set("X-Tenant-Key", "pub-a")
	wDown := httptest.NewRecorder()
	router.ServeHTTP(wDown, reqDown)
	if wDown.Code != http.StatusOK {
		t.Fatalf("esperava 200 duplicado protegendo pedido confirmado, obteve %d: %s", wDown.Code, wDown.Body.String())
	}
	salvo, ok := env.repo.BuscarPedidoPorExternalID(contextoComTenantID(context.Background(), "tenant_a"), "PED-WEBHOOK-99")
	if !ok || salvo.Status != "CONFIRMADO" {
		t.Fatalf("pedido confirmado via webhook sofreu downgrade indevido: %+v", salvo)
	}

	// 6. Isolamento multi-tenant: mesmo external_id em tenant_b cria novo pedido 201
	reqB := httptest.NewRequest(http.MethodPost, "/eventos/pedido", strings.NewReader(bodyValido))
	reqB.Header.Set("Content-Type", "application/json")
	reqB.Header.Set("X-Tenant-Key", "pub-b")
	wB := httptest.NewRecorder()
	router.ServeHTTP(wB, reqB)
	if wB.Code != http.StatusCreated {
		t.Fatalf("esperava 201 para tenant_b com mesmo external_id, obteve %d: %s", wB.Code, wB.Body.String())
	}

	// 7. Preflight OPTIONS em /eventos/pedido e /eventos/busca libera X-Tenant-Key e Content-Type
	for _, rota := range []string{"/eventos/pedido", "/eventos/busca"} {
		reqOpt := httptest.NewRequest(http.MethodOptions, rota, nil)
		reqOpt.Header.Set("Origin", "http://localhost:5173")
		wOpt := httptest.NewRecorder()
		router.ServeHTTP(wOpt, reqOpt)
		allowHeaders := wOpt.Header().Get("Access-Control-Allow-Headers")
		if wOpt.Code != http.StatusNoContent || !strings.Contains(allowHeaders, "X-Tenant-Key") || !strings.Contains(allowHeaders, "Content-Type") {
			t.Fatalf("preflight CORS falhou em %s: code=%d allowHeaders=%q", rota, wOpt.Code, allowHeaders)
		}
	}
}

func TestSDK_ServirLojaTrackerJS(t *testing.T) {
	env := setupTestEnv(t)

	req := httptest.NewRequest(http.MethodGet, "/sdk/loja-tracker.js", nil)
	w := httptest.NewRecorder()
	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK em /sdk/loja-tracker.js, obteve %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "application/javascript") {
		t.Fatalf("Content-Type inesperado: %q", ct)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "public, max-age=300" {
		t.Fatalf("Cache-Control inesperado: %q", cc)
	}

	body := w.Body.String()
	for _, esperado := range []string{"X-Tenant-Key", "keepalive", "trackBusca", "trackPedido", "dataLayer", "gatech_sdk_queue", "localStorage", "online"} {
		if !strings.Contains(body, esperado) {
			t.Fatalf("esperava %q no script loja-tracker.js", esperado)
		}
	}
}
