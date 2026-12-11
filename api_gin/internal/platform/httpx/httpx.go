package httpx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"api_gin/internal/platform/metrics"
	"api_gin/internal/platform/tenant"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const MaxDefaultBodyBytes = 1 << 20 // 1 MB

type ctxKeyRequestID struct{}

func ContextoComRequestID(ctx context.Context, reqID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, ctxKeyRequestID{}, reqID)
}

func RequestIDDoContexto(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if reqID, ok := ctx.Value(ctxKeyRequestID{}).(string); ok {
		return reqID
	}
	return ""
}

func ParseIDParam(idStr string) (int64, bool) {
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func ContextoReq(c *gin.Context, extras ...any) []any {
	reqID, _ := c.Get("request_id")
	attrs := []any{
		"request_id", reqID,
		"method", c.Request.Method,
		"path", c.Request.URL.Path,
	}
	return append(attrs, extras...)
}

func ResponderErroBindJSON(c *gin.Context, err error) {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Payload excede o limite de 1 MB"})
		return
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
}

func SecurityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		c.Next()
	}
}

func MaxBodyBytesMiddleware(defaultLimit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.URL.Path == "/pedidos/importar-csv" {
			c.Next()
			return
		}
		if c.Request.ContentLength > defaultLimit {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Payload excede o limite de 1 MB"})
			return
		}
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, defaultLimit)
		}
		c.Next()
	}
}

func CORSMiddleware(allowedOrigins []string) gin.HandlerFunc {
	permitidas := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		o = strings.TrimSpace(o)
		if o != "" && o != "*" {
			permitidas[o] = true
		}
	}

	return func(c *gin.Context) {
		origin := strings.TrimSpace(c.GetHeader("Origin"))
		if origin != "" && permitidas[origin] {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Authorization, X-API-Key, Content-Type, X-Tenant-Key, X-Tenant-ID, X-Request-ID, X-Signature, X-Hub-Signature-256, X-Webhook-Signature, X-Webhook-Timestamp, X-Shopify-Hmac-Sha256, X-Wc-Webhook-Signature")
			c.Header("Access-Control-Expose-Headers", "X-Request-ID, X-Total-Count, X-Page, X-Limit")
		}

		if c.Request.Method == http.MethodOptions {
			if origin != "" && !permitidas[origin] {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

func RequestLoggerMiddleware(m *metrics.LojaMetrics) gin.HandlerFunc {
	if m == nil {
		m = metrics.Default
	}
	return func(c *gin.Context) {
		inicio := time.Now()
		reqID := c.GetHeader("X-Request-ID")
		if reqID == "" {
			reqID = uuid.NewString()
		}
		c.Set("request_id", reqID)
		c.Request = c.Request.WithContext(ContextoComRequestID(c.Request.Context(), reqID))
		c.Writer.Header().Set("X-Request-ID", reqID)

		c.Next()

		status := c.Writer.Status()
		duracao := time.Since(inicio)
		latenciaMs := duracao.Milliseconds()
		rota := c.FullPath()
		if rota == "" {
			rota = c.Request.URL.Path
		}
		m.ObservarHTTP(c.Request.Method, rota, status, duracao)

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

type RateLimiter struct {
	mu               sync.Mutex
	limite           int
	janela           time.Duration
	registros        map[string][]time.Time
	agora            func() time.Time
	ultimaLimpeza    time.Time
	intervaloLimpeza time.Duration
}

func NovoRateLimiter(limite int, janela time.Duration) *RateLimiter {
	if limite <= 0 {
		limite = 10
	}
	if janela <= 0 {
		janela = time.Minute
	}
	return &RateLimiter{
		limite:           limite,
		janela:           janela,
		registros:        make(map[string][]time.Time),
		agora:            time.Now,
		intervaloLimpeza: janela,
	}
}

// SetClock permite injetar relógio determinístico em testes.
func (rl *RateLimiter) SetClock(fn func() time.Time) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	if fn != nil {
		rl.agora = fn
	}
}

func (rl *RateLimiter) limparExpiradosLocked(now time.Time) {
	corte := now.Add(-rl.janela)
	for k, hist := range rl.registros {
		validos := hist[:0]
		for _, ts := range hist {
			if ts.After(corte) {
				validos = append(validos, ts)
			}
		}
		if len(validos) == 0 {
			delete(rl.registros, k)
		} else {
			rl.registros[k] = validos
		}
	}
	rl.ultimaLimpeza = now
}

func (rl *RateLimiter) Tamanho() int {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	return len(rl.registros)
}

func (rl *RateLimiter) Permitir(chave string) (bool, time.Duration) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.agora()
	if rl.ultimaLimpeza.IsZero() {
		rl.ultimaLimpeza = now
	} else if now.Sub(rl.ultimaLimpeza) >= rl.intervaloLimpeza {
		rl.limparExpiradosLocked(now)
	}

	corte := now.Add(-rl.janela)

	historico := rl.registros[chave]
	validos := historico[:0]
	for _, ts := range historico {
		if ts.After(corte) {
			validos = append(validos, ts)
		}
	}

	if len(validos) >= rl.limite {
		rl.registros[chave] = validos
		retryAfter := validos[0].Add(rl.janela).Sub(now)
		if retryAfter < time.Second {
			retryAfter = time.Second
		}
		return false, retryAfter
	}

	rl.registros[chave] = append(validos, now)
	return true, 0
}

func RateLimitMiddleware(limiter *RateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if limiter == nil {
			c.Next()
			return
		}

		chave := c.ClientIP()
		if tenantID := tenant.TenantIDDoContexto(c.Request.Context()); tenantID != "" {
			chave = tenantID + ":" + chave
		}
		permitido, retryAfter := limiter.Permitir(chave)
		if !permitido {
			segundos := int(retryAfter.Seconds())
			if segundos < 1 {
				segundos = 1
			}
			c.Header("Retry-After", strconv.Itoa(segundos))
			slog.Warn("limite de requisições excedido", ContextoReq(c, "client_ip", c.ClientIP(), "retry_after_s", segundos)...)
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "Limite de requisições à IA excedido. Tente novamente em instantes.",
			})
			return
		}

		c.Next()
	}
}

// PostJSONComRetry executa POST JSON com backoff exponencial em 429/503 ou falhas transitórias de rede.
func PostJSONComRetry(
	ctx context.Context,
	client *http.Client,
	url string,
	headers map[string]string,
	body []byte,
	maxTentativas int,
	esperaBase time.Duration,
) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if maxTentativas <= 0 {
		maxTentativas = 1
	}

	var ultimoErro error
	for tentativa := 0; tentativa < maxTentativas; tentativa++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(body))
		if err != nil {
			return nil, err
		}
		for k, v := range headers {
			httpReq.Header.Set(k, v)
		}
		httpReq.Header.Set("Content-Type", "application/json")

		resp, err := client.Do(httpReq)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			ultimoErro = err
		} else {
			corpoBytes, readErr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if readErr != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				ultimoErro = readErr
			} else if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return corpoBytes, nil
			} else {
				ultimoErro = fmt.Errorf("status %d: %s", resp.StatusCode, string(corpoBytes))
				if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode != http.StatusServiceUnavailable {
					return nil, ultimoErro
				}
			}
		}

		if tentativa < maxTentativas-1 && esperaBase > 0 {
			timer := time.NewTimer(esperaBase * time.Duration(1<<tentativa))
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
	}

	return nil, ultimoErro
}
