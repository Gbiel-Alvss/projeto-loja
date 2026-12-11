package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"api_gin/internal/leads"
)

func TestPublicLeadsValidacoesHoneypotDedupIPHashEWebhook(t *testing.T) {
	t.Setenv("APP_ENCRYPTION_KEY", "segredo-hash-ip-teste")
	env := setupTestEnv(t)

	var webhookChamadas atomic.Int32
	webhookRecebido := make(chan map[string]any, 2)
	webhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		webhookChamadas.Add(1)
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		webhookRecebido <- payload
		w.WriteHeader(http.StatusOK)
	}))
	defer webhookSrv.Close()

	env.app.LeadsService.SetWebhookURL(webhookSrv.URL)
	env.app.LeadsService.SetHTTPClient(webhookSrv.Client())

	router := env.app.SetupRouter(RouterOptions{
		Identities: map[string]AuthIdentity{
			"owner-admin": {TenantID: "gatech_owner", Role: "admin"},
		},
		LeadsOwnerTenantID: "gatech_owner",
		LeadsLimiter:       NovoRateLimiter(20, 15*time.Minute),
		CORSOrigins:        []string{"https://gatech.com.br"},
	})

	// 1. Sem consentimento LGPD -> 400
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/public/leads", strings.NewReader(`{"nome":"Rafael","email":"rafael@loja.com","consentimento_lgpd":false}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("sem LGPD: esperado 400, obteve %d (%s)", w.Code, w.Body.String())
	}

	// 2. Email invalido -> 400
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/public/leads", strings.NewReader(`{"nome":"Rafael","email":"email-invalido","consentimento_lgpd":true}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("email invalido: esperado 400, obteve %d", w.Code)
	}

	// 3. Payload > 16 KB -> 413
	gigante, _ := json.Marshal(map[string]any{
		"nome":               "Rafael",
		"email":              "grande@loja.com",
		"mensagem":           strings.Repeat("a", 17*1024),
		"consentimento_lgpd": true,
	})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/public/leads", bytes.NewReader(gigante))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("payload > 16KB: esperado 413, obteve %d (%s)", w.Code, w.Body.String())
	}

	// 4. Honeypot preenchido -> 201 sem gravar no banco e sem chamar webhook
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/public/leads", strings.NewReader(`{"nome":"Bot Spam","email":"bot@spam.com","website":"https://spam.biz","consentimento_lgpd":true}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("honeypot: esperado 201, obteve %d", w.Code)
	}
	var count int64
	env.db.Model(&leads.Lead{}).Count(&count)
	if count != 0 {
		t.Fatalf("honeypot gravou no banco indevidamente: count=%d", count)
	}
	if webhookChamadas.Load() != 0 {
		t.Fatalf("honeypot disparou webhook indevidamente")
	}

	// 5. Envio valido -> 201, grava no banco com ip_hash (sem IP puro) e dispara webhook assincrono
	payloadValido := `{"nome":"Marina Costa","email":"Marina@LojaDemo.com.br","whatsapp":"(11) 98765-4321","empresa":"Loja Demo","canais":"Mercado Livre, Shopee","mensagem":"Quero conhecer a plataforma","consentimento_lgpd":true}`
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/public/leads", strings.NewReader(payloadValido))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "203.0.113.55:44321"
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("lead valido: esperado 201, obteve %d (%s)", w.Code, w.Body.String())
	}

	var salvo leads.Lead
	if err := env.db.First(&salvo).Error; err != nil {
		t.Fatalf("lead nao encontrado no banco: %v", err)
	}
	if salvo.IPHash == "" || strings.Contains(salvo.IPHash, "203.0.113.55") {
		t.Fatalf("ip_hash invalido ou expondo IP puro: %q", salvo.IPHash)
	}
	if salvo.Status != leads.StatusNovo || !salvo.ConsentimentoLGPD {
		t.Fatalf("campos padrao incorretos: %+v", salvo)
	}

	select {
	case msg := <-webhookRecebido:
		if msg["nome"] != "Marina Costa" || msg["empresa"] != "Loja Demo" {
			t.Fatalf("payload de webhook inesperado: %+v", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("webhook assincrono nao foi disparado dentro do prazo")
	}

	// 6. Deduplicacao suave (mesmo LOWER(email) nos ultimos 10 min -> 200 OK sem duplicar)
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/public/leads", strings.NewReader(`{"nome":"Marina Costa","email":"marina@lojademo.com.br","consentimento_lgpd":true}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("deduplicacao 10 min: esperado 200, obteve %d (%s)", w.Code, w.Body.String())
	}
	env.db.Model(&leads.Lead{}).Count(&count)
	if count != 1 {
		t.Fatalf("deduplicacao falhou: esperava 1 registro, obteve %d", count)
	}
}

func TestPublicLeadsRateLimit5Por15Min(t *testing.T) {
	env := setupTestEnv(t)
	router := env.app.SetupRouter(RouterOptions{
		LeadsLimiter: NovoRateLimiter(5, 15*time.Minute),
	})

	for i := 1; i <= 5; i++ {
		body, _ := json.Marshal(map[string]any{
			"nome":               "Teste Rate",
			"email":              "rate" + string(rune('0'+i)) + "@loja.com",
			"consentimento_lgpd": true,
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/public/leads", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "198.51.100.10:12345"
		router.ServeHTTP(w, req)
		if w.Code != http.StatusCreated {
			t.Fatalf("req %d: esperado 201, obteve %d", i, w.Code)
		}
	}

	// 6a requisicao do mesmo IP -> 429
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/public/leads", strings.NewReader(`{"nome":"Excedeu","email":"excedeu@loja.com","consentimento_lgpd":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "198.51.100.10:12345"
	router.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("6a req mesmo IP: esperado 429, obteve %d", w.Code)
	}
}

func TestAdminLeadsBloqueadoSemOwnerTenantERBACRestrito(t *testing.T) {
	env := setupTestEnv(t)

	// Cria 2 leads diretamente
	_, err := env.app.LeadsService.CapturarLeadPublico(t.Context(), leads.CriarLeadRequest{
		Nome:              "Lead Um",
		Email:             "um@loja.com",
		Empresa:           "Loja Um",
		ConsentimentoLGPD: true,
	}, "198.51.100.1")
	if err != nil {
		t.Fatalf("erro ao criar lead 1: %v", err)
	}
	res2, err := env.app.LeadsService.CapturarLeadPublico(t.Context(), leads.CriarLeadRequest{
		Nome:              "Lead Dois",
		Email:             "dois@loja.com",
		Empresa:           "Loja Dois",
		ConsentimentoLGPD: true,
	}, "198.51.100.2")
	if err != nil {
		t.Fatalf("erro ao criar lead 2: %v", err)
	}

	identities := map[string]AuthIdentity{
		"owner-admin":   {TenantID: "gatech_owner", Role: "admin"},
		"owner-mkt":     {TenantID: "gatech_owner", Role: "marketing"},
		"cliente-admin": {TenantID: "cliente_xyz", Role: "admin"},
	}

	// 1. Quando LEADS_OWNER_TENANT_ID esta vazio -> 403 ate para admin!
	t.Setenv("LEADS_OWNER_TENANT_ID", "")
	routerSemOwner := env.app.SetupRouter(RouterOptions{
		Identities:         identities,
		LeadsOwnerTenantID: "",
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/leads", nil)
	req.Header.Set("Authorization", "Bearer owner-admin")
	routerSemOwner.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("LEADS_OWNER_TENANT_ID vazio: esperado 403, obteve %d", w.Code)
	}

	// 2. Com LEADS_OWNER_TENANT_ID=gatech_owner configurado:
	t.Setenv("LEADS_OWNER_TENANT_ID", "gatech_owner")
	router := env.app.SetupRouter(RouterOptions{
		Identities:         identities,
		LeadsOwnerTenantID: "gatech_owner",
	})

	// 2a. Admin de outro tenant (cliente_xyz) -> 403
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/admin/leads", nil)
	req.Header.Set("Authorization", "Bearer cliente-admin")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("admin de outro tenant: esperado 403, obteve %d", w.Code)
	}

	// 2b. Marketing do tenant dono -> 403
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/admin/leads", nil)
	req.Header.Set("Authorization", "Bearer owner-mkt")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("marketing no tenant dono: esperado 403, obteve %d", w.Code)
	}

	// 2c. Admin do tenant dono -> 200 e lista os 2 leads sem expor ip_hash
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/admin/leads?page=1&limit=10", nil)
	req.Header.Set("Authorization", "Bearer owner-admin")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("admin dono GET /admin/leads: esperado 200, obteve %d (%s)", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "ip_hash") {
		t.Fatalf("ip_hash nao deve ser serializado no JSON")
	}
	var listResp leads.ListarLeadsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("erro json listResp: %v", err)
	}
	if listResp.Total != 2 || len(listResp.Leads) != 2 {
		t.Fatalf("esperava 2 leads, obteve %+v", listResp)
	}

	// 2d. PATCH status invalido -> 400
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/admin/leads/1/status", strings.NewReader(`{"status":"inexistente"}`))
	req.Header.Set("Authorization", "Bearer owner-admin")
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status invalido: esperado 400, obteve %d", w.Code)
	}

	// 2e. PATCH status valido -> 200 e filtro por status funciona
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/admin/leads/2/status", strings.NewReader(`{"status":"qualificado"}`))
	req.Header.Set("Authorization", "Bearer owner-admin")
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("PATCH status valido: esperado 200, obteve %d (%s)", w.Code, w.Body.String())
	}
	var atualizado leads.Lead
	_ = json.Unmarshal(w.Body.Bytes(), &atualizado)
	if atualizado.ID != res2.Lead.ID || atualizado.Status != leads.StatusQualificado {
		t.Fatalf("lead atualizado inesperado: %+v", atualizado)
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/admin/leads?status=qualificado", nil)
	req.Header.Set("Authorization", "Bearer owner-admin")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET filtrado: esperado 200, obteve %d", w.Code)
	}
	var filtrado leads.ListarLeadsResponse
	_ = json.Unmarshal(w.Body.Bytes(), &filtrado)
	if filtrado.Total != 1 || filtrado.Leads[0].Status != leads.StatusQualificado {
		t.Fatalf("filtro status falhou: %+v", filtrado)
	}
}
