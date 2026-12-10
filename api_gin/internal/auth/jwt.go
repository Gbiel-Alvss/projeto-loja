package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"api_gin/internal/platform/config"
)

func RoleUsuarioValida(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "admin", "financeiro", "marketing":
		return true
	default:
		return false
	}
}

func JWTSecretAtivo() string {
	return strings.TrimSpace(os.Getenv("JWT_SECRET"))
}

func JWTExpiracaoMinutosAtivo() int {
	if raw := strings.TrimSpace(os.Getenv("JWT_EXPIRATION_MINUTES")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return config.DefaultJWTExpMinutes
}

// GerarJWTUsuario assina um JWT HS256 (RFC 7519) sem dependências externas.
func GerarJWTUsuario(u Usuario, secret string, expMinutes int, agora time.Time) (string, int, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return "", 0, errors.New("JWT_SECRET não configurado")
	}
	if expMinutes <= 0 {
		expMinutes = config.DefaultJWTExpMinutes
	}

	headerJSON := `{"alg":"HS256","typ":"JWT"}`
	headerB64 := base64.RawURLEncoding.EncodeToString([]byte(headerJSON))

	iat := agora.UTC().Unix()
	expSec := expMinutes * 60
	claims := JWTClaims{
		Sub:      u.ID,
		TenantID: strings.TrimSpace(u.TenantID),
		Role:     strings.ToLower(strings.TrimSpace(u.Role)),
		Nome:     strings.TrimSpace(u.Nome),
		Email:    strings.ToLower(strings.TrimSpace(u.Email)),
		Iat:      iat,
		Exp:      iat + int64(expSec),
	}
	claimsBytes, err := json.Marshal(claims)
	if err != nil {
		return "", 0, err
	}
	payloadB64 := base64.RawURLEncoding.EncodeToString(claimsBytes)

	signingInput := headerB64 + "." + payloadB64
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signingInput))
	sigB64 := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	return signingInput + "." + sigB64, expSec, nil
}

// ValidarJWTUsuario valida estritamente o algoritmo HS256 (rejeitando "none"), assinatura em tempo constante e expiração.
func ValidarJWTUsuario(tokenStr, secret string, agora time.Time) (JWTClaims, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return JWTClaims{}, errors.New("JWT_SECRET não configurado")
	}
	partes := strings.Split(strings.TrimSpace(tokenStr), ".")
	if len(partes) != 3 || partes[0] == "" || partes[1] == "" || partes[2] == "" {
		return JWTClaims{}, errors.New("formato JWT inválido")
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(partes[0])
	if err != nil {
		return JWTClaims{}, errors.New("header JWT inválido")
	}
	var header struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil || header.Alg != "HS256" {
		return JWTClaims{}, errors.New("algoritmo JWT não permitido")
	}

	sigRecebida, err := base64.RawURLEncoding.DecodeString(partes[2])
	if err != nil || len(sigRecebida) == 0 {
		return JWTClaims{}, errors.New("assinatura JWT malformada")
	}
	signingInput := partes[0] + "." + partes[1]
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signingInput))
	if !hmac.Equal(sigRecebida, mac.Sum(nil)) {
		return JWTClaims{}, errors.New("assinatura JWT inválida")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(partes[1])
	if err != nil {
		return JWTClaims{}, errors.New("payload JWT inválido")
	}
	var claims JWTClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return JWTClaims{}, errors.New("claims JWT inválidas")
	}
	if claims.Exp <= 0 || agora.UTC().Unix() > claims.Exp {
		return JWTClaims{}, errors.New("token JWT expirado")
	}
	if claims.Sub <= 0 || strings.TrimSpace(claims.TenantID) == "" || !RoleUsuarioValida(claims.Role) {
		return JWTClaims{}, errors.New("claims JWT incompletas")
	}
	return claims, nil
}

func MascararSegredo(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= 4 {
		return "****"
	}
	return "****" + string(runes[len(runes)-4:])
}
