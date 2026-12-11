package marketplaces

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"api_gin/internal/platform/crypto"
	"api_gin/internal/platform/httpx"
	"api_gin/internal/platform/metrics"
	"api_gin/internal/platform/tenant"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Handler struct {
	repo         *Repository
	ingestor     PedidoIngestor
	sugestor     SugestorPerguntaIA
	metrics      *metrics.LojaMetrics
	MLClient     *MLClient
	ShopeeClient *ShopeeClient
}

func NovoHandler(repo *Repository, ingestor PedidoIngestor, sugestor SugestorPerguntaIA, m *metrics.LojaMetrics) *Handler {
	if m == nil {
		m = metrics.Default
	}
	return &Handler{
		repo:         repo,
		ingestor:     ingestor,
		sugestor:     sugestor,
		metrics:      m,
		MLClient:     NovoMLClientDoAmbiente(),
		ShopeeClient: NovoShopeeClientDoAmbiente(),
	}
}

func (h *Handler) obterTokenAcessoValido(ctx context.Context, conexao MarketplaceConexao) (string, MarketplaceConexao, error) {
	chave, err := crypto.ChaveCriptografiaAtiva()
	if err != nil {
		return "", conexao, err
	}
	accessToken, err := crypto.DecryptToken(conexao.AccessTokenEnc, chave)
	if err != nil {
		return "", conexao, err
	}
	if conexao.ExpiresAt != nil && time.Now().UTC().After(conexao.ExpiresAt.Add(-2*time.Minute)) && conexao.RefreshTokenEnc != "" {
		refreshToken, decErr := crypto.DecryptToken(conexao.RefreshTokenEnc, chave)
		if decErr == nil && refreshToken != "" {
			var novos OAuthTokens
			var refErr error
			if conexao.Provedor == ProvedorMercadoLivre {
				novos, refErr = h.MLClient.RenovarToken(ctx, refreshToken)
			} else if conexao.Provedor == ProvedorShopee {
				novos, refErr = h.ShopeeClient.RenovarToken(ctx, refreshToken, conexao.SellerID)
			}
			if refErr == nil && novos.AccessToken != "" {
				encAcc, errAcc := crypto.EncryptToken(novos.AccessToken, chave)
				if errAcc == nil {
					conexao.AccessTokenEnc = encAcc
					if novos.RefreshToken != "" {
						if encRef, errRef := crypto.EncryptToken(novos.RefreshToken, chave); errRef == nil {
							conexao.RefreshTokenEnc = encRef
						}
					}
					if novos.ExpiresInSec > 0 {
						exp := time.Now().UTC().Add(time.Duration(novos.ExpiresInSec) * time.Second)
						conexao.ExpiresAt = &exp
					}
					if salva, errSave := h.repo.SalvarConexao(ctx, conexao); errSave == nil {
						conexao = salva
					}
					return novos.AccessToken, conexao, nil
				}
			}
		}
	}
	return accessToken, conexao, nil
}

// OAuthURLHandler godoc
// @Summary      Gerar URL OAuth de marketplace
// @Description  Gera a URL de autorização OAuth do Mercado Livre ou Shopee com state assinado HMAC anti-CSRF contendo o tenant_id. Requer perfil admin.
// @Tags         marketplaces
// @Produce      json
// @Security     ApiKeyAuth
// @Param        provedor  path      string  true  "Provedor (mercado_livre ou shopee)"
// @Success      200       {object}  map[string]string
// @Failure      400       {object}  map[string]string
// @Failure      401       {object}  map[string]string
// @Failure      403       {object}  map[string]string
// @Failure      500       {object}  map[string]string
// @Router       /integracoes/marketplace/{provedor}/oauth-url [get]
func (h *Handler) OAuthURLHandler(c *gin.Context) {
	provedor := strings.ToLower(strings.TrimSpace(c.Param("provedor")))
	if !ProvedorSuportado(provedor) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Provedor não suportado; use mercado_livre ou shopee"})
		return
	}
	tenantID, err := tenant.ExigirTenantID(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Tenant não autorizado"})
		return
	}
	chave, err := crypto.ChaveCriptografiaAtiva()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Chave de criptografia não configurada"})
		return
	}
	state, err := GerarOAuthState(tenantID, provedor, chave, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao gerar state OAuth"})
		return
	}

	var authURL string
	if provedor == ProvedorMercadoLivre {
		authURL = h.MLClient.OAuthURL(state)
	} else {
		authURL = h.ShopeeClient.OAuthURL(state)
	}

	c.JSON(http.StatusOK, gin.H{"url": authURL, "state": state})
}

// OAuthCallbackHandler godoc
// @Summary      Callback OAuth de marketplace
// @Description  Valida o state assinado HMAC anti-CSRF, troca o code por tokens via API do marketplace, criptografa em AES-256-GCM e persiste a conexão do tenant.
// @Tags         marketplaces
// @Produce      json
// @Param        provedor  path      string  true   "Provedor (mercado_livre ou shopee)"
// @Param        code      query     string  true   "Código de autorização OAuth"
// @Param        state     query     string  true   "State assinado HMAC"
// @Param        shop_id   query     string  false  "ID da loja (Shopee)"
// @Success      200       {object}  map[string]any
// @Failure      400       {object}  map[string]string
// @Failure      401       {object}  map[string]string
// @Failure      502       {object}  map[string]string
// @Router       /integracoes/marketplace/{provedor}/callback [get]
func (h *Handler) OAuthCallbackHandler(c *gin.Context) {
	provedor := strings.ToLower(strings.TrimSpace(c.Param("provedor")))
	if !ProvedorSuportado(provedor) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Provedor não suportado"})
		return
	}
	code := strings.TrimSpace(c.Query("code"))
	state := strings.TrimSpace(c.Query("state"))
	if code == "" || state == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Parâmetros 'code' e 'state' são obrigatórios"})
		return
	}
	chave, err := crypto.ChaveCriptografiaAtiva()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Chave de criptografia não configurada"})
		return
	}
	tenantID, err := ValidarOAuthState(state, provedor, chave, time.Now())
	if err != nil {
		slog.Warn("callback OAuth rejeitado por state inválido/expirado", httpx.ContextoReq(c, "provedor", provedor)...)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "State OAuth inválido ou expirado"})
		return
	}

	var tokens OAuthTokens
	if provedor == ProvedorMercadoLivre {
		tokens, err = h.MLClient.TrocarCodigo(c.Request.Context(), code)
	} else {
		tokens, err = h.ShopeeClient.TrocarCodigo(c.Request.Context(), code, strings.TrimSpace(c.Query("shop_id")))
	}
	if err != nil {
		slog.Error("falha na troca de código OAuth do marketplace", httpx.ContextoReq(c, "provedor", provedor, "tenant_id", tenantID, "err", err)...)
		c.JSON(http.StatusBadGateway, gin.H{"error": "Falha ao autenticar com o marketplace"})
		return
	}

	encAccess, err := crypto.EncryptToken(tokens.AccessToken, chave)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao criptografar credenciais"})
		return
	}
	encRefresh := ""
	if tokens.RefreshToken != "" {
		encRefresh, err = crypto.EncryptToken(tokens.RefreshToken, chave)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao criptografar credenciais"})
			return
		}
	}

	var exp *time.Time
	if tokens.ExpiresInSec > 0 {
		t := time.Now().UTC().Add(time.Duration(tokens.ExpiresInSec) * time.Second)
		exp = &t
	}

	ctxTenant := tenant.ContextoComTenantID(c.Request.Context(), tenantID)
	conexao, err := h.repo.SalvarConexao(ctxTenant, MarketplaceConexao{
		TenantID:        tenantID,
		Provedor:        provedor,
		SellerID:        tokens.SellerID,
		AccessTokenEnc:  encAccess,
		RefreshTokenEnc: encRefresh,
		ExpiresAt:       exp,
		Ativo:           true,
	})
	if err != nil {
		slog.Error("falha ao salvar conexão marketplace", httpx.ContextoReq(c, "provedor", provedor, "tenant_id", tenantID, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao salvar conexão"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     "conectado",
		"provedor":   conexao.Provedor,
		"seller_id":  conexao.SellerID,
		"expires_at": conexao.ExpiresAt,
	})
}

// StatusHandler godoc
// @Summary      Status das conexões de marketplaces
// @Description  Lista o status de conexão do Mercado Livre e da Shopee para o tenant autenticado (sem expor tokens). Requer perfil admin ou marketing.
// @Tags         marketplaces
// @Produce      json
// @Security     ApiKeyAuth
// @Success      200  {array}   MarketplaceStatusItem
// @Failure      401  {object}  map[string]string
// @Failure      403  {object}  map[string]string
// @Router       /integracoes/marketplace/status [get]
func (h *Handler) StatusHandler(c *gin.Context) {
	conexoes, err := h.repo.ListarConexoes(c.Request.Context())
	if err != nil {
		slog.Error("erro ao listar status de marketplaces", httpx.ContextoReq(c, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao consultar integrações"})
		return
	}

	porProvedor := make(map[string]MarketplaceConexao, len(conexoes))
	for _, cx := range conexoes {
		porProvedor[cx.Provedor] = cx
	}

	resposta := make([]MarketplaceStatusItem, 0, 2)
	for _, prov := range []string{ProvedorMercadoLivre, ProvedorShopee} {
		if cx, ok := porProvedor[prov]; ok && cx.Ativo {
			resposta = append(resposta, MarketplaceStatusItem{
				Provedor:  prov,
				Conectado: true,
				SellerID:  cx.SellerID,
				ExpiresAt: cx.ExpiresAt,
			})
		} else {
			resposta = append(resposta, MarketplaceStatusItem{
				Provedor:  prov,
				Conectado: false,
			})
		}
	}
	c.JSON(http.StatusOK, resposta)
}

// SincronizarHandler godoc
// @Summary      Sincronizar pedidos recentes do marketplace
// @Description  Busca pedidos recentes da conta conectada (renovando token se expirado) e importa de forma idempotente por (tenant_id, external_id). Requer perfil admin.
// @Tags         marketplaces
// @Produce      json
// @Security     ApiKeyAuth
// @Param        provedor  path      string  true  "Provedor (mercado_livre ou shopee)"
// @Success      200       {object}  map[string]any
// @Failure      400       {object}  map[string]string
// @Failure      401       {object}  map[string]string
// @Failure      403       {object}  map[string]string
// @Failure      404       {object}  map[string]string
// @Router       /integracoes/marketplace/{provedor}/sincronizar [post]
func (h *Handler) SincronizarHandler(c *gin.Context) {
	provedor := strings.ToLower(strings.TrimSpace(c.Param("provedor")))
	if !ProvedorSuportado(provedor) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Provedor não suportado"})
		return
	}

	conexao, err := h.repo.BuscarConexao(c.Request.Context(), provedor)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Conta de marketplace não conectada para este tenant"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao consultar conexão"})
		return
	}

	accessToken, conexao, err := h.obterTokenAcessoValido(c.Request.Context(), conexao)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao obter credenciais da conexão"})
		return
	}

	var lista []PedidoWebhookInput
	if provedor == ProvedorMercadoLivre {
		lista, err = h.MLClient.ListarPedidosRecentes(c.Request.Context(), accessToken, conexao.SellerID)
	} else {
		lista, err = h.ShopeeClient.ListarPedidosRecentes(c.Request.Context(), accessToken, conexao.SellerID)
	}
	if err != nil {
		slog.Error("erro ao sincronizar pedidos do marketplace", httpx.ContextoReq(c, "provedor", provedor, "err", err)...)
		c.JSON(http.StatusBadGateway, gin.H{"error": "Falha ao consultar pedidos no marketplace"})
		return
	}

	importados, duplicados, atualizados := 0, 0, 0
	for _, in := range lista {
		_, acao, errProc := h.ingestor.ProcessarPedidoMarketplace(c.Request.Context(), in)
		if errProc != nil {
			continue
		}
		switch acao {
		case "criado":
			importados++
		case "duplicado":
			duplicados++
		case "atualizado":
			atualizados++
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"provedor":    provedor,
		"importados":  importados,
		"atualizados": atualizados,
		"duplicados":  duplicados,
	})
}

// WebhookMercadoLivreHandler godoc
// @Summary      Webhook oficial do Mercado Livre
// @Description  Recebe notificações de orders_v2 e questions, resolve o tenant_id pelo user_id (seller_id) cadastrado e processa idempotentemente.
// @Tags         marketplaces
// @Accept       json
// @Produce      json
// @Success      200  {object}  map[string]any
// @Failure      400  {object}  map[string]string
// @Router       /webhooks/marketplace/mercado_livre [post]
func (h *Handler) WebhookMercadoLivreHandler(c *gin.Context) {
	var payload struct {
		Topic    string      `json:"topic"`
		Resource string      `json:"resource"`
		UserID   json.Number `json:"user_id"`
	}
	dec := json.NewDecoder(c.Request.Body)
	dec.UseNumber()
	if err := dec.Decode(&payload); err != nil {
		httpx.ResponderErroBindJSON(c, err)
		return
	}
	sellerID := strings.TrimSpace(payload.UserID.String())
	if sellerID == "" || strings.TrimSpace(payload.Topic) == "" || strings.TrimSpace(payload.Resource) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Campos 'topic', 'resource' e 'user_id' são obrigatórios"})
		return
	}

	conexao, err := h.repo.BuscarConexaoPorSeller(c.Request.Context(), ProvedorMercadoLivre, sellerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusOK, gin.H{"status": "ignorado", "motivo": "seller não conectado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao resolver tenant"})
		return
	}

	ctxTenant := tenant.ContextoComTenantID(c.Request.Context(), conexao.TenantID)
	accessToken, _, err := h.obterTokenAcessoValido(ctxTenant, conexao)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao obter token do marketplace"})
		return
	}

	switch strings.ToLower(strings.TrimSpace(payload.Topic)) {
	case "orders_v2":
		input, err := h.MLClient.BuscarPedido(ctxTenant, accessToken, payload.Resource)
		if err != nil {
			slog.Error("erro ao buscar pedido no webhook ML", httpx.ContextoReq(c, "tenant_id", conexao.TenantID, "err", err)...)
			c.JSON(http.StatusBadGateway, gin.H{"error": "Falha ao consultar pedido no Mercado Livre"})
			return
		}
		pedido, acao, err := h.ingestor.ProcessarPedidoMarketplace(ctxTenant, input)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao processar pedido do Mercado Livre"})
			return
		}
		if acao == "duplicado" {
			h.metrics.IncWebhookDuplicado()
		} else {
			h.metrics.IncWebhookProcessado()
		}
		c.JSON(http.StatusOK, gin.H{"status": acao, "pedido": pedido})

	case "questions":
		q, err := h.MLClient.BuscarPergunta(ctxTenant, accessToken, payload.Resource)
		if err != nil {
			slog.Error("erro ao buscar pergunta no webhook ML", httpx.ContextoReq(c, "tenant_id", conexao.TenantID, "err", err)...)
			c.JSON(http.StatusBadGateway, gin.H{"error": "Falha ao consultar pergunta no Mercado Livre"})
			return
		}
		var sug SugestaoAtendimentoML
		if h.sugestor != nil {
			sug = h.sugestor.SugerirAtendimentoML(ctxTenant, q.ItemID, q.Texto)
		}
		salva, duplicada, err := h.repo.SalvarPerguntaIdempotente(ctxTenant, MarketplacePergunta{
			TenantID:           conexao.TenantID,
			Provedor:           ProvedorMercadoLivre,
			ExternalQuestionID: q.ID,
			ItemID:             q.ItemID,
			Pergunta:           q.Texto,
			SugestaoIA:         sug.Texto,
			Confianca:          sug.Confianca,
			ComplianceAjustado: sug.ComplianceAjustado,
			ComplianceMotivos:  sug.ComplianceMotivos,
			ProdutoResumo:      sug.ProdutoResumo,
			Status:             "pendente",
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao salvar pergunta"})
			return
		}
		statusResp := "criada"
		if duplicada {
			statusResp = "duplicada"
		}
		c.JSON(http.StatusOK, gin.H{"status": statusResp, "pergunta": salva})

	default:
		c.JSON(http.StatusOK, gin.H{"status": "ignorado", "topic": payload.Topic})
	}
}

// WebhookShopeeHandler godoc
// @Summary      Webhook oficial da Shopee
// @Description  Valida assinatura HMAC-SHA256 em tempo constante, resolve o tenant_id pelo shop_id cadastrado e importa o pedido idempotentemente.
// @Tags         marketplaces
// @Accept       json
// @Produce      json
// @Param        Authorization  header  string  true  "Assinatura HMAC-SHA256 da Shopee"
// @Success      200            {object}  map[string]any
// @Failure      400            {object}  map[string]string
// @Failure      401            {object}  map[string]string
// @Router       /webhooks/marketplace/shopee [post]
func (h *Handler) WebhookShopeeHandler(c *gin.Context) {
	rawBody, err := io.ReadAll(c.Request.Body)
	if err != nil {
		httpx.ResponderErroBindJSON(c, err)
		return
	}
	assinatura := strings.TrimSpace(c.GetHeader("Authorization"))
	if assinatura == "" {
		assinatura = strings.TrimSpace(c.GetHeader("X-Shopee-Signature"))
	}
	scheme := "https"
	if c.Request.TLS == nil {
		scheme = "http"
	}
	urlCompleta := scheme + "://" + c.Request.Host + c.Request.RequestURI
	if !h.ShopeeClient.ValidarAssinaturaWebhook(rawBody, assinatura, urlCompleta) {
		slog.Warn("assinatura HMAC Shopee inválida", httpx.ContextoReq(c)...)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Assinatura inválida"})
		return
	}

	var payload struct {
		ShopID json.Number `json:"shop_id"`
		Data   struct {
			OrderSN string `json:"ordersn"`
			Status  string `json:"status"`
		} `json:"data"`
	}
	dec := json.NewDecoder(bytes.NewReader(rawBody))
	dec.UseNumber()
	if err := dec.Decode(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSON inválido"})
		return
	}
	shopID := strings.TrimSpace(payload.ShopID.String())
	orderSN := strings.TrimSpace(payload.Data.OrderSN)
	if shopID == "" || orderSN == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Campos 'shop_id' e 'data.ordersn' são obrigatórios"})
		return
	}

	conexao, err := h.repo.BuscarConexaoPorSeller(c.Request.Context(), ProvedorShopee, shopID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusOK, gin.H{"status": "ignorado", "motivo": "loja não conectada"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao resolver tenant"})
		return
	}

	ctxTenant := tenant.ContextoComTenantID(c.Request.Context(), conexao.TenantID)
	accessToken, _, err := h.obterTokenAcessoValido(ctxTenant, conexao)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao obter token Shopee"})
		return
	}

	input, err := h.ShopeeClient.BuscarPedido(ctxTenant, accessToken, shopID, orderSN)
	if err != nil {
		slog.Error("erro ao buscar pedido no webhook Shopee", httpx.ContextoReq(c, "tenant_id", conexao.TenantID, "err", err)...)
		c.JSON(http.StatusBadGateway, gin.H{"error": "Falha ao consultar pedido na Shopee"})
		return
	}
	pedido, acao, err := h.ingestor.ProcessarPedidoMarketplace(ctxTenant, input)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao processar pedido Shopee"})
		return
	}
	if acao == "duplicado" {
		h.metrics.IncWebhookDuplicado()
	} else {
		h.metrics.IncWebhookProcessado()
	}
	c.JSON(http.StatusOK, gin.H{"status": acao, "pedido": pedido})
}

// ListarPerguntasHandler godoc
// @Summary      Listar perguntas de anúncios de marketplaces
// @Description  Retorna as perguntas recebidas (ex.: Mercado Livre) com a sugestão gerada pelo RAG do tenant. Requer perfil admin ou marketing.
// @Tags         marketplaces
// @Produce      json
// @Security     ApiKeyAuth
// @Param        status  query     string  false  "Filtro opcional de status (pendente, respondida, descartada)"
// @Success      200     {array}   MarketplacePergunta
// @Failure      401     {object}  map[string]string
// @Failure      403     {object}  map[string]string
// @Router       /marketplace/perguntas [get]
func (h *Handler) ListarPerguntasHandler(c *gin.Context) {
	status := strings.TrimSpace(c.Query("status"))
	lista, err := h.repo.ListarPerguntas(c.Request.Context(), status)
	if err != nil {
		slog.Error("erro ao listar perguntas de marketplace", httpx.ContextoReq(c, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao listar perguntas"})
		return
	}
	if lista == nil {
		lista = []MarketplacePergunta{}
	}
	c.JSON(http.StatusOK, lista)
}

// AprovarPerguntaHandler godoc
// @Summary      Aprovar e enviar resposta de pergunta do Mercado Livre
// @Description  Envia a resposta final (editável) para a API do Mercado Livre usando o token do tenant e marca a pergunta como respondida. Requer perfil admin ou marketing.
// @Tags         marketplaces
// @Accept       json
// @Produce      json
// @Security     ApiKeyAuth
// @Param        id        path      int                     true  "ID interno da pergunta"
// @Param        resposta  body      AprovarPerguntaRequest  true  "Resposta final aprovada"
// @Success      200       {object}  MarketplacePergunta
// @Failure      400       {object}  map[string]string
// @Failure      401       {object}  map[string]string
// @Failure      403       {object}  map[string]string
// @Failure      404       {object}  map[string]string
// @Router       /marketplace/perguntas/{id}/aprovar [post]
func (h *Handler) AprovarPerguntaHandler(c *gin.Context) {
	id, ok := httpx.ParseIDParam(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de pergunta inválido"})
		return
	}
	var req AprovarPerguntaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.ResponderErroBindJSON(c, err)
		return
	}
	respostaFinal := strings.TrimSpace(req.RespostaFinal)
	if respostaFinal == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Campo 'resposta_final' é obrigatório"})
		return
	}

	pergunta, err := h.repo.BuscarPerguntaPorID(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Pergunta não encontrada"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao consultar pergunta"})
		return
	}

	if pergunta.Provedor == ProvedorMercadoLivre {
		conexao, errCx := h.repo.BuscarConexao(c.Request.Context(), ProvedorMercadoLivre)
		if errCx == nil && conexao.Ativo {
			accessToken, _, errTok := h.obterTokenAcessoValido(c.Request.Context(), conexao)
			if errTok != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao obter credenciais do Mercado Livre"})
				return
			}
			if errResp := h.MLClient.ResponderPergunta(c.Request.Context(), accessToken, pergunta.ExternalQuestionID, respostaFinal); errResp != nil {
				slog.Error("falha ao publicar resposta no Mercado Livre", httpx.ContextoReq(c, "pergunta_id", id, "err", errResp)...)
				c.JSON(http.StatusBadGateway, gin.H{"error": "Falha ao publicar resposta no Mercado Livre"})
				return
			}
		}
	}

	atualizada, err := h.repo.MarcarPerguntaRespondida(c.Request.Context(), id, respostaFinal)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro ao atualizar status da pergunta"})
		return
	}
	if h.sugestor != nil {
		tenantID := tenant.TenantIDDoContexto(c.Request.Context())
		h.sugestor.RegistrarRespostaAprovadaML(tenantID, pergunta.ItemID, pergunta.Pergunta, respostaFinal)
	}
	c.JSON(http.StatusOK, atualizada)
}
