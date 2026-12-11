package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"api_gin/internal/ia"
	"api_gin/internal/platform/tenant"
)

func setupRouterAtendimentoMultiTenant(t *testing.T) (*testEnv, http.Handler) {
	t.Helper()
	env := setupTestEnv(t)
	identities := map[string]AuthIdentity{
		"adm-a": {TenantID: "tenant_a", Role: "admin"},
		"mkt-a": {TenantID: "tenant_a", Role: "marketing"},
		"fin-a": {TenantID: "tenant_a", Role: "financeiro"},
		"adm-b": {TenantID: "tenant_b", Role: "admin"},
	}
	router := setupRouterComIdentidades(
		env.app,
		identities,
		map[string]string{},
		testWebhookSecret,
		NovoRateLimiter(100, time.Minute),
		NovoRateLimiter(100, time.Minute),
	)
	return env, router
}

func TestRegrasLojaRBACValidacaoEMultiTenant(t *testing.T) {
	_, router := setupRouterAtendimentoMultiTenant(t)

	// 1. Sem token -> 401
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ia/regras-loja", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("GET sem token: esperado 401, obteve %d", w.Code)
	}

	// 2. Financeiro consegue ler (200), mas recebe 403 ao tentar salvar
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/ia/regras-loja", nil)
	req.Header.Set("Authorization", "Bearer fin-a")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET financeiro: esperado 200, obteve %d (%s)", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/ia/regras-loja", strings.NewReader(`{"prazo_postagem":"Mesmo dia"}`))
	req.Header.Set("Authorization", "Bearer fin-a")
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("PUT financeiro: esperado 403, obteve %d", w.Code)
	}

	// 3. Validacao de limite de caracteres (>300 runes no campo curto -> 400)
	longo := strings.Repeat("á", 301)
	bodyLongo, _ := json.Marshal(map[string]string{"prazo_postagem": longo})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/ia/regras-loja", bytes.NewReader(bodyLongo))
	req.Header.Set("Authorization", "Bearer mkt-a")
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("PUT campo >300 runes: esperado 400, obteve %d (%s)", w.Code, w.Body.String())
	}

	// 4. Validacao observacoes_extras > 2000 runes -> 400
	obsLonga := strings.Repeat("ç", 2001)
	bodyObs, _ := json.Marshal(map[string]string{"observacoes_extras": obsLonga})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/ia/regras-loja", bytes.NewReader(bodyObs))
	req.Header.Set("Authorization", "Bearer adm-a")
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("PUT observacoes >2000 runes: esperado 400, obteve %d", w.Code)
	}

	// 5. Marketing salva regras para tenant_a (tentando injetar tenant_id alheio no body -> deve ser ignorado)
	payloadA := `{"tenant_id":"tenant_b","prazo_postagem":"Postagem em 24h úteis","emite_nota_fiscal":"Sim, NF-e em todos os pedidos","garantia_loja":"90 dias","tom_de_voz":"direto"}`
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/ia/regras-loja", strings.NewReader(payloadA))
	req.Header.Set("Authorization", "Bearer mkt-a")
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT marketing: esperado 200, obteve %d (%s)", w.Code, w.Body.String())
	}

	// 6. Tenant A le suas regras gravadas
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/ia/regras-loja", nil)
	req.Header.Set("Authorization", "Bearer adm-a")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET adm-a: esperado 200, obteve %d", w.Code)
	}
	var regrasA ia.RegrasLoja
	if err := json.Unmarshal(w.Body.Bytes(), &regrasA); err != nil {
		t.Fatalf("erro json regrasA: %v", err)
	}
	if regrasA.PrazoPostagem != "Postagem em 24h úteis" || regrasA.TomDeVoz != "direto" {
		t.Fatalf("regrasA inesperadas: %+v", regrasA)
	}

	// 7. Tenant B NAO pode ver as regras do Tenant A
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/ia/regras-loja", nil)
	req.Header.Set("Authorization", "Bearer adm-b")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET adm-b: esperado 200, obteve %d", w.Code)
	}
	var regrasB ia.RegrasLoja
	if err := json.Unmarshal(w.Body.Bytes(), &regrasB); err != nil {
		t.Fatalf("erro json regrasB: %v", err)
	}
	if regrasB.PrazoPostagem != "" || regrasB.EmiteNotaFiscal != "" {
		t.Fatalf("vazamento cross-tenant em /ia/regras-loja: tenant_b recebeu %+v", regrasB)
	}
}

func TestCopilotoRespostaSemToolsFinanceirasComComplianceEAutoaprendizado(t *testing.T) {
	env, router := setupRouterAtendimentoMultiTenant(t)

	// Mock do LLM retornando um telefone proibido e validando que NENHUMA tool financeira foi enviada
	var recebeuTools bool
	embedFn := func(_ context.Context, texto string) ([]float64, error) {
		if strings.Contains(strings.ToLower(texto), "nota") || strings.Contains(strings.ToLower(texto), "nf") {
			return []float64{1, 0, 0}, nil
		}
		return []float64{0, 1, 0}, nil
	}
	store := NovoConhecimentoAprendidoStore(env.db, embedFn)
	env.agente.EnviarChatFn = func(_ context.Context, payload ia.ChatRequest) (ia.ChatResponde, error) {
		if len(payload.Tools) > 0 {
			recebeuTools = true
		}
		return ia.ChatResponde{
			Choices: []ia.Choice{
				{
					Message: ia.Message{
						Role:    "assistant",
						Content: "Sim, acompanha NF-e e garantia de 12 meses. Me chama no WhatsApp (11) 98888-7777.",
					},
				},
			},
		}, nil
	}
	env.agente.GerarEmbeddingFn = embedFn
	env.agente.Conhecimento = store

	// 1. Financeiro recebe 403 no copiloto
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/ia/copiloto-resposta", strings.NewReader(`{"canal":"shopee","pergunta":"Tem NF?"}`))
	req.Header.Set("Authorization", "Bearer fin-a")
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("copiloto financeiro: esperado 403, obteve %d", w.Code)
	}

	// 2. Admin gera sugestao no copiloto Shopee -> compliance deve sanitizar WhatsApp/telefone e ZERO tools financeiras
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/ia/copiloto-resposta", strings.NewReader(`{"canal":"shopee","item_id":"SHP123","pergunta":"Emite nota fiscal?"}`))
	req.Header.Set("Authorization", "Bearer adm-a")
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("copiloto adm-a: esperado 200, obteve %d (%s)", w.Code, w.Body.String())
	}
	if recebeuTools {
		t.Fatalf("atendimento/copiloto NUNCA pode enviar tools financeiras para a LLM")
	}
	var res ia.ResultadoAtendimento
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("erro json resultado copiloto: %v", err)
	}
	if !res.ComplianceAjustado || len(res.ComplianceMotivos) == 0 {
		t.Fatalf("esperava compliance_ajustado=true, obteve %+v", res)
	}
	if strings.Contains(res.RespostaSugerida, "98888-7777") {
		t.Fatalf("telefone nao foi removido da sugestao: %q", res.RespostaSugerida)
	}

	// 3. Admin aprova resposta para ensinar a IA (assincrono)
	w = httptest.NewRecorder()
	aprovarBody := `{"canal":"shopee","item_id":"SHP123","pergunta":"Emite nota fiscal?","resposta":"Sim, emitimos NF-e em 100% dos pedidos."}`
	req = httptest.NewRequest(http.MethodPost, "/ia/copiloto-resposta/aprovar", strings.NewReader(aprovarBody))
	req.Header.Set("Authorization", "Bearer adm-a")
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("aprovar copiloto: esperado 200, obteve %d (%s)", w.Code, w.Body.String())
	}

	// Aguarda goroutine assincrona gravar o aprendizado
	ctxA := tenant.ContextoComTenantID(context.Background(), "tenant_a")
	var encontrados []ia.RespostaAprendida
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		lista, err := store.BuscarSimilares(ctxA, "tenant_a", "shopee", "SHP123", "Emite nota fiscal?", 3)
		if err == nil && len(lista) > 0 {
			encontrados = lista
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if len(encontrados) == 0 {
		t.Fatalf("resposta aprovada nao foi indexada para tenant_a")
	}
	if encontrados[0].Resposta != "Sim, emitimos NF-e em 100% dos pedidos." {
		t.Fatalf("resposta aprendida inesperada: %+v", encontrados[0])
	}

	// 4. Isolamento multi-tenant: tenant_b NAO pode recuperar o aprendizado do tenant_a
	ctxB := tenant.ContextoComTenantID(context.Background(), "tenant_b")
	listaB, err := store.BuscarSimilares(ctxB, "tenant_b", "shopee", "SHP123", "Emite nota fiscal?", 3)
	if err != nil {
		t.Fatalf("erro BuscarSimilares tenant_b: %v", err)
	}
	if len(listaB) != 0 {
		t.Fatalf("vazamento cross-tenant no autoaprendizado: tenant_b recebeu %+v", listaB)
	}
}
