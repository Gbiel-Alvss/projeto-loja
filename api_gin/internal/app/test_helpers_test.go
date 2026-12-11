package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"api_gin/internal/analytics"
	"api_gin/internal/auth"
	"api_gin/internal/ia"
	"api_gin/internal/leads"
	"api_gin/internal/marketplaces"
	"api_gin/internal/outbox"
	"api_gin/internal/pedidos"
	"api_gin/internal/platform/config"
	"api_gin/internal/platform/crypto"
	"api_gin/internal/platform/database"
	"api_gin/internal/platform/httpx"
	"api_gin/internal/platform/metrics"
	"api_gin/internal/platform/tenant"
	"api_gin/migrations"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

const (
	testAPIAuthKey           = "test-api-key-123"
	testWebhookSecret        = "test-webhook-secret-123"
	defaultTenantID          = tenant.DefaultTenantID
	defaultTenantPublicKey   = config.DefaultTenantPublicKey
	defaultCORSOrigin        = config.DefaultCORSOrigin
	rateLimitIAPadrao        = config.RateLimitIAPadrao
	rateLimitEventosPadrao   = config.RateLimitEventosPadrao
	limiarSimilaridadePadrao = ia.LimiarSimilaridadePadrao
	topKPoliticasPadrao      = ia.TopKPoliticasPadrao
	maxTurnosAgente          = ia.MaxTurnosAgente
	provedorMercadoLivre     = marketplaces.ProvedorMercadoLivre
	provedorShopee           = marketplaces.ProvedorShopee
	statusPedidoSDK          = pedidos.StatusPedidoSDK
	maxWebhookBodyBytes      = pedidos.MaxWebhookBodyBytes
	maxCSVUploadBytes        = pedidos.MaxCSVUploadBytes
	outboxMaxTentativas      = 5
)

var migrationsFS = migrations.FS

type (
	AuthIdentity               = tenant.AuthIdentity
	RateLimiter                = httpx.RateLimiter
	Tenant                     = auth.Tenant
	Usuario                    = auth.Usuario
	UsuarioPublico             = auth.UsuarioPublico
	LoginRequest               = auth.LoginRequest
	LoginResponse              = auth.LoginResponse
	AlterarSenhaRequest        = auth.AlterarSenhaRequest
	CriarUsuarioRequest        = auth.CriarUsuarioRequest
	AtualizarUsuarioRequest    = auth.AtualizarUsuarioRequest
	IntegracoesChavesResponse  = auth.IntegracoesChavesResponse
	Item                       = pedidos.Item
	Pedido                     = pedidos.Pedido
	FiltroPedidos              = pedidos.FiltroPedidos
	ReciboResposta             = pedidos.ReciboResposta
	FaturamentoResponse        = pedidos.FaturamentoResponse
	EventoPedidoRequest        = pedidos.EventoPedidoRequest
	ImportarCSVResponse        = pedidos.ImportarCSVResponse
	linhaPedidoCSV             = pedidos.LinhaPedidoCSV
	PedidoWebhookInput         = pedidos.PedidoWebhookInput
	PlataformaItemPayload      = pedidos.PlataformaItemPayload
	PlataformaPedidoPayload    = pedidos.PlataformaPedidoPayload
	EventoBusca                = analytics.EventoBusca
	EventoBuscaRequest         = analytics.EventoBuscaRequest
	TendenciaResultado         = analytics.TendenciaResultado
	RelatorioExecutivoResponse = analytics.RelatorioExecutivoResponse
	BuscaWorker                = analytics.BuscaWorker
	EventoBuscaRepository      = analytics.EventoBuscaRepository
	OutboxEvent                = outbox.OutboxEvent
	OutboxWorker               = outbox.Worker
	MarketplaceConexao         = marketplaces.MarketplaceConexao
	MarketplacePergunta        = marketplaces.MarketplacePergunta
	MarketplaceStatusItem      = marketplaces.MarketplaceStatusItem
	MLClient                   = marketplaces.MLClient
	ShopeeClient               = marketplaces.ShopeeClient
	Message                    = ia.Message
	ChatRequest                = ia.ChatRequest
	Choice                     = ia.Choice
	ChatResponde               = ia.ChatResponde
	ToolCall                   = ia.ToolCall
	FunctionCall               = ia.FunctionCall
	MensagemSessao             = ia.MensagemSessao
	ChunkPolitica              = ia.ChunkPolitica
	IndicePoliticas            = ia.IndicePoliticas
	RespostaPoliticas          = ia.RespostaPoliticas
	SemanticCache              = ia.SemanticCache
	AgenteIA                   = ia.AgenteIA
	Config                     = config.Config
)

var (
	ErrTenantObrigatorio          = tenant.ErrTenantObrigatorio
	ErrPedidoNaoEncontrado        = pedidos.ErrPedidoNaoEncontrado
	ErrStatusInvalido             = pedidos.ErrStatusInvalido
	appMetrics                    = metrics.Default
	contextoComTenantID           = tenant.ContextoComTenantID
	tenantIDDoContexto            = tenant.TenantIDDoContexto
	exigirTenantID                = tenant.ExigirTenantID
	NovoRateLimiter               = httpx.NovoRateLimiter
	NovoBuscaWorker               = analytics.NovoBuscaWorker
	NovoSemanticCache             = ia.NovoSemanticCache
	SimilaridadeCosseno           = ia.SimilaridadeCosseno
	CalcularScoreLexico           = ia.CalcularScoreLexico
	sanearHistoricoSessao         = ia.SanearHistoricoSessao
	EncryptToken                  = crypto.EncryptToken
	DecryptToken                  = crypto.DecryptToken
	DecodificarChaveAES           = crypto.DecodificarChaveAES
	GerarOAuthState               = marketplaces.GerarOAuthState
	ValidarOAuthState             = marketplaces.ValidarOAuthState
	GerarJWTUsuario               = auth.GerarJWTUsuario
	ValidarJWTUsuario             = auth.ValidarJWTUsuario
	AplicarMigracoes              = database.AplicarMigracoes
	ReverterUltimaMigracao        = database.ReverterUltimaMigracao
	construirServidorMCP          = ia.ConstruirServidorMCP
	extrairTenantDoRequestMCP     = ia.ExtrairTenantDoRequestMCP
	encerrarRecursos              = EncerrarRecursos
	construirMapaIdentidades      = config.ConstruirMapaIdentidades
	construirMapaTenantPublicKeys = config.ConstruirMapaTenantPublicKeys
	construirMapaWebhookSecrets   = config.ConstruirMapaWebhookSecrets
	construirCORSAllowedOrigins   = config.ConstruirCORSAllowedOrigins
	construirTrustedProxies       = config.ConstruirTrustedProxies
	executarPostJSONComRetry      = ia.ExecutarPostJSONComRetry
	executarChatStreamComCliente  = ia.ExecutarChatStreamComCliente
	ferramentasLoja               = ia.FerramentasLoja
	truncarRunes                  = analytics.TruncarRunes
	parseValorParaCentavos        = pedidos.ParseValorParaCentavos
)

func NovoOutboxWorker(repo *testRepoFacade) *outbox.Worker {
	return outbox.NovoWorker(repo.app.OutboxRepo, repo.app.Metrics)
}

func assinarBodyHMAC(body string, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

// testRepoFacade delega chamadas de teste para os repositórios modulares reais.
type testRepoFacade struct {
	app *Application
}

func (r *testRepoFacade) SalvarPedido(ctx context.Context, p *Pedido) error {
	return r.app.PedidosRepo.SalvarPedido(ctx, p)
}
func (r *testRepoFacade) ListarPedidos(ctx context.Context) []Pedido {
	return r.app.PedidosRepo.ListarPedidos(ctx)
}
func (r *testRepoFacade) BuscarPedidoPorID(ctx context.Context, id int64) (Pedido, bool) {
	return r.app.PedidosRepo.BuscarPedidoPorID(ctx, id)
}
func (r *testRepoFacade) BuscarPedidoPorExternalID(ctx context.Context, extID string) (Pedido, bool) {
	return r.app.PedidosRepo.BuscarPedidoPorExternalID(ctx, extID)
}
func (r *testRepoFacade) ListarPedidosPaginados(ctx context.Context, filtro FiltroPedidos) ([]Pedido, int64, error) {
	return r.app.PedidosRepo.ListarPedidosPaginados(ctx, filtro)
}
func (r *testRepoFacade) AtualizarStatusPedido(ctx context.Context, id int64, status string) (Pedido, error) {
	return r.app.PedidosRepo.AtualizarStatusPedido(ctx, id, status)
}
func (r *testRepoFacade) RemoverPedido(ctx context.Context, id int64) error {
	return r.app.PedidosRepo.RemoverPedido(ctx, id)
}
func (r *testRepoFacade) SalvarEventos(ctx context.Context, eventos []EventoBusca) error {
	return r.app.AnalyticsRepo.SalvarEventos(ctx, eventos)
}
func (r *testRepoFacade) BuscarTendencias(ctx context.Context, dias, limite int, semResultado bool) ([]TendenciaResultado, error) {
	return r.app.AnalyticsRepo.BuscarTendencias(ctx, dias, limite, semResultado)
}
func (r *testRepoFacade) SalvarChunksPoliticas(ctx context.Context, chunks []ChunkPolitica) error {
	return r.app.IAPort.SalvarChunksPoliticas(ctx, chunks)
}
func (r *testRepoFacade) CarregarIndicePoliticas(ctx context.Context, caminho string) ([]ChunkPolitica, error) {
	return r.app.IAPort.CarregarIndicePoliticas(ctx, caminho)
}
func (r *testRepoFacade) BuscarScoresFullTextPoliticas(ctx context.Context, pergunta string) map[string]float64 {
	return r.app.IAPort.BuscarScoresFullTextPoliticas(ctx, pergunta)
}
func (r *testRepoFacade) ListarMensagensSessao(ctx context.Context, sessionID string, limite int) ([]MensagemSessao, error) {
	return r.app.IAPort.ListarMensagensSessao(ctx, sessionID, limite)
}
func (r *testRepoFacade) SalvarTurnoSessao(ctx context.Context, sessionID, pergunta, resposta string) error {
	return r.app.IAPort.SalvarTurnoSessao(ctx, sessionID, pergunta, resposta)
}
func (r *testRepoFacade) ListarOutboxPendentes(ctx context.Context, limite, maxTentativas int) ([]OutboxEvent, error) {
	return r.app.OutboxRepo.ListarPendentes(ctx, limite, maxTentativas)
}
func (r *testRepoFacade) ContarOutboxPorStatus(ctx context.Context) (int64, int64, error) {
	return r.app.OutboxRepo.ContarPorStatus(ctx)
}
func (r *testRepoFacade) SalvarMarketplaceConexao(ctx context.Context, c MarketplaceConexao) (MarketplaceConexao, error) {
	return r.app.MarketplacesRepo.SalvarConexao(ctx, c)
}
func (r *testRepoFacade) ListarMarketplaceConexoes(ctx context.Context) ([]MarketplaceConexao, error) {
	return r.app.MarketplacesRepo.ListarConexoes(ctx)
}
func (r *testRepoFacade) BuscarMarketplaceConexao(ctx context.Context, provedor string) (MarketplaceConexao, error) {
	return r.app.MarketplacesRepo.BuscarConexao(ctx, provedor)
}
func (r *testRepoFacade) SalvarMarketplacePerguntaIdempotente(ctx context.Context, p MarketplacePergunta) (MarketplacePergunta, bool, error) {
	return r.app.MarketplacesRepo.SalvarPerguntaIdempotente(ctx, p)
}
func (r *testRepoFacade) ListarMarketplacePerguntas(ctx context.Context, status string) ([]MarketplacePergunta, error) {
	return r.app.MarketplacesRepo.ListarPerguntas(ctx, status)
}
func (r *testRepoFacade) CriarUsuario(ctx context.Context, u Usuario) (Usuario, error) {
	return r.app.AuthRepo.CriarUsuario(ctx, u)
}
func (r *testRepoFacade) BuscarUsuarioPorEmail(ctx context.Context, email string) (Usuario, error) {
	return r.app.AuthRepo.BuscarUsuarioPorEmail(ctx, email)
}
func (r *testRepoFacade) GarantirAdminInicial(ctx context.Context, email, senha string) error {
	return r.app.AuthRepo.GarantirAdminInicial(ctx, email, senha)
}
func (r *testRepoFacade) ListarUsuarios(ctx context.Context) ([]Usuario, error) {
	return r.app.AuthRepo.ListarUsuarios(ctx)
}
func (r *testRepoFacade) AtualizarUsuario(ctx context.Context, u Usuario) error {
	return r.app.AuthRepo.AtualizarUsuario(ctx, u)
}

// testServiceFacade delega chamadas de teste para os services modulares reais.
type testServiceFacade struct {
	app *Application
}

func (s *testServiceFacade) ProcessarPedido(ctx context.Context, p Pedido) (ReciboResposta, error) {
	return s.app.PedidosService.ProcessarPedido(ctx, p)
}
func (s *testServiceFacade) ProcessarPedidoWebhook(ctx context.Context, input PedidoWebhookInput) (Pedido, string, error) {
	return s.app.PedidosService.ProcessarPedidoWebhook(ctx, input)
}
func (s *testServiceFacade) ProcessarPedidoSDK(ctx context.Context, req EventoPedidoRequest) (Pedido, bool, error) {
	return s.app.PedidosService.ProcessarPedidoSDK(ctx, req)
}
func (s *testServiceFacade) ImportarPedidosCSV(ctx context.Context, canal string, linhas []linhaPedidoCSV) (int, int, error) {
	return s.app.PedidosService.ImportarPedidosCSV(ctx, canal, linhas)
}
func (s *testServiceFacade) AtualizarStatusPedido(ctx context.Context, id int64, status string) (Pedido, error) {
	return s.app.PedidosService.AtualizarStatusPedido(ctx, id, status)
}
func (s *testServiceFacade) RemoverPedido(ctx context.Context, id int64) error {
	return s.app.PedidosService.RemoverPedido(ctx, id)
}
func (s *testServiceFacade) ListarPedidos(ctx context.Context) []Pedido {
	return s.app.PedidosService.ListarPedidos(ctx)
}
func (s *testServiceFacade) ListarPedidosPaginados(ctx context.Context, filtro FiltroPedidos) ([]Pedido, int64, FiltroPedidos, error) {
	return s.app.PedidosService.ListarPedidosPaginados(ctx, filtro)
}
func (s *testServiceFacade) BuscarPedidoPorID(ctx context.Context, id int64) (Pedido, error) {
	return s.app.PedidosService.BuscarPedidoPorID(ctx, id)
}
func (s *testServiceFacade) ObterFaturamento(ctx context.Context) FaturamentoResponse {
	return s.app.PedidosService.ObterFaturamento(ctx)
}
func (s *testServiceFacade) BuscaWorker() *BuscaWorker {
	return s.app.AnalyticsService.BuscaWorker()
}
func (s *testServiceFacade) RegistrarBusca(ev EventoBusca) bool {
	return s.app.AnalyticsService.RegistrarBusca(ev)
}
func (s *testServiceFacade) BuscarTendencias(ctx context.Context, dias, limite int, semResultado bool) ([]TendenciaResultado, error) {
	return s.app.AnalyticsService.BuscarTendencias(ctx, dias, limite, semResultado)
}
func (s *testServiceFacade) GerarRelatorioExecutivo(ctx context.Context, dias int) (RelatorioExecutivoResponse, error) {
	return s.app.AnalyticsService.GerarRelatorioExecutivo(ctx, dias)
}
func (s *testServiceFacade) CarregarIndicePoliticas(ctx context.Context, caminho string) ([]ChunkPolitica, error) {
	return s.app.IAPort.CarregarIndicePoliticas(ctx, caminho)
}
func (s *testServiceFacade) ConsultarPoliticas(ctx context.Context, pergunta string, chunks []ChunkPolitica, gerarEmbedding func(context.Context, string) ([]float64, error), limiar float64, topK int) (RespostaPoliticas, error) {
	return ia.ConsultarPoliticas(ctx, pergunta, chunks, gerarEmbedding, limiar, topK)
}
func (s *testServiceFacade) ConsultarPoliticasHibrido(ctx context.Context, pergunta string, chunks []ChunkPolitica, scoresFTS map[string]float64, gerarEmbedding func(context.Context, string) ([]float64, error), limiar float64, topK int) (RespostaPoliticas, error) {
	return ia.ConsultarPoliticasHibrido(ctx, pergunta, chunks, scoresFTS, gerarEmbedding, limiar, topK)
}
func (s *testServiceFacade) CarregarHistoricoSessao(ctx context.Context, sessionID string) ([]Message, error) {
	regs, err := s.app.IAPort.ListarMensagensSessao(ctx, sessionID, ia.MaxHistoricoSessao)
	if err != nil {
		return nil, err
	}
	return ia.SanearHistoricoSessao(regs), nil
}
func (s *testServiceFacade) SalvarHistoricoSessao(ctx context.Context, sessionID, pergunta, resposta string) error {
	return s.app.IAPort.SalvarTurnoSessao(ctx, sessionID, pergunta, resposta)
}

type testEnv struct {
	db      *gorm.DB
	app     *Application
	repo    *testRepoFacade
	service *testServiceFacade
	agente  *AgenteIA
	handler *Application
	limiter *RateLimiter
	router  *gin.Engine
}

func setupRouter(a *Application, apiAuthKey, webhookSecret string, iaLimiter *RateLimiter) *gin.Engine {
	identities := map[string]AuthIdentity{}
	if apiAuthKey != "" {
		identities[apiAuthKey] = AuthIdentity{TenantID: defaultTenantID, Role: "admin"}
	}
	publicKeys := map[string]string{defaultTenantPublicKey: defaultTenantID}
	eventosLimiter := NovoRateLimiter(rateLimitEventosPadrao, time.Minute)
	return setupRouterComIdentidades(a, identities, publicKeys, webhookSecret, iaLimiter, eventosLimiter)
}

func setupRouterComRBAC(a *Application, keyRoles map[string]string, webhookSecret string, iaLimiter, eventosLimiter *RateLimiter) *gin.Engine {
	identities := make(map[string]AuthIdentity, len(keyRoles))
	for k, role := range keyRoles {
		identities[k] = AuthIdentity{TenantID: defaultTenantID, Role: role}
	}
	publicKeys := map[string]string{defaultTenantPublicKey: defaultTenantID}
	return setupRouterComIdentidades(a, identities, publicKeys, webhookSecret, iaLimiter, eventosLimiter)
}

func setupRouterComIdentidades(
	a *Application,
	identities map[string]AuthIdentity,
	tenantPublicKeys map[string]string,
	webhookSecret string,
	iaLimiter, eventosLimiter *RateLimiter,
	corsOrigins ...string,
) *gin.Engine {
	webhookSecrets := map[string]string{}
	if webhookSecret != "" {
		webhookSecrets[defaultTenantID] = webhookSecret
	}
	return setupRouterCompleto(a, identities, tenantPublicKeys, webhookSecret, webhookSecrets, iaLimiter, eventosLimiter, corsOrigins...)
}

func setupRouterCompleto(
	a *Application,
	identities map[string]AuthIdentity,
	tenantPublicKeys map[string]string,
	webhookSecret string,
	webhookSecrets map[string]string,
	iaLimiter, eventosLimiter *RateLimiter,
	corsOrigins ...string,
) *gin.Engine {
	return a.SetupRouter(RouterOptions{
		Identities:       identities,
		TenantPublicKeys: tenantPublicKeys,
		WebhookSecret:    webhookSecret,
		WebhookSecrets:   webhookSecrets,
		IALimiter:        iaLimiter,
		EventosLimiter:   eventosLimiter,
		CORSOrigins:      corsOrigins,
	})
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

	if err := testDB.AutoMigrate(
		&Tenant{},
		&Pedido{},
		&Item{},
		&MensagemSessao{},
		&ChunkPolitica{},
		&OutboxEvent{},
		&EventoBusca{},
		&MarketplaceConexao{},
		&MarketplacePergunta{},
		&Usuario{},
		&RegrasLojaModel{},
		&RespostaAprendidaModel{},
		&leads.Lead{},
	); err != nil {
		t.Fatalf("erro ao migrar schema: %v", err)
	}

	t.Cleanup(func() {
		sqlDB, err := testDB.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})

	application := New(testDB, metrics.Default)
	limiter := NovoRateLimiter(rateLimitIAPadrao, time.Minute)
	router := setupRouter(application, testAPIAuthKey, testWebhookSecret, limiter)

	return &testEnv{
		db:      testDB,
		app:     application,
		repo:    &testRepoFacade{app: application},
		service: &testServiceFacade{app: application},
		agente:  application.Agente,
		handler: application,
		limiter: limiter,
		router:  router,
	}
}

func criarPedidoTeste(t *testing.T, svc *testServiceFacade, cliente string, itens []Item) ReciboResposta {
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
