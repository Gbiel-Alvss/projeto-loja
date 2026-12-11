package ia

import (
	"context"
	"errors"
	"strings"
	"time"
)

var ErrCanalNaoSuportado = errors.New("canal não suportado para busca automática de produto")

const (
	TomDeVozPadrao          = "direto, educado e objetivo"
	MaxRunesRegraCurta      = 300
	MaxRunesObservacoesLoja = 2000
	MaxRunesPerguntaCliente = 1500
	MaxRunesRespostaAprovar = 2000
)

type AtributoProduto struct {
	Nome  string `json:"nome"`
	Valor string `json:"valor"`
}

type VariacaoProduto struct {
	Nome    string `json:"nome"`
	Estoque int    `json:"estoque"`
	SKU     string `json:"sku,omitempty"`
}

type ProdutoContexto struct {
	Canal         string            `json:"canal"`
	ItemID        string            `json:"item_id"`
	Titulo        string            `json:"titulo"`
	PrecoCentavos int64             `json:"preco_centavos"`
	Estoque       int               `json:"estoque"`
	Status        string            `json:"status"`
	Condicao      string            `json:"condicao,omitempty"`
	Garantia      string            `json:"garantia,omitempty"`
	Descricao     string            `json:"descricao,omitempty"`
	Atributos     []AtributoProduto `json:"atributos,omitempty"`
	Variacoes     []VariacaoProduto `json:"variacoes,omitempty"`
}

type BuscadorProdutoPort interface {
	BuscarProduto(ctx context.Context, tenantID, canal, itemID string) (*ProdutoContexto, error)
}

type RegrasLoja struct {
	TenantID           string    `json:"-"`
	PrazoPostagem      string    `json:"prazo_postagem"`
	EmiteNotaFiscal    string    `json:"emite_nota_fiscal"`
	HorarioAtendimento string    `json:"horario_atendimento"`
	GarantiaLoja       string    `json:"garantia_loja"`
	RetiradaLocal      string    `json:"retirada_local"`
	TomDeVoz           string    `json:"tom_de_voz"`
	ObservacoesExtras  string    `json:"observacoes_extras"`
	AtualizadoEm       time.Time `json:"atualizado_em"`
}

type RegrasLojaPort interface {
	ObterRegras(ctx context.Context, tenantID string) (*RegrasLoja, error)
	SalvarRegras(ctx context.Context, tenantID string, regras RegrasLoja) (*RegrasLoja, error)
}

type RespostaAprendida struct {
	Canal    string  `json:"canal"`
	ItemID   string  `json:"item_id"`
	Pergunta string  `json:"pergunta"`
	Resposta string  `json:"resposta"`
	Score    float64 `json:"score"`
}

type ConhecimentoAprendidoPort interface {
	SalvarRespostaAprovada(ctx context.Context, tenantID, canal, itemID, pergunta, resposta string) error
	BuscarSimilares(ctx context.Context, tenantID, canal, itemID, pergunta string, limite int) ([]RespostaAprendida, error)
}

type ResultadoCompliance struct {
	TextoFinal         string   `json:"texto_final"`
	ComplianceAjustado bool     `json:"compliance_ajustado"`
	Motivos            []string `json:"motivos,omitempty"`
}

type ResultadoAtendimento struct {
	Canal                string           `json:"canal"`
	ItemID               string           `json:"item_id,omitempty"`
	RespostaSugerida     string           `json:"resposta_sugerida"`
	Confianca            string           `json:"confianca"` // "alta", "media", "baixa"
	ComplianceAjustado   bool             `json:"compliance_ajustado"`
	ComplianceMotivos    []string         `json:"compliance_motivos,omitempty"`
	ProdutoEncontrado    bool             `json:"produto_encontrado"`
	Produto              *ProdutoContexto `json:"produto,omitempty"`
	Aviso                string           `json:"aviso,omitempty"`
	ExemplosUsados       int              `json:"exemplos_usados"`
}

type CopilotoRespostaRequest struct {
	Canal    string `json:"canal" binding:"required,max=32"`
	ItemID   string `json:"item_id,omitempty" binding:"max=128"`
	Pergunta string `json:"pergunta" binding:"required,max=1500"`
}

type CopilotoAprovarRequest struct {
	Canal    string `json:"canal" binding:"required,max=32"`
	ItemID   string `json:"item_id,omitempty" binding:"max=128"`
	Pergunta string `json:"pergunta" binding:"required,max=1500"`
	Resposta string `json:"resposta" binding:"required,max=2000"`
}

// NormalizarCanalAtendimento padroniza nomes de canais aceitos pelo motor de atendimento.
func NormalizarCanalAtendimento(canal string) string {
	s := strings.ToLower(strings.TrimSpace(canal))
	switch s {
	case "ml", "mercado_livre", "mercadolivre":
		return "mercadolivre"
	case "shopee":
		return "shopee"
	case "loja_propria", "loja", "site", "shopify", "woocommerce":
		return s
	default:
		return s
	}
}
