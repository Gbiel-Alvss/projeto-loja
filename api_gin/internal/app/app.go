package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "api_gin/docs"
	"api_gin/internal/analytics"
	"api_gin/internal/auth"
	"api_gin/internal/ia"
	"api_gin/internal/leads"
	"api_gin/internal/marketplaces"
	"api_gin/internal/outbox"
	"api_gin/internal/pedidos"
	"api_gin/internal/platform/config"
	"api_gin/internal/platform/database"
	"api_gin/internal/platform/httpx"
	"api_gin/internal/platform/metrics"
	"api_gin/internal/platform/tenant"
	"api_gin/sdk"

	"github.com/gin-gonic/gin"
	"github.com/mark3labs/mcp-go/server"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"gorm.io/gorm"
)

const shutdownTimeout = 10 * time.Second

type Application struct {
	DB                  *gorm.DB
	Metrics             *metrics.LojaMetrics
	AuthRepo            *auth.Repository
	AuthHandler         *auth.Handler
	PedidosRepo         *pedidos.Repository
	PedidosService      *pedidos.Service
	PedidosHandler      *pedidos.Handler
	AnalyticsRepo       *analytics.Repository
	AnalyticsService    *analytics.Service
	AnalyticsHandler    *analytics.Handler
	OutboxRepo          *outbox.Repository
	OutboxWorker        *outbox.Worker
	MarketplacesRepo    *marketplaces.Repository
	MarketplacesHandler *marketplaces.Handler
	CatalogoRouter      *marketplaces.CatalogoRouter
	RegrasLojaStore     *RegrasLojaStore
	ConhecimentoStore   *ConhecimentoAprendidoStore
	IAPort              *IALojaPort
	Agente              *ia.AgenteIA
	IAHandler           *ia.Handler
	LeadsRepo           *leads.Repository
	LeadsService        *leads.Service
	LeadsHandler        *leads.Handler
}

func New(db *gorm.DB, m *metrics.LojaMetrics) *Application {
	if m == nil {
		m = metrics.Default
	}
	authRepo := auth.NovoRepository(db)
	authHandler := auth.NovoHandler(authRepo)

	pedidosRepo := pedidos.NovoRepository(db)
	pedidosService := pedidos.NovoService(pedidosRepo)
	pedidosHandler := pedidos.NovoHandler(pedidosService, m)

	analyticsRepo := analytics.NovoRepository(db)
	analyticsService := analytics.NovoService(analyticsRepo)
	analyticsHandler := analytics.NovoHandler(analyticsService)

	outboxRepo := outbox.NovoRepository(db)
	outboxWorker := outbox.NovoWorker(outboxRepo, m)

	iaPort := NovoIALojaPort(db, pedidosService, analyticsService)
	agente := ia.NovoAgenteIA(iaPort, m)

	// Conecta invalidação de SemanticCache por tenant quando pedidos mudam.
	pedidosService.SetOnPedidoAlterado(agente.SemanticCache.LimparTenant)
	m.RegistrarBufferBuscaFn(analyticsService.BuscaWorker().BufferLen)

	mpRepo := marketplaces.NovoRepository(db)
	mpAdapter := &MarketplacePedidoAdapter{pedidos: pedidosService}
	sugestorML := &SugestorMLAdapter{agente: agente}
	mpHandler := marketplaces.NovoHandler(mpRepo, mpAdapter, sugestorML, m)

	catalogoRouter := marketplaces.NovoCatalogoRouter(
		marketplaces.NovoBuscadorProdutoML(mpRepo, mpHandler.MLClient),
		marketplaces.NovoBuscadorProdutoShopee(mpRepo, mpHandler.ShopeeClient),
	)
	regrasStore := NovoRegrasLojaStore(db)
	conhecimentoStore := NovoConhecimentoAprendidoStore(db, func(ctx context.Context, texto string) ([]float64, error) {
		if agente.GerarEmbeddingFn != nil {
			return agente.GerarEmbeddingFn(ctx, texto)
		}
		return ia.GerarEmbedding(ctx, texto)
	})
	agente.BuscadorProduto = catalogoRouter
	agente.RegrasLoja = regrasStore
	agente.Conhecimento = conhecimentoStore

	iaHandler := ia.NovoHandler(agente)

	leadsRepo := leads.NovoRepository(db)
	leadsService := leads.NovoService(leadsRepo, os.Getenv("APP_ENCRYPTION_KEY"), os.Getenv("LEADS_WEBHOOK_URL"))
	if secret := strings.TrimSpace(os.Getenv("TURNSTILE_SECRET_KEY")); secret != "" {
		leadsService.SetTurnstileVerifier(leads.NovoCloudflareTurnstileVerifier(secret))
	}
	leadsHandler := leads.NovoHandler(leadsService)

	return &Application{
		DB:                  db,
		Metrics:             m,
		AuthRepo:            authRepo,
		AuthHandler:         authHandler,
		PedidosRepo:         pedidosRepo,
		PedidosService:      pedidosService,
		PedidosHandler:      pedidosHandler,
		AnalyticsRepo:       analyticsRepo,
		AnalyticsService:    analyticsService,
		AnalyticsHandler:    analyticsHandler,
		OutboxRepo:          outboxRepo,
		OutboxWorker:        outboxWorker,
		MarketplacesRepo:    mpRepo,
		MarketplacesHandler: mpHandler,
		CatalogoRouter:      catalogoRouter,
		RegrasLojaStore:     regrasStore,
		ConhecimentoStore:   conhecimentoStore,
		IAPort:              iaPort,
		Agente:              agente,
		IAHandler:           iaHandler,
		LeadsRepo:           leadsRepo,
		LeadsService:        leadsService,
		LeadsHandler:        leadsHandler,
	}
}

type RouterOptions struct {
	Identities       map[string]tenant.AuthIdentity
	TenantPublicKeys map[string]string
	WebhookSecret    string
	WebhookSecrets   map[string]string
	IALimiter          *httpx.RateLimiter
	EventosLimiter     *httpx.RateLimiter
	LeadsLimiter       *httpx.RateLimiter
	LeadsOwnerTenantID string
	CORSOrigins        []string
	TrustedProxies     []string
}

func SwaggerHabilitado() bool {
	if gin.Mode() != gin.ReleaseMode {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(os.Getenv("ENABLE_SWAGGER")), "true")
}

func aplicarTrustedProxies(r *gin.Engine, proxies []string) {
	if err := r.SetTrustedProxies(proxies); err != nil {
		slog.Warn("falha ao configurar TRUSTED_PROXIES; usando nil (sem proxies confiáveis)", "err", err)
		_ = r.SetTrustedProxies(nil)
	}
}

// HealthHandler godoc
// @Summary      Health check da API
// @Description  Verifica se o serviço HTTP está ativo.
// @Tags         sistema
// @Produce      json
// @Success      200  {object}  map[string]string
// @Router       /health [get]
func (a *Application) HealthHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "UP"})
}

// HealthLiveHandler godoc
// @Summary      Liveness probe da API
// @Description  Indica se o processo HTTP está vivo (sem depender de I/O externo).
// @Tags         sistema
// @Produce      json
// @Success      200  {object}  map[string]string
// @Router       /health/live [get]
func (a *Application) HealthLiveHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "LIVE"})
}

// HealthReadyHandler godoc
// @Summary      Readiness probe da API
// @Description  Executa PingContext no banco de dados com timeout de 2s; retorna 200 READY ou 503 UNAVAILABLE.
// @Tags         sistema
// @Produce      json
// @Success      200  {object}  map[string]string
// @Failure      503  {object}  map[string]string
// @Router       /health/ready [get]
func (a *Application) HealthReadyHandler(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	if err := database.PingContext(ctx, a.DB); err != nil {
		slog.Warn("health ready falhou ao pingar banco", httpx.ContextoReq(c, "err", err)...)
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "UNAVAILABLE"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "READY"})
}

// SDKTrackerHandler godoc
// @Summary      Servir SDK JS único da loja (Buscas + Pedidos)
// @Description  Retorna o snippet JavaScript loja-tracker.js embutido via go:embed para captura de buscas e pedidos com X-Tenant-Key.
// @Tags         sdk
// @Produce      application/javascript
// @Success      200  {string}  string
// @Router       /sdk/loja-tracker.js [get]
func (a *Application) SDKTrackerHandler(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=300")
	c.Data(http.StatusOK, "application/javascript; charset=utf-8", sdk.TrackerJS)
}

func (a *Application) SetupRouter(opts RouterOptions) *gin.Engine {
	corsOrigins := opts.CORSOrigins
	if len(corsOrigins) == 0 {
		corsOrigins = []string{config.DefaultCORSOrigin}
	}
	proxies := opts.TrustedProxies
	if proxies == nil {
		proxies = config.ConstruirTrustedProxies()
	}

	r := gin.New()
	aplicarTrustedProxies(r, proxies)
	r.Use(
		gin.Recovery(),
		httpx.SecurityHeadersMiddleware(),
		httpx.CORSMiddleware(corsOrigins),
		httpx.MaxBodyBytesMiddleware(pedidos.MaxWebhookBodyBytes),
		httpx.RequestLoggerMiddleware(a.Metrics),
	)

	r.GET("/health", a.HealthHandler)
	r.GET("/health/live", a.HealthLiveHandler)
	r.GET("/health/ready", a.HealthReadyHandler)
	if SwaggerHabilitado() {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}
	leadsLimiter := opts.LeadsLimiter
	if leadsLimiter == nil {
		leadsLimiter = httpx.NovoRateLimiter(5, 15*time.Minute)
	}
	leadsOwnerTenantID := strings.TrimSpace(opts.LeadsOwnerTenantID)
	if leadsOwnerTenantID == "" {
		leadsOwnerTenantID = strings.TrimSpace(os.Getenv("LEADS_OWNER_TENANT_ID"))
	}

	r.GET("/sdk/loja-tracker.js", a.SDKTrackerHandler)
	r.POST("/public/leads", httpx.MaxBodyBytesMiddleware(leads.MaxLeadBodyBytes), httpx.RateLimitMiddleware(leadsLimiter), a.LeadsHandler.CriarLeadPublicoHandler)
	r.POST("/eventos/busca", auth.TenantKeyMiddleware(opts.TenantPublicKeys), httpx.RateLimitMiddleware(opts.EventosLimiter), a.AnalyticsHandler.RegistrarEventoBuscaHandler)
	r.POST("/eventos/pedido", auth.TenantKeyMiddleware(opts.TenantPublicKeys), httpx.RateLimitMiddleware(opts.EventosLimiter), a.PedidosHandler.RegistrarEventoPedidoHandler)
	r.POST("/webhooks/pedidos/:provedor", pedidos.WebhookHMACMiddleware(opts.WebhookSecrets), httpx.RateLimitMiddleware(opts.EventosLimiter), a.PedidosHandler.WebhookPedidoHandler)
	r.POST("/webhooks/marketplace/mercado_livre", httpx.RateLimitMiddleware(opts.EventosLimiter), a.MarketplacesHandler.WebhookMercadoLivreHandler)
	r.POST("/webhooks/marketplace/shopee", httpx.RateLimitMiddleware(opts.EventosLimiter), a.MarketplacesHandler.WebhookShopeeHandler)
	r.GET("/integracoes/marketplace/:provedor/callback", a.MarketplacesHandler.OAuthCallbackHandler)
	r.POST("/auth/login", httpx.RateLimitMiddleware(opts.EventosLimiter), a.AuthHandler.LoginHandler)

	protegidas := r.Group("/")
	protegidas.Use(auth.RBACMiddleware(opts.Identities))
	protegidas.GET("/metrics", auth.RequireRoles("admin"), gin.WrapH(a.Metrics.Handler()))
	protegidas.GET("/auth/me", a.AuthHandler.AuthMeHandler)
	protegidas.POST("/auth/alterar-senha", a.AuthHandler.AlterarSenhaHandler)
	protegidas.GET("/equipe/usuarios", auth.RequireRoles("admin"), a.AuthHandler.ListarEquipeHandler)
	protegidas.POST("/equipe/usuarios", auth.RequireRoles("admin"), a.AuthHandler.CriarUsuarioEquipeHandler)
	protegidas.PATCH("/equipe/usuarios/:id", auth.RequireRoles("admin"), a.AuthHandler.AtualizarUsuarioEquipeHandler)
	protegidas.GET("/integracoes/chaves", auth.RequireRoles("admin"), a.AuthHandler.IntegracoesChavesHandler(opts.TenantPublicKeys, opts.WebhookSecrets))
	protegidas.GET("/pedidos", a.PedidosHandler.ListarPedidosHandler)
	protegidas.POST("/pedidos", pedidos.HMACSignatureMiddleware(opts.WebhookSecret), a.PedidosHandler.CriarPedidoHandler)
	protegidas.POST("/pedidos/importar-csv", auth.RequireRoles("financeiro", "admin"), a.PedidosHandler.ImportarPedidosCSVHandler)
	protegidas.PATCH("/pedidos/:id", a.PedidosHandler.AtualizarStatusPedidoHandler)
	protegidas.DELETE("/pedidos/:id", a.PedidosHandler.RemoverPedidoHandler)
	protegidas.GET("/faturamento", auth.RequireRoles("financeiro", "admin"), a.PedidosHandler.FaturamentoHandler)
	protegidas.POST("/ia/perguntar", auth.RequireRoles("admin"), httpx.RateLimitMiddleware(opts.IALimiter), a.IAHandler.PerguntarIAHandler)
	protegidas.POST("/ia/perguntar/stream", auth.RequireRoles("admin"), httpx.RateLimitMiddleware(opts.IALimiter), a.IAHandler.PerguntarIAStreamHandler)
	protegidas.GET("/ia/regras-loja", auth.RequireRoles("admin", "marketing", "financeiro"), a.IAHandler.ObterRegrasLojaHandler)
	protegidas.PUT("/ia/regras-loja", auth.RequireRoles("admin", "marketing"), a.IAHandler.SalvarRegrasLojaHandler)
	protegidas.POST("/ia/copiloto-resposta", auth.RequireRoles("admin", "marketing"), httpx.RateLimitMiddleware(opts.IALimiter), a.IAHandler.CopilotoRespostaHandler)
	protegidas.POST("/ia/copiloto-resposta/aprovar", auth.RequireRoles("admin", "marketing"), a.IAHandler.CopilotoAprovarHandler)
	protegidas.GET("/analytics/tendencias", auth.RequireRoles("marketing", "admin"), a.AnalyticsHandler.TendenciasBuscaHandler)
	protegidas.GET("/analytics/relatorio", auth.RequireRoles("admin"), httpx.RateLimitMiddleware(opts.EventosLimiter), a.AnalyticsHandler.RelatorioExecutivoHandler)
	protegidas.GET("/integracoes/marketplace/status", auth.RequireRoles("admin", "marketing"), a.MarketplacesHandler.StatusHandler)
	protegidas.GET("/integracoes/marketplace/:provedor/oauth-url", auth.RequireRoles("admin"), a.MarketplacesHandler.OAuthURLHandler)
	protegidas.POST("/integracoes/marketplace/:provedor/sincronizar", auth.RequireRoles("admin"), a.MarketplacesHandler.SincronizarHandler)
	protegidas.GET("/marketplace/perguntas", auth.RequireRoles("admin", "marketing"), a.MarketplacesHandler.ListarPerguntasHandler)
	protegidas.POST("/marketplace/perguntas/:id/aprovar", auth.RequireRoles("admin", "marketing"), a.MarketplacesHandler.AprovarPerguntaHandler)
	protegidas.GET("/admin/leads", auth.RequireRoles("admin"), requireLeadsOwner(leadsOwnerTenantID), a.LeadsHandler.ListarLeadsAdminHandler)
	protegidas.PATCH("/admin/leads/:id/status", auth.RequireRoles("admin"), requireLeadsOwner(leadsOwnerTenantID), a.LeadsHandler.AtualizarStatusLeadHandler)

	return r
}

func requireLeadsOwner(ownerTenantID string) gin.HandlerFunc {
	owner := strings.TrimSpace(ownerTenantID)
	return func(c *gin.Context) {
		if owner == "" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Gestão de leads restrita ao administrador da plataforma"})
			return
		}
		tenantID := strings.TrimSpace(tenant.TenantIDDoContexto(c.Request.Context()))
		if tenantID == "" || tenantID != owner {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Acesso restrito ao administrador da plataforma"})
			return
		}
		c.Next()
	}
}

func EncerrarRecursos(
	ctx context.Context,
	srv *http.Server,
	sse *server.SSEServer,
	buscaWorker *analytics.BuscaWorker,
	outboxWorker *outbox.Worker,
	db *gorm.DB,
	extras ...interface{ Encerrar() },
) {
	slog.Info("iniciando graceful shutdown")

	if srv != nil {
		if err := srv.Shutdown(ctx); err != nil {
			slog.Error("erro ao encerrar servidor HTTP", "err", err)
		}
	}
	if sse != nil {
		if err := sse.Shutdown(ctx); err != nil {
			slog.Error("erro ao encerrar servidor MCP", "err", err)
		}
	}
	if buscaWorker != nil {
		buscaWorker.Encerrar()
	}
	if outboxWorker != nil {
		outboxWorker.Encerrar()
	}
	for _, w := range extras {
		if w != nil {
			w.Encerrar()
		}
	}
	if err := database.FecharBanco(db); err != nil {
		slog.Error("erro ao fechar conexão com banco de dados", "err", err)
	} else if db != nil {
		slog.Info("conexão com banco de dados fechada")
	}

	slog.Info("graceful shutdown concluído")
}

func InicializarLogger() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)
}

func Run() {
	InicializarLogger()
	cfg := config.CarregarConfig()
	if err := cfg.ValidateRelease(); err != nil {
		slog.Error("falha na validação de configuração em modo release", "err", err)
		os.Exit(1)
	}
	if strings.EqualFold(strings.TrimSpace(cfg.GinMode), "release") && strings.TrimSpace(cfg.TurnstileSecretKey) == "" {
		slog.Warn("TURNSTILE_SECRET_KEY não configurada em modo release; POST /public/leads rodará sem verificação Cloudflare Turnstile")
	}

	db, err := database.IniciarBanco(cfg.DatabaseURL, database.PoolConfig{
		MaxOpenConns:           cfg.DBMaxOpenConns,
		MaxIdleConns:           cfg.DBMaxIdleConns,
		ConnMaxLifetimeMinutes: cfg.DBConnMaxLifetimeMinutes,
	})
	if err != nil {
		slog.Error("falha ao inicializar banco de dados", "err", err)
		os.Exit(1)
	}

	application := New(db, metrics.Default)
	if err := application.AuthRepo.GarantirAdminInicial(context.Background(), cfg.AdminEmail, cfg.AdminPassword); err != nil {
		slog.Error("erro ao criar usuário admin inicial", "err", err)
	}

	sse := ia.IniciarServidorMCP(application.IAPort, cfg.APIIdentities)
	iaLimiter := httpx.NovoRateLimiter(cfg.RateLimitIAPerMin, time.Minute)
	eventosLimiter := httpx.NovoRateLimiter(cfg.RateLimitEventosPerMin, time.Minute)

	r := application.SetupRouter(RouterOptions{
		Identities:         cfg.APIIdentities,
		TenantPublicKeys:   cfg.TenantPublicKeys,
		WebhookSecret:      cfg.WebhookSecret,
		WebhookSecrets:     cfg.WebhookSecrets,
		IALimiter:          iaLimiter,
		EventosLimiter:     eventosLimiter,
		LeadsLimiter:       httpx.NovoRateLimiter(5, 15*time.Minute),
		LeadsOwnerTenantID: cfg.LeadsOwnerTenantID,
		CORSOrigins:        cfg.CORSAllowedOrigins,
		TrustedProxies:     cfg.TrustedProxies,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	buscaWorker := application.AnalyticsService.BuscaWorker()
	buscaWorker.Iniciar()

	outboxWorker := application.OutboxWorker
	outboxWorker.Iniciar(context.Background())

	var mpSyncWorker *marketplaces.SyncWorker
	if cfg.MarketplaceSyncInterval > 0 {
		mpSyncWorker = marketplaces.NovoSyncWorker(
			application.MarketplacesRepo,
			&MarketplacePedidoAdapter{pedidos: application.PedidosService},
			application.MarketplacesHandler.MLClient,
			application.MarketplacesHandler.ShopeeClient,
			cfg.MarketplaceSyncInterval,
		)
		mpSyncWorker.Iniciar(context.Background())
	}

	go func() {
		slog.Info("servidor HTTP iniciado", "port", ":"+cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("erro no servidor HTTP", "err", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	EncerrarRecursos(ctx, srv, sse, buscaWorker, outboxWorker, db, mpSyncWorker)
}
