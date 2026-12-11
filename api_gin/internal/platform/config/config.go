package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"api_gin/internal/platform/crypto"
	"api_gin/internal/platform/tenant"

	"github.com/joho/godotenv"
)

const (
	RateLimitIAPadrao             = 10
	RateLimitEventosPadrao        = 60
	DefaultTenantPublicKey        = "public-default-key"
	DefaultCORSOrigin             = "http://localhost:5173"
	DefaultMLAPIBaseURL           = "https://api.mercadolibre.com"
	DefaultShopeeBaseURL          = "https://partner.shopeemobile.com"
	DefaultJWTExpMinutes          = 60
	DefaultDBMaxOpenConns         = 25
	DefaultDBMaxIdleConns         = 10
	DefaultDBConnMaxLifetimeMin   = 30
	MinJWTSecretLengthRelease     = 32
)

type Config struct {
	Port                     string
	GinMode                  string
	GeminiAPIKey             string
	LLMFallbackModel         string
	APIAuthKey               string
	APIIdentities            map[string]tenant.AuthIdentity
	TenantPublicKeys         map[string]string
	WebhookSecrets           map[string]string
	CORSAllowedOrigins       []string
	TrustedProxies           []string
	WebhookSecret            string
	DatabaseURL              string
	DBMaxOpenConns           int
	DBMaxIdleConns           int
	DBConnMaxLifetimeMinutes int
	RateLimitIAPerMin        int
	RateLimitEventosPerMin   int
	AppEncryptionKey         string
	MLClientID               string
	MLClientSecret           string
	MLRedirectURI            string
	MLAPIBaseURL             string
	ShopeePartnerID          string
	ShopeePartnerKey         string
	ShopeeRedirectURI        string
	ShopeeAPIBaseURL         string
	MarketplaceSyncInterval  time.Duration
	JWTSecret                string
	JWTExpirationMinutes     int
	AdminEmail               string
	AdminPassword            string
	LeadsOwnerTenantID       string
	LeadsWebhookURL          string
	TurnstileSecretKey       string
}

func (c Config) SegredoWebhookDoTenant(tenantID string) (string, bool) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		tenantID = tenant.DefaultTenantID
	}
	secret, ok := c.WebhookSecrets[tenantID]
	return secret, ok && secret != ""
}

// ValidateRelease valida requisitos críticos de segurança quando o serviço roda em GIN_MODE=release.
func (c Config) ValidateRelease() error {
	mode := strings.ToLower(strings.TrimSpace(c.GinMode))
	if mode == "" {
		mode = strings.ToLower(strings.TrimSpace(os.Getenv("GIN_MODE")))
	}
	if mode != "release" {
		return nil
	}

	if len(strings.TrimSpace(c.JWTSecret)) < MinJWTSecretLengthRelease {
		return fmt.Errorf("ERRO CRÍTICO em modo release: JWT_SECRET deve ter pelo menos %d caracteres", MinJWTSecretLengthRelease)
	}
	if _, err := crypto.DecodificarChaveAES(c.AppEncryptionKey); err != nil {
		return fmt.Errorf("ERRO CRÍTICO em modo release: %w", err)
	}
	return nil
}

func ConstruirMapaWebhookSecrets(defaultSecret string) map[string]string {
	secrets := map[string]string{}
	if s := strings.TrimSpace(defaultSecret); s != "" {
		secrets[tenant.DefaultTenantID] = s
	}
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

func ConstruirTrustedProxies() []string {
	raw := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES"))
	if raw == "" {
		return nil
	}
	var proxies []string
	for _, item := range strings.Split(raw, ",") {
		p := strings.TrimSpace(item)
		if p != "" {
			proxies = append(proxies, p)
		}
	}
	if len(proxies) == 0 {
		return nil
	}
	return proxies
}

func ConstruirCORSAllowedOrigins() []string {
	raw := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS"))
	if raw == "" {
		return []string{DefaultCORSOrigin}
	}
	var origins []string
	for _, item := range strings.Split(raw, ",") {
		o := strings.TrimSpace(item)
		if o != "" && o != "*" {
			origins = append(origins, o)
		}
	}
	if len(origins) == 0 {
		return []string{DefaultCORSOrigin}
	}
	return origins
}

func ConstruirMapaIdentidades(adminKey string) map[string]tenant.AuthIdentity {
	identities := map[string]tenant.AuthIdentity{}
	if k := strings.TrimSpace(adminKey); k != "" {
		identities[k] = tenant.AuthIdentity{TenantID: tenant.DefaultTenantID, Role: "admin"}
	}
	if k := strings.TrimSpace(os.Getenv("API_KEY_MARKETING")); k != "" {
		identities[k] = tenant.AuthIdentity{TenantID: tenant.DefaultTenantID, Role: "marketing"}
	}
	if k := strings.TrimSpace(os.Getenv("API_KEY_FINANCEIRO")); k != "" {
		identities[k] = tenant.AuthIdentity{TenantID: tenant.DefaultTenantID, Role: "financeiro"}
	}
	if raw := strings.TrimSpace(os.Getenv("API_AUTH_KEYS")); raw != "" {
		for _, par := range strings.Split(raw, ",") {
			partes := strings.Split(strings.TrimSpace(par), ":")
			if len(partes) == 2 {
				chave := strings.TrimSpace(partes[0])
				role := strings.ToLower(strings.TrimSpace(partes[1]))
				if chave != "" && role != "" {
					identities[chave] = tenant.AuthIdentity{TenantID: tenant.DefaultTenantID, Role: role}
				}
			} else if len(partes) == 3 {
				chave := strings.TrimSpace(partes[0])
				tenantID := strings.TrimSpace(partes[1])
				role := strings.ToLower(strings.TrimSpace(partes[2]))
				if chave != "" && tenantID != "" && role != "" {
					identities[chave] = tenant.AuthIdentity{TenantID: tenantID, Role: role}
				}
			}
		}
	}
	return identities
}

func ConstruirMapaTenantPublicKeys() map[string]string {
	publicKeys := map[string]string{}
	if k := strings.TrimSpace(os.Getenv("TENANT_PUBLIC_KEY")); k != "" {
		publicKeys[k] = tenant.DefaultTenantID
	}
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
		publicKeys[DefaultTenantPublicKey] = tenant.DefaultTenantID
	}
	return publicKeys
}

func lerIntPositivoEnv(nome string, padrao int) int {
	raw := strings.TrimSpace(os.Getenv(nome))
	if raw == "" {
		return padrao
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return padrao
	}
	return n
}

func LoadConfig() (Config, error) {
	_ = godotenv.Load()

	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return Config{}, errors.New("ERRO CRÍTICO: Variável GEMINI_API_KEY é obrigatória")
	}

	authKey := os.Getenv("API_AUTH_KEY")
	if authKey == "" {
		return Config{}, errors.New("ERRO CRÍTICO: Variável API_AUTH_KEY é obrigatória")
	}

	webhookSecret := os.Getenv("WEBHOOK_SECRET")
	if webhookSecret == "" {
		return Config{}, errors.New("ERRO CRÍTICO: Variável WEBHOOK_SECRET é obrigatória")
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, errors.New("ERRO CRÍTICO: Variável DATABASE_URL é obrigatória")
	}

	rateLimit := RateLimitIAPadrao
	if rawLimit := os.Getenv("RATE_LIMIT_IA_PER_MIN"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			return Config{}, errors.New("ERRO CRÍTICO: Variável RATE_LIMIT_IA_PER_MIN deve ser um inteiro positivo")
		}
		rateLimit = parsed
	}

	rateLimitEventos := RateLimitEventosPadrao
	if rawLimit := os.Getenv("RATE_LIMIT_EVENTOS_PER_MIN"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			return Config{}, errors.New("ERRO CRÍTICO: Variável RATE_LIMIT_EVENTOS_PER_MIN deve ser um inteiro positivo")
		}
		rateLimitEventos = parsed
	}

	porta := os.Getenv("PORT")
	if porta == "" {
		porta = "8080"
	}

	mlBaseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("ML_API_BASE_URL")), "/")
	if mlBaseURL == "" {
		mlBaseURL = DefaultMLAPIBaseURL
	}

	shopeeBaseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("SHOPEE_API_BASE_URL")), "/")
	if shopeeBaseURL == "" {
		shopeeBaseURL = DefaultShopeeBaseURL
	}

	var syncInterval time.Duration
	if rawSync := strings.TrimSpace(os.Getenv("MARKETPLACE_SYNC_INTERVAL")); rawSync != "" && rawSync != "0" {
		if d, err := time.ParseDuration(rawSync); err == nil && d > 0 {
			syncInterval = d
		}
	}

	return Config{
		Port:                     porta,
		GinMode:                  strings.TrimSpace(os.Getenv("GIN_MODE")),
		GeminiAPIKey:             apiKey,
		LLMFallbackModel:         strings.TrimSpace(os.Getenv("LLM_FALLBACK_MODEL")),
		APIAuthKey:               authKey,
		APIIdentities:            ConstruirMapaIdentidades(authKey),
		TenantPublicKeys:         ConstruirMapaTenantPublicKeys(),
		WebhookSecrets:           ConstruirMapaWebhookSecrets(webhookSecret),
		CORSAllowedOrigins:       ConstruirCORSAllowedOrigins(),
		TrustedProxies:           ConstruirTrustedProxies(),
		WebhookSecret:            webhookSecret,
		DatabaseURL:              databaseURL,
		DBMaxOpenConns:           lerIntPositivoEnv("DB_MAX_OPEN_CONNS", DefaultDBMaxOpenConns),
		DBMaxIdleConns:           lerIntPositivoEnv("DB_MAX_IDLE_CONNS", DefaultDBMaxIdleConns),
		DBConnMaxLifetimeMinutes: lerIntPositivoEnv("DB_CONN_MAX_LIFETIME_MINUTES", DefaultDBConnMaxLifetimeMin),
		RateLimitIAPerMin:        rateLimit,
		RateLimitEventosPerMin:   rateLimitEventos,
		AppEncryptionKey:         strings.TrimSpace(os.Getenv("APP_ENCRYPTION_KEY")),
		MLClientID:               strings.TrimSpace(os.Getenv("ML_CLIENT_ID")),
		MLClientSecret:           strings.TrimSpace(os.Getenv("ML_CLIENT_SECRET")),
		MLRedirectURI:            strings.TrimSpace(os.Getenv("ML_REDIRECT_URI")),
		MLAPIBaseURL:             mlBaseURL,
		ShopeePartnerID:          strings.TrimSpace(os.Getenv("SHOPEE_PARTNER_ID")),
		ShopeePartnerKey:         strings.TrimSpace(os.Getenv("SHOPEE_PARTNER_KEY")),
		ShopeeRedirectURI:        strings.TrimSpace(os.Getenv("SHOPEE_REDIRECT_URI")),
		ShopeeAPIBaseURL:         shopeeBaseURL,
		MarketplaceSyncInterval:  syncInterval,
		JWTSecret:                strings.TrimSpace(os.Getenv("JWT_SECRET")),
		JWTExpirationMinutes:     lerIntPositivoEnv("JWT_EXPIRATION_MINUTES", DefaultJWTExpMinutes),
		AdminEmail:               strings.TrimSpace(os.Getenv("ADMIN_EMAIL")),
		AdminPassword:            os.Getenv("ADMIN_PASSWORD"),
		LeadsOwnerTenantID:       strings.TrimSpace(os.Getenv("LEADS_OWNER_TENANT_ID")),
		LeadsWebhookURL:          strings.TrimSpace(os.Getenv("LEADS_WEBHOOK_URL")),
		TurnstileSecretKey:       strings.TrimSpace(os.Getenv("TURNSTILE_SECRET_KEY")),
	}, nil
}

func CarregarConfig() Config {
	cfg, err := LoadConfig()
	if err != nil {
		panic(err.Error())
	}
	return cfg
}
