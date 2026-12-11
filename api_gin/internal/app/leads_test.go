package app

import (
	"bytes"
	"context"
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

type turnstileVerifierStub struct {
	chamadas   atomic.Int32
	ultimoTok  string
	ultimoIP   string
	errRetorno error
}

func (s *turnstileVerifierStub) Verify(_ context.Context, token, remoteIP string) error {
	s.chamadas.Add(1)
	s.ultimoTok = token
	s.ultimoIP = remoteIP
	return s.errRetorno
}

func TestPublicLeadsTurnstileFluxoCompleto(t *testing.T) {
	env := setupTestEnv(t)
	stub := &turnstileVerifierStub{}
	env.app.LeadsService.SetTurnstileVerifier(stub)

	router := env.app.SetupRouter(RouterOptions{
		LeadsLimiter: NovoRateLimiter(50, 15*time.Minute),
	})

	// 1. Token ausente quando verifier esta ativo -> 400 e nao grava no banco
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/public/leads", strings.NewReader(`{"nome":"Ana","email":"ana@loja.com","consentimento_lgpd":true}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("token ausente: esperado 400, obteve %d (%s)", w.Code, w.Body.String())
	}
	if stub.chamadas.Load() != 0 {
		t.Fatalf("nao deveria chamar verifier quando token esta vazio")
	}

	// 2. Honeypot preenchido -> 201 silencioso SEM chamar verifier e SEM gravar no banco
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/public/leads", strings.NewReader(`{"nome":"Bot","email":"bot@spam.com","website":"https://bot.site","consentimento_lgpd":true}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("honeypot com turnstile ativo: esperado 201, obteve %d", w.Code)
	}
	if stub.chamadas.Load() != 0 {
		t.Fatalf("honeypot nao deveria chamar verifier")
	}

	// 3. Token rejeitado pelo verifier -> 400 e nao grava no banco
	stub.errRetorno = leads.ErrTurnstileInvalido
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/public/leads", strings.NewReader(`{"nome":"Ana","email":"ana@loja.com","consentimento_lgpd":true,"turnstile_token":"tok-invalido"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("token invalido: esperado 400, obteve %d (%s)", w.Code, w.Body.String())
	}
	var count int64
	env.db.Model(&leads.Lead{}).Count(&count)
	if count != 0 {
		t.Fatalf("token invalido nao pode gravar no banco: count=%d", count)
	}

	// 4. Erro de rede/timeout na Cloudflare -> 503 e nao grava no banco
	stub.errRetorno = leads.ErrTurnstileIndisponivel
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/public/leads", strings.NewReader(`{"nome":"Ana","email":"ana@loja.com","consentimento_lgpd":true,"turnstile_token":"tok-rede"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("erro rede turnstile: esperado 503, obteve %d (%s)", w.Code, w.Body.String())
	}
	env.db.Model(&leads.Lead{}).Count(&count)
	if count != 0 {
		t.Fatalf("erro 503 nao pode gravar no banco: count=%d", count)
	}

	// 5. Token valido -> 201 e grava no banco
	stub.errRetorno = nil
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/public/leads", strings.NewReader(`{"nome":"Ana Paula","email":"ana@loja.com","consentimento_lgpd":true,"turnstile_token":"tok-ok-123"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "198.51.100.77:5555"
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("token valido: esperado 201, obteve %d (%s)", w.Code, w.Body.String())
	}
	if stub.ultimoTok != "tok-ok-123" || stub.ultimoIP != "198.51.100.77" {
		t.Fatalf("verifier recebeu parametros incorretos: tok=%q ip=%q", stub.ultimoTok, stub.ultimoIP)
	}
	env.db.Model(&leads.Lead{}).Count(&count)
	if count != 1 {
		t.Fatalf("esperava 1 lead gravado apos token valido, obteve %d", count)
	}
}

func TestCloudflareTurnstileVerifierHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.FormValue("secret") != "secret-test" {
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false})
			return
		}
		switch r.FormValue("response") {
		case "valid-token":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
		case "bad-token":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "error-codes": []string{"invalid-input-response"}})
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()

	v := leads.NovoCloudflareTurnstileVerifier("secret-test")
	v.Endpoint = srv.URL
	v.HTTPClient = srv.Client()

	if err := v.Verify(context.Background(), "valid-token", "203.0.113.10"); err != nil {
		t.Fatalf("esperava sucesso para valid-token, obteve %v", err)
	}
	if err := v.Verify(context.Background(), "bad-token", "203.0.113.10"); err != leads.ErrTurnstileInvalido {
		t.Fatalf("esperava ErrTurnstileInvalido, obteve %v", err)
	}
	if err := v.Verify(context.Background(), "server-error", "203.0.113.10"); err == nil || !strings.Contains(err.Error(), "indisponível") {
		t.Fatalf("esperava ErrTurnstileIndisponivel em status 502, obteve %v", err)
	}
}

func TestPublicLeadsIPRealAtrasDeProxyConfiavel(t *testing.T) {
	env := setupTestEnv(t)
	router := env.app.SetupRouter(RouterOptions{
		LeadsLimiter:   NovoRateLimiter(1, 15*time.Minute),
		TrustedProxies: []string{"10.0.0.0/8"},
	})

	// Visitante 1 (IP real 203.0.113.1) passando pelo mesmo proxy 10.0.0.5 -> 201
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/public/leads", strings.NewReader(`{"nome":"Cliente 1","email":"c1@loja.com","consentimento_lgpd":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "203.0.113.1")
	req.RemoteAddr = "10.0.0.5:40001"
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("visitante 1: esperado 201, obteve %d", w.Code)
	}

	// Visitante 2 (IP real 203.0.113.2) pelo MESMO proxy 10.0.0.5 -> deve ter balde proprio e receber 201!
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/public/leads", strings.NewReader(`{"nome":"Cliente 2","email":"c2@loja.com","consentimento_lgpd":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "203.0.113.2")
	req.RemoteAddr = "10.0.0.5:40002"
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("visitante 2 atras do mesmo proxy: esperado 201 (balde independente), obteve %d", w.Code)
	}

	// Visitante 1 novamente -> 429 (rate limit do balde 203.0.113.1)
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/public/leads", strings.NewReader(`{"nome":"Cliente 1 bis","email":"c1b@loja.com","consentimento_lgpd":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "203.0.113.1")
	req.RemoteAddr = "10.0.0.5:40003"
	router.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("visitante 1 segunda req: esperado 429, obteve %d", w.Code)
	}
}
