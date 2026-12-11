package leads

import (
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	StatusNovo        = "novo"
	StatusEmContato   = "em_contato"
	StatusQualificado = "qualificado"
	StatusConvertido  = "convertido"
	StatusDescartado  = "descartado"

	MaxLeadBodyBytes = 16 * 1024 // 16 KB
	DedupWindow      = 10 * time.Minute
)

var (
	ErrLeadNaoEncontrado = errors.New("lead não encontrado")
	ErrStatusInvalido    = errors.New("status inválido; use novo, em_contato, qualificado, convertido ou descartado")
)

var statusPermitidos = map[string]bool{
	StatusNovo:        true,
	StatusEmContato:   true,
	StatusQualificado: true,
	StatusConvertido:  true,
	StatusDescartado:  true,
}

func StatusValido(status string) bool {
	return statusPermitidos[strings.ToLower(strings.TrimSpace(status))]
}

type Lead struct {
	ID                int64     `json:"id" gorm:"primaryKey"`
	Nome              string    `json:"nome" gorm:"type:text;not null"`
	Email             string    `json:"email" gorm:"type:text;not null"`
	WhatsApp          string    `json:"whatsapp" gorm:"column:whatsapp;type:text;not null;default:''"`
	Empresa           string    `json:"empresa" gorm:"type:text;not null;default:''"`
	Canais            string    `json:"canais" gorm:"type:text;not null;default:''"`
	Mensagem          string    `json:"mensagem" gorm:"type:text;not null;default:''"`
	Status            string    `json:"status" gorm:"type:text;not null;default:'novo'"`
	Origem            string    `json:"origem" gorm:"type:text;not null;default:'landing'"`
	ConsentimentoLGPD bool      `json:"consentimento_lgpd" gorm:"column:consentimento_lgpd;not null;default:false"`
	ConsentidoEm      time.Time `json:"consentido_em" gorm:"column:consentido_em;not null"`
	IPHash            string    `json:"-" gorm:"column:ip_hash;type:text;not null;default:''"`
	CriadoEm          time.Time `json:"criado_em" gorm:"column:criado_em;not null"`
}

func (Lead) TableName() string {
	return "leads"
}

type CriarLeadRequest struct {
	Nome              string `json:"nome"`
	Email             string `json:"email"`
	WhatsApp          string `json:"whatsapp"`
	Empresa           string `json:"empresa"`
	Canais            string `json:"canais"`
	Mensagem          string `json:"mensagem"`
	Origem            string `json:"origem,omitempty"`
	ConsentimentoLGPD bool   `json:"consentimento_lgpd"`
	Website           string `json:"website,omitempty"`         // Honeypot anti-bot
	TurnstileToken    string `json:"turnstile_token,omitempty"` // Cloudflare Turnstile
}

type AtualizarStatusLeadRequest struct {
	Status string `json:"status" binding:"required"`
}

type ListarLeadsResponse struct {
	Leads      []Lead `json:"leads"`
	Total      int64  `json:"total"`
	Page       int    `json:"page"`
	Limit      int    `json:"limit"`
	TotalPages int    `json:"total_pages"`
}

func ValidarEmail(email string) bool {
	email = strings.TrimSpace(email)
	if email == "" || utf8.RuneCountInString(email) > 160 {
		return false
	}
	if strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed == nil || !strings.EqualFold(parsed.Address, email) {
		return false
	}
	partes := strings.Split(email, "@")
	if len(partes) != 2 || partes[0] == "" || !strings.Contains(partes[1], ".") {
		return false
	}
	if strings.HasPrefix(partes[1], ".") || strings.HasSuffix(partes[1], ".") {
		return false
	}
	return true
}

func ValidarCriarLeadRequest(req CriarLeadRequest) error {
	nome := strings.TrimSpace(req.Nome)
	nomeLen := utf8.RuneCountInString(nome)
	if nomeLen < 2 || nomeLen > 120 {
		return errors.New("nome deve ter entre 2 e 120 caracteres")
	}

	email := strings.TrimSpace(req.Email)
	if !ValidarEmail(email) {
		return errors.New("informe um e-mail válido (máximo 160 caracteres)")
	}

	if utf8.RuneCountInString(strings.TrimSpace(req.WhatsApp)) > 30 {
		return errors.New("whatsapp deve ter no máximo 30 caracteres")
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.Empresa)) > 200 {
		return errors.New("empresa deve ter no máximo 200 caracteres")
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.Canais)) > 200 {
		return errors.New("canais deve ter no máximo 200 caracteres")
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.Mensagem)) > 1000 {
		return errors.New("mensagem deve ter no máximo 1000 caracteres")
	}
	if !req.ConsentimentoLGPD {
		return errors.New("é obrigatório aceitar o consentimento LGPD para envio da solicitação")
	}
	return nil
}
