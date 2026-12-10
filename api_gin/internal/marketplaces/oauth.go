package marketplaces

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"api_gin/internal/platform/crypto"
)

// GerarOAuthState gera um parâmetro state assinado com HMAC-SHA256 contendo tenant_id, provedor e expiração.
func GerarOAuthState(tenantID, provedor string, chave []byte, agora time.Time) (string, error) {
	if len(chave) == 0 {
		return "", crypto.ErrChaveCriptografiaAusente
	}
	tenantID = strings.TrimSpace(tenantID)
	provedor = strings.ToLower(strings.TrimSpace(provedor))
	if tenantID == "" || !ProvedorSuportado(provedor) {
		return "", errors.New("tenant_id ou provedor inválido para state OAuth")
	}
	exp := agora.UTC().Add(oauthStateTTL).Unix()
	payload := fmt.Sprintf("%s|%s|%d", tenantID, provedor, exp)
	payloadB64 := base64.RawURLEncoding.EncodeToString([]byte(payload))

	mac := hmac.New(sha256.New, chave)
	mac.Write([]byte(payloadB64))
	sigHex := hex.EncodeToString(mac.Sum(nil))
	return payloadB64 + "." + sigHex, nil
}

// ValidarOAuthState valida a assinatura HMAC em tempo constante, o provedor e a expiração do state OAuth.
func ValidarOAuthState(state, provedorEsperado string, chave []byte, agora time.Time) (string, error) {
	if len(chave) == 0 {
		return "", crypto.ErrChaveCriptografiaAusente
	}
	partes := strings.Split(strings.TrimSpace(state), ".")
	if len(partes) != 2 || partes[0] == "" || partes[1] == "" {
		return "", errors.New("state OAuth malformado")
	}
	payloadB64, sigHex := partes[0], partes[1]
	sigRecebida, err := hex.DecodeString(sigHex)
	if err != nil || len(sigRecebida) == 0 {
		return "", errors.New("assinatura do state OAuth inválida")
	}

	mac := hmac.New(sha256.New, chave)
	mac.Write([]byte(payloadB64))
	sigEsperada := mac.Sum(nil)
	if !hmac.Equal(sigRecebida, sigEsperada) {
		return "", errors.New("assinatura do state OAuth inválida")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return "", errors.New("payload do state OAuth inválido")
	}
	campos := strings.Split(string(payloadBytes), "|")
	if len(campos) != 3 {
		return "", errors.New("payload do state OAuth incompleto")
	}
	tenantID := strings.TrimSpace(campos[0])
	provedor := strings.ToLower(strings.TrimSpace(campos[1]))
	expUnix, err := strconv.ParseInt(campos[2], 10, 64)
	if err != nil || tenantID == "" {
		return "", errors.New("campos do state OAuth inválidos")
	}
	if provedor != strings.ToLower(strings.TrimSpace(provedorEsperado)) {
		return "", errors.New("state OAuth não corresponde ao provedor")
	}
	if agora.UTC().Unix() > expUnix {
		return "", errors.New("state OAuth expirado")
	}
	return tenantID, nil
}
