package auth

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"api_gin/internal/platform/httpx"
	"api_gin/internal/platform/tenant"

	"github.com/gin-gonic/gin"
)

func ResolverIdentidadeAPIKey(providedKey string, identities map[string]tenant.AuthIdentity) (tenant.AuthIdentity, bool) {
	var matched tenant.AuthIdentity
	found := false
	for expectedKey, id := range identities {
		if expectedKey != "" && subtle.ConstantTimeCompare([]byte(providedKey), []byte(expectedKey)) == 1 {
			matched = tenant.AuthIdentity{
				TenantID: strings.TrimSpace(id.TenantID),
				Role:     strings.ToLower(strings.TrimSpace(id.Role)),
			}
			found = matched.TenantID != "" && matched.Role != ""
		}
	}
	return matched, found
}

func RBACMiddleware(identities map[string]tenant.AuthIdentity) gin.HandlerFunc {
	return func(c *gin.Context) {
		providedKey := strings.TrimSpace(c.GetHeader("X-API-Key"))
		if providedKey == "" {
			authHeader := c.GetHeader("Authorization")
			if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
				providedKey = strings.TrimSpace(authHeader[len("Bearer "):])
			}
		}

		if providedKey == "" {
			slog.Warn("acesso não autorizado", httpx.ContextoReq(c)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Não autorizado"})
			return
		}

		// 1. Tenta validar como JWT de usuário (HS256) se JWT_SECRET estiver configurado
		if strings.Count(providedKey, ".") == 2 {
			if secret := JWTSecretAtivo(); secret != "" {
				if claims, err := ValidarJWTUsuario(providedKey, secret, time.Now()); err == nil {
					c.Set("tenant_id", claims.TenantID)
					c.Set("user_role", claims.Role)
					c.Set("user_id", claims.Sub)
					c.Set("user_nome", claims.Nome)
					c.Set("user_email", claims.Email)
					c.Request = c.Request.WithContext(tenant.ContextoComTenantID(c.Request.Context(), claims.TenantID))
					c.Next()
					return
				}
			}
		}

		// 2. Fallback: valida contra API_AUTH_KEYS em tempo constante
		if len(identities) == 0 {
			slog.Warn("acesso não autorizado: nenhuma chave de API configurada", httpx.ContextoReq(c)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Não autorizado"})
			return
		}

		identity, ok := ResolverIdentidadeAPIKey(providedKey, identities)
		if !ok {
			slog.Warn("acesso não autorizado", httpx.ContextoReq(c)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Não autorizado"})
			return
		}

		c.Set("tenant_id", identity.TenantID)
		c.Set("user_role", identity.Role)
		c.Request = c.Request.WithContext(tenant.ContextoComTenantID(c.Request.Context(), identity.TenantID))
		c.Next()
	}
}

func TenantKeyMiddleware(publicKeys map[string]string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(publicKeys) == 0 {
			slog.Warn("acesso não autorizado: nenhuma chave pública de tenant configurada", httpx.ContextoReq(c)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Tenant não autorizado"})
			return
		}

		providedKey := strings.TrimSpace(c.GetHeader("X-Tenant-Key"))
		if providedKey == "" {
			slog.Warn("X-Tenant-Key ausente", httpx.ContextoReq(c)...)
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
			slog.Warn("X-Tenant-Key inválido", httpx.ContextoReq(c)...)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Tenant não autorizado"})
			return
		}

		c.Set("tenant_id", matchedTenant)
		c.Request = c.Request.WithContext(tenant.ContextoComTenantID(c.Request.Context(), matchedTenant))
		c.Next()
	}
}

func RequireRoles(allowed ...string) gin.HandlerFunc {
	permitidos := make(map[string]bool, len(allowed))
	for _, r := range allowed {
		permitidos[strings.ToLower(strings.TrimSpace(r))] = true
	}

	return func(c *gin.Context) {
		role := strings.ToLower(strings.TrimSpace(c.GetString("user_role")))
		if !permitidos[role] {
			slog.Warn("acesso negado por perfil", httpx.ContextoReq(c, "role", role)...)
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Acesso negado para o perfil atual"})
			return
		}
		c.Next()
	}
}
