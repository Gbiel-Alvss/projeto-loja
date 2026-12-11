package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"api_gin/internal/platform/httpx"
	"api_gin/internal/platform/tenant"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type Handler struct {
	repo *Repository
}

func NovoHandler(repo *Repository) *Handler {
	return &Handler{repo: repo}
}

// AuthMeHandler godoc
// @Summary      Identidade da sessão atual
// @Description  Retorna tenant_id, role e, quando autenticado via JWT, id, nome e e-mail do usuário.
// @Tags         auth
// @Produce      json
// @Security     ApiKeyAuth
// @Success      200  {object}  map[string]any
// @Failure      401  {object}  map[string]string
// @Router       /auth/me [get]
func (h *Handler) AuthMeHandler(c *gin.Context) {
	tenantID := tenant.TenantIDDoContexto(c.Request.Context())
	role := c.GetString("user_role")
	ownerTenant := strings.TrimSpace(os.Getenv("LEADS_OWNER_TENANT_ID"))
	resp := gin.H{
		"tenant_id":      tenantID,
		"role":           role,
		"is_leads_owner": ownerTenant != "" && tenantID == ownerTenant && role == "admin",
	}
	if uid, ok := c.Get("user_id"); ok {
		resp["id"] = uid
	}
	if nome := c.GetString("user_nome"); nome != "" {
		resp["nome"] = nome
	}
	if email := c.GetString("user_email"); email != "" {
		resp["email"] = email
	}
	c.JSON(http.StatusOK, resp)
}

// LoginHandler godoc
// @Summary      Autenticar usuário com e-mail e senha
// @Description  Valida credenciais via bcrypt e emite um JWT HS256 com tenant_id e role. Retorna sempre 401 genérico para evitar enumeração de contas.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        credenciais  body      LoginRequest   true  "E-mail e senha do usuário"
// @Success      200          {object}  LoginResponse
// @Failure      400          {object}  map[string]string
// @Failure      401          {object}  map[string]string
// @Failure      429          {object}  map[string]string
// @Router       /auth/login [post]
func (h *Handler) LoginHandler(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.ResponderErroBindJSON(c, err)
		return
	}

	secret := JWTSecretAtivo()
	if secret == "" {
		slog.Error("tentativa de login sem JWT_SECRET configurado", httpx.ContextoReq(c)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Autenticação de usuários não configurada"})
		return
	}

	usuario, err := h.repo.BuscarUsuarioPorEmail(c.Request.Context(), req.Email)
	if err != nil || !usuario.Ativo {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "credenciais inválidas"})
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(usuario.SenhaHash), []byte(req.Senha)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "credenciais inválidas"})
		return
	}

	token, expSec, err := GerarJWTUsuario(usuario, secret, JWTExpiracaoMinutosAtivo(), time.Now())
	if err != nil {
		slog.Error("erro ao assinar JWT", httpx.ContextoReq(c, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao gerar token de acesso"})
		return
	}

	c.JSON(http.StatusOK, LoginResponse{
		Token:     token,
		ExpiresIn: expSec,
		Usuario: UsuarioPublico{
			ID:       usuario.ID,
			Nome:     usuario.Nome,
			Email:    usuario.Email,
			Role:     usuario.Role,
			TenantID: usuario.TenantID,
		},
	})
}

// AlterarSenhaHandler godoc
// @Summary      Alterar senha do usuário autenticado
// @Description  Valida a senha atual e atualiza o hash bcrypt da senha do usuário logado via JWT (mínimo 8 caracteres).
// @Tags         auth
// @Accept       json
// @Produce      json
// @Security     ApiKeyAuth
// @Param        dados  body      AlterarSenhaRequest  true  "Senha atual e nova senha"
// @Success      200    {object}  map[string]string
// @Failure      400    {object}  map[string]string
// @Failure      401    {object}  map[string]string
// @Router       /auth/alterar-senha [post]
func (h *Handler) AlterarSenhaHandler(c *gin.Context) {
	userIDVal, ok := c.Get("user_id")
	userID, _ := userIDVal.(int64)
	if !ok || userID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Troca de senha disponível apenas para sessões de usuário"})
		return
	}

	var req AlterarSenhaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.ResponderErroBindJSON(c, err)
		return
	}
	if utf8.RuneCountInString(req.NovaSenha) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "A nova senha deve ter no mínimo 8 caracteres"})
		return
	}

	usuario, err := h.repo.BuscarUsuarioPorID(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Usuário não encontrado"})
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(usuario.SenhaHash), []byte(req.SenhaAtual)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Senha atual incorreta"})
		return
	}

	novoHash, err := bcrypt.GenerateFromPassword([]byte(req.NovaSenha), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao atualizar senha"})
		return
	}
	usuario.SenhaHash = string(novoHash)
	if err := h.repo.AtualizarUsuario(c.Request.Context(), usuario); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao atualizar senha"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Senha alterada com sucesso"})
}

// ListarEquipeHandler godoc
// @Summary      Listar usuários da equipe do tenant
// @Description  Retorna todos os usuários cadastrados no tenant do administrador autenticado (sem expor senha_hash). Requer perfil admin.
// @Tags         equipe
// @Produce      json
// @Security     ApiKeyAuth
// @Success      200  {array}   Usuario
// @Failure      401  {object}  map[string]string
// @Failure      403  {object}  map[string]string
// @Router       /equipe/usuarios [get]
func (h *Handler) ListarEquipeHandler(c *gin.Context) {
	lista, err := h.repo.ListarUsuarios(c.Request.Context())
	if err != nil {
		slog.Error("erro ao listar equipe", httpx.ContextoReq(c, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao listar usuários"})
		return
	}
	if lista == nil {
		lista = []Usuario{}
	}
	c.JSON(http.StatusOK, lista)
}

// CriarUsuarioEquipeHandler godoc
// @Summary      Criar novo usuário na equipe do tenant
// @Description  Cadastra um usuário (admin, financeiro ou marketing) com senha em bcrypt isolado no tenant do admin autenticado. Requer perfil admin.
// @Tags         equipe
// @Accept       json
// @Produce      json
// @Security     ApiKeyAuth
// @Param        usuario  body      CriarUsuarioRequest  true  "Dados do novo usuário"
// @Success      201      {object}  Usuario
// @Failure      400      {object}  map[string]string
// @Failure      401      {object}  map[string]string
// @Failure      403      {object}  map[string]string
// @Failure      409      {object}  map[string]string
// @Router       /equipe/usuarios [post]
func (h *Handler) CriarUsuarioEquipeHandler(c *gin.Context) {
	var req CriarUsuarioRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.ResponderErroBindJSON(c, err)
		return
	}
	role := strings.ToLower(strings.TrimSpace(req.Role))
	if !RoleUsuarioValida(role) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cargo inválido; use admin, financeiro ou marketing"})
		return
	}
	if utf8.RuneCountInString(req.Senha) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "A senha deve ter no mínimo 8 caracteres"})
		return
	}

	if _, err := h.repo.BuscarUsuarioPorEmail(c.Request.Context(), req.Email); err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "Já existe um usuário cadastrado com este e-mail"})
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Senha), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao processar senha"})
		return
	}

	criado, err := h.repo.CriarUsuario(c.Request.Context(), Usuario{
		Nome:      strings.TrimSpace(req.Nome),
		Email:     strings.ToLower(strings.TrimSpace(req.Email)),
		SenhaHash: string(hash),
		Role:      role,
		Ativo:     true,
	})
	if err != nil {
		slog.Error("erro ao criar usuário na equipe", httpx.ContextoReq(c, "err", err)...)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao criar usuário"})
		return
	}
	c.JSON(http.StatusCreated, criado)
}

// AtualizarUsuarioEquipeHandler godoc
// @Summary      Atualizar status ou cargo de usuário da equipe
// @Description  Ativa/desativa um usuário ou altera seu cargo no tenant atual. Impede o admin de desativar a si mesmo e retorna 404 para usuários de outro tenant.
// @Tags         equipe
// @Accept       json
// @Produce      json
// @Security     ApiKeyAuth
// @Param        id     path      int                      true  "ID do usuário"
// @Param        dados  body      AtualizarUsuarioRequest  true  "Campos a atualizar"
// @Success      200    {object}  Usuario
// @Failure      400    {object}  map[string]string
// @Failure      401    {object}  map[string]string
// @Failure      403    {object}  map[string]string
// @Failure      404    {object}  map[string]string
// @Router       /equipe/usuarios/{id} [patch]
func (h *Handler) AtualizarUsuarioEquipeHandler(c *gin.Context) {
	id, ok := httpx.ParseIDParam(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de usuário inválido"})
		return
	}

	var req AtualizarUsuarioRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.ResponderErroBindJSON(c, err)
		return
	}

	if req.Ativo != nil && !*req.Ativo {
		if userIDVal, existe := c.Get("user_id"); existe {
			if userIDAtual, okID := userIDVal.(int64); okID && userIDAtual == id {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Não é permitido desativar a própria conta"})
				return
			}
		}
	}

	usuario, err := h.repo.BuscarUsuarioPorID(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Usuário não encontrado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao consultar usuário"})
		return
	}

	if req.Role != nil {
		role := strings.ToLower(strings.TrimSpace(*req.Role))
		if !RoleUsuarioValida(role) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Cargo inválido; use admin, financeiro ou marketing"})
			return
		}
		usuario.Role = role
	}
	if req.Ativo != nil {
		usuario.Ativo = *req.Ativo
	}

	if err := h.repo.AtualizarUsuario(c.Request.Context(), usuario); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao atualizar usuário"})
		return
	}
	c.JSON(http.StatusOK, usuario)
}

// IntegracoesChavesHandler godoc
// @Summary      Obter chaves de integração do tenant atual
// @Description  Retorna a chave pública do SDK (tenant_public_key) e o segredo de webhook mascarado para preencher o snippet do painel automaticamente. Requer perfil admin.
// @Tags         sistema
// @Produce      json
// @Security     ApiKeyAuth
// @Success      200  {object}  IntegracoesChavesResponse
// @Failure      401  {object}  map[string]string
// @Failure      403  {object}  map[string]string
// @Router       /integracoes/chaves [get]
func (h *Handler) IntegracoesChavesHandler(tenantPublicKeys, webhookSecrets map[string]string) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, err := tenant.ExigirTenantID(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Tenant não autorizado"})
			return
		}

		pubKey := ""
		for k, tid := range tenantPublicKeys {
			if strings.TrimSpace(tid) == tenantID {
				pubKey = k
				break
			}
		}
		whSecret := strings.TrimSpace(webhookSecrets[tenantID])

		c.JSON(http.StatusOK, IntegracoesChavesResponse{
			TenantID:                 tenantID,
			TenantPublicKey:          pubKey,
			WebhookSecretMascarado:   MascararSegredo(whSecret),
			WebhookSecretConfigurado: whSecret != "",
		})
	}
}
