package main

import (
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

const (
	rateLimitIAPadrao      = 10
	rateLimitEventosPadrao = 60
	defaultTenantPublicKey = "public-default-key"
	defaultCORSOrigin      = "http://localhost:5173"
)

type Config struct {
	Port                   string
	GeminiAPIKey           string
	APIAuthKey             string
	APIIdentities          map[string]AuthIdentity
	TenantPublicKeys       map[string]string
	WebhookSecrets         map[string]string
	CORSAllowedOrigins     []string
	WebhookSecret          string
	DatabaseURL            string
	RateLimitIAPerMin      int
	RateLimitEventosPerMin int
}

func (c Config) SegredoWebhookDoTenant(tenantID string) (string, bool) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		tenantID = defaultTenantID
	}
	secret, ok := c.WebhookSecrets[tenantID]
	return secret, ok && secret != ""
}

func construirMapaWebhookSecrets(defaultSecret string) map[string]string {
	secrets := map[string]string{}
	if s := strings.TrimSpace(defaultSecret); s != "" {
		secrets[defaultTenantID] = s
	}
	// Formato: "tenant_a:segredo_a,tenant_b:segredo_b"
	if raw := strings.TrimSpace(os.Getenv("WEBHOOK_SECRETS")); raw != "" {
		for _, par := range strings.Split(raw, ",") {
			partes := strings.SplitN(strings.TrimSpace(par), ":", 2)
			if len(partes) != 2 {
				continue
			}
			tenantID := strings.TrimSpace(partes[0])
			secret := strings.TrimSpace(partes[1])
			if tenantID != "" && secret != "" {
				secrets[tenantID] = secret
			}
		}
	}
	return secrets
}

func construirCORSAllowedOrigins() []string {
	raw := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS"))
	if raw == "" {
		return []string{defaultCORSOrigin}
	}
	var origins []string
	for _, item := range strings.Split(raw, ",") {
		o := strings.TrimSpace(item)
		if o != "" && o != "*" {
			origins = append(origins, o)
		}
	}
	if len(origins) == 0 {
		return []string{defaultCORSOrigin}
	}
	return origins
}

func construirMapaIdentidades(adminKey string) map[string]AuthIdentity {
	identities := map[string]AuthIdentity{}
	if k := strings.TrimSpace(adminKey); k != "" {
		identities[k] = AuthIdentity{TenantID: defaultTenantID, Role: "admin"}
	}
	if k := strings.TrimSpace(os.Getenv("API_KEY_MARKETING")); k != "" {
		identities[k] = AuthIdentity{TenantID: defaultTenantID, Role: "marketing"}
	}
	if k := strings.TrimSpace(os.Getenv("API_KEY_FINANCEIRO")); k != "" {
		identities[k] = AuthIdentity{TenantID: defaultTenantID, Role: "financeiro"}
	}
	// Formatos suportados em API_AUTH_KEYS:
	//   - "chave:role" (usa tenant default)
	//   - "chave:tenant_id:role"
	if raw := strings.TrimSpace(os.Getenv("API_AUTH_KEYS")); raw != "" {
		for _, par := range strings.Split(raw, ",") {
			partes := strings.Split(strings.TrimSpace(par), ":")
			if len(partes) == 2 {
				chave := strings.TrimSpace(partes[0])
				role := strings.ToLower(strings.TrimSpace(partes[1]))
				if chave != "" && role != "" {
					identities[chave] = AuthIdentity{TenantID: defaultTenantID, Role: role}
				}
			} else if len(partes) == 3 {
				chave := strings.TrimSpace(partes[0])
				tenantID := strings.TrimSpace(partes[1])
				role := strings.ToLower(strings.TrimSpace(partes[2]))
				if chave != "" && tenantID != "" && role != "" {
					identities[chave] = AuthIdentity{TenantID: tenantID, Role: role}
				}
			}
		}
	}
	return identities
}

func construirMapaTenantPublicKeys() map[string]string {
	publicKeys := map[string]string{}
	if k := strings.TrimSpace(os.Getenv("TENANT_PUBLIC_KEY")); k != "" {
		publicKeys[k] = defaultTenantID
	}
	// Formato: "chave_publica_1:tenant_a,chave_publica_2:tenant_b"
	if raw := strings.TrimSpace(os.Getenv("TENANT_PUBLIC_KEYS")); raw != "" {
		for _, par := range strings.Split(raw, ",") {
			partes := strings.SplitN(strings.TrimSpace(par), ":", 2)
			if len(partes) != 2 {
				continue
			}
			chave := strings.TrimSpace(partes[0])
			tenantID := strings.TrimSpace(partes[1])
			if chave != "" && tenantID != "" {
				publicKeys[chave] = tenantID
			}
		}
	}
	if len(publicKeys) == 0 {
		publicKeys[defaultTenantPublicKey] = defaultTenantID
	}
	return publicKeys
}

func CarregarConfig() Config {
	_ = godotenv.Load()

	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		panic("ERRO CRÍTICO: Variável GEMINI_API_KEY é obrigatória")
	}

	authKey := os.Getenv("API_AUTH_KEY")
	if authKey == "" {
		panic("ERRO CRÍTICO: Variável API_AUTH_KEY é obrigatória")
	}

	webhookSecret := os.Getenv("WEBHOOK_SECRET")
	if webhookSecret == "" {
		panic("ERRO CRÍTICO: Variável WEBHOOK_SECRET é obrigatória")
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		panic("ERRO CRÍTICO: Variável DATABASE_URL é obrigatória")
	}

	rateLimit := rateLimitIAPadrao
	if rawLimit := os.Getenv("RATE_LIMIT_IA_PER_MIN"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			panic("ERRO CRÍTICO: Variável RATE_LIMIT_IA_PER_MIN deve ser um inteiro positivo")
		}
		rateLimit = parsed
	}

	rateLimitEventos := rateLimitEventosPadrao
	if rawLimit := os.Getenv("RATE_LIMIT_EVENTOS_PER_MIN"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			panic("ERRO CRÍTICO: Variável RATE_LIMIT_EVENTOS_PER_MIN deve ser um inteiro positivo")
		}
		rateLimitEventos = parsed
	}

	porta := os.Getenv("PORT")
	if porta == "" {
		porta = "8080"
	}

	return Config{
		Port:                   porta,
		GeminiAPIKey:           apiKey,
		APIAuthKey:             authKey,
		APIIdentities:          construirMapaIdentidades(authKey),
		TenantPublicKeys:       construirMapaTenantPublicKeys(),
		WebhookSecrets:         construirMapaWebhookSecrets(webhookSecret),
		CORSAllowedOrigins:     construirCORSAllowedOrigins(),
		WebhookSecret:          webhookSecret,
		DatabaseURL:            databaseURL,
		RateLimitIAPerMin:      rateLimit,
		RateLimitEventosPerMin: rateLimitEventos,
	}
}
