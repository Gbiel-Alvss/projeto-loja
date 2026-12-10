package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

func TestHardening_SecurityHeadersPresentes(t *testing.T) {
	env := setupTestEnv(t)

	for _, rota := range []struct {
		path   string
		apiKey string
	}{
		{path: "/health"},
		{path: "/pedidos", apiKey: testAPIAuthKey},
	} {
		req := httptest.NewRequest(http.MethodGet, rota.path, nil)
		if rota.apiKey != "" {
			req.Header.Set("X-API-Key", rota.apiKey)
		}
		w := httptest.NewRecorder()
		env.router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("GET %s esperava 200, obteve %d", rota.path, w.Code)
		}
		if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("GET %s: X-Content-Type-Options esperado nosniff, obteve %q", rota.path, got)
		}
		if got := w.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Fatalf("GET %s: X-Frame-Options esperado DENY, obteve %q", rota.path, got)
		}
		if got := w.Header().Get("Referrer-Policy"); got != "strict-origin-when-cross-origin" {
			t.Fatalf("GET %s: Referrer-Policy inesperado: %q", rota.path, got)
		}
		if got := w.Header().Get("Permissions-Policy"); got != "geolocation=(), microphone=(), camera=()" {
			t.Fatalf("GET %s: Permissions-Policy inesperado: %q", rota.path, got)
		}
	}
}

func TestHardening_MaxBodyBytesJSON413_PreservaCSV5MB(t *testing.T) {
	env := setupTestEnv(t)

	// 1. Payload JSON > 1 MB em rota JSON deve retornar 413 Request Entity Too Large
	grande := strings.Repeat("a", int(maxWebhookBodyBytes)+2048)
	bodyJSON := fmt.Sprintf(`{"termo":"%s","resultados_encontrados":0}`, grande)

	reqJSON := httptest.NewRequest(http.MethodPost, "/eventos/busca", bytes.NewBufferString(bodyJSON))
	reqJSON.Header.Set("Content-Type", "application/json")
	reqJSON.Header.Set("X-Tenant-Key", testAPIAuthKey)
	wJSON := httptest.NewRecorder()
	env.router.ServeHTTP(wJSON, reqJSON)

	if wJSON.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("POST /eventos/busca >1MB esperava 413, obteve %d: %s", wJSON.Code, wJSON.Body.String())
	}

	// 2. Payload JSON > 1 MB sem Content-Length explícito (chunked) em rota autenticada também deve retornar 413
	bodyPergunta := fmt.Sprintf(`{"pergunta":"%s"}`, grande)
	reqChunked := httptest.NewRequest(http.MethodPost, "/ia/perguntar", bytes.NewBufferString(bodyPergunta))
	reqChunked.ContentLength = -1
	reqChunked.Header.Set("Content-Type", "application/json")
	reqChunked.Header.Set("X-API-Key", testAPIAuthKey)
	wChunked := httptest.NewRecorder()
	env.router.ServeHTTP(wChunked, reqChunked)

	if wChunked.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("POST /ia/perguntar chunked >1MB esperava 413, obteve %d: %s", wChunked.Code, wChunked.Body.String())
	}

	// 3. POST /pedidos/importar-csv deve continuar aceitando CSV > 1 MB (até 5 MB)
	var csvBuilder strings.Builder
	csvBuilder.WriteString("external_id,cliente,produto,valor,status,canal\n")
	linha := "CSV-BIG-%d,Cliente Teste Grande,Produto Muito Descritivo Para Preencher Mais De Um Megabyte Com Folga,199.90,CONFIRMADO,mercado_livre\n"
	for i := 0; csvBuilder.Len() <= int(maxWebhookBodyBytes)+64*1024; i++ {
		if i == 0 {
			csvBuilder.WriteString(fmt.Sprintf(linha, i))
		} else {
			// Mesmo external_id para evitar milhares de inserts em SQLite no teste, mas ainda ultrapassando 1 MB
			csvBuilder.WriteString(fmt.Sprintf(linha, 0))
		}
	}

	var mpBuf bytes.Buffer
	writer := multipart.NewWriter(&mpBuf)
	if err := writer.WriteField("canal", "mercado_livre"); err != nil {
		t.Fatalf("erro ao escrever campo canal: %v", err)
	}
	part, err := writer.CreateFormFile("arquivo", "grande.csv")
	if err != nil {
		t.Fatalf("erro ao criar form file: %v", err)
	}
	if _, err := part.Write([]byte(csvBuilder.String())); err != nil {
		t.Fatalf("erro ao escrever CSV no multipart: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("erro ao fechar multipart: %v", err)
	}

	if int64(mpBuf.Len()) <= maxWebhookBodyBytes {
		t.Fatalf("payload CSV de teste deveria ser > 1MB, obteve %d bytes", mpBuf.Len())
	}

	reqCSV := httptest.NewRequest(http.MethodPost, "/pedidos/importar-csv", &mpBuf)
	reqCSV.Header.Set("Content-Type", writer.FormDataContentType())
	reqCSV.Header.Set("X-API-Key", testAPIAuthKey)
	wCSV := httptest.NewRecorder()
	env.router.ServeHTTP(wCSV, reqCSV)

	if wCSV.Code == http.StatusRequestEntityTooLarge {
		t.Fatalf("POST /pedidos/importar-csv >1MB não deveria retornar 413")
	}
	if wCSV.Code != http.StatusOK {
		t.Fatalf("POST /pedidos/importar-csv >1MB esperava 200, obteve %d: %s", wCSV.Code, wCSV.Body.String())
	}
}

func TestHardening_OutboxWorker_CicloVidaEFalha(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)

	// Cria 2 pedidos para gerar 2 eventos PENDING no outbox
	criarPedidoTeste(t, env.service, "Cliente A", []Item{{Nome: "Item A", Preco: 1000}})
	criarPedidoTeste(t, env.service, "Cliente B", []Item{{Nome: "Item B", Preco: 2000}})

	worker := NovoOutboxWorker(env.repo)
	worker.SetIntervalo(15 * time.Millisecond)
	worker.SetMaxTentativas(2)

	var chamadas atomic.Int64
	worker.SetDespachar(func(_ context.Context, ev OutboxEvent) error {
		n := chamadas.Add(1)
		// Primeiro evento processa com sucesso; demais falham para exercitar retry -> FAILED
		if ev.ID == 1 && n == 1 {
			return nil
		}
		return errors.New("falha simulada no destino")
	})

	worker.Iniciar(context.Background())
	// Aguarda alguns ciclos suficientes para processar evento 1 e levar evento 2 até FAILED
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		pendentes, falhas, err := env.repo.ContarOutboxPorStatus(ctx)
		if err == nil && pendentes == 0 && falhas == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	worker.Encerrar()
	// Chamada duplicada de Encerrar deve ser idempotente e segura
	worker.Encerrar()

	pendentes, falhas, err := env.repo.ContarOutboxPorStatus(ctx)
	if err != nil {
		t.Fatalf("ContarOutboxPorStatus retornou erro: %v", err)
	}
	if pendentes != 0 || falhas != 1 {
		t.Fatalf("esperava pendentes=0 e falhas=1 após OutboxWorker, obteve pendentes=%d falhas=%d", pendentes, falhas)
	}

	var ev1, ev2 OutboxEvent
	if err := env.db.First(&ev1, 1).Error; err != nil {
		t.Fatalf("erro ao buscar ev1: %v", err)
	}
	if err := env.db.First(&ev2, 2).Error; err != nil {
		t.Fatalf("erro ao buscar ev2: %v", err)
	}
	if ev1.Status != "PROCESSED" || ev1.ProcessedAt == nil {
		t.Fatalf("ev1 deveria estar PROCESSED com processed_at, obteve status=%s processed_at=%v", ev1.Status, ev1.ProcessedAt)
	}
	if ev2.Status != "FAILED" || ev2.Attempts != 2 {
		t.Fatalf("ev2 deveria estar FAILED com attempts=2, obteve status=%s attempts=%d", ev2.Status, ev2.Attempts)
	}
}

func TestHardening_MetricsExpoemContadoresOperacionais(t *testing.T) {
	env := setupTestEnv(t)

	appMetrics.IncWebhookProcessado()
	appMetrics.IncWebhookDuplicado()
	appMetrics.IncIARetry()
	appMetrics.AtualizarOutbox(3, 1)
	appMetrics.RegistrarBufferBuscaFn(env.service.BuscaWorker().BufferLen)

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("X-API-Key", testAPIAuthKey)
	w := httptest.NewRecorder()
	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("GET /metrics esperava 200, obteve %d", w.Code)
	}

	body := w.Body.String()
	metricasEsperadas := []string{
		"loja_webhooks_processados_total",
		"loja_webhooks_duplicados_total",
		"loja_ia_retries_total",
		"loja_busca_worker_buffer_len",
		"loja_outbox_pendentes_total",
		"loja_outbox_falhas_total",
	}
	for _, m := range metricasEsperadas {
		if !strings.Contains(body, m) {
			t.Fatalf("GET /metrics não contém métrica esperada %q", m)
		}
	}
}

func TestHardening_MetricsRBAC_401_403_200(t *testing.T) {
	env := setupTestEnv(t)
	router := setupRouterComRBAC(env.handler, map[string]string{
		"chave-admin":      "admin",
		"chave-marketing":  "marketing",
		"chave-financeiro": "financeiro",
	}, testWebhookSecret, env.limiter, NovoRateLimiter(60, time.Minute))

	// Sem token -> 401
	reqSemToken := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	wSemToken := httptest.NewRecorder()
	router.ServeHTTP(wSemToken, reqSemToken)
	if wSemToken.Code != http.StatusUnauthorized {
		t.Fatalf("GET /metrics sem token esperava 401, obteve %d", wSemToken.Code)
	}

	// Marketing -> 403
	reqMkt := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqMkt.Header.Set("Authorization", "Bearer chave-marketing")
	wMkt := httptest.NewRecorder()
	router.ServeHTTP(wMkt, reqMkt)
	if wMkt.Code != http.StatusForbidden {
		t.Fatalf("GET /metrics com marketing esperava 403, obteve %d", wMkt.Code)
	}

	// Financeiro -> 403
	reqFin := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqFin.Header.Set("Authorization", "Bearer chave-financeiro")
	wFin := httptest.NewRecorder()
	router.ServeHTTP(wFin, reqFin)
	if wFin.Code != http.StatusForbidden {
		t.Fatalf("GET /metrics com financeiro esperava 403, obteve %d", wFin.Code)
	}

	// Admin -> 200
	reqAdm := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqAdm.Header.Set("Authorization", "Bearer chave-admin")
	wAdm := httptest.NewRecorder()
	router.ServeHTTP(wAdm, reqAdm)
	if wAdm.Code != http.StatusOK {
		t.Fatalf("GET /metrics com admin esperava 200, obteve %d", wAdm.Code)
	}
}

func TestHardening_SwaggerDesabilitadoEmReleaseMode(t *testing.T) {
	env := setupTestEnv(t)
	modoOriginal := gin.Mode()
	defer gin.SetMode(modoOriginal)

	gin.SetMode(gin.ReleaseMode)
	t.Setenv("ENABLE_SWAGGER", "")

	routerRelease := setupRouter(env.handler, testAPIAuthKey, testWebhookSecret, env.limiter)
	req := httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil)
	w := httptest.NewRecorder()
	routerRelease.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("GET /swagger/index.html em ReleaseMode sem ENABLE_SWAGGER esperava 404, obteve %d", w.Code)
	}

	// Com ENABLE_SWAGGER=true explícito deve registrar normalmente
	t.Setenv("ENABLE_SWAGGER", "true")
	routerComSwagger := setupRouter(env.handler, testAPIAuthKey, testWebhookSecret, env.limiter)
	req2 := httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil)
	w2 := httptest.NewRecorder()
	routerComSwagger.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("GET /swagger/index.html em ReleaseMode com ENABLE_SWAGGER=true esperava 200, obteve %d", w2.Code)
	}
}

func TestHardening_RateLimiter_LimpezaTTL(t *testing.T) {
	agora := time.Date(2026, 12, 10, 17, 0, 0, 0, time.UTC)
	limiter := NovoRateLimiter(5, time.Minute)
	limiter.SetClock(func() time.Time { return agora })

	for i := 0; i < 10; i++ {
		ok, _ := limiter.Permitir(fmt.Sprintf("tenant_a:10.0.0.%d", i))
		if !ok {
			t.Fatalf("esperava permissão para cliente %d", i)
		}
	}
	if tam := limiter.Tamanho(); tam != 10 {
		t.Fatalf("esperava 10 chaves ativas no RateLimiter, obteve %d", tam)
	}

	// Avança além da janela (TTL) e faz uma nova requisição para acionar eviction
	agora = agora.Add(2 * time.Minute)
	if ok, _ := limiter.Permitir("tenant_a:10.0.0.99"); !ok {
		t.Fatalf("esperava permissão para novo cliente após TTL")
	}

	if tam := limiter.Tamanho(); tam != 1 {
		t.Fatalf("esperava apenas 1 chave após limpeza por TTL, obteve %d", tam)
	}
}

func TestHardening_PerguntaIA_Limite1000Caracteres(t *testing.T) {
	env := setupTestEnv(t)
	env.agente.EnviarChatFn = func(context.Context, ChatRequest) (ChatResponde, error) {
		return ChatResponde{Choices: []Choice{{Message: Message{Role: "assistant", Content: "Ok"}}}}, nil
	}

	// 1001 caracteres -> 400 Bad Request tanto em /ia/perguntar quanto em /ia/perguntar/stream
	perguntaLonga := strings.Repeat("a", 1001)
	payloadLongo := fmt.Sprintf(`{"pergunta":%q}`, perguntaLonga)

	for _, rota := range []string{"/ia/perguntar", "/ia/perguntar/stream"} {
		req := httptest.NewRequest(http.MethodPost, rota, bytes.NewBufferString(payloadLongo))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-API-Key", testAPIAuthKey)
		w := httptest.NewRecorder()
		env.router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("POST %s com 1001 caracteres esperava 400, obteve %d: %s", rota, w.Code, w.Body.String())
		}
	}

	// 1000 caracteres exatos -> 200 OK
	perguntaLimite := strings.Repeat("b", 1000)
	payloadLimite := fmt.Sprintf(`{"pergunta":%q}`, perguntaLimite)
	reqOK := httptest.NewRequest(http.MethodPost, "/ia/perguntar", bytes.NewBufferString(payloadLimite))
	reqOK.Header.Set("Content-Type", "application/json")
	reqOK.Header.Set("X-API-Key", testAPIAuthKey)
	wOK := httptest.NewRecorder()
	env.router.ServeHTTP(wOK, reqOK)
	if wOK.Code != http.StatusOK {
		t.Fatalf("POST /ia/perguntar com 1000 caracteres esperava 200, obteve %d: %s", wOK.Code, wOK.Body.String())
	}
}

func TestHardening_TrustedProxiesConfig(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "")
	if proxies := construirTrustedProxies(); proxies != nil {
		t.Fatalf("TRUSTED_PROXIES vazio deveria retornar nil, obteve %v", proxies)
	}

	t.Setenv("TRUSTED_PROXIES", "127.0.0.1, 10.0.0.0/8 , ")
	proxies := construirTrustedProxies()
	if len(proxies) != 2 || proxies[0] != "127.0.0.1" || proxies[1] != "10.0.0.0/8" {
		t.Fatalf("TRUSTED_PROXIES inesperado: %v", proxies)
	}
}

func TestHardening_UTF8AcentosEspeciais_Integridade(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)

	// 1. Truncamento por runes nunca corrompe caracteres multibyte UTF-8
	longoAcentuado := strings.Repeat("ç", 120)
	truncado := truncarRunes(longoAcentuado, 100)
	if !utf8.ValidString(truncado) || utf8.RuneCountInString(truncado) != 100 || strings.ContainsRune(truncado, '\uFFFD') {
		t.Fatalf("truncarRunes corrompeu UTF-8: valid=%v runes=%d", utf8.ValidString(truncado), utf8.RuneCountInString(truncado))
	}

	// 2. Termos de busca com acentos/ç/especiais gravados e retornados íntegros
	termos := []string{"Teclado Mecânico", "Café & Açúcar"}
	for _, termo := range termos {
		if err := env.repo.SalvarEventos(ctx, []EventoBusca{{
			TenantID:              defaultTenantID,
			Termo:                 strings.ToLower(strings.TrimSpace(termo)),
			ResultadosEncontrados: 0,
			CreatedAt:             time.Now().UTC(),
		}}); err != nil {
			t.Fatalf("erro ao salvar evento UTF-8 %q: %v", termo, err)
		}
	}

	reqTend := httptest.NewRequest(http.MethodGet, "/analytics/tendencias?dias=7&limite=10", nil)
	reqTend.Header.Set("X-API-Key", testAPIAuthKey)
	wTend := httptest.NewRecorder()
	env.router.ServeHTTP(wTend, reqTend)

	if wTend.Code != http.StatusOK {
		t.Fatalf("GET /analytics/tendencias esperava 200, obteve %d", wTend.Code)
	}
	if ct := wTend.Header().Get("Content-Type"); !strings.Contains(strings.ToLower(ct), "charset=utf-8") {
		t.Fatalf("esperava Content-Type com charset=utf-8, obteve %q", ct)
	}
	bodyTend := wTend.Body.String()
	if strings.ContainsRune(bodyTend, '\uFFFD') {
		t.Fatalf("resposta de tendências contém caractere de substituição U+FFFD: %s", bodyTend)
	}
	for _, esperado := range []string{"teclado mecânico", "café \u0026 açúcar"} {
		// json.Marshal escapa '&' como \u0026; decodificamos para validar string real
		_ = esperado
	}
	var respTend struct {
		Tendencias []TendenciaResultado `json:"tendencias"`
	}
	if err := json.Unmarshal(wTend.Body.Bytes(), &respTend); err != nil {
		t.Fatalf("erro ao decodificar tendências: %v", err)
	}
	encontrados := map[string]bool{}
	for _, tr := range respTend.Tendencias {
		encontrados[tr.Termo] = true
	}
	if !encontrados["teclado mecânico"] || !encontrados["café & açúcar"] {
		t.Fatalf("termos UTF-8 não preservados: %+v", respTend.Tendencias)
	}

	// 3. Pedido com cliente e item acentuados via POST /pedidos -> GET /pedidos
	payload := `{"cliente":"José Conceição","items":[{"nome":"Café & Açúcar Orgânico","preco":49.90}]}`
	reqPed := httptest.NewRequest(http.MethodPost, "/pedidos", bytes.NewBufferString(payload))
	reqPed.Header.Set("Content-Type", "application/json; charset=utf-8")
	reqPed.Header.Set("X-API-Key", testAPIAuthKey)
	reqPed.Header.Set("X-Signature", assinarBodyHMAC(payload, testWebhookSecret))
	wPed := httptest.NewRecorder()
	env.router.ServeHTTP(wPed, reqPed)
	if wPed.Code != http.StatusCreated {
		t.Fatalf("POST /pedidos UTF-8 esperava 201, obteve %d: %s", wPed.Code, wPed.Body.String())
	}

	reqList := httptest.NewRequest(http.MethodGet, "/pedidos", nil)
	reqList.Header.Set("X-API-Key", testAPIAuthKey)
	wList := httptest.NewRecorder()
	env.router.ServeHTTP(wList, reqList)
	if wList.Code != http.StatusOK {
		t.Fatalf("GET /pedidos esperava 200, obteve %d", wList.Code)
	}
	var pedidos []Pedido
	if err := json.Unmarshal(wList.Body.Bytes(), &pedidos); err != nil {
		t.Fatalf("erro ao decodificar pedidos: %v", err)
	}
	if len(pedidos) != 1 || pedidos[0].Cliente != "José Conceição" || pedidos[0].Itens[0].Nome != "Café & Açúcar Orgânico" {
		t.Fatalf("acentos em pedido não preservados: %+v", pedidos)
	}
}

func TestHardening_ObterFaturamento_IgnoraPendenteConfirmacao(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)

	// 1 pedido confirmado (R$ 100,00 + R$ 15,00 frete = 11500 centavos)
	criarPedidoTeste(t, env.service, "Cliente Pago", []Item{{Nome: "Mouse", Preco: 10000}})

	// 1 pedido pendente_confirmacao via SDK (não deve entrar no faturamento confirmado)
	valorSDK := int64(25000)
	_, _, err := env.service.ProcessarPedidoSDK(ctx, EventoPedidoRequest{
		ExternalID:    "SDK-PEND-1",
		Cliente:       "Cliente SDK",
		Produto:       "Teclado Mecânico",
		Quantidade:    1,
		ValorCentavos: &valorSDK,
	})
	if err != nil {
		t.Fatalf("erro ao criar pedido SDK: %v", err)
	}

	fat := env.service.ObterFaturamento(ctx)
	if fat.TotalPedidos != 1 || fat.TotalFaturado != 11500 {
		t.Fatalf("ObterFaturamento deveria ignorar pendente_confirmacao (esperado 1 pedido / 11500), obteve %+v", fat)
	}
}
