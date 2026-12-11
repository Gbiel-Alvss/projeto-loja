package leads

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultTurnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	turnstileHTTPTimeout      = 5 * time.Second
)

var (
	ErrTurnstileObrigatorio  = errors.New("token de verificação de segurança obrigatório")
	ErrTurnstileInvalido     = errors.New("verificação de segurança inválida")
	ErrTurnstileIndisponivel = errors.New("serviço de verificação de segurança temporariamente indisponível")
)

type TurnstileVerifier interface {
	Verify(ctx context.Context, token, remoteIP string) error
}

type CloudflareTurnstileVerifier struct {
	SecretKey  string
	Endpoint   string
	HTTPClient *http.Client
}

func NovoCloudflareTurnstileVerifier(secretKey string) *CloudflareTurnstileVerifier {
	return &CloudflareTurnstileVerifier{
		SecretKey:  strings.TrimSpace(secretKey),
		Endpoint:   DefaultTurnstileVerifyURL,
		HTTPClient: &http.Client{Timeout: turnstileHTTPTimeout},
	}
}

func (v *CloudflareTurnstileVerifier) Verify(ctx context.Context, token, remoteIP string) error {
	secret := strings.TrimSpace(v.SecretKey)
	if secret == "" {
		return nil
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return ErrTurnstileObrigatorio
	}

	endpoint := strings.TrimSpace(v.Endpoint)
	if endpoint == "" {
		endpoint = DefaultTurnstileVerifyURL
	}
	client := v.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: turnstileHTTPTimeout}
	}

	ctxReq, cancel := context.WithTimeout(ctx, turnstileHTTPTimeout)
	defer cancel()

	form := url.Values{}
	form.Set("secret", secret)
	form.Set("response", token)
	if ip := strings.TrimSpace(remoteIP); ip != "" {
		form.Set("remoteip", ip)
	}

	req, err := http.NewRequestWithContext(ctxReq, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTurnstileIndisponivel, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTurnstileIndisponivel, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTurnstileIndisponivel, err)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: status HTTP %d", ErrTurnstileIndisponivel, resp.StatusCode)
	}

	var parsed struct {
		Success    bool     `json:"success"`
		ErrorCodes []string `json:"error-codes"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return fmt.Errorf("%w: resposta inválida da Cloudflare", ErrTurnstileIndisponivel)
	}

	if !parsed.Success {
		return ErrTurnstileInvalido
	}
	return nil
}
