package ia

import (
	"context"
	"time"
)

// LojaToolsPort define a fronteira de acesso do agente de IA aos dados do domínio sem importar gorm.DB.
type LojaToolsPort interface {
	ObterFaturamentoJSON(ctx context.Context) (string, error)
	ListarPedidosJSON(ctx context.Context) (string, error)
	BuscarPedidoPorIDJSON(ctx context.Context, id int64) (string, error)
	BuscarTendenciasJSON(ctx context.Context, dias, limite int, semResultado bool) (string, error)
	GerarRelatorioExecutivoJSON(ctx context.Context, dias int) (string, error)
	CarregarIndicePoliticas(ctx context.Context, caminho string) ([]ChunkPolitica, error)
	BuscarScoresFullTextPoliticas(ctx context.Context, pergunta string) map[string]float64
	ListarMensagensSessao(ctx context.Context, sessionID string, limite int) ([]MensagemSessao, error)
	SalvarTurnoSessao(ctx context.Context, sessionID, pergunta, resposta string) error
}

type Message struct {
	Role        string     `json:"role"`
	Content     string     `json:"content,omitempty"`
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
	Pergunta  string `json:"pergunta" binding:"required,max=1000"`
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

func (MensagemSessao) TableName() string {
	return "mensagem_sessaos"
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

func (ChunkPolitica) TableName() string {
	return "chunk_politicas"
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

type TendenciasArgs struct {
	Dias         int  `json:"dias"`
	Limite       int  `json:"limite"`
	SemResultado bool `json:"sem_resultado"`
}

type RelatorioExecutivoArgs struct {
	Dias int `json:"dias"`
}
