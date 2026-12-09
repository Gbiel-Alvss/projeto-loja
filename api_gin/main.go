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
	r := gin.New()
	r.Use(gin.Recovery(), requestLoggerMiddleware())
	r.GET("/health", h.healthHandler)
	r.GET("/metrics", gin.WrapH(appMetrics.Handler()))
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	r.GET("/pedidos", h.listarPedidosHandler)
	r.POST("/pedidos", hmacSignatureMiddleware(webhookSecret), h.criarPedidoHandler)
	r.PATCH("/pedidos/:id", h.atualizarStatusPedidoHandler)
	r.DELETE("/pedidos/:id", h.removerPedidoHandler)

	protegidas := r.Group("/")
	protegidas.Use(authMiddleware(apiAuthKey))
	protegidas.GET("/faturamento", h.faturamentoHandler)
	protegidas.POST("/ia/perguntar", rateLimitMiddleware(iaLimiter), h.perguntarIAHandler)

	return r
}

func encerrarRecursos(ctx context.Context, srv *http.Server, sse *server.SSEServer, database *gorm.DB) {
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
	if err := fecharBanco(database); err != nil {
		slog.Error("erro ao fechar conexão com banco de dados", "err", err)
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

	sse := IniciarServidorMCP(service)
	iaLimiter := NovoRateLimiter(cfg.RateLimitIAPerMin, time.Minute)

	r := setupRouter(handler, cfg.APIAuthKey, cfg.WebhookSecret, iaLimiter)
	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: r,
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	outboxWorker := NovoOutboxWorker(repo)
	outboxWorker.Iniciar(sigCtx)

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
	encerrarRecursos(shutdownCtx, srv, sse, db)
}
