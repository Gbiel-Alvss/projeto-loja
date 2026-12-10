package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	maxWebhookBodyBytes    int64 = 1 << 20 // 1 MB
	webhookReplayTolerance       = 5 * time.Minute
	ctxKeyWebhookRawBody         = "webhook_raw_body"
)

type PedidoWebhookInput struct {
	ExternalID    string
	Cliente       string
	Produto       string
	Quantidade    int
	ValorCentavos int64
	Status        string
	Provedor      string
}

func provedorWebhookSuportado(provedor string) bool {
	switch strings.ToLower(strings.TrimSpace(provedor)) {
	case "generic", "shopify", "woocommerce":
		return true
	default:
		return false
	}
}

func validarTimestampWebhook(raw string, agora time.Time) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	var ts time.Time
	if unixSec, err := strconv.ParseInt(raw, 10, 64); err == nil {
		ts = time.Unix(unixSec, 0).UTC()
	} else if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		ts = parsed.UTC()
	} else {
		return errors.New("timestamp de webhook malformado")
	}

	diff := agora.UTC().Sub(ts)
	if diff < 0 {
		diff = -diff
	}
	if diff > webhookReplayTolerance {
		return errors.New("timestamp de webhook fora da janela de tolerância")
	}
	return nil
}

func parseValorParaCentavos(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, errors.New("valor monetário vazio")
	}
	if strings.HasPrefix(s, "-") {
		return 0, errors.New("valor monetário não pode ser negativo")
	}
	s = strings.TrimPrefix(s, "+")
	s = strings.ReplaceAll(s, ",", ".")

	partes := strings.Split(s, ".")
	if len(partes) > 2 {
		return 0, fmt.Errorf("valor monetário inválido: %q", raw)
	}

	inteiroStr := partes[0]
	if inteiroStr == "" {
		inteiroStr = "0"
	}
	reais, err := strconv.ParseInt(inteiroStr, 10, 64)
	if err != nil || reais < 0 {
		return 0, fmt.Errorf("valor monetário inválido: %q", raw)
	}

	var centavos int64
	if len(partes) == 2 {
		frac := partes[1]
		if len(frac) == 0 {
			centavos = 0
		} else if len(frac) == 1 {
			c, err := strconv.ParseInt(frac, 10, 64)
			if err != nil || c < 0 {
				return 0, fmt.Errorf("valor monetário inválido: %q", raw)
			}
			centavos = c * 10
		} else {
			c, err := strconv.ParseInt(frac[:2], 10, 64)
			if err != nil || c < 0 {
				return 0, fmt.Errorf("valor monetário inválido: %q", raw)
			}
			centavos = c
		}
	}

	return reais*100 + centavos, nil
}

func normalizarStatusWebhook(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	switch s {
	case "", "PAID", "PROCESSING", "CONFIRMED", "CONFIRMADO":
		return "CONFIRMADO"
	case "EM_PREPARACAO", "PREPARING", "PENDING":
		return "EM_PREPARACAO"
	case "SHIPPED", "FULFILLED", "ENVIADO":
		return "ENVIADO"
	case "DELIVERED", "COMPLETED", "ENTREGUE":
		return "ENTREGUE"
	case "CANCELLED", "CANCELED", "REFUNDED", "CANCELADO":
		return "CANCELADO"
	default:
		return s
	}
}

func parseWebhookGeneric(rawBody []byte) (PedidoWebhookInput, error) {
	var p struct {
		ExternalID    string      `json:"external_id"`
		Cliente       string      `json:"cliente"`
		Produto       string      `json:"produto"`
		Quantidade    int         `json:"quantidade"`
		Valor         json.Number `json:"valor"`
		ValorCentavos *int64      `json:"valor_centavos"`
		Status        string      `json:"status"`
	}
	dec := json.NewDecoder(bytes.NewReader(rawBody))
	dec.UseNumber()
	if err := dec.Decode(&p); err != nil {
		return PedidoWebhookInput{}, fmt.Errorf("JSON inválido: %w", err)
	}
	extID := strings.TrimSpace(p.ExternalID)
	if extID == "" {
		return PedidoWebhookInput{}, errors.New("campo 'external_id' é obrigatório")
	}

	var centavos int64
	if p.ValorCentavos != nil {
		if *p.ValorCentavos < 0 {
			return PedidoWebhookInput{}, errors.New("valor_centavos deve ser >= 0")
		}
		centavos = *p.ValorCentavos
	} else if s := strings.TrimSpace(p.Valor.String()); s != "" {
		c, err := parseValorParaCentavos(s)
		if err != nil {
			return PedidoWebhookInput{}, err
		}
		centavos = c
	} else {
		return PedidoWebhookInput{}, errors.New("campo 'valor' ou 'valor_centavos' é obrigatório")
	}

	qtd := p.Quantidade
	if qtd <= 0 {
		qtd = 1
	}
	cliente := strings.TrimSpace(p.Cliente)
	if cliente == "" {
		cliente = "Cliente Webhook"
	}
	produto := strings.TrimSpace(p.Produto)
	if produto == "" {
		produto = "Pedido " + extID
	}

	return PedidoWebhookInput{
		ExternalID:    extID,
		Cliente:       cliente,
		Produto:       produto,
		Quantidade:    qtd,
		ValorCentavos: centavos,
		Status:        normalizarStatusWebhook(p.Status),
		Provedor:      "generic",
	}, nil
}

func parseWebhookShopify(rawBody []byte) (PedidoWebhookInput, error) {
	var p struct {
		ID                json.Number `json:"id"`
		TotalPrice        string      `json:"total_price"`
		FinancialStatus   string      `json:"financial_status"`
		FulfillmentStatus string      `json:"fulfillment_status"`
		Customer          struct {
			FirstName string `json:"first_name"`
			LastName  string `json:"last_name"`
			Email     string `json:"email"`
		} `json:"customer"`
		LineItems []struct {
			Title    string `json:"title"`
			Quantity int    `json:"quantity"`
		} `json:"line_items"`
	}
	dec := json.NewDecoder(bytes.NewReader(rawBody))
	dec.UseNumber()
	if err := dec.Decode(&p); err != nil {
		return PedidoWebhookInput{}, fmt.Errorf("JSON Shopify inválido: %w", err)
	}
	extID := strings.TrimSpace(p.ID.String())
	if extID == "" {
		return PedidoWebhookInput{}, errors.New("campo 'id' é obrigatório no webhook Shopify")
	}
	centavos, err := parseValorParaCentavos(p.TotalPrice)
	if err != nil {
		return PedidoWebhookInput{}, err
	}

	cliente := strings.TrimSpace(p.Customer.FirstName + " " + p.Customer.LastName)
	if cliente == "" {
		cliente = strings.TrimSpace(p.Customer.Email)
	}
	if cliente == "" {
		cliente = "Cliente Shopify"
	}
	produto := "Pedido Shopify #" + extID
	qtd := 1
	if len(p.LineItems) > 0 {
		if strings.TrimSpace(p.LineItems[0].Title) != "" {
			produto = strings.TrimSpace(p.LineItems[0].Title)
		}
		if p.LineItems[0].Quantity > 0 {
			qtd = p.LineItems[0].Quantity
		}
	}

	statusBruto := p.FinancialStatus
	if strings.TrimSpace(p.FulfillmentStatus) != "" {
		statusBruto = p.FulfillmentStatus
	}

	return PedidoWebhookInput{
		ExternalID:    "shopify-" + extID,
		Cliente:       cliente,
		Produto:       produto,
		Quantidade:    qtd,
		ValorCentavos: centavos,
		Status:        normalizarStatusWebhook(statusBruto),
		Provedor:      "shopify",
	}, nil
}

func parseWebhookWooCommerce(rawBody []byte) (PedidoWebhookInput, error) {
	var p struct {
		ID      json.Number `json:"id"`
		Total   string      `json:"total"`
		Status  string      `json:"status"`
		Billing struct {
			FirstName string `json:"first_name"`
			LastName  string `json:"last_name"`
			Email     string `json:"email"`
		} `json:"billing"`
		LineItems []struct {
			Name     string `json:"name"`
			Quantity int    `json:"quantity"`
		} `json:"line_items"`
	}
	dec := json.NewDecoder(bytes.NewReader(rawBody))
	dec.UseNumber()
	if err := dec.Decode(&p); err != nil {
		return PedidoWebhookInput{}, fmt.Errorf("JSON WooCommerce inválido: %w", err)
	}
	extID := strings.TrimSpace(p.ID.String())
	if extID == "" {
		return PedidoWebhookInput{}, errors.New("campo 'id' é obrigatório no webhook WooCommerce")
	}
	centavos, err := parseValorParaCentavos(p.Total)
	if err != nil {
		return PedidoWebhookInput{}, err
	}

	cliente := strings.TrimSpace(p.Billing.FirstName + " " + p.Billing.LastName)
	if cliente == "" {
		cliente = strings.TrimSpace(p.Billing.Email)
	}
	if cliente == "" {
		cliente = "Cliente WooCommerce"
	}
	produto := "Pedido WooCommerce #" + extID
	qtd := 1
	if len(p.LineItems) > 0 {
		if strings.TrimSpace(p.LineItems[0].Name) != "" {
			produto = strings.TrimSpace(p.LineItems[0].Name)
		}
		if p.LineItems[0].Quantity > 0 {
			qtd = p.LineItems[0].Quantity
		}
	}

	return PedidoWebhookInput{
		ExternalID:    "woo-" + extID,
		Cliente:       cliente,
		Produto:       produto,
		Quantidade:    qtd,
		ValorCentavos: centavos,
		Status:        normalizarStatusWebhook(p.Status),
		Provedor:      "woocommerce",
	}, nil
}

func parseWebhookPorProvedor(provedor string, rawBody []byte) (PedidoWebhookInput, error) {
	switch strings.ToLower(strings.TrimSpace(provedor)) {
	case "generic":
		return parseWebhookGeneric(rawBody)
	case "shopify":
		return parseWebhookShopify(rawBody)
	case "woocommerce":
		return parseWebhookWooCommerce(rawBody)
	default:
		return PedidoWebhookInput{}, fmt.Errorf("provedor de webhook não suportado: %s", provedor)
	}
}

func extrairAssinaturaWebhook(c *gin.Context, provedor string) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(provedor)) {
	case "generic":
		raw := strings.TrimSpace(c.GetHeader("X-Webhook-Signature"))
		raw = strings.TrimPrefix(strings.ToLower(raw), "sha256=")
		if raw == "" {
			return nil, errors.New("assinatura ausente")
		}
		return hex.DecodeString(raw)
	case "shopify":
		raw := strings.TrimSpace(c.GetHeader("X-Shopify-Hmac-Sha256"))
		if raw == "" {
			return nil, errors.New("assinatura ausente")
		}
		return base64.StdEncoding.DecodeString(raw)
	case "woocommerce":
		raw := strings.TrimSpace(c.GetHeader("X-Wc-Webhook-Signature"))
		if raw == "" {
			return nil, errors.New("assinatura ausente")
		}
		return base64.StdEncoding.DecodeString(raw)
	default:
		return nil, errors.New("provedor não suportado")
	}
}

func webhookHMACMiddleware(webhookSecrets map[string]string) gin.HandlerFunc {
	return func(c *gin.Context) {
		provedor := strings.ToLower(strings.TrimSpace(c.Param("provedor")))
		if !provedorWebhookSuportado(provedor) {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "Provedor de webhook não suportado"})
			return
		}

		tenantID := strings.TrimSpace(c.GetHeader("X-Tenant-ID"))
		if tenantID == "" {
			tenantID = defaultTenantID
		}
		secret := strings.TrimSpace(webhookSecrets[tenantID])
		if secret == "" {
			slog.Warn("webhook rejeitado: tenant sem segredo configurado", contextoReq(c, "tenant_id", tenantID, "provedor", provedor)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Assinatura inválida"})
			return
		}

		if err := validarTimestampWebhook(c.GetHeader("X-Webhook-Timestamp"), time.Now()); err != nil {
			slog.Warn("webhook rejeitado por timestamp inválido ou expirado", contextoReq(c, "tenant_id", tenantID, "provedor", provedor)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Timestamp de webhook inválido ou expirado"})
			return
		}

		assinaturaRecebida, err := extrairAssinaturaWebhook(c, provedor)
		if err != nil || len(assinaturaRecebida) == 0 {
			slog.Warn("assinatura de webhook ausente ou malformada", contextoReq(c, "tenant_id", tenantID, "provedor", provedor)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Assinatura inválida"})
			return
		}

		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxWebhookBodyBytes)
		rawBody, err := io.ReadAll(c.Request.Body)
		if err != nil {
			var maxBytesErr *http.MaxBytesError
			if errors.As(err, &maxBytesErr) {
				c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Payload do webhook excede o limite de 1 MB"})
				return
			}
			slog.Warn("falha ao ler rawBody do webhook", contextoReq(c, "tenant_id", tenantID, "provedor", provedor)...)
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "Corpo da requisição inválido"})
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewBuffer(rawBody))

		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(rawBody)
		esperado := mac.Sum(nil)

		if !hmac.Equal(assinaturaRecebida, esperado) {
			slog.Warn("assinatura HMAC de webhook inválida", contextoReq(c, "tenant_id", tenantID, "provedor", provedor)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Assinatura inválida"})
			return
		}

		c.Set("tenant_id", tenantID)
		c.Set(ctxKeyWebhookRawBody, rawBody)
		c.Request = c.Request.WithContext(contextoComTenantID(c.Request.Context(), tenantID))
		c.Next()
	}
}

// webhookPedidoHandler godoc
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
func (h *LojaHandler) webhookPedidoHandler(c *gin.Context) {
	provedor := strings.ToLower(strings.TrimSpace(c.Param("provedor")))
	rawVal, ok := c.Get(ctxKeyWebhookRawBody)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Payload do webhook ausente"})
		return
	}
	rawBody, _ := rawVal.([]byte)

	input, err := parseWebhookPorProvedor(provedor, rawBody)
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
		slog.Error("erro ao processar webhook de pedido", contextoReq(c, "provedor", provedor, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao processar webhook"})
		return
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
