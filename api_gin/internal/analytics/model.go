package analytics

import "time"

const (
	MaxRunesTermoBusca = 100
	statusPedidoSDK    = "pendente_confirmacao"
)

type EventoBusca struct {
	ID                    int64     `json:"id" gorm:"primaryKey"`
	TenantID              string    `json:"-" gorm:"size:64;not null;default:default;index"`
	Termo                 string    `json:"termo" gorm:"size:100;not null;index"`
	ResultadosEncontrados int       `json:"resultados_encontrados" gorm:"not null;default:0"`
	Categoria             string    `json:"categoria,omitempty" gorm:"size:100"`
	CreatedAt             time.Time `json:"created_at" gorm:"index"`
}

func (EventoBusca) TableName() string {
	return "evento_buscas"
}

type EventoBuscaRequest struct {
	Termo                 string `json:"termo" binding:"required,max=100"`
	ResultadosEncontrados int    `json:"resultados_encontrados" binding:"gte=0"`
	Categoria             string `json:"categoria,omitempty" binding:"max=100"`
}

type TendenciaResultado struct {
	Termo           string  `json:"termo"`
	TotalBuscas     int64   `json:"total_buscas"`
	MediaResultados float64 `json:"media_resultados"`
}

type RelatorioVendasResumo struct {
	TotalPedidos              int   `json:"total_pedidos"`
	PedidosPagos              int   `json:"pedidos_pagos"`
	PedidosPendentes          int   `json:"pedidos_pendentes"`
	PedidosCancelados         int   `json:"pedidos_cancelados"`
	ReceitaConfirmadaCentavos int64 `json:"receita_confirmada_centavos"`
	ReceitaPendenteCentavos   int64 `json:"receita_pendente_centavos"`
	TicketMedioCentavos       int64 `json:"ticket_medio_centavos"`
}

type RelatorioCanalResumo struct {
	Canal                     string `json:"canal"`
	TotalPedidos              int    `json:"total_pedidos"`
	ReceitaConfirmadaCentavos int64  `json:"receita_confirmada_centavos"`
	TicketMedioCentavos       int64  `json:"ticket_medio_centavos"`
}

type RelatorioBuscasResumo struct {
	TotalBuscas         int64                `json:"total_buscas"`
	BuscasSemResultado  int64                `json:"buscas_sem_resultado"`
	TaxaSemResultadoPct float64              `json:"taxa_sem_resultado_pct"`
	TopTermos           []TendenciaResultado `json:"top_termos"`
	TopOportunidades    []TendenciaResultado `json:"top_oportunidades"`
}

type RelatorioSerieDiariaItem struct {
	Data            string `json:"data"`
	Pedidos         int    `json:"pedidos"`
	ReceitaCentavos int64  `json:"receita_centavos"`
	Buscas          int64  `json:"buscas"`
}

type RelatorioExecutivoResponse struct {
	PeriodoDias int                        `json:"periodo_dias"`
	Vendas      RelatorioVendasResumo      `json:"vendas"`
	PorCanal    []RelatorioCanalResumo     `json:"por_canal"`
	Buscas      RelatorioBuscasResumo      `json:"buscas"`
	SerieDiaria []RelatorioSerieDiariaItem `json:"serie_diaria"`
}

// projeções internas somente-leitura para gerar relatório sem acoplar em internal/pedidos.
type itemRelatorio struct {
	ID       uint  `gorm:"primaryKey"`
	PedidoID int64
	Preco    int64
}

func (itemRelatorio) TableName() string { return "items" }

type pedidoRelatorio struct {
	ID        int64 `gorm:"primaryKey"`
	TenantID  string
	Status    string
	Canal     string
	CreatedAt time.Time
	Itens     []itemRelatorio `gorm:"foreignKey:PedidoID"`
}

func (pedidoRelatorio) TableName() string { return "pedidos" }
