package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func assinarHMACHex(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func assinarHMACBase64(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func TestWebhook_ParseValorParaCentavosSemFloat(t *testing.T) {
	casos := []struct {
		in   string
		want int64
	}{
		{"199.90", 19990},
		{"19,99", 1999},
		{"0.01", 1},
		{"250", 25000},
		{"10.5", 1050},
		{"0", 0},
	}
	for _, tc := range casos {
		got, err := parseValorParaCentavos(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("parseValorParaCentavos(%q) = (%d, %v), esperava (%d, nil)", tc.in, got, err, tc.want)
		}
	}
	if _, err := parseValorParaCentavos("-10.00"); err == nil {
		t.Fatalf("esperava erro para valor negativo")
	}
}

func TestWebhook_HMACSegurancaReplayEProvedores(t *testing.T) {
	env := setupTestEnv(t)

	webhookSecrets := map[string]string{
		"tenant_a": "secret-tenant-a",
		"tenant_b": "secret-tenant-b",
	}
	router := setupRouterCompleto(
		env.handler,
		map[string]AuthIdentity{"key-a": {TenantID: "tenant_a", Role: "admin"}},
		map[string]string{"pub-a": "tenant_a"},
		testWebhookSecret,
		webhookSecrets,
		env.limiter,
		NovoRateLimiter(60, time.Minute),
	)

	// 1. Provedor desconhecido -> 400
	reqProv := httptest.NewRequest(http.MethodPost, "/webhooks/pedidos/desconhecido", strings.NewReader(`{}`))
	wProv := httptest.NewRecorder()
	router.ServeHTTP(wProv, reqProv)
	if wProv.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 para provedor desconhecido, obteve %d", wProv.Code)
	}

	// 2. Assinatura ausente -> 401
	payloadGeneric := `{"external_id":"gen-1","cliente":"Ana","produto":"Teclado","valor":"199.90","status":"paid"}`
	reqSemSig := httptest.NewRequest(http.MethodPost, "/webhooks/pedidos/generic", strings.NewReader(payloadGeneric))
	reqSemSig.Header.Set("X-Tenant-ID", "tenant_a")
	wSemSig := httptest.NewRecorder()
	router.ServeHTTP(wSemSig, reqSemSig)
	if wSemSig.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 sem assinatura, obteve %d", wSemSig.Code)
	}

	// 3. 1 byte alterado no payload após assinatura -> 401
	sigOriginal := assinarHMACHex(payloadGeneric, "secret-tenant-a")
	payloadAdulterado := strings.Replace(payloadGeneric, "199.90", "199.91", 1)
	reqAdulterado := httptest.NewRequest(http.MethodPost, "/webhooks/pedidos/generic", strings.NewReader(payloadAdulterado))
	reqAdulterado.Header.Set("X-Tenant-ID", "tenant_a")
	reqAdulterado.Header.Set("X-Webhook-Signature", "sha256="+sigOriginal)
	wAdulterado := httptest.NewRecorder()
	router.ServeHTTP(wAdulterado, reqAdulterado)
	if wAdulterado.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 com 1 byte adulterado, obteve %d", wAdulterado.Code)
	}

	// 4. Timestamp expirado (proteção contra replay) -> 401
	tsAntigo := strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10)
	reqReplay := httptest.NewRequest(http.MethodPost, "/webhooks/pedidos/generic", strings.NewReader(payloadGeneric))
	reqReplay.Header.Set("X-Tenant-ID", "tenant_a")
	reqReplay.Header.Set("X-Webhook-Signature", sigOriginal)
	reqReplay.Header.Set("X-Webhook-Timestamp", tsAntigo)
	wReplay := httptest.NewRecorder()
	router.ServeHTTP(wReplay, reqReplay)
	if wReplay.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 para timestamp expirado (replay), obteve %d", wReplay.Code)
	}

	// 5. Generic válido (hex + sha256= + timestamp recente) sem Bearer -> 201 no tenant_a
	tsAgora := strconv.FormatInt(time.Now().Unix(), 10)
	reqGen := httptest.NewRequest(http.MethodPost, "/webhooks/pedidos/generic", strings.NewReader(payloadGeneric))
	reqGen.Header.Set("X-Tenant-ID", "tenant_a")
	reqGen.Header.Set("X-Webhook-Signature", "sha256="+sigOriginal)
	reqGen.Header.Set("X-Webhook-Timestamp", tsAgora)
	wGen := httptest.NewRecorder()
	router.ServeHTTP(wGen, reqGen)
	if wGen.Code != http.StatusCreated {
		t.Fatalf("esperava 201 para generic válido, obteve %d: %s", wGen.Code, wGen.Body.String())
	}

	// 6. Shopify válido (base64) no tenant_b -> 201 isolado em tenant_b
	payloadShopify := `{"id":9001,"total_price":"350.50","financial_status":"paid","customer":{"first_name":"Lucas","last_name":"Lima"},"line_items":[{"title":"Monitor","quantity":1}]}`
	reqShop := httptest.NewRequest(http.MethodPost, "/webhooks/pedidos/shopify", strings.NewReader(payloadShopify))
	reqShop.Header.Set("X-Tenant-ID", "tenant_b")
	reqShop.Header.Set("X-Shopify-Hmac-Sha256", assinarHMACBase64(payloadShopify, "secret-tenant-b"))
	wShop := httptest.NewRecorder()
	router.ServeHTTP(wShop, reqShop)
	if wShop.Code != http.StatusCreated {
		t.Fatalf("esperava 201 para shopify válido, obteve %d: %s", wShop.Code, wShop.Body.String())
	}

	// 7. WooCommerce válido (base64) no tenant_b -> 201
	payloadWoo := `{"id":77,"total":"89.90","status":"processing","billing":{"first_name":"Maria","last_name":"Silva"},"line_items":[{"name":"Mousepad","quantity":2}]}`
	reqWoo := httptest.NewRequest(http.MethodPost, "/webhooks/pedidos/woocommerce", strings.NewReader(payloadWoo))
	reqWoo.Header.Set("X-Tenant-ID", "tenant_b")
	reqWoo.Header.Set("X-Wc-Webhook-Signature", assinarHMACBase64(payloadWoo, "secret-tenant-b"))
	wWoo := httptest.NewRecorder()
	router.ServeHTTP(wWoo, reqWoo)
	if wWoo.Code != http.StatusCreated {
		t.Fatalf("esperava 201 para woocommerce válido, obteve %d: %s", wWoo.Code, wWoo.Body.String())
	}

	// Verifica isolamento no banco: tenant_a tem 1 pedido (19990 centavos), tenant_b tem 2 pedidos
	pedidosA := env.service.ListarPedidos(contextoComTenantID(context.Background(), "tenant_a"))
	pedidosB := env.service.ListarPedidos(contextoComTenantID(context.Background(), "tenant_b"))
	if len(pedidosA) != 1 || pedidosA[0].Itens[0].Preco != 19990 {
		t.Fatalf("pedidos inesperados em tenant_a: %+v", pedidosA)
	}
	if len(pedidosB) != 2 {
		t.Fatalf("esperava 2 pedidos em tenant_b, obteve %d: %+v", len(pedidosB), pedidosB)
	}
}

func TestWebhook_IdempotenciaAtualizacaoOutboxEConcorrencia(t *testing.T) {
	env := setupTestEnv(t)

	webhookSecrets := map[string]string{
		"tenant_a": "secret-a",
		"tenant_b": "secret-b",
	}
	router := setupRouterCompleto(
		env.handler,
		map[string]AuthIdentity{
			"key-a": {TenantID: "tenant_a", Role: "admin"},
			"key-b": {TenantID: "tenant_b", Role: "admin"},
		},
		map[string]string{"pub-a": "tenant_a"},
		testWebhookSecret,
		webhookSecrets,
		env.limiter,
		NovoRateLimiter(100, time.Minute),
	)

	enviar := func(tenantID, secret, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/webhooks/pedidos/generic", strings.NewReader(body))
		req.Header.Set("X-Tenant-ID", tenantID)
		req.Header.Set("X-Webhook-Signature", assinarHMACHex(body, secret))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	// 1. Primeira entrega -> 201 Created (1 Pedido + 1 OutboxEvent pedido.criado)
	payloadPaid := `{"external_id":"ext-500","cliente":"Gabriel","produto":"Headset","valor":"250.00","status":"paid"}`
	w1 := enviar("tenant_a", "secret-a", payloadPaid)
	if w1.Code != http.StatusCreated {
		t.Fatalf("1a entrega esperava 201, obteve %d: %s", w1.Code, w1.Body.String())
	}

	// Popula cache de faturamento de tenant_a (25000 + 1500 frete = 26500)
	ctxA := contextoComTenantID(context.Background(), "tenant_a")
	fatAntes := env.service.ObterFaturamento(ctxA)
	if fatAntes.TotalPedidos != 1 || fatAntes.TotalFaturado != 26500 {
		t.Fatalf("faturamento inicial inesperado: %+v", fatAntes)
	}

	// 2. Segunda entrega idêntica -> 200 OK com status "duplicado", sem duplicar pedido nem outbox
	w2 := enviar("tenant_a", "secret-a", payloadPaid)
	if w2.Code != http.StatusOK {
		t.Fatalf("2a entrega duplicada esperava 200, obteve %d: %s", w2.Code, w2.Body.String())
	}
	var respDup struct {
		Status string `json:"status"`
		Pedido Pedido `json:"pedido"`
	}
	if err := json.Unmarshal(w2.Body.Bytes(), &respDup); err != nil || respDup.Status != "duplicado" {
		t.Fatalf("esperava status 'duplicado', obteve: %s (err=%v)", w2.Body.String(), err)
	}

	var totalOutbox int64
	env.db.Model(&OutboxEvent{}).Where("tenant_id = ?", "tenant_a").Count(&totalOutbox)
	if totalOutbox != 1 {
		t.Fatalf("esperava apenas 1 OutboxEvent após duplicata, obteve %d", totalOutbox)
	}

	// 3. Atualização de status (paid -> cancelled) no mesmo external_id -> 200 OK "atualizado" + outbox pedido.atualizado + invalida cache
	payloadCancel := `{"external_id":"ext-500","cliente":"Gabriel","produto":"Headset","valor":"250.00","status":"cancelled"}`
	w3 := enviar("tenant_a", "secret-a", payloadCancel)
	if w3.Code != http.StatusOK {
		t.Fatalf("atualização de status esperava 200, obteve %d: %s", w3.Code, w3.Body.String())
	}
	var respAtu struct {
		Status string `json:"status"`
		Pedido Pedido `json:"pedido"`
	}
	if err := json.Unmarshal(w3.Body.Bytes(), &respAtu); err != nil || respAtu.Status != "atualizado" || respAtu.Pedido.Status != "CANCELADO" {
		t.Fatalf("esperava status 'atualizado' com pedido CANCELADO, obteve: %s", w3.Body.String())
	}

	env.db.Model(&OutboxEvent{}).Where("tenant_id = ? AND event_type = ?", "tenant_a", "pedido.atualizado").Count(&totalOutbox)
	if totalOutbox != 1 {
		t.Fatalf("esperava 1 OutboxEvent pedido.atualizado, obteve %d", totalOutbox)
	}

	// Cache de faturamento de tenant_a deve ter sido invalidado (pedido cancelado -> 0 ativos)
	fatDepois := env.service.ObterFaturamento(ctxA)
	if fatDepois.TotalPedidos != 0 || fatDepois.TotalFaturado != 0 {
		t.Fatalf("esperava faturamento zerado após cancelamento via webhook, obteve %+v", fatDepois)
	}

	// 4. Mesmo external_id ("ext-500") no tenant_b -> 201 Created isolado em tenant_b
	wB := enviar("tenant_b", "secret-b", payloadPaid)
	if wB.Code != http.StatusCreated {
		t.Fatalf("esperava 201 para mesmo external_id em tenant_b, obteve %d: %s", wB.Code, wB.Body.String())
	}

	// 5. Concorrência: 5 goroutines enviando o mesmo (tenant_b, ext-concorrente) simultaneamente
	payloadConc := `{"external_id":"ext-concorrente","cliente":"Concorrente","produto":"Mouse","valor":"100.00","status":"paid"}`
	var wg sync.WaitGroup
	codigos := make([]int, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			w := enviar("tenant_b", "secret-b", payloadConc)
			codigos[idx] = w.Code
		}(i)
	}
	wg.Wait()

	for i, code := range codigos {
		if code != http.StatusCreated && code != http.StatusOK {
			t.Fatalf("goroutine %d retornou status inesperado %d", i, code)
		}
	}

	var countConc int64
	env.db.Model(&Pedido{}).Where("tenant_id = ? AND external_id = ?", "tenant_b", "ext-concorrente").Count(&countConc)
	if countConc != 1 {
		t.Fatalf("esperava exatamente 1 pedido após 5 disparos concorrentes, obteve %d", countConc)
	}
}
