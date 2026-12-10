package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type LojaHandler struct {
	service *LojaService
	agente  *AgenteIA
}

func NovoLojaHandler(service *LojaService, agente *AgenteIA) *LojaHandler {
	return &LojaHandler{
		service: service,
		agente:  agente,
	}
}

func parseIDParam(idStr string) (int64, bool) {
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func contextoReq(c *gin.Context, extras ...any) []any {
	reqID, _ := c.Get("request_id")
	attrs := []any{
		"request_id", reqID,
		"method", c.Request.Method,
		"path", c.Request.URL.Path,
	}
	return append(attrs, extras...)
}

func corsMiddleware(allowedOrigins []string) gin.HandlerFunc {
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
			c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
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

func authMiddleware(expectedKey string) gin.HandlerFunc {
	identities := map[string]AuthIdentity{}
	if expectedKey != "" {
		identities[expectedKey] = AuthIdentity{TenantID: defaultTenantID, Role: "admin"}
	}
	return authRBACMiddleware(identities)
}

func resolverIdentidadeAPIKey(providedKey string, identities map[string]AuthIdentity) (AuthIdentity, bool) {
	var matched AuthIdentity
	found := false
	for expectedKey, id := range identities {
		if expectedKey != "" && subtle.ConstantTimeCompare([]byte(providedKey), []byte(expectedKey)) == 1 {
			matched = AuthIdentity{
				TenantID: strings.TrimSpace(id.TenantID),
				Role:     strings.ToLower(strings.TrimSpace(id.Role)),
			}
			found = matched.TenantID != "" && matched.Role != ""
		}
	}
	return matched, found
}

func authRBACMiddleware(identities map[string]AuthIdentity) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(identities) == 0 {
			slog.Warn("acesso não autorizado: nenhuma chave de API configurada", contextoReq(c)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Não autorizado"})
			return
		}

		providedKey := strings.TrimSpace(c.GetHeader("X-API-Key"))
		if providedKey == "" {
			authHeader := c.GetHeader("Authorization")
			if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
				providedKey = strings.TrimSpace(authHeader[len("Bearer "):])
			}
		}

		if providedKey == "" {
			slog.Warn("acesso não autorizado", contextoReq(c)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Não autorizado"})
			return
		}

		identity, ok := resolverIdentidadeAPIKey(providedKey, identities)
		if !ok {
			slog.Warn("acesso não autorizado", contextoReq(c)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Não autorizado"})
			return
		}

		c.Set("tenant_id", identity.TenantID)
		c.Set("user_role", identity.Role)
		c.Request = c.Request.WithContext(contextoComTenantID(c.Request.Context(), identity.TenantID))
		c.Next()
	}
}

func tenantKeyMiddleware(publicKeys map[string]string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(publicKeys) == 0 {
			slog.Warn("acesso não autorizado: nenhuma chave pública de tenant configurada", contextoReq(c)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Tenant não autorizado"})
			return
		}

		providedKey := strings.TrimSpace(c.GetHeader("X-Tenant-Key"))
		if providedKey == "" {
			slog.Warn("X-Tenant-Key ausente", contextoReq(c)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Header X-Tenant-Key obrigatório"})
			return
		}

		matchedTenant := ""
		for expectedKey, tenantID := range publicKeys {
			if expectedKey != "" && subtle.ConstantTimeCompare([]byte(providedKey), []byte(expectedKey)) == 1 {
				matchedTenant = strings.TrimSpace(tenantID)
			}
		}

		if matchedTenant == "" {
			slog.Warn("X-Tenant-Key inválido", contextoReq(c)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Tenant não autorizado"})
			return
		}

		c.Set("tenant_id", matchedTenant)
		c.Request = c.Request.WithContext(contextoComTenantID(c.Request.Context(), matchedTenant))
		c.Next()
	}
}

func requireRoles(allowed ...string) gin.HandlerFunc {
	permitidos := make(map[string]bool, len(allowed))
	for _, r := range allowed {
		permitidos[strings.ToLower(strings.TrimSpace(r))] = true
	}

	return func(c *gin.Context) {
		role := strings.ToLower(strings.TrimSpace(c.GetString("user_role")))
		if !permitidos[role] {
			slog.Warn("acesso negado por perfil", contextoReq(c, "role", role)...)
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Acesso negado para o perfil atual"})
			return
		}
		c.Next()
	}
}

func hmacSignatureMiddleware(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if secret == "" {
			slog.Warn("assinatura HMAC rejeitada: segredo não configurado", contextoReq(c)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Assinatura inválida"})
			return
		}

		assinaturaHeader := strings.TrimSpace(c.GetHeader("X-Signature"))
		if assinaturaHeader == "" {
			assinaturaHeader = strings.TrimSpace(c.GetHeader("X-Hub-Signature-256"))
		}
		assinaturaHeader = strings.TrimPrefix(strings.ToLower(assinaturaHeader), "sha256=")

		assinaturaBytes, err := hex.DecodeString(assinaturaHeader)
		if err != nil || len(assinaturaBytes) == 0 {
			slog.Warn("assinatura HMAC ausente ou malformada", contextoReq(c)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Assinatura inválida"})
			return
		}

		bodyBytes, err := io.ReadAll(c.Request.Body)
		if err != nil {
			slog.Warn("falha ao ler corpo para validar HMAC", contextoReq(c)...)
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "Corpo da requisição inválido"})
			return
		}
		// Restaura o Body para o handler conseguir fazer ShouldBindJSON em seguida
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(bodyBytes)
		esperado := mac.Sum(nil)

		if !hmac.Equal(assinaturaBytes, esperado) {
			slog.Warn("assinatura HMAC inválida", contextoReq(c)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Assinatura inválida"})
			return
		}

		c.Next()
	}
}

type RateLimiter struct {
	mu        sync.Mutex
	limite    int
	janela    time.Duration
	registros map[string][]time.Time
	agora     func() time.Time
}

func NovoRateLimiter(limite int, janela time.Duration) *RateLimiter {
	if limite <= 0 {
		limite = rateLimitIAPadrao
	}
	if janela <= 0 {
		janela = time.Minute
	}
	return &RateLimiter{
		limite:    limite,
		janela:    janela,
		registros: make(map[string][]time.Time),
		agora:     time.Now,
	}
}

func (rl *RateLimiter) Permitir(chave string) (bool, time.Duration) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.agora()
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

func rateLimitMiddleware(limiter *RateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if limiter == nil {
			c.Next()
			return
		}

		chave := c.ClientIP()
		if tenantID := tenantIDDoContexto(c.Request.Context()); tenantID != "" {
			chave = tenantID + ":" + chave
		}
		permitido, retryAfter := limiter.Permitir(chave)
		if !permitido {
			segundos := int(retryAfter.Seconds())
			if segundos < 1 {
				segundos = 1
			}
			c.Header("Retry-After", strconv.Itoa(segundos))
			slog.Warn("limite de requisições à IA excedido", contextoReq(c, "client_ip", c.ClientIP(), "retry_after_s", segundos)...)
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "Limite de requisições à IA excedido. Tente novamente em instantes.",
			})
			return
		}

		c.Next()
	}
}

// healthHandler godoc
// @Summary      Health check da API
// @Description  Verifica se o serviço HTTP está ativo.
// @Tags         sistema
// @Produce      json
// @Success      200  {object}  map[string]string
// @Router       /health [get]
func (h *LojaHandler) healthHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "UP"})
}

// authMeHandler godoc
// @Summary      Identidade da sessão atual
// @Description  Retorna o tenant_id e a role resolvidos a partir da API Key enviada.
// @Tags         sistema
// @Produce      json
// @Security     ApiKeyAuth
// @Success      200  {object}  map[string]string
// @Failure      401  {object}  map[string]string
// @Router       /auth/me [get]
func (h *LojaHandler) authMeHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"tenant_id": tenantIDDoContexto(c.Request.Context()),
		"role":      c.GetString("user_role"),
	})
}

// faturamentoHandler godoc
// @Summary      Consultar faturamento
// @Description  Retorna quantidade de pedidos ativos e valor total faturado em centavos.
// @Tags         financeiro
// @Produce      json
// @Security     ApiKeyAuth
// @Success      200  {object}  FaturamentoResponse
// @Failure      401  {object}  map[string]string
// @Router       /faturamento [get]
func (h *LojaHandler) faturamentoHandler(c *gin.Context) {
	c.JSON(http.StatusOK, h.service.ObterFaturamento(c.Request.Context()))
}

type PlataformaItemPayload struct {
	Nome  string  `json:"nome" binding:"required"`
	Preco float64 `json:"preco" binding:"required,gt=0"`
}

type PlataformaPedidoPayload struct {
	ID         int64                   `json:"pedido_id"`
	ExternalID string                  `json:"external_id"`
	Cliente    string                  `json:"cliente" binding:"required"`
	Itens      []PlataformaItemPayload `json:"items" binding:"required,min=1,dive"`
}

func (p PlataformaPedidoPayload) ParaPedido() (Pedido, error) {
	itens := make([]Item, 0, len(p.Itens))
	for _, item := range p.Itens {
		centavos := int64(math.Round(item.Preco * 100))
		if centavos <= 0 {
			return Pedido{}, errors.New("preço do item deve ser maior que zero")
		}
		itens = append(itens, Item{
			Nome:  item.Nome,
			Preco: centavos,
		})
	}

	var externalID *string
	extLimpo := strings.TrimSpace(p.ExternalID)
	if extLimpo == "" && p.ID > 0 {
		extLimpo = strconv.FormatInt(p.ID, 10)
	}
	if extLimpo != "" {
		externalID = &extLimpo
	}

	return Pedido{
		ID:         p.ID,
		ExternalID: externalID,
		Cliente:    strings.TrimSpace(p.Cliente),
		Itens:      itens,
	}, nil
}

// criarPedidoHandler godoc
// @Summary      Criar pedido
// @Description  Recebe o payload da plataforma (preços em reais), converte via adapter para centavos e registra o pedido.
// @Tags         pedidos
// @Accept       json
// @Produce      json
// @Param        X-Signature  header  string                   true  "Assinatura HMAC-SHA256 em hexadecimal do corpo da requisição"
// @Param        pedido       body    PlataformaPedidoPayload  true  "Dados do pedido no formato da plataforma"
// @Success      201          {object}  ReciboResposta
// @Failure      400          {object}  map[string]string
// @Failure      401          {object}  map[string]string
// @Failure      500          {object}  map[string]string
// @Router       /pedidos [post]
func (h *LojaHandler) criarPedidoHandler(c *gin.Context) {
	var payload PlataformaPedidoPayload

	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	transacao, err := payload.ParaPedido()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	recibo, err := h.service.ProcessarPedido(c.Request.Context(), transacao)
	if err != nil {
		slog.Error("erro ao processar pedido", contextoReq(c, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao processar pedido"})
		return
	}
	c.JSON(http.StatusCreated, recibo)
}

// listarPedidosHandler godoc
// @Summary      Listar ou buscar pedidos
// @Description  Lista pedidos paginados/filtrados ou busca um pedido específico via ?id=.
// @Tags         pedidos
// @Produce      json
// @Param        id       query     int     false  "ID do pedido"
// @Param        page     query     int     false  "Página (padrão 1)"
// @Param        limit    query     int     false  "Itens por página (padrão 20, máximo 100)"
// @Param        status   query     string  false  "Filtro por status (CONFIRMADO, EM_PREPARACAO, ENVIADO, ENTREGUE, CANCELADO)"
// @Param        cliente  query     string  false  "Filtro parcial por nome do cliente"
// @Success      200      {array}   Pedido
// @Failure      400      {object}  map[string]string
// @Failure      404      {object}  map[string]string
// @Router       /pedidos [get]
func (h *LojaHandler) listarPedidosHandler(c *gin.Context) {
	idParam := c.Query("id")

	if idParam == "" {
		page := paginaPadrao
		if rawPage := c.Query("page"); rawPage != "" {
			p, ok := parseIDParam(rawPage)
			if !ok {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Parâmetro 'page' inválido"})
				return
			}
			page = int(p)
		}

		limit := limitePadraoPedidos
		if rawLimit := c.Query("limit"); rawLimit != "" {
			l, ok := parseIDParam(rawLimit)
			if !ok {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Parâmetro 'limit' inválido"})
				return
			}
			limit = int(l)
		}

		filtro := FiltroPedidos{
			Page:    page,
			Limit:   limit,
			Status:  c.Query("status"),
			Cliente: c.Query("cliente"),
		}

		pedidos, total, aplicado, err := h.service.ListarPedidosPaginados(c.Request.Context(), filtro)
		if err != nil {
			if errors.Is(err, ErrStatusInvalido) {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			slog.Error("erro ao listar pedidos", contextoReq(c, "err", err)...)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao listar pedidos"})
			return
		}

		c.Header("X-Page", strconv.Itoa(aplicado.Page))
		c.Header("X-Limit", strconv.Itoa(aplicado.Limit))
		c.Header("X-Total-Count", strconv.FormatInt(total, 10))
		c.JSON(http.StatusOK, pedidos)
		return
	}

	idNum, ok := parseIDParam(idParam)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
		return
	}

	pedido, err := h.service.BuscarPedidoPorID(c.Request.Context(), idNum)
	if err != nil {
		if errors.Is(err, ErrPedidoNaoEncontrado) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Pedido não encontrado"})
			return
		}
		slog.Error("erro ao buscar pedido", contextoReq(c, "pedido_id", idNum, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao buscar pedido"})
		return
	}
	c.JSON(http.StatusOK, pedido)
}

// atualizarStatusPedidoHandler godoc
// @Summary      Atualizar status do pedido
// @Description  Atualiza o status de um pedido existente.
// @Tags         pedidos
// @Accept       json
// @Produce      json
// @Param        id      path      int                     true  "ID do pedido"
// @Param        status  body      AtualizarStatusRequest  true  "Novo status"
// @Success      200     {object}  Pedido
// @Failure      400     {object}  map[string]string
// @Failure      404     {object}  map[string]string
// @Failure      500     {object}  map[string]string
// @Router       /pedidos/{id} [patch]
func (h *LojaHandler) atualizarStatusPedidoHandler(c *gin.Context) {
	id, ok := parseIDParam(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
		return
	}

	var req AtualizarStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	pedido, err := h.service.AtualizarStatusPedido(c.Request.Context(), id, req.Status)
	if err != nil {
		switch {
		case errors.Is(err, ErrStatusInvalido):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		case errors.Is(err, ErrPedidoNaoEncontrado):
			c.JSON(http.StatusNotFound, gin.H{"error": "Pedido não encontrado"})
		default:
			slog.Error("erro ao atualizar status do pedido", contextoReq(c, "pedido_id", id, "err", err)...)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao atualizar pedido"})
		}
		return
	}

	c.JSON(http.StatusOK, pedido)
}

// removerPedidoHandler godoc
// @Summary      Remover pedido
// @Description  Remove um pedido e seus itens vinculados.
// @Tags         pedidos
// @Produce      json
// @Param        id   path      int  true  "ID do pedido"
// @Success      200  {object}  map[string]any
// @Failure      400  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /pedidos/{id} [delete]
func (h *LojaHandler) removerPedidoHandler(c *gin.Context) {
	id, ok := parseIDParam(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
		return
	}

	if err := h.service.RemoverPedido(c.Request.Context(), id); err != nil {
		if errors.Is(err, ErrPedidoNaoEncontrado) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Pedido não encontrado"})
			return
		}
		slog.Error("erro ao remover pedido", contextoReq(c, "pedido_id", id, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao remover pedido"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":   "Pedido removido com sucesso",
		"pedido_id": id,
	})
}

// perguntarIAHandler godoc
// @Summary      Perguntar ao agente de IA
// @Description  Envia pergunta ao agente Gemini (suporta ?stream=true ou Accept: text/event-stream para SSE em tempo real).
// @Tags         ia
// @Accept       json
// @Produce      json
// @Security     ApiKeyAuth
// @Param        stream    query     bool               false  "Se true, responde em streaming SSE (text/event-stream)"
// @Param        pergunta  body      PerguntaIARequest  true   "Pergunta e session_id opcional"
// @Success      200       {string}  string
// @Failure      400       {object}  map[string]string
// @Failure      401       {object}  map[string]string
// @Failure      429       {object}  map[string]string
// @Failure      500       {object}  map[string]string
// @Router       /ia/perguntar [post]
func (h *LojaHandler) perguntarIAHandler(c *gin.Context) {
	var req PerguntaIARequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	usarStream := c.Query("stream") == "true" || strings.Contains(c.GetHeader("Accept"), "text/event-stream")
	if usarStream {
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		c.Status(http.StatusOK)

		resposta, err := h.agente.ExecutarStream(c.Request.Context(), req.Pergunta, req.SessionID, func(delta string) error {
			c.SSEvent("message", delta)
			c.Writer.Flush()
			return nil
		})
		if err != nil {
			slog.Error("erro ao consultar IA em stream", contextoReq(c, "session_id", req.SessionID, "err", err)...)
			c.SSEvent("error", "Falha ao consultar IA")
			c.Writer.Flush()
			return
		}

		c.SSEvent("done", "[DONE]")
		c.Writer.Flush()
		slog.Info("resposta streaming enviada pela IA", contextoReq(c, "session_id", req.SessionID, "response_len", len(resposta))...)
		return
	}

	resposta, err := h.agente.Executar(c.Request.Context(), req.Pergunta, req.SessionID)
	if err != nil {
		slog.Error("erro ao consultar IA", contextoReq(c, "session_id", req.SessionID, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao consultar IA"})
		return
	}

	slog.Info("resposta recebida da IA", contextoReq(c, "session_id", req.SessionID, "response_len", len(resposta))...)

	c.JSON(http.StatusOK, resposta)
}

type eventoSSE struct {
	Event string
	Data  string
}

// perguntarIAStreamHandler godoc
// @Summary      Perguntar ao agente de IA com streaming SSE
// @Description  Responde em tempo real via Server-Sent Events (event: status, delta, done, error). Usa authRBACMiddleware e rateLimitMiddleware isolados por tenant.
// @Tags         ia
// @Accept       json
// @Produce      text/event-stream
// @Security     ApiKeyAuth
// @Param        pergunta  body      PerguntaIARequest  true  "Pergunta e session_id opcional"
// @Success      200       {string}  string
// @Failure      400       {object}  map[string]string
// @Failure      401       {object}  map[string]string
// @Failure      429       {object}  map[string]string
// @Router       /ia/perguntar/stream [post]
func (h *LojaHandler) perguntarIAStreamHandler(c *gin.Context) {
	var req PerguntaIARequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()

	eventos := make(chan eventoSSE, 16)
	concluido := make(chan struct{})
	go func() {
		defer close(concluido)
		defer close(eventos)
		emit := func(event, payload string) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case eventos <- eventoSSE{Event: event, Data: payload}:
				return nil
			}
		}

		if err := h.agente.PerguntarStream(ctx, req.SessionID, req.Pergunta, emit); err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("erro ao consultar IA em stream dedicado", contextoReq(c, "session_id", req.SessionID, "err", err)...)
			_ = emit("error", marshalEventoSSE(map[string]string{"erro": "Falha ao consultar IA"}))
		}
	}()

	c.Writer.WriteHeaderNow()
	for {
		select {
		case <-ctx.Done():
			<-concluido
			return
		case ev, ok := <-eventos:
			if !ok {
				<-concluido
				return
			}
			_, _ = io.WriteString(c.Writer, "event: "+ev.Event+"\ndata: "+ev.Data+"\n\n")
			c.Writer.Flush()
		}
	}
}

// registrarEventoBuscaHandler godoc
// @Summary      Registrar evento de busca
// @Description  Valida e enfileira de forma assíncrona um evento de busca do catálogo, respondendo imediatamente 202 Accepted.
// @Tags         analytics
// @Accept       json
// @Produce      json
// @Param        X-Tenant-Key  header    string              true  "Chave pública da loja (tenant)"
// @Param        evento        body      EventoBuscaRequest  true  "Dados do evento de busca"
// @Success      202           {object}  map[string]string
// @Failure      400           {object}  map[string]string
// @Failure      401           {object}  map[string]string
// @Failure      429           {object}  map[string]string
// @Router       /eventos/busca [post]
func (h *LojaHandler) registrarEventoBuscaHandler(c *gin.Context) {
	tenantID, err := exigirTenantID(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Tenant não autorizado"})
		return
	}

	var req EventoBuscaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	h.service.RegistrarBusca(EventoBusca{
		TenantID:              tenantID,
		Termo:                 req.Termo,
		ResultadosEncontrados: req.ResultadosEncontrados,
		Categoria:             req.Categoria,
	})

	c.JSON(http.StatusAccepted, gin.H{
		"status": "accepted",
	})
}

// registrarEventoPedidoHandler godoc
// @Summary      Registrar evento de pedido via SDK público
// @Description  Captura pedido da página de confirmação do site usando X-Tenant-Key. Status nasce obrigatoriamente como pendente_confirmacao com idempotência por (tenant_id, external_id).
// @Tags         eventos
// @Accept       json
// @Produce      json
// @Param        X-Tenant-Key  header    string               true  "Chave pública da loja (tenant)"
// @Param        evento        body      EventoPedidoRequest  true  "Dados do pedido capturado no checkout"
// @Success      201           {object}  map[string]any
// @Success      200           {object}  map[string]any
// @Failure      400           {object}  map[string]string
// @Failure      401           {object}  map[string]string
// @Failure      429           {object}  map[string]string
// @Router       /eventos/pedido [post]
func (h *LojaHandler) registrarEventoPedidoHandler(c *gin.Context) {
	var req EventoPedidoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	pedido, duplicado, err := h.service.ProcessarPedidoSDK(c.Request.Context(), req)
	if err != nil {
		slog.Error("erro ao processar evento de pedido do SDK", contextoReq(c, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao registrar pedido"})
		return
	}

	if duplicado {
		c.JSON(http.StatusOK, gin.H{
			"status": "duplicado",
			"pedido": pedido,
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"status": "criado",
		"pedido": pedido,
	})
}

// tendenciasBuscaHandler godoc
// @Summary      Consultar tendências de busca
// @Description  Retorna os termos mais buscados no período informado. Requer perfil marketing ou admin.
// @Tags         analytics
// @Produce      json
// @Security     ApiKeyAuth
// @Param        dias           query     int   false  "Janela de dias para análise (padrão 7)"
// @Param        limite         query     int   false  "Máximo de termos retornados (padrão 10, teto 50)"
// @Param        sem_resultado  query     bool  false  "Se true, filtra apenas buscas com 0 resultados"
// @Success      200            {object}  map[string]any
// @Failure      400            {object}  map[string]string
// @Failure      401            {object}  map[string]string
// @Failure      403            {object}  map[string]string
// @Failure      500            {object}  map[string]string
// @Router       /analytics/tendencias [get]
func (h *LojaHandler) tendenciasBuscaHandler(c *gin.Context) {
	dias := 7
	if rawDias := strings.TrimSpace(c.Query("dias")); rawDias != "" {
		parsed, err := strconv.Atoi(rawDias)
		if err != nil || parsed <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Parâmetro 'dias' deve ser um inteiro positivo"})
			return
		}
		dias = parsed
	}

	limite := 10
	if rawLimite := strings.TrimSpace(c.Query("limite")); rawLimite != "" {
		parsed, err := strconv.Atoi(rawLimite)
		if err != nil || parsed <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Parâmetro 'limite' deve ser um inteiro positivo"})
			return
		}
		if parsed > 50 {
			parsed = 50
		}
		limite = parsed
	}

	semResultado := false
	if rawSem := strings.TrimSpace(c.Query("sem_resultado")); rawSem != "" {
		parsed, err := strconv.ParseBool(rawSem)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Parâmetro 'sem_resultado' deve ser booleano (true/false)"})
			return
		}
		semResultado = parsed
	}

	tendencias, err := h.service.BuscarTendencias(c.Request.Context(), dias, limite, semResultado)
	if err != nil {
		slog.Error("erro ao consultar tendências de busca", contextoReq(c, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao consultar tendências"})
		return
	}
	if tendencias == nil {
		tendencias = []TendenciaResultado{}
	}

	c.JSON(http.StatusOK, gin.H{
		"dias":          dias,
		"limite":        limite,
		"sem_resultado": semResultado,
		"tendencias":    tendencias,
	})
}
