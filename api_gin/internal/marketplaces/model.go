package marketplaces

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	ProvedorMercadoLivre = "mercado_livre"
	ProvedorShopee       = "shopee"
	oauthStateTTL        = 10 * time.Minute
)

// PedidoWebhookInput é o DTO de fronteira emitido pelo módulo de marketplaces para ingestão de pedidos.
type PedidoWebhookInput struct {
	ExternalID    string
	Cliente       string
	Produto       string
	Quantidade    int
	ValorCentavos int64
	Status        string
	Provedor      string
}

// PedidoIngestor é a porta consumida por marketplaces para persistir pedidos sem importar internal/pedidos.
type PedidoIngestor interface {
	ProcessarPedidoMarketplace(ctx context.Context, input PedidoWebhookInput) (any, string, error)
}

// SugestaoAtendimentoML carrega a sugestão enriquecida gerada pelo motor unificado de atendimento.
type SugestaoAtendimentoML struct {
	Texto              string
	Confianca          string
	ComplianceAjustado bool
	ComplianceMotivos  string
	ProdutoResumo      string
}

// SugestorPerguntaIA é a porta consumida por marketplaces para sugerir respostas de perguntas ML e registrar autoaprendizado.
type SugestorPerguntaIA interface {
	SugerirAtendimentoML(ctx context.Context, itemID, pergunta string) SugestaoAtendimentoML
	RegistrarRespostaAprovadaML(tenantID, itemID, pergunta, resposta string)
}

type MarketplaceConexao struct {
	ID              int64      `json:"id" gorm:"primaryKey"`
	TenantID        string     `json:"-" gorm:"size:64;not null;default:default;uniqueIndex:idx_marketplace_conexoes_tenant_provedor"`
	Provedor        string     `json:"provedor" gorm:"size:32;not null;uniqueIndex:idx_marketplace_conexoes_tenant_provedor;index:idx_marketplace_conexoes_provedor_seller"`
	SellerID        string     `json:"seller_id" gorm:"size:128;not null;index:idx_marketplace_conexoes_provedor_seller"`
	AccessTokenEnc  string     `json:"-" gorm:"type:text;not null"`
	RefreshTokenEnc string     `json:"-" gorm:"type:text;not null;default:''"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
	Ativo           bool       `json:"ativo" gorm:"not null;default:true"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func (MarketplaceConexao) TableName() string {
	return "marketplace_conexoes"
}

type MarketplacePergunta struct {
	ID                 int64      `json:"id" gorm:"primaryKey"`
	TenantID           string     `json:"-" gorm:"size:64;not null;default:default;uniqueIndex:idx_marketplace_perguntas_tenant_ext;index:idx_marketplace_perguntas_tenant_status_created"`
	Provedor           string     `json:"provedor" gorm:"size:32;not null;uniqueIndex:idx_marketplace_perguntas_tenant_ext"`
	ExternalQuestionID string     `json:"external_question_id" gorm:"size:128;not null;uniqueIndex:idx_marketplace_perguntas_tenant_ext"`
	ItemID             string     `json:"item_id" gorm:"size:128;not null;default:''"`
	Pergunta           string     `json:"pergunta" gorm:"type:text;not null"`
	SugestaoIA         string     `json:"sugestao_ia" gorm:"type:text;not null;default:''"`
	RespostaFinal      string     `json:"resposta_final" gorm:"type:text;not null;default:''"`
	Status             string     `json:"status" gorm:"size:32;not null;default:pendente;index:idx_marketplace_perguntas_tenant_status_created"`
	Confianca          string     `json:"confianca,omitempty" gorm:"size:16;not null;default:''"`
	ComplianceAjustado bool       `json:"compliance_ajustado" gorm:"not null;default:false"`
	ComplianceMotivos  string     `json:"compliance_motivos,omitempty" gorm:"type:text;not null;default:''"`
	ProdutoResumo      string     `json:"produto_resumo,omitempty" gorm:"type:text;not null;default:''"`
	CreatedAt          time.Time  `json:"created_at" gorm:"index:idx_marketplace_perguntas_tenant_status_created"`
	RespondidaEm       *time.Time `json:"respondida_em,omitempty"`
}

func (MarketplacePergunta) TableName() string {
	return "marketplace_perguntas"
}

type MarketplaceStatusItem struct {
	Provedor  string     `json:"provedor"`
	Conectado bool       `json:"conectado"`
	SellerID  string     `json:"seller_id,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type AprovarPerguntaRequest struct {
	RespostaFinal string `json:"resposta_final" binding:"required,max=2000"`
}

type OAuthTokens struct {
	AccessToken  string
	RefreshToken string
	SellerID     string
	ExpiresInSec int64
}

type MLPerguntaAPI struct {
	ID     string
	ItemID string
	Texto  string
	Status string
}

func ProvedorSuportado(provedor string) bool {
	switch strings.ToLower(strings.TrimSpace(provedor)) {
	case ProvedorMercadoLivre, ProvedorShopee:
		return true
	default:
		return false
	}
}

func parseValorParaCentavos(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, errors.New("valor monetário vazio")
	}
	if strings.HasPrefix(s, "-") {
		return 0, errors.New("valor monetário não pode ser negativo")
	}
	s = strings.TrimPrefix(s, "+")
	s = strings.ReplaceAll(s, ",", ".")

	partes := strings.Split(s, ".")
	if len(partes) > 2 {
		return 0, fmt.Errorf("valor monetário inválido: %q", raw)
	}
	inteiroStr := partes[0]
	if inteiroStr == "" {
		inteiroStr = "0"
	}
	reais, err := strconv.ParseInt(inteiroStr, 10, 64)
	if err != nil || reais < 0 {
		return 0, fmt.Errorf("valor monetário inválido: %q", raw)
	}
	var centavos int64
	if len(partes) == 2 {
		frac := partes[1]
		if len(frac) == 1 {
			c, err := strconv.ParseInt(frac, 10, 64)
			if err != nil || c < 0 {
				return 0, fmt.Errorf("valor monetário inválido: %q", raw)
			}
			centavos = c * 10
		} else if len(frac) >= 2 {
			c, err := strconv.ParseInt(frac[:2], 10, 64)
			if err != nil || c < 0 {
				return 0, fmt.Errorf("valor monetário inválido: %q", raw)
			}
			centavos = c
		}
	}
	return reais*100 + centavos, nil
}

func normalizarStatus(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	switch s {
	case "", "PAID", "PROCESSING", "CONFIRMED", "CONFIRMADO":
		return "CONFIRMADO"
	case "EM_PREPARACAO", "PREPARING", "PENDING":
		return "EM_PREPARACAO"
	case "SHIPPED", "FULFILLED", "ENVIADO":
		return "ENVIADO"
	case "DELIVERED", "COMPLETED", "ENTREGUE":
		return "ENTREGUE"
	case "CANCELLED", "CANCELED", "REFUNDED", "CANCELADO":
		return "CANCELADO"
	default:
		return s
	}
}
