package pedidos

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"api_gin/internal/platform/httpx"
	"api_gin/internal/platform/metrics"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
	metrics *metrics.LojaMetrics
}

func NovoHandler(service *Service, m *metrics.LojaMetrics) *Handler {
	if m == nil {
		m = metrics.Default
	}
	return &Handler{service: service, metrics: m}
}

// FaturamentoHandler godoc
// @Summary      Consultar faturamento
// @Description  Retorna quantidade de pedidos ativos e valor total faturado em centavos.
// @Tags         financeiro
// @Produce      json
// @Security     ApiKeyAuth
// @Success      200  {object}  FaturamentoResponse
// @Failure      401  {object}  map[string]string
// @Router       /faturamento [get]
func (h *Handler) FaturamentoHandler(c *gin.Context) {
	c.JSON(http.StatusOK, h.service.ObterFaturamento(c.Request.Context()))
}

// CriarPedidoHandler godoc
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
func (h *Handler) CriarPedidoHandler(c *gin.Context) {
	var payload PlataformaPedidoPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		httpx.ResponderErroBindJSON(c, err)
		return
	}

	transacao, err := payload.ParaPedido()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	recibo, err := h.service.ProcessarPedido(c.Request.Context(), transacao)
	if err != nil {
		slog.Error("erro ao processar pedido", httpx.ContextoReq(c, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao processar pedido"})
		return
	}
	c.JSON(http.StatusCreated, recibo)
}

// ListarPedidosHandler godoc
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
func (h *Handler) ListarPedidosHandler(c *gin.Context) {
	idParam := c.Query("id")

	if idParam == "" {
		page := PaginaPadrao
		if rawPage := c.Query("page"); rawPage != "" {
			p, ok := httpx.ParseIDParam(rawPage)
			if !ok {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Parâmetro 'page' inválido"})
				return
			}
			page = int(p)
		}

		limit := LimitePadraoPedidos
		if rawLimit := c.Query("limit"); rawLimit != "" {
			l, ok := httpx.ParseIDParam(rawLimit)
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
			slog.Error("erro ao listar pedidos", httpx.ContextoReq(c, "err", err)...)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao listar pedidos"})
			return
		}

		c.Header("X-Page", strconv.Itoa(aplicado.Page))
		c.Header("X-Limit", strconv.Itoa(aplicado.Limit))
		c.Header("X-Total-Count", strconv.FormatInt(total, 10))
		c.JSON(http.StatusOK, pedidos)
		return
	}

	idNum, ok := httpx.ParseIDParam(idParam)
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
		slog.Error("erro ao buscar pedido", httpx.ContextoReq(c, "pedido_id", idNum, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao buscar pedido"})
		return
	}
	c.JSON(http.StatusOK, pedido)
}

// AtualizarStatusPedidoHandler godoc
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
func (h *Handler) AtualizarStatusPedidoHandler(c *gin.Context) {
	id, ok := httpx.ParseIDParam(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
		return
	}

	var req AtualizarStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.ResponderErroBindJSON(c, err)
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
			slog.Error("erro ao atualizar status do pedido", httpx.ContextoReq(c, "pedido_id", id, "err", err)...)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao atualizar pedido"})
		}
		return
	}

	c.JSON(http.StatusOK, pedido)
}

// RemoverPedidoHandler godoc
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
func (h *Handler) RemoverPedidoHandler(c *gin.Context) {
	id, ok := httpx.ParseIDParam(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
		return
	}

	if err := h.service.RemoverPedido(c.Request.Context(), id); err != nil {
		if errors.Is(err, ErrPedidoNaoEncontrado) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Pedido não encontrado"})
			return
		}
		slog.Error("erro ao remover pedido", httpx.ContextoReq(c, "pedido_id", id, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao remover pedido"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":   "Pedido removido com sucesso",
		"pedido_id": id,
	})
}

// RegistrarEventoPedidoHandler godoc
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
func (h *Handler) RegistrarEventoPedidoHandler(c *gin.Context) {
	var req EventoPedidoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.ResponderErroBindJSON(c, err)
		return
	}

	pedido, duplicado, err := h.service.ProcessarPedidoSDK(c.Request.Context(), req)
	if err != nil {
		slog.Error("erro ao processar evento de pedido do SDK", httpx.ContextoReq(c, "err", err)...)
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

// WebhookPedidoHandler godoc
// @Summary      Receber webhook de pedido
// @Description  Autentica via HMAC-SHA256 em tempo constante (generic: X-Webhook-Signature hex, shopify: X-Shopify-Hmac-Sha256 base64, woocommerce: X-Wc-Webhook-Signature base64) e registra/atualiza pedido do tenant.
// @Tags         webhooks
// @Accept       json
// @Produce      json
// @Param        provedor                  path    string  true   "Provedor do webhook (generic, shopify, woocommerce)"
// @Param        X-Tenant-ID               header  string  false  "Identificador do tenant (padrão: default)"
// @Param        X-Webhook-Signature       header  string  false  "Assinatura HMAC-SHA256 hex (generic)"
// @Param        X-Shopify-Hmac-Sha256     header  string  false  "Assinatura HMAC-SHA256 base64 (shopify)"
// @Param        X-Wc-Webhook-Signature    header  string  false  "Assinatura HMAC-SHA256 base64 (woocommerce)"
// @Param        X-Webhook-Timestamp       header  string  false  "Timestamp opcional (Unix segundos ou RFC3339) para proteção contra replay"
// @Success      201                       {object}  ReciboResposta
// @Success      200                       {object}  map[string]any
// @Failure      400                       {object}  map[string]string
// @Failure      401                       {object}  map[string]string
// @Failure      429                       {object}  map[string]string
// @Router       /webhooks/pedidos/{provedor} [post]
func (h *Handler) WebhookPedidoHandler(c *gin.Context) {
	provedor := strings.ToLower(strings.TrimSpace(c.Param("provedor")))
	rawVal, ok := c.Get(ctxKeyWebhookRawBody)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Payload do webhook ausente"})
		return
	}
	rawBody, _ := rawVal.([]byte)

	input, err := ParseWebhookPorProvedor(provedor, rawBody)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	pedido, acao, err := h.service.ProcessarPedidoWebhook(c.Request.Context(), input)
	if err != nil {
		if errors.Is(err, ErrStatusInvalido) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		slog.Error("erro ao processar webhook de pedido", httpx.ContextoReq(c, "provedor", provedor, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao processar webhook"})
		return
	}

	if acao == "duplicado" {
		h.metrics.IncWebhookDuplicado()
	} else {
		h.metrics.IncWebhookProcessado()
	}

	httpStatus := http.StatusOK
	if acao == "criado" {
		httpStatus = http.StatusCreated
	}
	c.JSON(httpStatus, gin.H{
		"status": acao,
		"pedido": pedido,
	})
}
