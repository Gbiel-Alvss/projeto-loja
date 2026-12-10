package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

const (
	testAPIAuthKey    = "test-api-key-123"
	testWebhookSecret = "test-webhook-secret-123"
)

func assinarBodyHMAC(body string, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

type testEnv struct {
	db      *gorm.DB
	repo    *PedidoRepository
	service *LojaService
	agente  *AgenteIA
	handler *LojaHandler
	limiter *RateLimiter
	router  *gin.Engine
}

func setupTestEnv(t *testing.T) *testEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)

	testDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("erro ao abrir banco em memória: %v", err)
	}
	if sqlDB, err := testDB.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}

	if err := testDB.AutoMigrate(&Tenant{}, &Pedido{}, &Item{}, &MensagemSessao{}, &ChunkPolitica{}, &OutboxEvent{}, &EventoBusca{}); err != nil {
		t.Fatalf("erro ao migrar schema: %v", err)
	}

	t.Cleanup(func() {
		sqlDB, err := testDB.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})

	repo := NovoPedidoRepository(testDB)
	service := NovoLojaService(repo)
	agente := NovoAgenteIA(service)
	handler := NovoLojaHandler(service, agente)
	limiter := NovoRateLimiter(rateLimitIAPadrao, time.Minute)
	router := setupRouter(handler, testAPIAuthKey, testWebhookSecret, limiter)

	return &testEnv{
		db:      testDB,
		repo:    repo,
		service: service,
		agente:  agente,
		handler: handler,
		limiter: limiter,
		router:  router,
	}
}

func criarPedidoTeste(t *testing.T, svc *LojaService, cliente string, itens []Item) ReciboResposta {
	t.Helper()
	recibo, err := svc.ProcessarPedido(contextoComTenantID(context.Background(), defaultTenantID), Pedido{
		Cliente: cliente,
		Itens:   itens,
	})
	if err != nil {
		t.Fatalf("erro ao criar pedido de teste: %v", err)
	}
	return recibo
}

func TestProcessarPedidoDefineStatusConfirmado(t *testing.T) {
	env := setupTestEnv(t)

	recibo := criarPedidoTeste(t, env.service, "Ana", []Item{{Nome: "Mouse", Preco: 100}})
	if recibo.ID <= 0 {
		t.Fatalf("esperava pedido_id > 0, obteve %d", recibo.ID)
	}
	if recibo.Status != "CONFIRMADO" {
		t.Fatalf("esperava status CONFIRMADO no recibo, obteve %q", recibo.Status)
	}

	salvo, err := env.service.BuscarPedidoPorID(contextoComTenantID(context.Background(), defaultTenantID), recibo.ID)
	if err != nil {
		t.Fatalf("esperava encontrar pedido %d no banco: %v", recibo.ID, err)
	}
	if salvo.Status != "CONFIRMADO" {
		t.Fatalf("esperava status CONFIRMADO persistido no banco, obteve %q", salvo.Status)
	}
}

func TestAtualizarStatusPedidoHandler_Sucesso(t *testing.T) {
	env := setupTestEnv(t)
	recibo := criarPedidoTeste(t, env.service, "Lucas", []Item{{Nome: "Teclado", Preco: 200}})

	body := bytes.NewBufferString(`{"status":"enviado"}`)
	req := httptest.NewRequest(http.MethodPatch, "/pedidos/"+strconv.FormatInt(recibo.ID, 10), body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testAPIAuthKey)
	w := httptest.NewRecorder()

	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("esperava status 200, obteve %d: %s", w.Code, w.Body.String())
	}

	var atualizado Pedido
	if err := json.Unmarshal(w.Body.Bytes(), &atualizado); err != nil {
		t.Fatalf("erro ao decodificar resposta: %v", err)
	}
	if atualizado.Status != "ENVIADO" {
		t.Fatalf("esperava status ENVIADO, obteve %q", atualizado.Status)
	}

	persistido, err := env.service.BuscarPedidoPorID(contextoComTenantID(context.Background(), defaultTenantID), recibo.ID)
	if err != nil || persistido.Status != "ENVIADO" {
		t.Fatalf("esperava status ENVIADO persistido, err=%v status=%q", err, persistido.Status)
	}
}

func TestAtualizarStatusPedidoHandler_StatusInvalido(t *testing.T) {
	env := setupTestEnv(t)
	recibo := criarPedidoTeste(t, env.service, "Maria", []Item{{Nome: "Monitor", Preco: 800}})

	body := bytes.NewBufferString(`{"status":"VOANDO"}`)
	req := httptest.NewRequest(http.MethodPatch, "/pedidos/"+strconv.FormatInt(recibo.ID, 10), body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testAPIAuthKey)
	w := httptest.NewRecorder()

	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("esperava status 400, obteve %d: %s", w.Code, w.Body.String())
	}
}

func TestAtualizarStatusPedidoHandler_PayloadInvalido(t *testing.T) {
	env := setupTestEnv(t)
	recibo := criarPedidoTeste(t, env.service, "Maria", []Item{{Nome: "Monitor", Preco: 800}})

	req := httptest.NewRequest(http.MethodPatch, "/pedidos/"+strconv.FormatInt(recibo.ID, 10), bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testAPIAuthKey)
	w := httptest.NewRecorder()

	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("esperava status 400, obteve %d: %s", w.Code, w.Body.String())
	}
}

func TestAtualizarStatusPedidoHandler_IDInvalido(t *testing.T) {
	env := setupTestEnv(t)

	for _, id := range []string{"abc", "0", "-5"} {
		req := httptest.NewRequest(http.MethodPatch, "/pedidos/"+id, bytes.NewBufferString(`{"status":"ENVIADO"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-API-Key", testAPIAuthKey)
		w := httptest.NewRecorder()

		env.router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("para id=%s esperava status 400, obteve %d: %s", id, w.Code, w.Body.String())
		}
	}
}

func TestAtualizarStatusPedidoHandler_NaoEncontrado(t *testing.T) {
	env := setupTestEnv(t)

	req := httptest.NewRequest(http.MethodPatch, "/pedidos/999", bytes.NewBufferString(`{"status":"ENVIADO"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testAPIAuthKey)
	w := httptest.NewRecorder()

	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("esperava status 404, obteve %d: %s", w.Code, w.Body.String())
	}
}

func TestRemoverPedidoHandler_Sucesso(t *testing.T) {
	env := setupTestEnv(t)
	recibo := criarPedidoTeste(t, env.service, "Carlos", []Item{{Nome: "Cabo", Preco: 50}, {Nome: "Adaptador", Preco: 30}})

	req := httptest.NewRequest(http.MethodDelete, "/pedidos/"+strconv.FormatInt(recibo.ID, 10), nil)
	req.Header.Set("X-API-Key", testAPIAuthKey)
	w := httptest.NewRecorder()

	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("esperava status 200, obteve %d: %s", w.Code, w.Body.String())
	}

	if _, err := env.service.BuscarPedidoPorID(contextoComTenantID(context.Background(), defaultTenantID), recibo.ID); err == nil {
		t.Fatalf("esperava que pedido %d tivesse sido removido", recibo.ID)
	}

	var itensRestantes int64
	env.db.Model(&Item{}).Where("pedido_id = ?", recibo.ID).Count(&itensRestantes)
	if itensRestantes != 0 {
		t.Fatalf("esperava 0 itens órfãos para pedido %d, encontrou %d", recibo.ID, itensRestantes)
	}
}

func TestRemoverPedidoHandler_IDInvalido(t *testing.T) {
	env := setupTestEnv(t)

	for _, id := range []string{"abc", "0", "-1"} {
		req := httptest.NewRequest(http.MethodDelete, "/pedidos/"+id, nil)
		req.Header.Set("X-API-Key", testAPIAuthKey)
		w := httptest.NewRecorder()

		env.router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("para id=%s esperava status 400, obteve %d: %s", id, w.Code, w.Body.String())
		}
	}
}

func TestRemoverPedidoHandler_NaoEncontrado(t *testing.T) {
	env := setupTestEnv(t)

	req := httptest.NewRequest(http.MethodDelete, "/pedidos/999", nil)
	req.Header.Set("X-API-Key", testAPIAuthKey)
	w := httptest.NewRecorder()

	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("esperava status 404, obteve %d: %s", w.Code, w.Body.String())
	}
}

func TestObterFaturamento_IgnoraPedidosCancelados(t *testing.T) {
	env := setupTestEnv(t)
	p1 := criarPedidoTeste(t, env.service, "João", []Item{{Nome: "Livro", Preco: 10000}})
	p2 := criarPedidoTeste(t, env.service, "Paula", []Item{{Nome: "Caneta", Preco: 2000}})

	req := httptest.NewRequest(http.MethodPatch, "/pedidos/"+strconv.FormatInt(p2.ID, 10), bytes.NewBufferString(`{"status":"CANCELADO"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", testAPIAuthKey)
	w := httptest.NewRecorder()
	env.router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("falha ao cancelar pedido %d: %d %s", p2.ID, w.Code, w.Body.String())
	}

	fat := env.service.ObterFaturamento(contextoComTenantID(context.Background(), defaultTenantID))
	if fat.TotalPedidos != 1 {
		t.Fatalf("esperava 1 pedido ativo no faturamento (p1=%d), obteve %d", p1.ID, fat.TotalPedidos)
	}
	if fat.TotalFaturado != 11500 {
		t.Fatalf("esperava faturamento 11500 centavos, obteve %d", fat.TotalFaturado)
	}
}
