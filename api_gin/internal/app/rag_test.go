package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func criarIndiceTemporario(t *testing.T, chunks []ChunkPolitica) string {
	t.Helper()
	dir := t.TempDir()
	caminho := filepath.Join(dir, "embeddings_politicas.json")

	indice := IndicePoliticas{
		Version: 1,
		Model:   "models/gemini-embedding-001",
		Chunks:  chunks,
	}
	dados, err := json.Marshal(indice)
	if err != nil {
		t.Fatalf("erro ao serializar indice de teste: %v", err)
	}
	if err := os.WriteFile(caminho, dados, 0600); err != nil {
		t.Fatalf("erro ao gravar indice de teste: %v", err)
	}
	return caminho
}

func TestCarregarIndicePoliticas(t *testing.T) {
	env := setupTestEnv(t)
	caminho := criarIndiceTemporario(t, []ChunkPolitica{
		{
			ID:         "abc123",
			Texto:      "Troca em ate 30 dias corridos.",
			Source:     "politicas.txt",
			Categoria:  "politicas_loja",
			ChunkIndex: 0,
			UpdatedAt:  "2026-12-09T15:00:00Z",
			Embedding:  []float64{1.0, 0.0},
		},
	})

	chunks, err := env.service.CarregarIndicePoliticas(contextoComTenantID(context.Background(), defaultTenantID), caminho)
	if err != nil {
		t.Fatalf("erro ao carregar indice: %v", err)
	}
	if len(chunks) != 1 || chunks[0].Texto != "Troca em ate 30 dias corridos." {
		t.Fatalf("chunks inesperados: %+v", chunks)
	}
}

func TestCarregarIndicePoliticas_DoBancoRelacional(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)
	t.Setenv("RAG_INDEX_PATH", "")

	err := env.repo.SalvarChunksPoliticas(ctx, []ChunkPolitica{
		{
			ID:         "db-1",
			Texto:      "Garantia legal de 90 dias.",
			Source:     "manual.pdf",
			Secao:      "Pagina 2",
			Categoria:  "politicas_loja",
			ChunkIndex: 0,
			UpdatedAt:  "2026-12-09T16:00:00Z",
			Embedding:  []float64{0.8, 0.2},
		},
	})
	if err != nil {
		t.Fatalf("erro ao salvar chunks no banco: %v", err)
	}

	chunks, err := env.service.CarregarIndicePoliticas(ctx, "")
	if err != nil {
		t.Fatalf("erro ao carregar chunks do banco: %v", err)
	}
	if len(chunks) != 1 || chunks[0].ID != "db-1" || chunks[0].Source != "manual.pdf" || chunks[0].Secao != "Pagina 2" {
		t.Fatalf("chunks do banco inesperados: %+v", chunks)
	}
}

func TestConsultarPoliticasService_EncontradoESemAlucinacao(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()
	chunks := []ChunkPolitica{
		{
			ID:        "1",
			Texto:     "Frete de retorno em caso de defeito e coberto integralmente pela loja.",
			Source:    "politicas.md",
			Secao:     "Frete e Garantia",
			Categoria: "politicas_loja",
			Embedding: []float64{1.0, 0.0},
		},
		{
			ID:        "2",
			Texto:     "Reembolso em ate 5 dias uteis.",
			Source:    "politicas.txt",
			Categoria: "politicas_loja",
			Embedding: []float64{0.0, 1.0},
		},
	}

	resp, err := env.service.ConsultarPoliticas(
		ctx,
		"Quem paga o frete de defeito?",
		chunks,
		func(context.Context, string) ([]float64, error) { return []float64{0.95, 0.05}, nil },
		0.55,
		2,
	)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if !resp.Encontrado || len(resp.Trechos) == 0 {
		t.Fatalf("esperava trecho encontrado, obteve %+v", resp)
	}
	if !strings.Contains(resp.Trechos[0].Texto, "defeito") {
		t.Fatalf("esperava trecho sobre defeito em primeiro, obteve %+v", resp.Trechos[0])
	}
	if resp.Trechos[0].Source != "politicas.md" || resp.Trechos[0].Secao != "Frete e Garantia" {
		t.Fatalf("esperava origem e secao no resultado, obteve %+v", resp.Trechos[0])
	}

	semMatch, err := env.service.ConsultarPoliticas(
		ctx,
		"Voces vendem geladeira?",
		chunks,
		func(context.Context, string) ([]float64, error) { return []float64{-1.0, 0.0}, nil },
		0.55,
		2,
	)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if semMatch.Encontrado {
		t.Fatalf("esperava Encontrado=false abaixo do limiar")
	}
	if !strings.Contains(strings.ToLower(semMatch.Mensagem), "não há informação cadastrada") {
		t.Fatalf("esperava instrucao anti-alucinacao na mensagem, obteve %q", semMatch.Mensagem)
	}
}

func TestExecutarToolAgente_ConsultarPoliticas(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)
	caminho := criarIndiceTemporario(t, []ChunkPolitica{
		{
			ID:        "1",
			Texto:     "Garantia legal de 90 dias para defeito de fabricacao.",
			Source:    "politicas.txt",
			Categoria: "politicas_loja",
			Embedding: []float64{1.0, 0.0},
		},
	})

	t.Setenv("RAG_INDEX_PATH", caminho)
	env.agente.GerarEmbeddingFn = func(context.Context, string) ([]float64, error) { return []float64{1.0, 0.0}, nil }

	resultado := env.agente.ExecutarTool(ctx, "consultar_politicas", `{"pergunta":"Qual o prazo de garantia?"}`)

	var resp RespostaPoliticas
	if err := json.Unmarshal([]byte(resultado), &resp); err != nil {
		t.Fatalf("esperava JSON válido de RespostaPoliticas, obteve %q: %v", resultado, err)
	}
	if !resp.Encontrado || len(resp.Trechos) != 1 {
		t.Fatalf("esperava 1 trecho encontrado, obteve %+v", resp)
	}

	erroResp := env.agente.ExecutarTool(ctx, "consultar_politicas", `{}`)
	var errMap map[string]string
	if err := json.Unmarshal([]byte(erroResp), &errMap); err != nil || errMap["erro"] == "" {
		t.Fatalf("esperava erro estruturado para parametro ausente, obteve %q", erroResp)
	}
}

func TestConstruirServidorMCP_RegistraConsultarPoliticas(t *testing.T) {
	env := setupTestEnv(t)
	caminho := criarIndiceTemporario(t, []ChunkPolitica{
		{
			ID:        "1",
			Texto:     "Troca em ate 30 dias corridos.",
			Source:    "politicas.txt",
			Categoria: "politicas_loja",
			Embedding: []float64{1.0, 0.0},
		},
	})
	t.Setenv("RAG_INDEX_PATH", caminho)

	s := construirServidorMCP(env.app.IAPort, func(context.Context, string) ([]float64, error) { return []float64{1.0, 0.0}, nil })
	tool := s.GetTool("consultar_politicas")
	if tool == nil {
		t.Fatalf("esperava tool consultar_politicas registrada no servidor MCP")
	}

	res, err := tool.Handler(contextoComTenantID(context.Background(), defaultTenantID), mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "consultar_politicas",
			Arguments: map[string]any{"pergunta": "Qual o prazo de troca?"},
		},
	})
	if err != nil || res == nil || len(res.Content) == 0 {
		t.Fatalf("falha ao executar tool MCP consultar_politicas: res=%v err=%v", res, err)
	}
}

func TestConsultarPoliticas_BuscaHibridaCodigoExato(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()

	chunks := []ChunkPolitica{
		{
			ID:        "sku",
			Texto:     "Para o produto SKU-X99 e protocolo PROT-8842, a troca tem prazo especial de 7 dias.",
			Source:    "manual.pdf",
			Secao:     "Codigos Especiais",
			Categoria: "politicas_loja",
			Embedding: []float64{0.0, 1.0}, // ortogonal à pergunta
		},
		{
			ID:        "geral",
			Texto:     "Política padrão de entregas.",
			Source:    "politicas.md",
			Secao:     "Entrega",
			Categoria: "politicas_loja",
			Embedding: []float64{0.3, 0.7},
		},
	}

	resp, err := env.service.ConsultarPoliticasHibrido(
		ctx,
		"SKU-X99",
		chunks,
		nil,
		func(context.Context, string) ([]float64, error) { return []float64{1.0, 0.0}, nil },
		0.55,
		2,
	)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if !resp.Encontrado || len(resp.Trechos) == 0 || !strings.Contains(resp.Trechos[0].Texto, "SKU-X99") {
		t.Fatalf("esperava encontrar chunk pelo código exato SKU-X99, obteve %+v", resp)
	}
}

func TestConsultarPoliticas_BuscaHibridaComTSVectorPostgresSimulado(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()

	chunks := []ChunkPolitica{
		{
			ID:        "fts-hit",
			Texto:     "Regra para devolução com código de rastreio.",
			Source:    "politicas.md",
			Secao:     "Rastreio",
			Embedding: []float64{0.4, 0.6},
		},
		{
			ID:        "outro",
			Texto:     "Texto genérico sem relação.",
			Source:    "politicas.md",
			Secao:     "Geral",
			Embedding: []float64{0.4, 0.6},
		},
	}

	scoresFTS := map[string]float64{"fts-hit": 1.0}
	resp, err := env.service.ConsultarPoliticasHibrido(
		ctx,
		"rastreio",
		chunks,
		scoresFTS,
		func(context.Context, string) ([]float64, error) { return []float64{1.0, 0.0}, nil },
		0.55,
		2,
	)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if !resp.Encontrado || len(resp.Trechos) == 0 || resp.Trechos[0].Secao != "Rastreio" {
		t.Fatalf("esperava chunk 'Rastreio' ranqueado em 1º pelo tsvector, obteve %+v", resp)
	}
}
