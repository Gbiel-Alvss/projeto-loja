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
)

type Config struct {
	Port                   string
	GeminiAPIKey           string
	APIAuthKey             string
	APIKeyRoles            map[string]string
	WebhookSecret          string
	DatabaseURL            string
	RateLimitIAPerMin      int
	RateLimitEventosPerMin int
}

func construirMapaRoles(adminKey string) map[string]string {
	roles := map[string]string{}
	if k := strings.TrimSpace(adminKey); k != "" {
		roles[k] = "admin"
	}
	if k := strings.TrimSpace(os.Getenv("API_KEY_MARKETING")); k != "" {
		roles[k] = "marketing"
	}
	if k := strings.TrimSpace(os.Getenv("API_KEY_FINANCEIRO")); k != "" {
		roles[k] = "financeiro"
	}
	// Formato opcional: "chave1:marketing,chave2:financeiro"
	if raw := strings.TrimSpace(os.Getenv("API_AUTH_KEYS")); raw != "" {
		for _, par := range strings.Split(raw, ",") {
			partes := strings.SplitN(strings.TrimSpace(par), ":", 2)
			if len(partes) != 2 {
				continue
			}
			chave := strings.TrimSpace(partes[0])
			role := strings.ToLower(strings.TrimSpace(partes[1]))
			if chave != "" && role != "" {
				roles[chave] = role
			}
		}
	}
	return roles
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
		APIKeyRoles:            construirMapaRoles(authKey),
		WebhookSecret:          webhookSecret,
		DatabaseURL:            databaseURL,
		RateLimitIAPerMin:      rateLimit,
		RateLimitEventosPerMin: rateLimitEventos,
	}
}
