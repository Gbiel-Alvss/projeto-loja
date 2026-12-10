package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	maxTurnosAgente         = 5
	semanticCacheLimiar     = 0.92
	semanticCacheTTL        = 10 * time.Minute
	semanticCacheMaxEntries = 100
)

type entradaSemanticCache struct {
	TenantID  string
	SessionID string
	Pergunta  string
	Embedding []float64
	Resposta  string
	CriadoEm  time.Time
}

type SemanticCache struct {
	mu       sync.RWMutex
	limiar   float64
	ttl      time.Duration
	maxItens int
	entradas []entradaSemanticCache
	agora    func() time.Time
}

func NovoSemanticCache(limiar float64, ttl time.Duration, maxItens int) *SemanticCache {
	return &SemanticCache{
		limiar:   limiar,
		ttl:      ttl,
		maxItens: maxItens,
		agora:    time.Now,
	}
}

func (sc *SemanticCache) Limpar() {
	sc.LimparTenant("")
}

func (sc *SemanticCache) LimparTenant(tenantID string) {
	if sc == nil {
		return
	}
	tenantID = strings.TrimSpace(tenantID)
	sc.mu.Lock()
	defer sc.mu.Unlock()
	if tenantID == "" {
		sc.entradas = nil
		return
	}
	restantes := sc.entradas[:0]
	for _, item := range sc.entradas {
		if item.TenantID != tenantID {
			restantes = append(restantes, item)
		}
	}
	sc.entradas = restantes
}

func (sc *SemanticCache) Buscar(tenantID, sessionID string, vetor []float64) (string, float64, bool) {
	tenantID = strings.TrimSpace(tenantID)
	if sc == nil || tenantID == "" || len(vetor) == 0 {
		return "", 0, false
	}

	sc.mu.RLock()
	defer sc.mu.RUnlock()

	agora := sc.agora()
	var melhorResp string
	var melhorNota float64

	for _, item := range sc.entradas {
		if item.TenantID != tenantID || item.SessionID != sessionID {
			continue
		}
		if sc.ttl > 0 && agora.Sub(item.CriadoEm) > sc.ttl {
			continue
		}
		nota := SimilaridadeCosseno(vetor, item.Embedding)
		if nota >= sc.limiar && nota > melhorNota {
			melhorNota = nota
			melhorResp = item.Resposta
		}
	}

	if melhorNota == 0 {
		return "", 0, false
	}
	return melhorResp, melhorNota, true
}

func (sc *SemanticCache) Salvar(tenantID, sessionID, pergunta string, vetor []float64, resposta string) {
	tenantID = strings.TrimSpace(tenantID)
	if sc == nil || tenantID == "" || len(vetor) == 0 || strings.TrimSpace(resposta) == "" {
		return
	}

	sc.mu.Lock()
	defer sc.mu.Unlock()

	if sc.maxItens > 0 && len(sc.entradas) >= sc.maxItens {
		sc.entradas = sc.entradas[1:]
	}
	sc.entradas = append(sc.entradas, entradaSemanticCache{
		TenantID:  tenantID,
		SessionID: sessionID,
		Pergunta:  pergunta,
		Embedding: vetor,
		Resposta:  resposta,
		CriadoEm:  sc.agora(),
	})
}

type AgenteIA struct {
	service          *LojaService
	enviarChat       func(context.Context, ChatRequest) (ChatResponde, error)
	enviarChatStream func(context.Context, ChatRequest, func(string) error) (Message, error)
	gerarEmbedding   func(context.Context, string) ([]float64, error)
	semanticCache    *SemanticCache
}

func NovoAgenteIA(service *LojaService) *AgenteIA {
	cache := NovoSemanticCache(semanticCacheLimiar, semanticCacheTTL, semanticCacheMaxEntries)
	if service != nil {
		service.cacheMu.Lock()
		service.onPedidoAlterado = cache.LimparTenant
		service.cacheMu.Unlock()
	}

	return &AgenteIA{
		service:          service,
		enviarChat:       EnviarChat,
		enviarChatStream: EnviarChatStream,
		gerarEmbedding:   GerarEmbedding,
		semanticCache:    cache,
	}
}

type TendenciasArgs struct {
	Dias         int  `json:"dias"`
	Limite       int  `json:"limite"`
	SemResultado bool `json:"sem_resultado"`
}

func erroToolJSON(mensagem string) string {
	bytesJSON, _ := json.Marshal(map[string]string{"erro": mensagem})
	return string(bytesJSON)
}

func ferramentasLoja() []Tool {
	return []Tool{
		{
			Type: "function",
			Function: FunctionDefinition{
				Name:        "obter_faturamento",
				Description: "Quando usar: perguntas sobre receita total, faturamento ou quantidade total de pedidos ativos. Retorna JSON com total_pedidos e total_faturado em centavos (inteiro, ex: 36500 = R$ 365,00). Não requer parâmetros.",
				Parameters: map[string]any{
					"type":       "object",
					"properties": map[string]any{},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionDefinition{
				Name:        "listar_pedidos",
				Description: "Quando usar: para listar todos os pedidos da loja ou localizar o pedido de um cliente pelo nome (ex: 'pedido do Lucas'). Retorna array JSON de pedidos com pedido_id, cliente, status e items. Não requer parâmetros.",
				Parameters: map[string]any{
					"type":       "object",
					"properties": map[string]any{},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionDefinition{
				Name:        "buscar_pedido_por_id",
				Description: "Quando usar: para consultar detalhes, status e itens de um pedido específico quando o pedido_id numérico for conhecido. Retorna JSON do pedido com pedido_id, cliente, status e items. Parâmetro obrigatório: pedido_id (integer > 0).",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"pedido_id": map[string]any{
							"type":        "integer",
							"description": "ID numérico positivo do pedido a ser consultado.",
						},
					},
					"required": []string{"pedido_id"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionDefinition{
				Name:        "consultar_politicas",
				Description: "Quando usar: para responder dúvidas sobre políticas da loja como trocas, devoluções, garantia, prazos e frete. Retorna os trechos oficiais com arquivo (source) e seção (secao) para citação na resposta, ou indica explicitamente quando não há informação cadastrada (nunca invente políticas). Parâmetro obrigatório: pergunta (string).",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"pergunta": map[string]any{
							"type":        "string",
							"description": "Dúvida do cliente sobre trocas, devoluções, garantia, prazos ou frete.",
						},
					},
					"required": []string{"pergunta"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionDefinition{
				Name:        "obter_tendencias_busca",
				Description: "Quando usar: perguntas sobre termos mais buscados pelos clientes, tendências de pesquisa, demanda reprimida ou buscas sem resultado na loja. Retorna JSON com dias, limite, sem_resultado e a lista de termos com total_buscas e media_resultados. Todos os parâmetros são opcionais (padrões: dias=7, limite=10, sem_resultado=false).",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"dias": map[string]any{
							"type":        "integer",
							"description": "Janela de dias para análise (padrão 7).",
						},
						"limite": map[string]any{
							"type":        "integer",
							"description": "Quantidade máxima de termos retornados (padrão 10, teto 50).",
						},
						"sem_resultado": map[string]any{
							"type":        "boolean",
							"description": "Se true, filtra apenas buscas com 0 resultados (demanda reprimida). Padrão false.",
						},
					},
				},
			},
		},
	}
}

func (a *AgenteIA) executarTool(ctx context.Context, nome string, argumentosJSON string) string {
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return erroToolJSON("tenant_id obrigatório no contexto")
	}
	slog.Info("executando tool", "request_id", requestIDDoContexto(ctx), "tenant_id", tenantID, "tool", nome)

	switch nome {
	case "obter_faturamento":
		relatorio := a.service.ObterFaturamento(ctx)
		bytesJSON, err := json.Marshal(relatorio)
		if err != nil {
			return erroToolJSON("falha ao serializar faturamento")
		}
		return string(bytesJSON)

	case "listar_pedidos":
		pedidos := a.service.ListarPedidos(ctx)
		bytesJSON, err := json.Marshal(pedidos)
		if err != nil {
			return erroToolJSON("falha ao serializar lista de pedidos")
		}
		return string(bytesJSON)

	case "buscar_pedido_por_id":
		var args struct {
			PedidoID int64 `json:"pedido_id"`
		}
		if err := json.Unmarshal([]byte(argumentosJSON), &args); err != nil || args.PedidoID <= 0 {
			return erroToolJSON("parâmetro 'pedido_id' inválido; informe um inteiro positivo")
		}

		pedido, err := a.service.BuscarPedidoPorID(ctx, args.PedidoID)
		if err != nil {
			return erroToolJSON(fmt.Sprintf("pedido %d não encontrado", args.PedidoID))
		}

		bytesJSON, err := json.Marshal(pedido)
		if err != nil {
			return erroToolJSON("falha ao serializar pedido")
		}
		return string(bytesJSON)

	case "consultar_politicas":
		var args struct {
			Pergunta string `json:"pergunta"`
		}
		if err := json.Unmarshal([]byte(argumentosJSON), &args); err != nil || strings.TrimSpace(args.Pergunta) == "" {
			return erroToolJSON("parâmetro 'pergunta' é obrigatório")
		}
		return executarConsultaPoliticasJSON(ctx, a.service, a.gerarEmbedding, args.Pergunta)

	case "obter_tendencias_busca":
		var args TendenciasArgs
		if strings.TrimSpace(argumentosJSON) != "" {
			if err := json.Unmarshal([]byte(argumentosJSON), &args); err != nil {
				return erroToolJSON("parâmetros inválidos para obter_tendencias_busca")
			}
		}
		return executarTendenciasBuscaJSON(ctx, a.service, args)

	default:
		return erroToolJSON(fmt.Sprintf("ferramenta desconhecida: %s", nome))
	}
}

func executarTendenciasBuscaJSON(ctx context.Context, service *LojaService, args TendenciasArgs) string {
	if args.Dias <= 0 {
		args.Dias = 7
	}
	if args.Limite <= 0 {
		args.Limite = 10
	}
	if args.Limite > 50 {
		args.Limite = 50
	}

	tendencias, err := service.BuscarTendencias(ctx, args.Dias, args.Limite, args.SemResultado)
	if err != nil {
		return erroToolJSON("falha ao consultar tendências de busca")
	}
	if tendencias == nil {
		tendencias = []TendenciaResultado{}
	}

	bytesJSON, err := json.Marshal(map[string]any{
		"dias":          args.Dias,
		"limite":        args.Limite,
		"sem_resultado": args.SemResultado,
		"tendencias":    tendencias,
	})
	if err != nil {
		return erroToolJSON("falha ao serializar tendências de busca")
	}
	return string(bytesJSON)
}

func executarConsultaPoliticasJSON(
	ctx context.Context,
	service *LojaService,
	gerarEmbedding func(context.Context, string) ([]float64, error),
	pergunta string,
) string {
	if strings.TrimSpace(pergunta) == "" {
		return erroToolJSON("parâmetro 'pergunta' é obrigatório")
	}

	chunks, err := service.CarregarIndicePoliticas(ctx, "")
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			resp := RespostaPoliticas{
				Encontrado: false,
				Mensagem:   "Não há informação cadastrada na base de políticas (índice ainda não gerado). Informe ao usuário que não há informação cadastrada e não invente políticas.",
			}
			bytesJSON, _ := json.Marshal(resp)
			return string(bytesJSON)
		}
		return erroToolJSON("falha ao carregar base de políticas")
	}

	scoresFTS := service.BuscarScoresFullTextPoliticas(ctx, pergunta)
	resp, err := service.ConsultarPoliticasHibrido(
		ctx,
		pergunta,
		chunks,
		scoresFTS,
		gerarEmbedding,
		limiarSimilaridadePadrao,
		topKPoliticasPadrao,
	)
	if err != nil {
		return erroToolJSON("falha ao consultar políticas da loja")
	}
	bytesJSON, err := json.Marshal(resp)
	if err != nil {
		return erroToolJSON("falha ao serializar resposta de políticas")
	}
	return string(bytesJSON)
}

func (a *AgenteIA) Executar(ctx context.Context, prompt, sessionID string) (string, error) {
	inicio := time.Now()
	cacheStatus := "miss"
	statusFinal := "error"
	defer func() {
		appMetrics.ObservarAgente("sync", cacheStatus, statusFinal, time.Since(inicio))
	}()

	if ctx == nil {
		ctx = context.Background()
	}
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return "", err
	}

	mensagens := []Message{
		{
			Role:    "system",
			Content: "Você é o assistente da loja. Para dúvidas sobre trocas, devoluções, garantia, prazos ou frete, use sempre a tool consultar_politicas. Ao responder com base nos trechos retornados, cite a origem (arquivo em 'source' e seção em 'secao'). Se a tool retornar encontrado=false ou indicar que não há informação cadastrada, informe isso ao usuário e nunca invente preços, prazos ou políticas.",
		},
	}

	sessionID = strings.TrimSpace(sessionID)

	var vetorPergunta []float64
	if a.semanticCache != nil && a.gerarEmbedding != nil {
		if v, embErr := a.gerarEmbedding(ctx, prompt); embErr == nil && len(v) > 0 {
			vetorPergunta = v
			if cachedResp, score, hit := a.semanticCache.Buscar(tenantID, sessionID, vetorPergunta); hit {
				cacheStatus = "hit"
				slog.Info("semantic cache hit",
					"request_id", requestIDDoContexto(ctx),
					"tenant_id", tenantID,
					"session_id", sessionID,
					"score", score,
				)
				if sessionID != "" {
					if err := a.service.SalvarHistoricoSessao(ctx, sessionID, prompt, cachedResp); err != nil {
						slog.Warn("falha ao salvar histórico da sessão", "request_id", requestIDDoContexto(ctx), "session_id", sessionID, "err", err)
					}
				}
				statusFinal = "ok"
				return cachedResp, nil
			}
		}
	}

	if sessionID != "" {
		historico, err := a.service.CarregarHistoricoSessao(ctx, sessionID)
		if err != nil {
			return "", err
		}
		mensagens = append(mensagens, historico...)
	}

	mensagens = append(mensagens, Message{Role: "user", Content: prompt})

	modelo := os.Getenv("GEMINI_MODEL")
	if modelo == "" {
		modelo = "gemini-3.5-flash"
	}

	req := ChatRequest{
		Model:    modelo,
		Messages: mensagens,
		Tools:    ferramentasLoja(),
	}

	for turno := 0; turno < maxTurnosAgente; turno++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		resp, err := a.enviarChat(ctx, req)
		if err != nil {
			return "", err
		}

		msgIA := resp.Choices[0].Message
		if len(msgIA.ToolCalls) == 0 {
			if a.semanticCache != nil && len(vetorPergunta) > 0 {
				a.semanticCache.Salvar(tenantID, sessionID, prompt, vetorPergunta, msgIA.Content)
			}
			if sessionID != "" {
				if err := a.service.SalvarHistoricoSessao(ctx, sessionID, prompt, msgIA.Content); err != nil {
					slog.Warn("falha ao salvar histórico da sessão", "request_id", requestIDDoContexto(ctx), "session_id", sessionID, "err", err)
				}
			}
			statusFinal = "ok"
			return msgIA.Content, nil
		}

		req.Messages = append(req.Messages, msgIA)
		for _, chamada := range msgIA.ToolCalls {
			resultadoJSON := a.executarTool(ctx, chamada.Function.Name, chamada.Function.Arguments)
			req.Messages = append(req.Messages, Message{
				Role:       "tool",
				ToolCallID: chamada.ID,
				Content:    resultadoJSON,
			})
		}
	}

	return "", errors.New("limite máximo de iterações do agente atingido")
}

func (a *AgenteIA) ExecutarStream(
	ctx context.Context,
	prompt, sessionID string,
	onDelta func(string) error,
) (string, error) {
	inicio := time.Now()
	cacheStatus := "miss"
	statusFinal := "error"
	defer func() {
		appMetrics.ObservarAgente("stream", cacheStatus, statusFinal, time.Since(inicio))
	}()

	if ctx == nil {
		ctx = context.Background()
	}
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return "", err
	}

	mensagens := []Message{
		{
			Role:    "system",
			Content: "Você é o assistente da loja. Para dúvidas sobre trocas, devoluções, garantia, prazos ou frete, use sempre a tool consultar_politicas. Ao responder com base nos trechos retornados, cite a origem (arquivo em 'source' e seção em 'secao'). Se a tool retornar encontrado=false ou indicar que não há informação cadastrada, informe isso ao usuário e nunca invente preços, prazos ou políticas.",
		},
	}

	sessionID = strings.TrimSpace(sessionID)

	var vetorPergunta []float64
	if a.semanticCache != nil && a.gerarEmbedding != nil {
		if v, embErr := a.gerarEmbedding(ctx, prompt); embErr == nil && len(v) > 0 {
			vetorPergunta = v
			if cachedResp, score, hit := a.semanticCache.Buscar(tenantID, sessionID, vetorPergunta); hit {
				cacheStatus = "hit"
				slog.Info("semantic cache hit",
					"request_id", requestIDDoContexto(ctx),
					"tenant_id", tenantID,
					"session_id", sessionID,
					"score", score,
				)
				if onDelta != nil {
					if err := onDelta(cachedResp); err != nil {
						return "", err
					}
				}
				if sessionID != "" {
					if err := a.service.SalvarHistoricoSessao(ctx, sessionID, prompt, cachedResp); err != nil {
						slog.Warn("falha ao salvar histórico da sessão", "request_id", requestIDDoContexto(ctx), "session_id", sessionID, "err", err)
					}
				}
				statusFinal = "ok"
				return cachedResp, nil
			}
		}
	}

	if sessionID != "" {
		historico, err := a.service.CarregarHistoricoSessao(ctx, sessionID)
		if err != nil {
			return "", err
		}
		mensagens = append(mensagens, historico...)
	}

	mensagens = append(mensagens, Message{Role: "user", Content: prompt})

	modelo := os.Getenv("GEMINI_MODEL")
	if modelo == "" {
		modelo = "gemini-3.5-flash"
	}

	req := ChatRequest{
		Model:    modelo,
		Messages: mensagens,
		Tools:    ferramentasLoja(),
		Stream:   true,
	}

	for turno := 0; turno < maxTurnosAgente; turno++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		msgIA, err := a.enviarChatStream(ctx, req, onDelta)
		if err != nil {
			return "", err
		}

		if len(msgIA.ToolCalls) == 0 {
			if a.semanticCache != nil && len(vetorPergunta) > 0 {
				a.semanticCache.Salvar(tenantID, sessionID, prompt, vetorPergunta, msgIA.Content)
			}
			if sessionID != "" {
				if err := a.service.SalvarHistoricoSessao(ctx, sessionID, prompt, msgIA.Content); err != nil {
					slog.Warn("falha ao salvar histórico da sessão", "request_id", requestIDDoContexto(ctx), "session_id", sessionID, "err", err)
				}
			}
			statusFinal = "ok"
			return msgIA.Content, nil
		}

		req.Messages = append(req.Messages, msgIA)
		for _, chamada := range msgIA.ToolCalls {
			resultadoJSON := a.executarTool(ctx, chamada.Function.Name, chamada.Function.Arguments)
			req.Messages = append(req.Messages, Message{
				Role:       "tool",
				ToolCallID: chamada.ID,
				Content:    resultadoJSON,
			})
		}
	}

	return "", errors.New("limite máximo de iterações do agente atingido")
}

func marshalEventoSSE(dados any) string {
	b, _ := json.Marshal(dados)
	return string(b)
}

func (a *AgenteIA) PerguntarStream(
	ctx context.Context,
	sessionID, pergunta string,
	emit func(event, payload string) error,
) error {
	inicio := time.Now()
	cacheStatus := "miss"
	statusFinal := "error"
	defer func() {
		appMetrics.ObservarAgente("stream", cacheStatus, statusFinal, time.Since(inicio))
	}()

	if ctx == nil {
		ctx = context.Background()
	}
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return err
	}

	emitir := func(event string, dados any) error {
		if emit == nil {
			return nil
		}
		return emit(event, marshalEventoSSE(dados))
	}

	mensagens := []Message{
		{
			Role:    "system",
			Content: "Você é o assistente da loja. Para dúvidas sobre trocas, devoluções, garantia, prazos ou frete, use sempre a tool consultar_politicas. Ao responder com base nos trechos retornados, cite a origem (arquivo em 'source' e seção em 'secao'). Se a tool retornar encontrado=false ou indicar que não há informação cadastrada, informe isso ao usuário e nunca invente preços, prazos ou políticas.",
		},
	}

	sessionID = strings.TrimSpace(sessionID)

	var vetorPergunta []float64
	if a.semanticCache != nil && a.gerarEmbedding != nil {
		if v, embErr := a.gerarEmbedding(ctx, pergunta); embErr == nil && len(v) > 0 {
			vetorPergunta = v
			if cachedResp, score, hit := a.semanticCache.Buscar(tenantID, sessionID, vetorPergunta); hit {
				cacheStatus = "hit"
				slog.Info("semantic cache hit",
					"request_id", requestIDDoContexto(ctx),
					"tenant_id", tenantID,
					"session_id", sessionID,
					"score", score,
				)
				if err := emitir("status", map[string]string{"step": "cache"}); err != nil {
					return err
				}
				if err := emitir("delta", map[string]string{"text": cachedResp}); err != nil {
					return err
				}
				if sessionID != "" {
					if err := a.service.SalvarHistoricoSessao(ctx, sessionID, pergunta, cachedResp); err != nil {
						slog.Warn("falha ao salvar histórico da sessão", "request_id", requestIDDoContexto(ctx), "session_id", sessionID, "err", err)
					}
				}
				if err := emitir("done", map[string]any{"cached": true}); err != nil {
					return err
				}
				statusFinal = "ok"
				return nil
			}
		}
	}

	if sessionID != "" {
		historico, err := a.service.CarregarHistoricoSessao(ctx, sessionID)
		if err != nil {
			return err
		}
		mensagens = append(mensagens, historico...)
	}

	mensagens = append(mensagens, Message{Role: "user", Content: pergunta})

	modelo := os.Getenv("GEMINI_MODEL")
	if modelo == "" {
		modelo = "gemini-3.8-flash"
	}

	req := ChatRequest{
		Model:    modelo,
		Messages: mensagens,
		Tools:    ferramentasLoja(),
		Stream:   true,
	}

	for turno := 0; turno < maxTurnosAgente; turno++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		msgIA, err := a.enviarChatStream(ctx, req, func(delta string) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return emitir("delta", map[string]string{"text": delta})
		})
		if err != nil {
			return err
		}

		if len(msgIA.ToolCalls) == 0 {
			if a.semanticCache != nil && len(vetorPergunta) > 0 {
				a.semanticCache.Salvar(tenantID, sessionID, pergunta, vetorPergunta, msgIA.Content)
			}
			if sessionID != "" {
				if err := a.service.SalvarHistoricoSessao(ctx, sessionID, pergunta, msgIA.Content); err != nil {
					slog.Warn("falha ao salvar histórico da sessão", "request_id", requestIDDoContexto(ctx), "session_id", sessionID, "err", err)
				}
			}
			if err := emitir("done", map[string]any{"cached": false}); err != nil {
				return err
			}
			statusFinal = "ok"
			return nil
		}

		req.Messages = append(req.Messages, msgIA)
		for _, chamada := range msgIA.ToolCalls {
			if err := emitir("status", map[string]string{
				"step": "executando_tool",
				"tool": chamada.Function.Name,
			}); err != nil {
				return err
			}
			resultadoJSON := a.executarTool(ctx, chamada.Function.Name, chamada.Function.Arguments)
			req.Messages = append(req.Messages, Message{
				Role:       "tool",
				ToolCallID: chamada.ID,
				Content:    resultadoJSON,
			})
		}
	}

	return errors.New("limite máximo de iterações do agente atingido")
}
