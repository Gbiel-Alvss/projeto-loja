package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestListarPedidosService(t *testing.T) {
	env := setupTestEnv(t)
	criarPedidoTeste(t, env.service, "Lucas", []Item{{Nome: "Teclado", Preco: 35000}})
	criarPedidoTeste(t, env.service, "Ana", []Item{{Nome: "Mouse", Preco: 12000}})

	pedidos := env.service.ListarPedidos(contextoComTenantID(context.Background(), defaultTenantID))
	if len(pedidos) != 2 {
		t.Fatalf("esperava 2 pedidos, obteve %d", len(pedidos))
	}
}

func TestBuscarPedidoPorIDService(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)
	criado := criarPedidoTeste(t, env.service, "Lucas", []Item{{Nome: "Teclado", Preco: 35000}})

	pedido, err := env.service.BuscarPedidoPorID(ctx, criado.ID)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if pedido.Cliente != "Lucas" || len(pedido.Itens) != 1 {
		t.Fatalf("pedido inesperado: %+v", pedido)
	}

	if _, err := env.service.BuscarPedidoPorID(ctx, 999); !errors.Is(err, ErrPedidoNaoEncontrado) {
		t.Fatalf("esperava ErrPedidoNaoEncontrado, obteve %v", err)
	}

	if _, err := env.service.BuscarPedidoPorID(ctx, 0); !errors.Is(err, ErrPedidoNaoEncontrado) {
		t.Fatalf("esperava ErrPedidoNaoEncontrado para id=0, obteve %v", err)
	}
}

func TestExecutarToolAgente_ListarPedidos(t *testing.T) {
	env := setupTestEnv(t)
	criarPedidoTeste(t, env.service, "Lucas", []Item{{Nome: "Teclado", Preco: 35000}})

	resultado := env.agente.ExecutarTool(contextoComTenantID(context.Background(), defaultTenantID), "listar_pedidos", "{}")

	var pedidos []Pedido
	if err := json.Unmarshal([]byte(resultado), &pedidos); err != nil {
		t.Fatalf("esperava JSON válido de lista de pedidos, obteve %q: %v", resultado, err)
	}
	if len(pedidos) != 1 || pedidos[0].Cliente != "Lucas" || len(pedidos[0].Itens) != 1 {
		t.Fatalf("lista inesperada: %+v", pedidos)
	}
}

func TestExecutarToolAgente_BuscarPedidoPorID_Sucesso(t *testing.T) {
	env := setupTestEnv(t)
	criado := criarPedidoTeste(t, env.service, "Lucas", []Item{{Nome: "Teclado", Preco: 35000}})

	args, _ := json.Marshal(map[string]any{"pedido_id": criado.ID})
	resultado := env.agente.ExecutarTool(contextoComTenantID(context.Background(), defaultTenantID), "buscar_pedido_por_id", string(args))

	var pedido Pedido
	if err := json.Unmarshal([]byte(resultado), &pedido); err != nil {
		t.Fatalf("esperava JSON válido de pedido, obteve %q: %v", resultado, err)
	}
	if pedido.ID != criado.ID || pedido.Cliente != "Lucas" || len(pedido.Itens) != 1 {
		t.Fatalf("pedido inesperado: %+v", pedido)
	}
}

func TestExecutarToolAgente_BuscarPedidoPorID_ErrosEstruturados(t *testing.T) {
	env := setupTestEnv(t)

	casos := []struct {
		nome string
		args string
	}{
		{"nao_encontrado", `{"pedido_id": 999}`},
		{"id_zero", `{"pedido_id": 0}`},
		{"json_invalido", `{invalido`},
		{"sem_parametro", `{}`},
	}

	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			resultado := env.agente.ExecutarTool(contextoComTenantID(context.Background(), defaultTenantID), "buscar_pedido_por_id", tc.args)
			var payload map[string]string
			if err := json.Unmarshal([]byte(resultado), &payload); err != nil {
				t.Fatalf("esperava JSON estruturado de erro, obteve %q: %v", resultado, err)
			}
			if payload["erro"] == "" {
				t.Fatalf("esperava campo 'erro' preenchido, obteve %+v", payload)
			}
		})
	}
}

func TestExecutarAgenteComCliente_MultiTurno(t *testing.T) {
	env := setupTestEnv(t)
	criado := criarPedidoTeste(t, env.service, "Lucas", []Item{{Nome: "Teclado Mecânico", Preco: 35000}})

	chamadas := 0
	env.agente.EnviarChatFn = func(_ context.Context, req ChatRequest) (ChatResponde, error) {
		chamadas++
		switch chamadas {
		case 1:
			return ChatResponde{
				Choices: []Choice{{
					Message: Message{
						Role: "assistant",
						ToolCalls: []ToolCall{{
							ID:   "call_1",
							Type: "function",
							Function: FunctionCall{
								Name:      "listar_pedidos",
								Arguments: "{}",
							},
						}},
					},
				}},
			}, nil
		case 2:
			args, _ := json.Marshal(map[string]any{"pedido_id": criado.ID})
			return ChatResponde{
				Choices: []Choice{{
					Message: Message{
						Role: "assistant",
						ToolCalls: []ToolCall{{
							ID:   "call_2",
							Type: "function",
							Function: FunctionCall{
								Name:      "buscar_pedido_por_id",
								Arguments: string(args),
							},
						}},
					},
				}},
			}, nil
		default:
			return ChatResponde{
				Choices: []Choice{{
					Message: Message{
						Role:    "assistant",
						Content: "O pedido do Lucas contém: Teclado Mecânico.",
					},
				}},
			}, nil
		}
	}

	resp, err := env.agente.Executar(contextoComTenantID(context.Background(), defaultTenantID), "Quais itens estão no pedido do Lucas?", "")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if !strings.Contains(resp, "Teclado Mecânico") {
		t.Fatalf("esperava resposta contendo o item do Lucas, obteve %q", resp)
	}
	if chamadas != 3 {
		t.Fatalf("esperava 3 chamadas ao cliente LLM, obteve %d", chamadas)
	}
}

func TestExecutarAgenteComCliente_LimiteIteracoes(t *testing.T) {
	env := setupTestEnv(t)

	chamadas := 0
	env.agente.EnviarChatFn = func(_ context.Context, req ChatRequest) (ChatResponde, error) {
		chamadas++
		return ChatResponde{
			Choices: []Choice{{
				Message: Message{
					Role: "assistant",
					ToolCalls: []ToolCall{{
						ID:   "call_loop",
						Type: "function",
						Function: FunctionCall{
							Name:      "listar_pedidos",
							Arguments: "{}",
						},
					}},
				},
			}},
		}, nil
	}

	_, err := env.agente.Executar(contextoComTenantID(context.Background(), defaultTenantID), "Loop infinito", "")
	if err == nil {
		t.Fatalf("esperava erro ao atingir o limite máximo de iterações")
	}
	if chamadas != maxTurnosAgente {
		t.Fatalf("esperava %d chamadas antes de interromper, obteve %d", maxTurnosAgente, chamadas)
	}
}

func TestConstruirServidorMCP_RegistraTools(t *testing.T) {
	env := setupTestEnv(t)
	criado := criarPedidoTeste(t, env.service, "Lucas", []Item{{Nome: "Teclado", Preco: 35000}})

	s := construirServidorMCP(env.app.IAPort, env.agente.GerarEmbeddingFn)
	tools := s.ListTools()

	for _, nome := range []string{"obter_faturamento", "listar_pedidos", "buscar_pedido_por_id"} {
		if _, ok := tools[nome]; !ok {
			t.Fatalf("esperava tool %q registrada no servidor MCP", nome)
		}
	}

	toolBuscar := s.GetTool("buscar_pedido_por_id")
	res, err := toolBuscar.Handler(contextoComTenantID(context.Background(), defaultTenantID), mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "buscar_pedido_por_id",
			Arguments: map[string]any{"pedido_id": float64(criado.ID)},
		},
	})
	if err != nil {
		t.Fatalf("erro inesperado no handler MCP: %v", err)
	}
	if res == nil || len(res.Content) == 0 {
		t.Fatalf("esperava resultado não vazio do handler MCP")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestExecutarPostJSONComRetry_SucessoApos503(t *testing.T) {
	tentativas := 0
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			tentativas++
			if tentativas < 3 {
				return &http.Response{
					StatusCode: http.StatusServiceUnavailable,
					Body:       io.NopCloser(strings.NewReader(`{"error":"UNAVAILABLE"}`)),
					Header:     make(http.Header),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	body, err := executarPostJSONComRetry(
		context.Background(),
		client,
		"https://exemplo.invalid/v1/chat",
		map[string]string{"Authorization": "Bearer test"},
		[]byte(`{}`),
		3,
		time.Millisecond,
	)
	if err != nil {
		t.Fatalf("esperava sucesso na 3a tentativa, obteve erro: %v", err)
	}
	if string(body) != `{"ok":true}` || tentativas != 3 {
		t.Fatalf("resposta=%q tentativas=%d", string(body), tentativas)
	}
}

func TestExecutarPostJSONComRetry_CancelaComContexto(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	tentativas := 0
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			tentativas++
			cancel()
			return &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Body:       io.NopCloser(strings.NewReader(`{"error":"UNAVAILABLE"}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	_, err := executarPostJSONComRetry(
		ctx,
		client,
		"https://exemplo.invalid/v1/chat",
		nil,
		[]byte(`{}`),
		3,
		time.Second,
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("esperava context.Canceled imediato, obteve %v", err)
	}
	if tentativas != 1 {
		t.Fatalf("esperava parar após 1 tentativa ao cancelar contexto, fez %d", tentativas)
	}
}

func TestExecutarAgenteComCliente_MultiplasToolsNoMesmoTurno(t *testing.T) {
	env := setupTestEnv(t)
	criarPedidoTeste(t, env.service, "Lucas", []Item{{Nome: "Teclado", Preco: 35000}})

	var msgsSegundoTurno []Message
	chamadas := 0
	env.agente.EnviarChatFn = func(_ context.Context, req ChatRequest) (ChatResponde, error) {
		chamadas++
		if chamadas == 1 {
			return ChatResponde{
				Choices: []Choice{{
					Message: Message{
						Role: "assistant",
						ToolCalls: []ToolCall{
							{
								ID:   "call_fat",
								Type: "function",
								Function: FunctionCall{
									Name:      "obter_faturamento",
									Arguments: "{}",
								},
							},
							{
								ID:   "call_list",
								Type: "function",
								Function: FunctionCall{
									Name:      "listar_pedidos",
									Arguments: "{}",
								},
							},
						},
					},
				}},
			}, nil
		}

		msgsSegundoTurno = make([]Message, len(req.Messages))
		copy(msgsSegundoTurno, req.Messages)
		return ChatResponde{
			Choices: []Choice{{
				Message: Message{
					Role:    "assistant",
					Content: "Faturamento e pedidos consultados.",
				},
			}},
		}, nil
	}

	resp, err := env.agente.Executar(contextoComTenantID(context.Background(), defaultTenantID), "Qual o faturamento e quais os pedidos?", "")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if resp != "Faturamento e pedidos consultados." {
		t.Fatalf("resposta inesperada: %q", resp)
	}

	var toolIDs []string
	for _, m := range msgsSegundoTurno {
		if m.Role == "tool" {
			toolIDs = append(toolIDs, m.ToolCallID)
		}
	}
	if len(toolIDs) != 2 || toolIDs[0] != "call_fat" || toolIDs[1] != "call_list" {
		t.Fatalf("esperava respostas das 2 tools no mesmo turno, obteve %+v", toolIDs)
	}
}

func TestSemanticCache_HitPorSimilaridadeEExpiracao(t *testing.T) {
	agora := time.Date(2026, 12, 9, 18, 0, 0, 0, time.UTC)
	cache := NovoSemanticCache(0.92, 5*time.Minute, 10)
	cache.SetClock(func() time.Time { return agora })

	cache.Salvar(defaultTenantID, "", "Qual o prazo de troca?", []float64{1.0, 0.0}, "Até 30 dias corridos.")

	// Similaridade ~0.995 >= 0.92 -> hit
	resp, score, ok := cache.Buscar(defaultTenantID, "", []float64{0.99, 0.10})
	if !ok || resp != "Até 30 dias corridos." || score < 0.92 {
		t.Fatalf("esperava cache hit, obteve ok=%v score=%f resp=%q", ok, score, resp)
	}

	// Sessão diferente não vaza resposta
	if _, _, ok := cache.Buscar(defaultTenantID, "sessao-outro", []float64{1.0, 0.0}); ok {
		t.Fatalf("esperava isolamento entre sessões")
	}

	// Similaridade baixa -> miss
	if _, _, ok := cache.Buscar(defaultTenantID, "", []float64{0.0, 1.0}); ok {
		t.Fatalf("esperava cache miss para pergunta diferente")
	}

	// Expirado por TTL -> miss
	agora = agora.Add(6 * time.Minute)
	if _, _, ok := cache.Buscar(defaultTenantID, "", []float64{1.0, 0.0}); ok {
		t.Fatalf("esperava cache miss após expirar TTL")
	}
}

func TestAgente_SemanticCacheEvitaChamadaDuplicadaLLM(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)

	chamadasLLM := 0
	env.agente.EnviarChatFn = func(context.Context, ChatRequest) (ChatResponde, error) {
		chamadasLLM++
		return ChatResponde{
			Choices: []Choice{{Message: Message{Role: "assistant", Content: "O prazo de troca é de 30 dias."}}},
		}, nil
	}
	env.agente.GerarEmbeddingFn = func(_ context.Context, prompt string) ([]float64, error) {
		if strings.Contains(prompt, "troca") || strings.Contains(prompt, "trocar") {
			return []float64{0.99, 0.05}, nil
		}
		return []float64{0.0, 1.0}, nil
	}

	r1, err := env.agente.Executar(ctx, "Qual o prazo de troca?", "")
	if err != nil {
		t.Fatalf("erro na 1a pergunta: %v", err)
	}
	r2, err := env.agente.Executar(ctx, "Em quantos dias posso trocar?", "")
	if err != nil {
		t.Fatalf("erro na 2a pergunta: %v", err)
	}

	if r1 != r2 || chamadasLLM != 1 {
		t.Fatalf("esperava 1 chamada ao LLM (2a via semantic cache), chamadas=%d r1=%q r2=%q", chamadasLLM, r1, r2)
	}

	// Novo pedido invalida o semantic cache
	criarPedidoTeste(t, env.service, "Lucas", []Item{{Nome: "Teclado", Preco: 35000}})
	if _, err := env.agente.Executar(ctx, "Qual o prazo de troca?", ""); err != nil {
		t.Fatalf("erro na 3a pergunta: %v", err)
	}
	if chamadasLLM != 2 {
		t.Fatalf("esperava nova chamada ao LLM após invalidação por pedido, chamadas=%d", chamadasLLM)
	}
}

func TestEnviarChatStream_ParseiaSSEEToolCalls(t *testing.T) {
	sseBody := strings.Join([]string{
		`data: {"choices":[{"delta":{"content":"Olá, "}}]}`,
		`data: {"choices":[{"delta":{"content":"Lucas!"}}]}`,
		`data: [DONE]`,
		``,
	}, "\n")

	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(sseBody)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	var deltas []string
	msg, err := executarChatStreamComCliente(
		context.Background(),
		client,
		"https://exemplo.invalid/v1/chat",
		"key",
		ChatRequest{Model: "gemini-3.5-flash"},
		func(d string) error {
			deltas = append(deltas, d)
			return nil
		},
	)
	if err != nil {
		t.Fatalf("erro inesperado no stream: %v", err)
	}
	if len(deltas) != 2 || deltas[0] != "Olá, " || deltas[1] != "Lucas!" || msg.Content != "Olá, Lucas!" {
		t.Fatalf("deltas=%+v msg=%+v", deltas, msg)
	}
}

func TestAgenteEMCP_ObterTendenciasBusca(t *testing.T) {
	env := setupTestEnv(t)
	ctx := contextoComTenantID(context.Background(), defaultTenantID)

	agora := time.Now()
	if err := env.repo.SalvarEventos(ctx, []EventoBusca{
		{Termo: "placa de video rtx", ResultadosEncontrados: 0, CreatedAt: agora.Add(-1 * time.Hour)},
		{Termo: "placa de video rtx", ResultadosEncontrados: 0, CreatedAt: agora.Add(-2 * time.Hour)},
		{Termo: "mousepad", ResultadosEncontrados: 5, CreatedAt: agora.Add(-1 * time.Hour)},
	}); err != nil {
		t.Fatalf("falha ao salvar eventos: %v", err)
	}

	// 1. Confirma declaração da tool no catálogo do agente
	encontrou := false
	for _, tool := range ferramentasLoja() {
		if tool.Function.Name == "obter_tendencias_busca" {
			encontrou = true
			break
		}
	}
	if !encontrou {
		t.Fatalf("esperava tool obter_tendencias_busca em ferramentasLoja()")
	}

	// 2. Fluxo completo do AgenteIA chamando a tool obter_tendencias_busca
	chamadas := 0
	var payloadToolRecebido string
	env.agente.EnviarChatFn = func(_ context.Context, req ChatRequest) (ChatResponde, error) {
		chamadas++
		if chamadas == 1 {
			return ChatResponde{
				Choices: []Choice{{
					Message: Message{
						Role: "assistant",
						ToolCalls: []ToolCall{{
							ID:   "call_tendencias_1",
							Type: "function",
							Function: FunctionCall{
								Name:      "obter_tendencias_busca",
								Arguments: `{"dias":7,"limite":100,"sem_resultado":true}`,
							},
						}},
					},
				}},
			}, nil
		}
		for _, m := range req.Messages {
			if m.Role == "tool" && m.ToolCallID == "call_tendencias_1" {
				payloadToolRecebido = m.Content
			}
		}
		return ChatResponde{
			Choices: []Choice{{
				Message: Message{
					Role:    "assistant",
					Content: "O termo mais buscado sem resultado nos últimos 7 dias foi placa de video rtx (2 buscas).",
				},
			}},
		}, nil
	}

	resp, err := env.agente.Executar(ctx, "Quais os termos mais buscados nos últimos 7 dias sem resultado?", "")
	if err != nil {
		t.Fatalf("erro inesperado no agente: %v", err)
	}
	if !strings.Contains(resp, "placa de video rtx") {
		t.Fatalf("resposta inesperada do agente: %q", resp)
	}
	if !strings.Contains(payloadToolRecebido, `"placa de video rtx"`) || !strings.Contains(payloadToolRecebido, `"limite":50`) {
		t.Fatalf("esperava resultado filtrado com teto limite=50, obteve: %s", payloadToolRecebido)
	}
	if strings.Contains(payloadToolRecebido, `"mousepad"`) {
		t.Fatalf("não esperava 'mousepad' quando sem_resultado=true: %s", payloadToolRecebido)
	}

	// 3. Verifica argumentos vazios (padrões seguros) e JSON inválido
	padrao := env.agente.ExecutarTool(ctx, "obter_tendencias_busca", "")
	if !strings.Contains(padrao, `"dias":7`) || !strings.Contains(padrao, `"limite":10`) {
		t.Fatalf("esperava padrões dias=7 e limite=10, obteve: %s", padrao)
	}
	invalido := env.agente.ExecutarTool(ctx, "obter_tendencias_busca", "{invalido")
	if !strings.Contains(invalido, `"erro"`) {
		t.Fatalf("esperava erro estruturado para JSON inválido, obteve: %s", invalido)
	}

	// 4. Verifica registro e execução no servidor MCP
	s := construirServidorMCP(env.app.IAPort, env.agente.GerarEmbeddingFn)
	toolMCP := s.GetTool("obter_tendencias_busca")
	if toolMCP == nil {
		t.Fatalf("esperava tool obter_tendencias_busca registrada no servidor MCP")
	}
	resMCP, err := toolMCP.Handler(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "obter_tendencias_busca",
			Arguments: map[string]any{"dias": float64(7), "limite": float64(5), "sem_resultado": true},
		},
	})
	if err != nil || resMCP == nil || len(resMCP.Content) == 0 {
		t.Fatalf("erro inesperado no handler MCP: res=%+v err=%v", resMCP, err)
	}
}
