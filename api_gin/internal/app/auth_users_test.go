package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const testJWTSecret = "segredo-jwt-super-seguro-para-testes-010"

func fazerLoginTeste(t *testing.T, router http.Handler, email, senha string) (int, LoginResponse, string) {
	t.Helper()
	body := fmt.Sprintf(`{"email":%q,"senha":%q}`, email, senha)
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	var resp LoginResponse
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return w.Code, resp, w.Body.String()
}

func TestAuthUsers_SeedIdempotente_LoginJWT_EErroGenerico401(t *testing.T) {
	t.Setenv("JWT_SECRET", testJWTSecret)
	t.Setenv("JWT_EXPIRATION_MINUTES", "60")
	env := setupTestEnv(t)

	// Seed idempotente (chamar 2x cria apenas 1 usuário)
	if err := env.repo.GarantirAdminInicial(context.Background(), "admin@loja.com", "SenhaForte123"); err != nil {
		t.Fatalf("erro no seed inicial 1: %v", err)
	}
	if err := env.repo.GarantirAdminInicial(context.Background(), "admin@loja.com", "SenhaForte123"); err != nil {
		t.Fatalf("erro no seed inicial 2: %v", err)
	}
	lista, _ := env.repo.ListarUsuarios(contextoComTenantID(context.Background(), defaultTenantID))
	if len(lista) != 1 {
		t.Fatalf("esperava 1 usuário após seed idempotente, obteve %d", len(lista))
	}

	// 1. Login válido -> 200 + JWT + /auth/me com nome e email
	code, loginResp, raw := fazerLoginTeste(t, env.router, "ADMIN@loja.com", "SenhaForte123")
	if code != http.StatusOK || loginResp.Token == "" || loginResp.Usuario.Role != "admin" {
		t.Fatalf("login válido falhou: code=%d body=%s", code, raw)
	}
	if strings.Contains(raw, "senha_hash") || strings.Contains(raw, "$2a$") {
		t.Fatalf("resposta de login vazou hash de senha: %s", raw)
	}

	reqMe := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	reqMe.Header.Set("Authorization", "Bearer "+loginResp.Token)
	wMe := httptest.NewRecorder()
	env.router.ServeHTTP(wMe, reqMe)
	if wMe.Code != http.StatusOK || !strings.Contains(wMe.Body.String(), `"email":"admin@loja.com"`) || !strings.Contains(wMe.Body.String(), `"nome":"Administrador"`) {
		t.Fatalf("GET /auth/me via JWT inesperado: code=%d body=%s", wMe.Code, wMe.Body.String())
	}

	// 2. Senha errada e e-mail inexistente -> ambos 401 com mensagem genérica idêntica
	codeErrSenha, _, bodyErrSenha := fazerLoginTeste(t, env.router, "admin@loja.com", "SenhaErrada")
	codeErrEmail, _, bodyErrEmail := fazerLoginTeste(t, env.router, "naoexiste@loja.com", "SenhaForte123")
	if codeErrSenha != http.StatusUnauthorized || codeErrEmail != http.StatusUnauthorized {
		t.Fatalf("esperava 401 para senha errada (%d) e email inexistente (%d)", codeErrSenha, codeErrEmail)
	}
	if !strings.Contains(bodyErrSenha, "credenciais inválidas") || bodyErrSenha != bodyErrEmail {
		t.Fatalf("mensagens 401 deveriam ser genéricas e idênticas: %q vs %q", bodyErrSenha, bodyErrEmail)
	}

	// 3. JWT expirado, adulterado e alg=none -> 401
	tokExpirado, _, _ := GerarJWTUsuario(lista[0], testJWTSecret, 1, time.Now().Add(-10*time.Minute))
	tokAdulterado := loginResp.Token + "x"
	hdrNone := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	partes := strings.Split(loginResp.Token, ".")
	tokNone := hdrNone + "." + partes[1] + "." + partes[2]

	for nomeCaso, tok := range map[string]string{
		"expirado":  tokExpirado,
		"adulterado": tokAdulterado,
		"alg_none":  tokNone,
	} {
		req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		env.router.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("JWT %s esperava 401, obteve %d", nomeCaso, w.Code)
		}
	}
}

func TestAuthUsers_RBACViaJWT_GestaoEquipe_CrossTenant_EChaves(t *testing.T) {
	t.Setenv("JWT_SECRET", testJWTSecret)
	env := setupTestEnv(t)

	identities := map[string]AuthIdentity{
		"api-key-a": {TenantID: "tenant_a", Role: "admin"},
	}
	pubKeys := map[string]string{
		"pub-key-loja-a": "tenant_a",
		"pub-key-loja-b": "tenant_b",
	}
	whSecrets := map[string]string{
		"tenant_a": "whs_segredo_super_confidencial_9988",
		"tenant_b": "whs_outro_segredo_7766",
	}
	router := setupRouterCompleto(env.handler, identities, pubKeys, testWebhookSecret, whSecrets, env.limiter, NovoRateLimiter(60, time.Minute))

	// Cria admins em tenant_a e tenant_b
	criarUsuarioDireto := func(tenantID, nome, email, senha, role string) Usuario {
		ctxT := contextoComTenantID(context.Background(), tenantID)
		req := httptest.NewRequest(http.MethodPost, "/equipe/usuarios", bytes.NewBufferString(fmt.Sprintf(
			`{"nome":%q,"email":%q,"senha":%q,"role":%q}`, nome, email, senha, role,
		)))
		_ = req
		// Usa GerarJWT temporário ou repo direto para bootstrap do teste
		u, err := env.repo.CriarUsuario(ctxT, Usuario{
			Nome:      nome,
			Email:     email,
			SenhaHash: mustBcrypt(t, senha),
			Role:      role,
			Ativo:     true,
		})
		if err != nil {
			t.Fatalf("erro ao criar usuário de teste %s: %v", email, err)
		}
		return u
	}

	adminA := criarUsuarioDireto("tenant_a", "Admin A", "admin.a@loja.com", "SenhaAdminA1", "admin")
	userB := criarUsuarioDireto("tenant_b", "Admin B", "admin.b@loja.com", "SenhaAdminB1", "admin")

	_, loginAdminA, _ := fazerLoginTeste(t, router, "admin.a@loja.com", "SenhaAdminA1")

	// 1. Admin A cria financeiro e marketing via POST /equipe/usuarios
	for _, novo := range []struct {
		nome, email, role string
	}{
		{"Fin A", "fin.a@loja.com", "financeiro"},
		{"Mkt A", "mkt.a@loja.com", "marketing"},
	} {
		body := fmt.Sprintf(`{"nome":%q,"email":%q,"senha":"SenhaEquipe123","role":%q}`, novo.nome, novo.email, novo.role)
		req := httptest.NewRequest(http.MethodPost, "/equipe/usuarios", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+loginAdminA.Token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusCreated {
			t.Fatalf("criação de %s esperava 201, obteve %d: %s", novo.role, w.Code, w.Body.String())
		}
	}

	_, loginFinA, _ := fazerLoginTeste(t, router, "fin.a@loja.com", "SenhaEquipe123")
	_, loginMktA, _ := fazerLoginTeste(t, router, "mkt.a@loja.com", "SenhaEquipe123")

	// 2. RBAC via JWT
	casosRBAC := []struct {
		path  string
		token string
		want  int
	}{
		{"/analytics/relatorio", loginAdminA.Token, http.StatusOK},
		{"/analytics/relatorio", loginFinA.Token, http.StatusForbidden},
		{"/analytics/relatorio", loginMktA.Token, http.StatusForbidden},
		{"/faturamento", loginFinA.Token, http.StatusOK},
		{"/faturamento", loginMktA.Token, http.StatusForbidden},
		{"/analytics/tendencias", loginMktA.Token, http.StatusOK},
		{"/analytics/tendencias", loginFinA.Token, http.StatusForbidden},
		{"/equipe/usuarios", loginAdminA.Token, http.StatusOK},
		{"/equipe/usuarios", loginFinA.Token, http.StatusForbidden},
		{"/equipe/usuarios", loginMktA.Token, http.StatusForbidden},
		{"/integracoes/chaves", loginAdminA.Token, http.StatusOK},
		{"/integracoes/chaves", loginMktA.Token, http.StatusForbidden},
	}
	for _, tc := range casosRBAC {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set("Authorization", "Bearer "+tc.token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Fatalf("GET %s esperava %d, obteve %d: %s", tc.path, tc.want, w.Code, w.Body.String())
		}
	}

	// 3. GET /integracoes/chaves retorna pubKey correta e webhook_secret mascarado (nunca texto puro)
	reqCh := httptest.NewRequest(http.MethodGet, "/integracoes/chaves", nil)
	reqCh.Header.Set("Authorization", "Bearer "+loginAdminA.Token)
	wCh := httptest.NewRecorder()
	router.ServeHTTP(wCh, reqCh)
	if !strings.Contains(wCh.Body.String(), `"pub-key-loja-a"`) || !strings.Contains(wCh.Body.String(), `"****9988"`) {
		t.Fatalf("GET /integracoes/chaves inesperado: %s", wCh.Body.String())
	}
	if strings.Contains(wCh.Body.String(), "whs_segredo_super_confidencial_9988") {
		t.Fatalf("GET /integracoes/chaves vazou webhook_secret em texto puro: %s", wCh.Body.String())
	}

	// 4. Isolamento cross-tenant: Admin A não vê Admin B e recebe 404 ao tentar desativar Admin B
	reqListA := httptest.NewRequest(http.MethodGet, "/equipe/usuarios", nil)
	reqListA.Header.Set("Authorization", "Bearer "+loginAdminA.Token)
	wListA := httptest.NewRecorder()
	router.ServeHTTP(wListA, reqListA)
	if strings.Contains(wListA.Body.String(), "admin.b@loja.com") {
		t.Fatalf("Admin A viu usuário de tenant_b: %s", wListA.Body.String())
	}

	reqDesatB := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/equipe/usuarios/%d", userB.ID), bytes.NewBufferString(`{"ativo":false}`))
	reqDesatB.Header.Set("Content-Type", "application/json")
	reqDesatB.Header.Set("Authorization", "Bearer "+loginAdminA.Token)
	wDesatB := httptest.NewRecorder()
	router.ServeHTTP(wDesatB, reqDesatB)
	if wDesatB.Code != http.StatusNotFound {
		t.Fatalf("Admin A tentando desativar usuário de tenant_b esperava 404, obteve %d", wDesatB.Code)
	}

	// 5. Admin A não pode desativar a própria conta -> 400
	reqAutoDesat := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/equipe/usuarios/%d", adminA.ID), bytes.NewBufferString(`{"ativo":false}`))
	reqAutoDesat.Header.Set("Content-Type", "application/json")
	reqAutoDesat.Header.Set("Authorization", "Bearer "+loginAdminA.Token)
	wAutoDesat := httptest.NewRecorder()
	router.ServeHTTP(wAutoDesat, reqAutoDesat)
	if wAutoDesat.Code != http.StatusBadRequest {
		t.Fatalf("Admin tentando desativar a si mesmo esperava 400, obteve %d", wAutoDesat.Code)
	}

	// 6. Compatibilidade com API_AUTH_KEYS mantida 100%
	reqAPIKey := httptest.NewRequest(http.MethodGet, "/equipe/usuarios", nil)
	reqAPIKey.Header.Set("X-API-Key", "api-key-a")
	wAPIKey := httptest.NewRecorder()
	router.ServeHTTP(wAPIKey, reqAPIKey)
	if wAPIKey.Code != http.StatusOK {
		t.Fatalf("API_AUTH_KEYS deveria continuar funcionando (200), obteve %d", wAPIKey.Code)
	}
}

func TestAuthUsers_AlterarSenhaEUsuarioInativo(t *testing.T) {
	t.Setenv("JWT_SECRET", testJWTSecret)
	env := setupTestEnv(t)

	_ = env.repo.GarantirAdminInicial(context.Background(), "dono@loja.com", "SenhaAntiga1")
	_, login1, _ := fazerLoginTeste(t, env.router, "dono@loja.com", "SenhaAntiga1")

	// Senha nova curta (< 8 chars) -> 400
	reqCurta := httptest.NewRequest(http.MethodPost, "/auth/alterar-senha", bytes.NewBufferString(`{"senha_atual":"SenhaAntiga1","nova_senha":"123"}`))
	reqCurta.Header.Set("Content-Type", "application/json")
	reqCurta.Header.Set("Authorization", "Bearer "+login1.Token)
	wCurta := httptest.NewRecorder()
	env.router.ServeHTTP(wCurta, reqCurta)
	if wCurta.Code != http.StatusBadRequest {
		t.Fatalf("nova senha curta esperava 400, obteve %d", wCurta.Code)
	}

	// Senha atual incorreta -> 401
	reqErr := httptest.NewRequest(http.MethodPost, "/auth/alterar-senha", bytes.NewBufferString(`{"senha_atual":"Errada123","nova_senha":"SenhaNova999"}`))
	reqErr.Header.Set("Content-Type", "application/json")
	reqErr.Header.Set("Authorization", "Bearer "+login1.Token)
	wErr := httptest.NewRecorder()
	env.router.ServeHTTP(wErr, reqErr)
	if wErr.Code != http.StatusUnauthorized {
		t.Fatalf("senha atual incorreta esperava 401, obteve %d", wErr.Code)
	}

	// Troca válida -> 200
	reqOK := httptest.NewRequest(http.MethodPost, "/auth/alterar-senha", bytes.NewBufferString(`{"senha_atual":"SenhaAntiga1","nova_senha":"SenhaNova999"}`))
	reqOK.Header.Set("Content-Type", "application/json")
	reqOK.Header.Set("Authorization", "Bearer "+login1.Token)
	wOK := httptest.NewRecorder()
	env.router.ServeHTTP(wOK, reqOK)
	if wOK.Code != http.StatusOK {
		t.Fatalf("alteração de senha válida esperava 200, obteve %d: %s", wOK.Code, wOK.Body.String())
	}

	// Senha antiga não funciona mais; nova senha funciona
	if codeOld, _, _ := fazerLoginTeste(t, env.router, "dono@loja.com", "SenhaAntiga1"); codeOld != http.StatusUnauthorized {
		t.Fatalf("senha antiga deveria falhar com 401, obteve %d", codeOld)
	}
	if codeNew, _, _ := fazerLoginTeste(t, env.router, "dono@loja.com", "SenhaNova999"); codeNew != http.StatusOK {
		t.Fatalf("nova senha deveria logar com 200, obteve %d", codeNew)
	}

	// Usuário desativado retorna 401 com mensagem genérica
	ctxDef := contextoComTenantID(context.Background(), defaultTenantID)
	u, _ := env.repo.BuscarUsuarioPorEmail(ctxDef, "dono@loja.com")
	u.Ativo = false
	_ = env.repo.AtualizarUsuario(ctxDef, u)
	codeInat, _, bodyInat := fazerLoginTeste(t, env.router, "dono@loja.com", "SenhaNova999")
	if codeInat != http.StatusUnauthorized || !strings.Contains(bodyInat, "credenciais inválidas") {
		t.Fatalf("usuário inativo deveria retornar 401 genérico, obteve code=%d body=%s", codeInat, bodyInat)
	}
}

func mustBcrypt(t *testing.T, senha string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(senha), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("erro bcrypt teste: %v", err)
	}
	return string(h)
}
