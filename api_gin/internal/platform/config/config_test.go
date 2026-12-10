package config

import (
	"strings"
	"testing"
)

func TestValidateRelease_RejeitaJWTSecretCurto(t *testing.T) {
	cfg := Config{
		GinMode:          "release",
		JWTSecret:        "curto-demais",
		AppEncryptionKey: strings.Repeat("a", 64),
	}

	err := cfg.ValidateRelease()
	if err == nil {
		t.Fatal("esperava erro ao validar JWT_SECRET curto em modo release")
	}
	if !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("erro inesperado: %v", err)
	}
}

func TestValidateRelease_RejeitaAppEncryptionKeyAusenteOuInvalida(t *testing.T) {
	cfg := Config{
		GinMode:          "release",
		JWTSecret:        strings.Repeat("s", 32),
		AppEncryptionKey: "invalida",
	}

	if err := cfg.ValidateRelease(); err == nil {
		t.Fatal("esperava erro ao validar APP_ENCRYPTION_KEY inválida em modo release")
	}
}

func TestValidateRelease_AceitaConfigValidaOuModoDebug(t *testing.T) {
	cfgDebug := Config{
		GinMode:          "debug",
		JWTSecret:        "curto",
		AppEncryptionKey: "",
	}
	if err := cfgDebug.ValidateRelease(); err != nil {
		t.Fatalf("não deveria falhar em modo debug: %v", err)
	}

	cfgRelease := Config{
		GinMode:          "release",
		JWTSecret:        strings.Repeat("s", 32),
		AppEncryptionKey: strings.Repeat("a", 64),
	}
	if err := cfgRelease.ValidateRelease(); err != nil {
		t.Fatalf("não deveria falhar com segredos válidos em release: %v", err)
	}
}
