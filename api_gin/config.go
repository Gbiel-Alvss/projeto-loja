package main

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

const rateLimitIAPadrao = 10

type Config struct {
	Port              string
	GeminiAPIKey      string
	APIAuthKey        string
	WebhookSecret     string
	DatabaseURL       string
	RateLimitIAPerMin int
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

	porta := os.Getenv("PORT")
	if porta == "" {
		porta = "8080"
	}

	return Config{
		Port:              porta,
		GeminiAPIKey:      apiKey,
		APIAuthKey:        authKey,
		WebhookSecret:     webhookSecret,
		DatabaseURL:       databaseURL,
		RateLimitIAPerMin: rateLimit,
	}
}
