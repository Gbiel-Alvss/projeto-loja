package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "api_gin/docs"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark3labs/mcp-go/server"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"gorm.io/gorm"
)

const shutdownTimeout = 10 * time.Second

type ctxKeyRequestID struct{}

func contextoComRequestID(ctx context.Context, reqID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, ctxKeyRequestID{}, reqID)
}

func requestIDDoContexto(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if reqID, ok := ctx.Value(ctxKeyRequestID{}).(string); ok {
		return reqID
	}
	return ""
}

func inicializarLogger() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)
}

func requestLoggerMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		inicio := time.Now()
		reqID := c.GetHeader("X-Request-ID")
		if reqID == "" {
			reqID = uuid.NewString()
		}
		c.Set("request_id", reqID)
		c.Request = c.Request.WithContext(contextoComRequestID(c.Request.Context(), reqID))
		c.Writer.Header().Set("X-Request-ID", reqID)

		c.Next()

		status := c.Writer.Status()
		duracao := time.Since(inicio)
		latenciaMs := duracao.Milliseconds()
		rota := c.FullPath()
		if rota == "" {
			rota = c.Request.URL.Path
		}
		appMetrics.ObservarHTTP(c.Request.Method, rota, status, duracao)

		attrs := []any{
			"request_id", reqID,
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"latency_ms", latenciaMs,
			"client_ip", c.ClientIP(),
		}

		if status >= 500 {
			slog.Error("requisição HTTP finalizada com erro", attrs...)
			return
		}
		slog.Info("requisição HTTP finalizada", attrs...)
	}
}

func setupRouter(h *LojaHandler, apiAuthKey, webhookSecret string, iaLimiter *RateLimiter) *gin.Engine {
	identities := map[string]AuthIdentity{}
	if apiAuthKey != "" {
		identities[apiAuthKey] = AuthIdentity{TenantID: defaultTenantID, Role: "admin"}
	}
	publicKeys := map[string]string{defaultTenantPublicKey: defaultTenantID}
	eventosLimiter := NovoRateLimiter(rateLimitEventosPadrao, time.Minute)
	return setupRouterComIdentidades(h, identities, publicKeys, webhookSecret, iaLimiter, eventosLimiter)
}

func setupRouterComRBAC(h *LojaHandler, keyRoles map[string]string, webhookSecret string, iaLimiter, eventosLimiter *RateLimiter) *gin.Engine {
	identities := make(map[string]AuthIdentity, len(keyRoles))
	for k, role := range keyRoles {
		identities[k] = AuthIdentity{TenantID: defaultTenantID, Role: role}
	}
	publicKeys := map[string]string{defaultTenantPublicKey: defaultTenantID}
	return setupRouterComIdentidades(h, identities, publicKeys, webhookSecret, iaLimiter, eventosLimiter)
}

func setupRouterComIdentidades(
	h *LojaHandler,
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
	return setupRouterCompleto(h, identities, tenantPublicKeys, webhookSecret, webhookSecrets, iaLimiter, eventosLimiter, corsOrigins...)
}

func setupRouterCompleto(
	h *LojaHandler,
	identities map[string]AuthIdentity,
	tenantPublicKeys map[string]string,
	webhookSecret string,
	webhookSecrets map[string]string,
	iaLimiter, eventosLimiter *RateLimiter,
	corsOrigins ...string,
) *gin.Engine {
	if len(corsOrigins) == 0 {
		corsOrigins = []string{defaultCORSOrigin}
	}
	r := gin.New()
	r.Use(gin.Recovery(), corsMiddleware(corsOrigins), requestLoggerMiddleware())
	r.GET("/health", h.healthHandler)
	r.GET("/metrics", gin.WrapH(appMetrics.Handler()))
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	r.GET("/sdk/loja-tracker.js", h.sdkTrackerHandler)
	r.POST("/eventos/busca", tenantKeyMiddleware(tenantPublicKeys), rateLimitMiddleware(eventosLimiter), h.registrarEventoBuscaHandler)
	r.POST("/eventos/pedido", tenantKeyMiddleware(tenantPublicKeys), rateLimitMiddleware(eventosLimiter), h.registrarEventoPedidoHandler)
	r.POST("/webhooks/pedidos/:provedor", webhookHMACMiddleware(webhookSecrets), rateLimitMiddleware(eventosLimiter), h.webhookPedidoHandler)

	protegidas := r.Group("/")
	protegidas.Use(authRBACMiddleware(identities))
	protegidas.GET("/auth/me", h.authMeHandler)
	protegidas.GET("/pedidos", h.listarPedidosHandler)
	protegidas.POST("/pedidos", hmacSignatureMiddleware(webhookSecret), h.criarPedidoHandler)
	protegidas.PATCH("/pedidos/:id", h.atualizarStatusPedidoHandler)
	protegidas.DELETE("/pedidos/:id", h.removerPedidoHandler)
	protegidas.GET("/faturamento", requireRoles("financeiro", "admin"), h.faturamentoHandler)
	protegidas.POST("/ia/perguntar", requireRoles("admin"), rateLimitMiddleware(iaLimiter), h.perguntarIAHandler)
	protegidas.POST("/ia/perguntar/stream", requireRoles("admin"), rateLimitMiddleware(iaLimiter), h.perguntarIAStreamHandler)
	protegidas.GET("/analytics/tendencias", requireRoles("marketing", "admin"), h.tendenciasBuscaHandler)

	return r
}

func encerrarRecursos(ctx context.Context, srv *http.Server, sse *server.SSEServer, buscaWorker *BuscaWorker, database *gorm.DB) {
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
	if err := fecharBanco(database); err != nil {
		slog.Error("erro ao fechar conexão com banco de dados", "err", err)
	} else if database != nil {
		slog.Info("conexão com banco de dados fechada")
	}

	slog.Info("graceful shutdown concluído")
}

// @title           API da Loja & Agente IA
// @version         1.0
// @description     API REST em Go (Gin + GORM + Postgres) para gestão de pedidos, faturamento, RAG de políticas e agente de IA.
// @BasePath        /
// @securityDefinitions.apikey ApiKeyAuth
// @in              header
// @name            X-API-Key
func main() {
	inicializarLogger()
	cfg := CarregarConfig()
	db := iniciarBanco(cfg.DatabaseURL)

	repo := NovoPedidoRepository(db)
	service := NovoLojaService(repo)
	agente := NovoAgenteIA(service)
	handler := NovoLojaHandler(service, agente)

	sse := IniciarServidorMCP(service, cfg.APIIdentities)
	iaLimiter := NovoRateLimiter(cfg.RateLimitIAPerMin, time.Minute)
	eventosLimiter := NovoRateLimiter(cfg.RateLimitEventosPerMin, time.Minute)

	r := setupRouterCompleto(handler, cfg.APIIdentities, cfg.TenantPublicKeys, cfg.WebhookSecret, cfg.WebhookSecrets, iaLimiter, eventosLimiter, cfg.CORSAllowedOrigins...)
	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: r,
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	outboxWorker := NovoOutboxWorker(repo)
	outboxWorker.Iniciar(sigCtx)

	buscaWorker := service.BuscaWorker()
	buscaWorker.Iniciar()

	go func() {
		slog.Info("servidor HTTP iniciado", "port", ":"+cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("erro ao iniciar servidor HTTP", "port", ":"+cfg.Port, "err", err)
			stop()
		}
	}()

	<-sigCtx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	encerrarRecursos(shutdownCtx, srv, sse, buscaWorker, db)
}
