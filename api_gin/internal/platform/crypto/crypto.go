package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
)

var (
	ErrChaveCriptografiaAusente  = errors.New("APP_ENCRYPTION_KEY não configurada")
	ErrChaveCriptografiaInvalida = errors.New("APP_ENCRYPTION_KEY deve ter 32 bytes (64 chars hex ou 32 bytes em base64)")
)

// DecodificarChaveAES decodifica uma chave AES-256 (32 bytes) a partir de hex (64 chars), base64 ou 32 bytes diretos.
func DecodificarChaveAES(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrChaveCriptografiaAusente
	}

	if len(raw) == 64 {
		if b, err := hex.DecodeString(raw); err == nil && len(b) == 32 {
			return b, nil
		}
	}

	if b, err := base64.StdEncoding.DecodeString(raw); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(raw); err == nil && len(b) == 32 {
		return b, nil
	}

	if len(raw) == 32 {
		return []byte(raw), nil
	}

	return nil, ErrChaveCriptografiaInvalida
}

// ChaveCriptografiaAtiva lê e valida APP_ENCRYPTION_KEY do ambiente.
func ChaveCriptografiaAtiva() ([]byte, error) {
	return DecodificarChaveAES(os.Getenv("APP_ENCRYPTION_KEY"))
}

// EncryptToken criptografa um token em AES-256-GCM com nonce aleatório de 12 bytes e retorna base64.
func EncryptToken(plaintext string, key []byte) (string, error) {
	if len(key) != 32 {
		return "", ErrChaveCriptografiaInvalida
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// DecryptToken descriptografa um token previamente criptografado por EncryptToken (AES-256-GCM).
func DecryptToken(ciphertextB64 string, key []byte) (string, error) {
	if len(key) != 32 {
		return "", ErrChaveCriptografiaInvalida
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(ciphertextB64))
	if err != nil {
		return "", errors.New("token criptografado em formato inválido")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonceSize := gcm.NonceSize()
	if len(raw) < nonceSize {
		return "", errors.New("payload criptografado corrompido")
	}
	nonce, ciphertext := raw[:nonceSize], raw[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", errors.New("falha ao descriptografar token")
	}
	return string(plaintext), nil
}
