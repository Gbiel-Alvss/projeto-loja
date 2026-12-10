package pedidos

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	FreteFixoCentavos   int64 = 1500
	StatusPedidoSDK           = "pendente_confirmacao"
	PaginaPadrao              = 1
	LimitePadraoPedidos       = 20
	LimiteMaximoPedidos       = 100
)

var (
	ErrPedidoNaoEncontrado = errors.New("pedido não encontrado")
	ErrStatusInvalido      = errors.New("status inválido; valores permitidos: CONFIRMADO, EM_PREPARACAO, ENVIADO, ENTREGUE, CANCELADO")
)

var StatusValidos = map[string]bool{
	"CONFIRMADO":    true,
	"EM_PREPARACAO": true,
	"ENVIADO":       true,
	"ENTREGUE":      true,
	"CANCELADO":     true,
}

type Item struct {
	ID       uint   `json:"-" gorm:"primaryKey"`
	PedidoID int64  `json:"-"`
	Nome     string `json:"nome" binding:"required"`
	Preco    int64  `json:"preco" binding:"required,gt=0"`
}

func (Item) TableName() string {
	return "items"
}

type Pedido struct {
	ID         int64     `json:"pedido_id" gorm:"primaryKey"`
	TenantID   string    `json:"-" gorm:"size:64;not null;default:default;index;uniqueIndex:idx_pedidos_tenant_external"`
	ExternalID *string   `json:"external_id,omitempty" gorm:"size:128;uniqueIndex:idx_pedidos_tenant_external"`
	Cliente    string    `json:"cliente" binding:"required"`
	Status     string    `json:"status" gorm:"default:CONFIRMADO"`
	Canal      string    `json:"canal" gorm:"size:50;not null;default:manual;index"`
	CreatedAt  time.Time `json:"created_at" gorm:"index"`
	Itens      []Item    `json:"items" binding:"required,dive" gorm:"foreignKey:PedidoID"`
}

func (Pedido) TableName() string {
	return "pedidos"
}

type AtualizarStatusRequest struct {
	Status string `json:"status" binding:"required"`
}

type FiltroPedidos struct {
	Page    int
	Limit   int
	Status  string
	Cliente string
}

type ReciboResposta struct {
	ID         int64  `json:"pedido_id"`
	Status     string `json:"status"`
	TotalItems int64  `json:"total_items"`
	Frete      int64  `json:"frete"`
	TotalFinal int64  `json:"total_final"`
}

type FaturamentoResponse struct {
	TotalPedidos  int   `json:"total_pedidos"`
	TotalFaturado int64 `json:"total_faturado"`
}

type EventoPedidoRequest struct {
	ExternalID    string `json:"external_id" binding:"required,max=120"`
	Cliente       string `json:"cliente" binding:"required,max=150"`
	Produto       string `json:"produto" binding:"required,max=200"`
	Quantidade    int    `json:"quantidade" binding:"required,min=1"`
	ValorCentavos *int64 `json:"valor_centavos" binding:"required,min=0"`
}

type ImportarCSVErroItem struct {
	Linha  int    `json:"linha"`
	Motivo string `json:"motivo"`
}

type ImportarCSVResponse struct {
	Importados int                   `json:"importados"`
	Duplicados int                   `json:"duplicados"`
	Erros      []ImportarCSVErroItem `json:"erros"`
}

type LinhaPedidoCSV struct {
	Linha         int
	ExternalID    string
	Cliente       string
	Produto       string
	Quantidade    int
	ValorCentavos int64
	Status        string
}

type PedidoWebhookInput struct {
	ExternalID    string
	Cliente       string
	Produto       string
	Quantidade    int
	ValorCentavos int64
	Status        string
	Provedor      string
}

type PlataformaItemPayload struct {
	Nome  string  `json:"nome" binding:"required"`
	Preco float64 `json:"preco" binding:"required,gt=0"`
}

type PlataformaPedidoPayload struct {
	ID         int64                   `json:"pedido_id"`
	ExternalID string                  `json:"external_id"`
	Cliente    string                  `json:"cliente" binding:"required"`
	Itens      []PlataformaItemPayload `json:"items" binding:"required,min=1,dive"`
}

func (p PlataformaPedidoPayload) ParaPedido() (Pedido, error) {
	itens := make([]Item, 0, len(p.Itens))
	for _, item := range p.Itens {
		centavos := int64(math.Round(item.Preco * 100))
		if centavos <= 0 {
			return Pedido{}, errors.New("preço do item deve ser maior que zero")
		}
		itens = append(itens, Item{
			Nome:  item.Nome,
			Preco: centavos,
		})
	}

	var externalID *string
	extLimpo := strings.TrimSpace(p.ExternalID)
	if extLimpo == "" && p.ID > 0 {
		extLimpo = strconv.FormatInt(p.ID, 10)
	}
	if extLimpo != "" {
		externalID = &extLimpo
	}

	return Pedido{
		ID:         p.ID,
		ExternalID: externalID,
		Cliente:    strings.TrimSpace(p.Cliente),
		Itens:      itens,
	}, nil
}
