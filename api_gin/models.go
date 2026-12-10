package main

import "time"

type Tenant struct {
	ID        string    `json:"id" gorm:"primaryKey;size:64"`
	Nome      string    `json:"nome" gorm:"size:120;not null"`
	Ativo     bool      `json:"ativo" gorm:"not null;default:true"`
	CreatedAt time.Time `json:"created_at"`
}

type Item struct {
	ID       uint   `json:"-" gorm:"primaryKey"`
	PedidoID int64  `json:"-"`
	Nome     string `json:"nome" binding:"required"`
	Preco    int64  `json:"preco" binding:"required,gt=0"`
}

type Pedido struct {
	ID         int64   `json:"pedido_id" gorm:"primaryKey"`
	TenantID   string  `json:"-" gorm:"size:64;not null;default:default;index;uniqueIndex:idx_pedidos_tenant_external"`
	ExternalID *string `json:"external_id,omitempty" gorm:"size:128;uniqueIndex:idx_pedidos_tenant_external"`
	Cliente    string  `json:"cliente" binding:"required"`
	Status     string  `json:"status" gorm:"default:CONFIRMADO"`
	Itens      []Item  `json:"items" binding:"required,dive" gorm:"foreignKey:PedidoID"`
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

type Message struct {
	Role        string     `json:"role"`
	Content     string     `json:"content"`
	ToolCalls   []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID  string     `json:"tool_call_id,omitempty"`
	ExtraConent any        `json:"extra_content,omitempty"`
}

type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Tools    []Tool    `json:"tools,omitempty"`
	Stream   bool      `json:"stream,omitempty"`
}

type Choice struct {
	Message Message `json:"message"`
}

type ChatResponde struct {
	Choices []Choice `json:"choices"`
}

type PerguntaIARequest struct {
	Pergunta  string `json:"pergunta" binding:"required"`
	SessionID string `json:"session_id,omitempty"`
}

type MensagemSessao struct {
	ID        uint      `json:"-" gorm:"primaryKey"`
	TenantID  string    `json:"-" gorm:"size:64;not null;default:default;index"`
	SessionID string    `json:"session_id" gorm:"index"`
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

type OutboxEvent struct {
	ID          int64      `json:"id" gorm:"primaryKey"`
	TenantID    string     `json:"-" gorm:"size:64;not null;default:default;index"`
	EventType   string     `json:"event_type" gorm:"size:100;not null"`
	AggregateID int64      `json:"aggregate_id" gorm:"not null"`
	Payload     string     `json:"payload" gorm:"type:text;not null"`
	Status      string     `json:"status" gorm:"size:32;default:PENDING;index"`
	Attempts    int        `json:"attempts" gorm:"default:0"`
	LastError   string     `json:"last_error,omitempty" gorm:"type:text"`
	CreatedAt   time.Time  `json:"created_at"`
	ProcessedAt *time.Time `json:"processed_at,omitempty"`
}

type FunctionDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type Tool struct {
	Type     string             `json:"type"`
	Function FunctionDefinition `json:"function"`
}

type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type ToolCall struct {
	ID           string       `json:"id"`
	Type         string       `json:"type"`
	Function     FunctionCall `json:"function"`
	ExtraContent any          `json:"extra_content,omitempty"`
}

type ChunkPolitica struct {
	ID          string    `json:"id" gorm:"primaryKey;size:64"`
	TenantID    string    `json:"tenant_id,omitempty" gorm:"size:64;not null;default:default;index"`
	ContentHash string    `json:"content_hash" gorm:"size:64;index"`
	Texto       string    `json:"texto" gorm:"type:text"`
	Source      string    `json:"source" gorm:"size:255"`
	Secao       string    `json:"secao" gorm:"size:255"`
	Categoria   string    `json:"categoria" gorm:"size:100"`
	ChunkIndex  int       `json:"chunk_index"`
	UpdatedAt   string    `json:"updated_at" gorm:"size:64"`
	Embedding   []float64 `json:"embedding" gorm:"serializer:json;type:text"`
}

type IndicePoliticas struct {
	Version int             `json:"version"`
	Model   string          `json:"model"`
	Chunks  []ChunkPolitica `json:"chunks"`
}

type ResultadoPolitica struct {
	Texto        string  `json:"texto"`
	Source       string  `json:"source"`
	Secao        string  `json:"secao,omitempty"`
	Categoria    string  `json:"categoria"`
	Similaridade float64 `json:"similaridade"`
}

type RespostaPoliticas struct {
	Encontrado bool                `json:"encontrado"`
	Mensagem   string              `json:"mensagem,omitempty"`
	Trechos    []ResultadoPolitica `json:"trechos,omitempty"`
}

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

type EventoPedidoRequest struct {
	ExternalID    string `json:"external_id" binding:"required,max=120"`
	Cliente       string `json:"cliente" binding:"required,max=150"`
	Produto       string `json:"produto" binding:"required,max=200"`
	Quantidade    int    `json:"quantidade" binding:"required,min=1"`
	ValorCentavos *int64 `json:"valor_centavos" binding:"required,min=0"`
}

type TendenciaResultado struct {
	Termo           string  `json:"termo"`
	TotalBuscas     int64   `json:"total_buscas"`
	MediaResultados float64 `json:"media_resultados"`
}
