package leads

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type Service struct {
	repo              *Repository
	appEncryptionKey  string
	webhookURL        string
	turnstileVerifier TurnstileVerifier
	httpClient        *http.Client
	agora             func() time.Time
}

func NovoService(repo *Repository, appEncryptionKey, webhookURL string) *Service {
	return &Service{
		repo:             repo,
		appEncryptionKey: strings.TrimSpace(appEncryptionKey),
		webhookURL:       strings.TrimSpace(webhookURL),
		httpClient:       &http.Client{Timeout: 5 * time.Second},
		agora:            func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) SetTurnstileVerifier(v TurnstileVerifier) {
	s.turnstileVerifier = v
}

func (s *Service) SetWebhookURL(url string) {
	s.webhookURL = strings.TrimSpace(url)
}

func (s *Service) SetHTTPClient(client *http.Client) {
	if client != nil {
		s.httpClient = client
	}
}

func (s *Service) SetClock(fn func() time.Time) {
	if fn != nil {
		s.agora = fn
	}
}

func (s *Service) calcularIPHash(ip string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return ""
	}
	soma := sha256.Sum256([]byte(ip + s.appEncryptionKey))
	return hex.EncodeToString(soma[:])
}

type ResultadoCapturaLead struct {
	Lead      Lead
	Duplicado bool
	Honeypot  bool
}

func (s *Service) CapturarLeadPublico(ctx context.Context, req CriarLeadRequest, clientIP string) (ResultadoCapturaLead, error) {
	// Honeypot anti-bot: retorna sucesso silencioso sem chamar Turnstile, gravar nem notificar.
	if strings.TrimSpace(req.Website) != "" {
		return ResultadoCapturaLead{Honeypot: true}, nil
	}

	// Cloudflare Turnstile (quando configurado): valida antes de qualquer operação de banco/webhook.
	if s.turnstileVerifier != nil {
		token := strings.TrimSpace(req.TurnstileToken)
		if token == "" {
			return ResultadoCapturaLead{}, ErrTurnstileObrigatorio
		}
		if err := s.turnstileVerifier.Verify(ctx, token, clientIP); err != nil {
			return ResultadoCapturaLead{}, err
		}
	}

	if err := ValidarCriarLeadRequest(req); err != nil {
		return ResultadoCapturaLead{}, err
	}

	agora := s.agora()
	email := strings.TrimSpace(req.Email)

	// Deduplicação suave por LOWER(email) nos últimos 10 minutos.
	existeRecente, err := s.repo.ExisteRecentePorEmail(ctx, email, agora.Add(-DedupWindow))
	if err != nil {
		return ResultadoCapturaLead{}, err
	}
	if existeRecente {
		return ResultadoCapturaLead{Duplicado: true}, nil
	}

	origem := strings.TrimSpace(req.Origem)
	if origem == "" || len(origem) > 64 {
		origem = "landing"
	}

	lead := Lead{
		Nome:              strings.TrimSpace(req.Nome),
		Email:             email,
		WhatsApp:          strings.TrimSpace(req.WhatsApp),
		Empresa:           strings.TrimSpace(req.Empresa),
		Canais:            strings.TrimSpace(req.Canais),
		Mensagem:          strings.TrimSpace(req.Mensagem),
		Status:            StatusNovo,
		Origem:            origem,
		ConsentimentoLGPD: true,
		ConsentidoEm:      agora,
		IPHash:            s.calcularIPHash(clientIP),
		CriadoEm:          agora,
	}

	if err := s.repo.Criar(ctx, &lead); err != nil {
		return ResultadoCapturaLead{}, err
	}

	if s.webhookURL != "" {
		go s.notificarWebhookAsync(lead)
	}

	return ResultadoCapturaLead{Lead: lead}, nil
}

func (s *Service) notificarWebhookAsync(lead Lead) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resumo := fmt.Sprintf(
		"Novo lead GA Tech: %s (%s) | Canais: %s | WhatsApp: %s",
		lead.Nome,
		fallbackTexto(lead.Empresa, "sem empresa"),
		fallbackTexto(lead.Canais, "não informado"),
		fallbackTexto(lead.WhatsApp, "não informado"),
	)

	payload := map[string]any{
		"content":  resumo, // Compatível com Discord
		"text":     resumo, // Compatível com Slack
		"evento":   "lead.criado",
		"nome":     lead.Nome,
		"empresa":  lead.Empresa,
		"canais":   lead.Canais,
		"whatsapp": lead.WhatsApp,
		"origem":   lead.Origem,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.webhookURL, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		slog.Warn("falha ao notificar webhook de leads", "err", err.Error())
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode >= 300 {
		slog.Warn("webhook de leads retornou status não-2xx", "status", resp.StatusCode)
	}
}

func fallbackTexto(v, padrao string) string {
	if strings.TrimSpace(v) == "" {
		return padrao
	}
	return strings.TrimSpace(v)
}

func (s *Service) ListarLeads(ctx context.Context, status string, page, limit int) (ListarLeadsResponse, error) {
	statusNorm := strings.ToLower(strings.TrimSpace(status))
	if statusNorm != "" && !StatusValido(statusNorm) {
		return ListarLeadsResponse{}, ErrStatusInvalido
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	lista, total, err := s.repo.Listar(ctx, statusNorm, page, limit)
	if err != nil {
		return ListarLeadsResponse{}, err
	}

	totalPages := int((total + int64(limit) - 1) / int64(limit))
	if totalPages < 1 {
		totalPages = 1
	}

	return ListarLeadsResponse{
		Leads:      lista,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}, nil
}

func (s *Service) AtualizarStatus(ctx context.Context, id int64, status string) (Lead, error) {
	return s.repo.AtualizarStatus(ctx, id, status)
}
