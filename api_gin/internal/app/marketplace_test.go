package app

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const testAESKeyHex = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestCryptoTokens_AES256GCM_RoundTripEChaveIncorreta(t *testing.T) {
	key, err := DecodificarChaveAES(testAESKeyHex)
	if err != nil {
		t.Fatalf("erro ao decodificar chave hex válida: %v", err)
	}

	segredo := "APP_USR-token-super-secreto-123"
	enc1, err := EncryptToken(segredo, key)
	if err != nil {
		t.Fatalf("EncryptToken falhou: %v", err)
	}
	enc2, err := EncryptToken(segredo, key)
	if err != nil {
		t.Fatalf("EncryptToken 2 falhou: %v", err)
	}
	if enc1 == enc2 {
		t.Fatalf("nonces aleatórios deveriam gerar ciphertexts distintos")
	}
	if strings.Contains(enc1, segredo) {
		t.Fatalf("ciphertext não pode conter token em texto puro")
	}

	dec, err := DecryptToken(enc1, key)
	if err != nil || dec != segredo {
		t.Fatalf("DecryptToken falhou: dec=%q err=%v", dec, err)
	}

	chaveErrada, _ := DecodificarChaveAES("fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210")
	if _, err := DecryptToken(enc1, chaveErrada); err == nil {
		t.Fatalf("esperava erro ao descriptografar com chave incorreta")
	}
}

func TestMarketplace_OAuthAntiCSRF_ECriptografiaEmRepouso(t *testing.T) {
	t.Setenv("APP_ENCRYPTION_KEY", testAESKeyHex)
	env := setupTestEnv(t)

	mockML := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/token" && r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"access_token":"ml-access-secret-999","refresh_token":"ml-refresh-888","user_id":551234,"expires_in":21600}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockML.Close()

	env.handler.MarketplacesHandler.MLClient = &MLClient{
		BaseURL:      mockML.URL,
		AuthURL:      "https://auth.mercadolivre.com.br/authorization",
		ClientID:     "client-ml-1",
		ClientSecret: "secret-ml-1",
		RedirectURI:  "http://localhost:8080/integracoes/marketplace/mercado_livre/callback",
		HTTPClient:   mockML.Client(),
	}

	identities := map[string]AuthIdentity{
		"key-a-admin": {TenantID: "tenant_a", Role: "admin"},
		"key-b-admin": {TenantID: "tenant_b", Role: "admin"},
		"key-a-fin":   {TenantID: "tenant_a", Role: "financeiro"},
	}
	router := setupRouterComIdentidades(env.handler, identities, map[string]string{"pub-a": "tenant_a"}, testWebhookSecret, env.limiter, NovoRateLimiter(60, time.Minute))

	// 1. Admin do tenant_a gera URL OAuth com state assinado
	reqURL := httptest.NewRequest(http.MethodGet, "/integracoes/marketplace/mercado_livre/oauth-url", nil)
	reqURL.Header.Set("Authorization", "Bearer key-a-admin")
	wURL := httptest.NewRecorder()
	router.ServeHTTP(wURL, reqURL)
	if wURL.Code != http.StatusOK {
		t.Fatalf("GET oauth-url esperava 200, obteve %d: %s", wURL.Code, wURL.Body.String())
	}
	var respURL struct {
		URL   string `json:"url"`
		State string `json:"state"`
	}
	if err := json.Unmarshal(wURL.Body.Bytes(), &respURL); err != nil || respURL.State == "" || !strings.Contains(respURL.URL, "client_id=client-ml-1") {
		t.Fatalf("resposta oauth-url inválida: %s", wURL.Body.String())
	}

	// 2. Callback com state adulterado -> 401
	reqBad := httptest.NewRequest(http.MethodGet, "/integracoes/marketplace/mercado_livre/callback?code=abc&state="+url.QueryEscape(respURL.State+"00"), nil)
	wBad := httptest.NewRecorder()
	router.ServeHTTP(wBad, reqBad)
	if wBad.Code != http.StatusUnauthorized {
		t.Fatalf("callback com state adulterado esperava 401, obteve %d", wBad.Code)
	}

	// 3. Callback com state expirado -> 401
	chave, _ := DecodificarChaveAES(testAESKeyHex)
	stateExpirado, _ := GerarOAuthState("tenant_a", provedorMercadoLivre, chave, time.Now().Add(-30*time.Minute))
	reqExp := httptest.NewRequest(http.MethodGet, "/integracoes/marketplace/mercado_livre/callback?code=abc&state="+url.QueryEscape(stateExpirado), nil)
	wExp := httptest.NewRecorder()
	router.ServeHTTP(wExp, reqExp)
	if wExp.Code != http.StatusUnauthorized {
		t.Fatalf("callback com state expirado esperava 401, obteve %d", wExp.Code)
	}

	// 4. Callback com state válido -> 200 e salva tokens criptografados para tenant_a
	reqOK := httptest.NewRequest(http.MethodGet, "/integracoes/marketplace/mercado_livre/callback?code=codigo-valido&state="+url.QueryEscape(respURL.State), nil)
	wOK := httptest.NewRecorder()
	router.ServeHTTP(wOK, reqOK)
	if wOK.Code != http.StatusOK {
		t.Fatalf("callback OAuth válido esperava 200, obteve %d: %s", wOK.Code, wOK.Body.String())
	}
	if strings.Contains(wOK.Body.String(), "ml-access-secret-999") {
		t.Fatalf("callback vazou access_token em texto puro: %s", wOK.Body.String())
	}

	// Verifica no banco que o token está criptografado e pertence ao tenant_a
	var cxDB MarketplaceConexao
	if err := env.db.Where("tenant_id = ? AND provedor = ?", "tenant_a", provedorMercadoLivre).First(&cxDB).Error; err != nil {
		t.Fatalf("conexão não foi salva para tenant_a: %v", err)
	}
	if cxDB.AccessTokenEnc == "ml-access-secret-999" || strings.Contains(cxDB.AccessTokenEnc, "ml-access-secret-999") {
		t.Fatalf("token foi salvo sem criptografia no banco!")
	}
	if dec, err := DecryptToken(cxDB.AccessTokenEnc, chave); err != nil || dec != "ml-access-secret-999" {
		t.Fatalf("falha ao descriptografar token salvo: dec=%q err=%v", dec, err)
	}

	// 5. Status isolado por tenant (tenant_a conectado, tenant_b desconectado, financeiro -> 403)
	reqStA := httptest.NewRequest(http.MethodGet, "/integracoes/marketplace/status", nil)
	reqStA.Header.Set("Authorization", "Bearer key-a-admin")
	wStA := httptest.NewRecorder()
	router.ServeHTTP(wStA, reqStA)
	if wStA.Code != http.StatusOK || !strings.Contains(wStA.Body.String(), `"conectado":true`) || !strings.Contains(wStA.Body.String(), `"551234"`) {
		t.Fatalf("status tenant_a inesperado: code=%d body=%s", wStA.Code, wStA.Body.String())
	}
	if strings.Contains(wStA.Body.String(), "ml-access-secret-999") || strings.Contains(wStA.Body.String(), cxDB.AccessTokenEnc) {
		t.Fatalf("status vazou token: %s", wStA.Body.String())
	}

	reqStB := httptest.NewRequest(http.MethodGet, "/integracoes/marketplace/status", nil)
	reqStB.Header.Set("Authorization", "Bearer key-b-admin")
	wStB := httptest.NewRecorder()
	router.ServeHTTP(wStB, reqStB)
	if wStB.Code != http.StatusOK || strings.Contains(wStB.Body.String(), `"conectado":true`) {
		t.Fatalf("tenant_b não deveria ver conexão de tenant_a: %s", wStB.Body.String())
	}

	reqStFin := httptest.NewRequest(http.MethodGet, "/integracoes/marketplace/status", nil)
	reqStFin.Header.Set("Authorization", "Bearer key-a-fin")
	wStFin := httptest.NewRecorder()
	router.ServeHTTP(wStFin, reqStFin)
	if wStFin.Code != http.StatusForbidden {
		t.Fatalf("financeiro deveria receber 403 em /integracoes/marketplace/status, obteve %d", wStFin.Code)
	}
}

func TestMarketplace_WebhooksML_OrdersEQuestions_EShopeeHMAC_Isolamento(t *testing.T) {
	t.Setenv("APP_ENCRYPTION_KEY", testAESKeyHex)
	env := setupTestEnv(t)
	chave, _ := DecodificarChaveAES(testAESKeyHex)

	// Mock do Mercado Livre (orders_v2, questions e answers)
	var respostaPublicadaML string
	mockML := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/orders/900123":
			_, _ = fmt.Fprint(w, `{"id":900123,"status":"paid","total_amount":299.90,"buyer":{"nickname":"COMPRADOR_ML"},"order_items":[{"quantity":1,"item":{"title":"Mouse Gamer Sem Fio"}}]}`)
		case r.Method == http.MethodGet && r.URL.Path == "/questions/7771":
			_, _ = fmt.Fprint(w, `{"id":7771,"item_id":"MLB12345","text":"Qual o prazo de troca deste mouse?","status":"UNANSWERED"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/questions/7772":
			_, _ = fmt.Fprint(w, `{"id":7772,"item_id":"MLB12345","text":"Vocês enviam hoje?","status":"UNANSWERED"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/answers":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			respostaPublicadaML = fmt.Sprint(body["text"])
			_, _ = fmt.Fprint(w, `{"status":"ANSWERED"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockML.Close()

	// Mock da Shopee (get_order_detail)
	mockShopee := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v2/order/get_order_detail" {
			_, _ = fmt.Fprint(w, `{"response":{"order_list":[{"order_sn":"SHP2026001","order_status":"READY_TO_SHIP","total_amount":149.50,"buyer_username":"joao_shopee","item_list":[{"item_name":"Headset USB","model_quantity_purchased":1}]}]}}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockShopee.Close()

	env.handler.MarketplacesHandler.MLClient = &MLClient{BaseURL: mockML.URL, HTTPClient: mockML.Client()}
	env.handler.MarketplacesHandler.ShopeeClient = &ShopeeClient{BaseURL: mockShopee.URL, PartnerID: "1001", PartnerKey: "shopee-partner-secret", HTTPClient: mockShopee.Client()}

	// Conecta tenant_a ao ML (seller 551234) e à Shopee (shop 889900)
	ctxA := contextoComTenantID(context.Background(), "tenant_a")
	encML, _ := EncryptToken("tok-ml-a", chave)
	encShopee, _ := EncryptToken("tok-shopee-a", chave)
	_, err := env.repo.SalvarMarketplaceConexao(ctxA, MarketplaceConexao{
		TenantID: "tenant_a", Provedor: provedorMercadoLivre, SellerID: "551234", AccessTokenEnc: encML, Ativo: true,
	})
	if err != nil {
		t.Fatalf("erro ao salvar conexão ML: %v", err)
	}
	_, err = env.repo.SalvarMarketplaceConexao(ctxA, MarketplaceConexao{
		TenantID: "tenant_a", Provedor: provedorShopee, SellerID: "889900", AccessTokenEnc: encShopee, Ativo: true,
	})
	if err != nil {
		t.Fatalf("erro ao salvar conexão Shopee: %v", err)
	}

	// Mock do agente para perguntas ML: confirma que ZERO tools financeiras são enviadas
	falharIA := false
	env.agente.GerarEmbeddingFn = func(context.Context, string) ([]float64, error) { return nil, nil }
	env.agente.EnviarChatFn = func(_ context.Context, req ChatRequest) (ChatResponde, error) {
		if len(req.Tools) != 0 {
			t.Errorf("RAG de perguntas ML não pode receber tools financeiras; recebeu %d tools", len(req.Tools))
		}
		if falharIA {
			return ChatResponde{}, errors.New("status 503 da Google: UNAVAILABLE")
		}
		return ChatResponde{Choices: []Choice{{Message: Message{Role: "assistant", Content: "Olá! O prazo de troca é de 30 dias corridos."}}}}, nil
	}

	identities := map[string]AuthIdentity{
		"key-a-admin": {TenantID: "tenant_a", Role: "admin"},
		"key-a-mkt":   {TenantID: "tenant_a", Role: "marketing"},
		"key-b-admin": {TenantID: "tenant_b", Role: "admin"},
	}
	router := setupRouterComIdentidades(env.handler, identities, map[string]string{"pub-a": "tenant_a"}, testWebhookSecret, env.limiter, NovoRateLimiter(60, time.Minute))

	// 1. Webhook ML orders_v2 -> cria pedido com canal=mercado_livre e valor 29990 centavos
	mlOrderBody := `{"topic":"orders_v2","resource":"/orders/900123","user_id":551234}`
	reqML1 := httptest.NewRequest(http.MethodPost, "/webhooks/marketplace/mercado_livre", bytes.NewBufferString(mlOrderBody))
	reqML1.Header.Set("Content-Type", "application/json")
	wML1 := httptest.NewRecorder()
	router.ServeHTTP(wML1, reqML1)
	if wML1.Code != http.StatusOK || !strings.Contains(wML1.Body.String(), `"status":"criado"`) || !strings.Contains(wML1.Body.String(), `"canal":"mercado_livre"`) {
		t.Fatalf("webhook ML orders_v2 falhou: code=%d body=%s", wML1.Code, wML1.Body.String())
	}

	// Reenvio duplicado -> 200 duplicado (idempotente)
	reqML2 := httptest.NewRequest(http.MethodPost, "/webhooks/marketplace/mercado_livre", bytes.NewBufferString(mlOrderBody))
	reqML2.Header.Set("Content-Type", "application/json")
	wML2 := httptest.NewRecorder()
	router.ServeHTTP(wML2, reqML2)
	if wML2.Code != http.StatusOK || !strings.Contains(wML2.Body.String(), `"status":"duplicado"`) {
		t.Fatalf("reenvio duplicado ML esperava 200 duplicado, obteve code=%d body=%s", wML2.Code, wML2.Body.String())
	}

	// 2. Webhook ML questions (com sugestão RAG)
	mlQ1 := `{"topic":"questions","resource":"/questions/7771","user_id":551234}`
	reqQ1 := httptest.NewRequest(http.MethodPost, "/webhooks/marketplace/mercado_livre", bytes.NewBufferString(mlQ1))
	reqQ1.Header.Set("Content-Type", "application/json")
	wQ1 := httptest.NewRecorder()
	router.ServeHTTP(wQ1, reqQ1)
	if wQ1.Code != http.StatusOK || !strings.Contains(wQ1.Body.String(), "30 dias corridos") {
		t.Fatalf("webhook ML questions falhou: code=%d body=%s", wQ1.Code, wQ1.Body.String())
	}

	// 3. Webhook ML questions com IA retornando 503 -> salva pergunta mesmo assim com sugestao_ia=""
	falharIA = true
	mlQ2 := `{"topic":"questions","resource":"/questions/7772","user_id":551234}`
	reqQ2 := httptest.NewRequest(http.MethodPost, "/webhooks/marketplace/mercado_livre", bytes.NewBufferString(mlQ2))
	reqQ2.Header.Set("Content-Type", "application/json")
	wQ2 := httptest.NewRecorder()
	router.ServeHTTP(wQ2, reqQ2)
	if wQ2.Code != http.StatusOK || !strings.Contains(wQ2.Body.String(), `"sugestao_ia":""`) {
		t.Fatalf("webhook ML questions com 503 deveria salvar pergunta sem sugestão: code=%d body=%s", wQ2.Code, wQ2.Body.String())
	}

	// 4. Marketing lista perguntas do tenant_a (2 perguntas) e tenant_b vê 0 (isolamento)
	reqListA := httptest.NewRequest(http.MethodGet, "/marketplace/perguntas", nil)
	reqListA.Header.Set("Authorization", "Bearer key-a-mkt")
	wListA := httptest.NewRecorder()
	router.ServeHTTP(wListA, reqListA)
	var perguntasA []MarketplacePergunta
	if wListA.Code != http.StatusOK || json.Unmarshal(wListA.Body.Bytes(), &perguntasA) != nil || len(perguntasA) != 2 {
		t.Fatalf("esperava 2 perguntas para tenant_a, obteve code=%d body=%s", wListA.Code, wListA.Body.String())
	}

	reqListB := httptest.NewRequest(http.MethodGet, "/marketplace/perguntas", nil)
	reqListB.Header.Set("Authorization", "Bearer key-b-admin")
	wListB := httptest.NewRecorder()
	router.ServeHTTP(wListB, reqListB)
	var perguntasB []MarketplacePergunta
	if wListB.Code != http.StatusOK || json.Unmarshal(wListB.Body.Bytes(), &perguntasB) != nil || len(perguntasB) != 0 {
		t.Fatalf("tenant_b não deveria ver perguntas de tenant_a: code=%d body=%s", wListB.Code, wListB.Body.String())
	}

	// 5. tenant_b tenta aprovar pergunta de tenant_a -> 404; marketing de tenant_a aprova -> 200 e publica no ML
	idPergunta := perguntasA[0].ID
	reqAprovB := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/marketplace/perguntas/%d/aprovar", idPergunta), bytes.NewBufferString(`{"resposta_final":"Invasao"}`))
	reqAprovB.Header.Set("Content-Type", "application/json")
	reqAprovB.Header.Set("Authorization", "Bearer key-b-admin")
	wAprovB := httptest.NewRecorder()
	router.ServeHTTP(wAprovB, reqAprovB)
	if wAprovB.Code != http.StatusNotFound {
		t.Fatalf("tenant_b deveria receber 404 ao aprovar pergunta de tenant_a, obteve %d", wAprovB.Code)
	}

	reqAprovA := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/marketplace/perguntas/%d/aprovar", idPergunta), bytes.NewBufferString(`{"resposta_final":"Resposta aprovada pela loja!"}`))
	reqAprovA.Header.Set("Content-Type", "application/json")
	reqAprovA.Header.Set("Authorization", "Bearer key-a-mkt")
	wAprovA := httptest.NewRecorder()
	router.ServeHTTP(wAprovA, reqAprovA)
	if wAprovA.Code != http.StatusOK || !strings.Contains(wAprovA.Body.String(), `"status":"respondida"`) {
		t.Fatalf("aprovação de pergunta ML falhou: code=%d body=%s", wAprovA.Code, wAprovA.Body.String())
	}
	if respostaPublicadaML != "Resposta aprovada pela loja!" {
		t.Fatalf("resposta publicada no mock ML inesperada: %q", respostaPublicadaML)
	}

	// 6. Webhook Shopee: HMAC inválido -> 401; HMAC válido -> 200 cria pedido com canal=shopee
	shopeeBody := `{"shop_id":889900,"data":{"ordersn":"SHP2026001","status":"READY_TO_SHIP"}}`
	reqShBad := httptest.NewRequest(http.MethodPost, "/webhooks/marketplace/shopee", bytes.NewBufferString(shopeeBody))
	reqShBad.Header.Set("Content-Type", "application/json")
	reqShBad.Header.Set("Authorization", "deadbeef")
	wShBad := httptest.NewRecorder()
	router.ServeHTTP(wShBad, reqShBad)
	if wShBad.Code != http.StatusUnauthorized {
		t.Fatalf("webhook Shopee com HMAC inválido esperava 401, obteve %d", wShBad.Code)
	}

	mac := hmac.New(sha256.New, []byte("shopee-partner-secret"))
	mac.Write([]byte(shopeeBody))
	sigShopee := hex.EncodeToString(mac.Sum(nil))

	reqShOK := httptest.NewRequest(http.MethodPost, "/webhooks/marketplace/shopee", bytes.NewBufferString(shopeeBody))
	reqShOK.Header.Set("Content-Type", "application/json")
	reqShOK.Header.Set("Authorization", sigShopee)
	wShOK := httptest.NewRecorder()
	router.ServeHTTP(wShOK, reqShOK)
	if wShOK.Code != http.StatusOK || !strings.Contains(wShOK.Body.String(), `"status":"criado"`) || !strings.Contains(wShOK.Body.String(), `"canal":"shopee"`) {
		t.Fatalf("webhook Shopee válido falhou: code=%d body=%s", wShOK.Code, wShOK.Body.String())
	}
}
