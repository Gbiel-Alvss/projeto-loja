package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func construirServidorMCP(service *LojaService, gerarEmbedding func(context.Context, string) ([]float64, error)) *server.MCPServer {
	s := server.NewMCPServer("Loja MCP", "1.0.0")

	ferramentaFaturamento := mcp.NewTool(
		"obter_faturamento",
		mcp.WithDescription("Consulta os pedidos ativos e retorna o faturamento total em centavos (inteiro, ex: 36500 = R$ 365,00) e a quantidade de pedidos da loja. Não requer parâmetros."),
	)
	s.AddTool(ferramentaFaturamento, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		tenantID, err := exigirTenantID(ctx)
		if err != nil {
			return mcp.NewToolResultText(erroToolJSON("tenant_id obrigatório no contexto")), nil
		}
		slog.Info("executando tool MCP", "tool", "obter_faturamento", "tenant_id", tenantID)
		relatorio := service.ObterFaturamento(ctx)
		bytesJSON, err := json.Marshal(relatorio)
		if err != nil {
			return mcp.NewToolResultText(erroToolJSON("falha ao serializar faturamento")), nil
		}
		return mcp.NewToolResultText(string(bytesJSON)), nil
	})

	ferramentaListarPedidos := mcp.NewTool(
		"listar_pedidos",
		mcp.WithDescription("Lista todos os pedidos da loja com pedido_id, cliente, status e items. Útil para localizar pedidos pelo nome do cliente. Não requer parâmetros."),
	)
	s.AddTool(ferramentaListarPedidos, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		tenantID, err := exigirTenantID(ctx)
		if err != nil {
			return mcp.NewToolResultText(erroToolJSON("tenant_id obrigatório no contexto")), nil
		}
		slog.Info("executando tool MCP", "tool", "listar_pedidos", "tenant_id", tenantID)
		pedidos := service.ListarPedidos(ctx)
		bytesJSON, err := json.Marshal(pedidos)
		if err != nil {
			return mcp.NewToolResultText(erroToolJSON("falha ao serializar lista de pedidos")), nil
		}
		return mcp.NewToolResultText(string(bytesJSON)), nil
	})

	ferramentaBuscarPedido := mcp.NewTool(
		"buscar_pedido_por_id",
		mcp.WithDescription("Busca um pedido específico pelo seu pedido_id numérico positivo, retornando pedido_id, cliente, status e items."),
		mcp.WithNumber("pedido_id",
			mcp.Required(),
			mcp.Description("ID numérico positivo do pedido a ser consultado."),
		),
	)
	s.AddTool(ferramentaBuscarPedido, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		tenantID, err := exigirTenantID(ctx)
		if err != nil {
			return mcp.NewToolResultText(erroToolJSON("tenant_id obrigatório no contexto")), nil
		}
		slog.Info("executando tool MCP", "tool", "buscar_pedido_por_id", "tenant_id", tenantID)
		id, err := request.RequireInt("pedido_id")
		if err != nil || id <= 0 {
			return mcp.NewToolResultText(erroToolJSON("parâmetro 'pedido_id' inválido; informe um inteiro positivo")), nil
		}

		pedido, err := service.BuscarPedidoPorID(ctx, int64(id))
		if err != nil {
			return mcp.NewToolResultText(erroToolJSON(fmt.Sprintf("pedido %d não encontrado", id))), nil
		}

		bytesJSON, err := json.Marshal(pedido)
		if err != nil {
			return mcp.NewToolResultText(erroToolJSON("falha ao serializar pedido")), nil
		}
		return mcp.NewToolResultText(string(bytesJSON)), nil
	})

	ferramentaPoliticas := mcp.NewTool(
		"consultar_politicas",
		mcp.WithDescription("Consulta as políticas oficiais da loja (trocas, devoluções, garantia, prazos e frete) sem alucinar. Retorna trechos cadastrados ou indica explicitamente quando não há informação cadastrada."),
		mcp.WithString("pergunta",
			mcp.Required(),
			mcp.Description("Dúvida sobre trocas, devoluções, garantia, prazos ou frete."),
		),
	)
	s.AddTool(ferramentaPoliticas, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		tenantID, err := exigirTenantID(ctx)
		if err != nil {
			return mcp.NewToolResultText(erroToolJSON("tenant_id obrigatório no contexto")), nil
		}
		slog.Info("executando tool MCP", "tool", "consultar_politicas", "tenant_id", tenantID)
		pergunta, err := request.RequireString("pergunta")
		if err != nil || strings.TrimSpace(pergunta) == "" {
			return mcp.NewToolResultText(erroToolJSON("parâmetro 'pergunta' é obrigatório")), nil
		}
		return mcp.NewToolResultText(executarConsultaPoliticasJSON(ctx, service, gerarEmbedding, pergunta)), nil
	})

	ferramentaTendenciasBusca := mcp.NewTool(
		"obter_tendencias_busca",
		mcp.WithDescription("Consulta os termos mais buscados pelos clientes na loja no período informado, podendo filtrar apenas buscas sem resultado (demanda reprimida)."),
		mcp.WithNumber("dias",
			mcp.Description("Janela de dias para análise (padrão 7)."),
		),
		mcp.WithNumber("limite",
			mcp.Description("Quantidade máxima de termos retornados (padrão 10, teto 50)."),
		),
		mcp.WithBoolean("sem_resultado",
			mcp.Description("Se true, filtra apenas buscas com 0 resultados. Padrão false."),
		),
	)
	s.AddTool(ferramentaTendenciasBusca, func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		tenantID, err := exigirTenantID(ctx)
		if err != nil {
			return mcp.NewToolResultText(erroToolJSON("tenant_id obrigatório no contexto")), nil
		}
		slog.Info("executando tool MCP", "tool", "obter_tendencias_busca", "tenant_id", tenantID)
		args := TendenciasArgs{
			Dias:         request.GetInt("dias", 7),
			Limite:       request.GetInt("limite", 10),
			SemResultado: request.GetBool("sem_resultado", false),
		}
		return mcp.NewToolResultText(executarTendenciasBuscaJSON(ctx, service, args)), nil
	})

	return s
}

func extrairTenantDoRequestMCP(ctx context.Context, r *http.Request, identities map[string]AuthIdentity) context.Context {
	if r == nil {
		return ctx
	}
	providedKey := strings.TrimSpace(r.Header.Get("X-API-Key"))
	if providedKey == "" {
		authHeader := r.Header.Get("Authorization")
		if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
			providedKey = strings.TrimSpace(authHeader[len("Bearer "):])
		}
	}
	if providedKey == "" {
		return ctx
	}
	if id, ok := resolverIdentidadeAPIKey(providedKey, identities); ok {
		return contextoComTenantID(ctx, id.TenantID)
	}
	return ctx
}

func IniciarServidorMCP(service *LojaService, identities map[string]AuthIdentity) *server.SSEServer {
	s := construirServidorMCP(service, GerarEmbedding)
	sse := server.NewSSEServer(s, server.WithSSEContextFunc(func(ctx context.Context, r *http.Request) context.Context {
		return extrairTenantDoRequestMCP(ctx, r, identities)
	}))

	go func() {
		slog.Info("servidor MCP SSE/HTTP iniciado", "port", ":8081")
		if err := sse.Start(":8081"); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("erro no servidor MCP SSE", "port", ":8081", "err", err)
		}
	}()

	return sse
}
