package ia

import (
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"api_gin/internal/platform/httpx"
	"api_gin/internal/platform/tenant"

	"github.com/gin-gonic/gin"
)

func validarRegrasLoja(r *RegrasLoja) string {
	camposCurtos := []struct {
		nome  string
		valor string
	}{
		{"prazo_postagem", r.PrazoPostagem},
		{"emite_nota_fiscal", r.EmiteNotaFiscal},
		{"horario_atendimento", r.HorarioAtendimento},
		{"garantia_loja", r.GarantiaLoja},
		{"retirada_local", r.RetiradaLocal},
		{"tom_de_voz", r.TomDeVoz},
	}
	for _, c := range camposCurtos {
		if utf8.RuneCountInString(strings.TrimSpace(c.valor)) > MaxRunesRegraCurta {
			return "Campo '" + c.nome + "' excede o limite de 300 caracteres"
		}
	}
	if utf8.RuneCountInString(strings.TrimSpace(r.ObservacoesExtras)) > MaxRunesObservacoesLoja {
		return "Campo 'observacoes_extras' excede o limite de 2000 caracteres"
	}
	return ""
}

// ObterRegrasLojaHandler godoc
// @Summary      Obter regras de atendimento da loja
// @Description  Retorna as regras curtas da loja usadas pela IA no atendimento ao comprador. Requer perfil admin, marketing ou financeiro.
// @Tags         ia
// @Produce      json
// @Security     ApiKeyAuth
// @Success      200  {object}  RegrasLoja
// @Failure      401  {object}  map[string]string
// @Failure      403  {object}  map[string]string
// @Router       /ia/regras-loja [get]
func (h *Handler) ObterRegrasLojaHandler(c *gin.Context) {
	tenantID, err := tenant.ExigirTenantID(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Tenant não autorizado"})
		return
	}
	if h.agente == nil || h.agente.RegrasLoja == nil {
		c.JSON(http.StatusOK, RegrasLoja{TomDeVoz: TomDeVozPadrao})
		return
	}
	regras, err := h.agente.RegrasLoja.ObterRegras(c.Request.Context(), tenantID)
	if err != nil {
		slog.Error("erro ao obter regras da loja", httpx.ContextoReq(c, "tenant_id", tenantID, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao consultar regras da loja"})
		return
	}
	if regras == nil {
		c.JSON(http.StatusOK, RegrasLoja{TomDeVoz: TomDeVozPadrao})
		return
	}
	c.JSON(http.StatusOK, regras)
}

// SalvarRegrasLojaHandler godoc
// @Summary      Salvar regras de atendimento da loja
// @Description  Cria ou atualiza as regras curtas da loja (máx. 300 chars por campo curto e 2000 em observacoes_extras). Requer perfil admin ou marketing.
// @Tags         ia
// @Accept       json
// @Produce      json
// @Security     ApiKeyAuth
// @Param        regras  body      RegrasLoja  true  "Regras da loja"
// @Success      200     {object}  RegrasLoja
// @Failure      400     {object}  map[string]string
// @Failure      401     {object}  map[string]string
// @Failure      403     {object}  map[string]string
// @Router       /ia/regras-loja [put]
func (h *Handler) SalvarRegrasLojaHandler(c *gin.Context) {
	tenantID, err := tenant.ExigirTenantID(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Tenant não autorizado"})
		return
	}
	var req RegrasLoja
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.ResponderErroBindJSON(c, err)
		return
	}
	if msgErro := validarRegrasLoja(&req); msgErro != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": msgErro})
		return
	}

	req.TenantID = tenantID
	req.PrazoPostagem = strings.TrimSpace(req.PrazoPostagem)
	req.EmiteNotaFiscal = strings.TrimSpace(req.EmiteNotaFiscal)
	req.HorarioAtendimento = strings.TrimSpace(req.HorarioAtendimento)
	req.GarantiaLoja = strings.TrimSpace(req.GarantiaLoja)
	req.RetiradaLocal = strings.TrimSpace(req.RetiradaLocal)
	req.TomDeVoz = strings.TrimSpace(req.TomDeVoz)
	if req.TomDeVoz == "" {
		req.TomDeVoz = TomDeVozPadrao
	}
	req.ObservacoesExtras = strings.TrimSpace(req.ObservacoesExtras)

	if h.agente == nil || h.agente.RegrasLoja == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Armazenamento de regras não configurado"})
		return
	}
	salva, err := h.agente.RegrasLoja.SalvarRegras(c.Request.Context(), tenantID, req)
	if err != nil {
		slog.Error("erro ao salvar regras da loja", httpx.ContextoReq(c, "tenant_id", tenantID, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao salvar regras da loja"})
		return
	}
	c.JSON(http.StatusOK, salva)
}

// CopilotoRespostaHandler godoc
// @Summary      Gerar sugestão de resposta no Copiloto Multi-Canal
// @Description  Gera resposta para Shopee, Mercado Livre ou Loja Própria combinando ficha técnica ao vivo, regras da loja, autoaprendizado e guardrail determinístico de compliance. Requer perfil admin ou marketing.
// @Tags         ia
// @Accept       json
// @Produce      json
// @Security     ApiKeyAuth
// @Param        dados  body      CopilotoRespostaRequest  true  "Canal, item_id opcional e pergunta do cliente"
// @Success      200    {object}  ResultadoAtendimento
// @Failure      400    {object}  map[string]string
// @Failure      401    {object}  map[string]string
// @Failure      403    {object}  map[string]string
// @Failure      502    {object}  map[string]string
// @Router       /ia/copiloto-resposta [post]
func (h *Handler) CopilotoRespostaHandler(c *gin.Context) {
	tenantID, err := tenant.ExigirTenantID(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Tenant não autorizado"})
		return
	}
	var req CopilotoRespostaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.ResponderErroBindJSON(c, err)
		return
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.Pergunta)) > MaxRunesPerguntaCliente {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Campo 'pergunta' excede o limite de 1500 caracteres"})
		return
	}

	res, err := h.agente.GerarSugestaoAtendimento(c.Request.Context(), tenantID, req.Canal, req.ItemID, req.Pergunta)
	if err != nil {
		slog.Error("erro ao gerar resposta no copiloto", httpx.ContextoReq(c, "tenant_id", tenantID, "canal", req.Canal, "err", err)...)
		c.JSON(http.StatusBadGateway, gin.H{"error": "Não foi possível gerar sugestão no momento. Tente novamente."})
		return
	}
	c.JSON(http.StatusOK, res)
}

// CopilotoAprovarHandler godoc
// @Summary      Aprovar resposta do Copiloto e ensinar a IA
// @Description  Salva a resposta final (editada ou não) de forma assíncrona no autoaprendizado pgvector isolado por tenant. Requer perfil admin ou marketing.
// @Tags         ia
// @Accept       json
// @Produce      json
// @Security     ApiKeyAuth
// @Param        dados  body      CopilotoAprovarRequest  true  "Canal, item_id opcional, pergunta e resposta aprovada"
// @Success      200    {object}  map[string]any
// @Failure      400    {object}  map[string]string
// @Failure      401    {object}  map[string]string
// @Failure      403    {object}  map[string]string
// @Router       /ia/copiloto-resposta/aprovar [post]
func (h *Handler) CopilotoAprovarHandler(c *gin.Context) {
	tenantID, err := tenant.ExigirTenantID(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Tenant não autorizado"})
		return
	}
	var req CopilotoAprovarRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.ResponderErroBindJSON(c, err)
		return
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.Pergunta)) > MaxRunesPerguntaCliente {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Campo 'pergunta' excede o limite de 1500 caracteres"})
		return
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.Resposta)) > MaxRunesRespostaAprovar {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Campo 'resposta' excede o limite de 2000 caracteres"})
		return
	}

	comp := SanitizarComplianceMarketplace(req.Canal, req.Resposta)
	h.agente.RegistrarRespostaAprovadaAsync(tenantID, req.Canal, req.ItemID, req.Pergunta, comp.TextoFinal)

	c.JSON(http.StatusOK, gin.H{
		"status":              "aprendizado_agendado",
		"compliance_ajustado": comp.ComplianceAjustado,
		"compliance_motivos":  comp.Motivos,
		"resposta_final":      comp.TextoFinal,
	})
}
