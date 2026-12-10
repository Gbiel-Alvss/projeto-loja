package analytics

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"api_gin/internal/platform/httpx"
	"api_gin/internal/platform/tenant"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NovoHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegistrarEventoBuscaHandler godoc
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
func (h *Handler) RegistrarEventoBuscaHandler(c *gin.Context) {
	tenantID, err := tenant.ExigirTenantID(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Tenant não autorizado"})
		return
	}

	var req EventoBuscaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.ResponderErroBindJSON(c, err)
		return
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.Termo)) > MaxRunesTermoBusca {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Campo 'termo' excede o limite de 100 caracteres"})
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

// TendenciasBuscaHandler godoc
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
func (h *Handler) TendenciasBuscaHandler(c *gin.Context) {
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
		slog.Error("erro ao consultar tendências de busca", httpx.ContextoReq(c, "err", err)...)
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

// RelatorioExecutivoHandler godoc
// @Summary      Gerar relatório executivo consolidado
// @Description  Retorna KPIs de vendas em centavos, receita por canal, série diária e resumo de buscas do tenant. Requer perfil admin.
// @Tags         analytics
// @Produce      json
// @Security     ApiKeyAuth
// @Param        dias  query     int  false  "Janela de dias para análise (1 a 90, padrão 30)"
// @Success      200   {object}  RelatorioExecutivoResponse
// @Failure      400   {object}  map[string]string
// @Failure      401   {object}  map[string]string
// @Failure      403   {object}  map[string]string
// @Failure      500   {object}  map[string]string
// @Router       /analytics/relatorio [get]
func (h *Handler) RelatorioExecutivoHandler(c *gin.Context) {
	dias := 30
	if rawDias := strings.TrimSpace(c.Query("dias")); rawDias != "" {
		parsed, err := strconv.Atoi(rawDias)
		if err != nil || parsed < 1 || parsed > 90 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Parâmetro 'dias' deve ser um inteiro entre 1 e 90"})
			return
		}
		dias = parsed
	}

	relatorio, err := h.service.GerarRelatorioExecutivo(c.Request.Context(), dias)
	if err != nil {
		slog.Error("erro ao gerar relatório executivo", httpx.ContextoReq(c, "dias", dias, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao gerar relatório executivo"})
		return
	}

	c.JSON(http.StatusOK, relatorio)
}
