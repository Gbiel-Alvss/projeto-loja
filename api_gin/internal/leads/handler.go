package leads

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NovoHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// CriarLeadPublicoHandler godoc
// @Summary Captura lead público da landing page
// @Description Recebe solicitação de demonstração da landing page com honeypot, consentimento LGPD, rate limit por IP e deduplicação suave por e-mail.
// @Tags Leads
// @Accept json
// @Produce json
// @Param payload body CriarLeadRequest true "Dados do lead"
// @Success 201 {object} map[string]any
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]string
// @Failure 413 {object} map[string]string
// @Failure 429 {object} map[string]string
// @Router /public/leads [post]
func (h *Handler) CriarLeadPublicoHandler(c *gin.Context) {
	var req CriarLeadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) || strings.Contains(strings.ToLower(err.Error()), "request body too large") {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Payload excede o limite máximo de 16 KB"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSON inválido"})
		return
	}

	res, err := h.service.CapturarLeadPublico(c.Request.Context(), req, c.ClientIP())
	if err != nil {
		if errors.Is(err, ErrTurnstileIndisponivel) {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"error": "Serviço de verificação de segurança temporariamente indisponível. Tente novamente em instantes.",
			})
			return
		}
		if errors.Is(err, ErrTurnstileObrigatorio) || errors.Is(err, ErrTurnstileInvalido) {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "Verificação de segurança inválida. Recarregue e tente novamente.",
			})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if res.Honeypot {
		c.JSON(http.StatusCreated, gin.H{
			"status":   "recebido",
			"mensagem": "Solicitação recebida com sucesso.",
		})
		return
	}

	if res.Duplicado {
		c.JSON(http.StatusOK, gin.H{
			"status":   "ja_recebido",
			"mensagem": "Já recebemos sua solicitação recentemente. Nossa equipe entrará em contato em breve.",
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"status":   "criado",
		"id":       res.Lead.ID,
		"mensagem": "Solicitação recebida com sucesso. Nossa equipe entrará em contato em breve.",
	})
}

// ListarLeadsAdminHandler godoc
// @Summary Lista leads comerciais (restrito ao dono da plataforma)
// @Description Lista leads ordenados por criado_em DESC com filtro opcional de status e paginação. Requer admin no tenant LEADS_OWNER_TENANT_ID.
// @Tags Leads
// @Produce json
// @Security BearerAuth
// @Param status query string false "Filtrar por status (novo, em_contato, qualificado, convertido, descartado)"
// @Param page query int false "Página (padrão 1)"
// @Param limit query int false "Itens por página (padrão 20, máximo 100)"
// @Success 200 {object} ListarLeadsResponse
// @Failure 400 {object} map[string]string
// @Failure 401 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Router /admin/leads [get]
func (h *Handler) ListarLeadsAdminHandler(c *gin.Context) {
	status := strings.TrimSpace(c.Query("status"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	resp, err := h.service.ListarLeads(c.Request.Context(), status, page, limit)
	if err != nil {
		if errors.Is(err, ErrStatusInvalido) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao listar leads"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// AtualizarStatusLeadHandler godoc
// @Summary Atualiza o status de um lead comercial (restrito ao dono da plataforma)
// @Description Atualiza o status de um lead para novo, em_contato, qualificado, convertido ou descartado.
// @Tags Leads
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID do lead"
// @Param payload body AtualizarStatusLeadRequest true "Novo status"
// @Success 200 {object} Lead
// @Failure 400 {object} map[string]string
// @Failure 401 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Router /admin/leads/{id}/status [patch]
func (h *Handler) AtualizarStatusLeadHandler(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de lead inválido"})
		return
	}

	var req AtualizarStatusLeadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Informe o campo 'status'"})
		return
	}

	atualizado, err := h.service.AtualizarStatus(c.Request.Context(), id, req.Status)
	if err != nil {
		if errors.Is(err, ErrStatusInvalido) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrLeadNaoEncontrado) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Lead não encontrado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao atualizar status do lead"})
		return
	}
	c.JSON(http.StatusOK, atualizado)
}
