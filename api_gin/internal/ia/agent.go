package ia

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

	"api_gin/internal/platform/httpx"
	"api_gin/internal/platform/metrics"
	"api_gin/internal/platform/tenant"
)

const (
	MaxTurnosAgente         = 5
	SemanticCacheLimiar     = 0.92
	SemanticCacheTTL        = 10 * time.Minute
	SemanticCacheMaxEntries = 100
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

func (sc *SemanticCache) SetClock(fn func() time.Time) {
	if sc == nil || fn == nil {
		return
	}
	sc.mu.Lock()
	sc.agora = fn
	sc.mu.Unlock()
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
	port             LojaToolsPort
	metrics          *metrics.LojaMetrics
	EnviarChatFn     func(context.Context, ChatRequest) (ChatResponde, error)
	EnviarChatStream func(context.Context, ChatRequest, func(string) error) (Message, error)
	GerarEmbeddingFn func(context.Context, string) ([]float64, error)
	SemanticCache    *SemanticCache
	BuscadorProduto  BuscadorProdutoPort
	RegrasLoja       RegrasLojaPort
	Conhecimento     ConhecimentoAprendidoPort
}

func NovoAgenteIA(port LojaToolsPort, m *metrics.LojaMetrics) *AgenteIA {
	if m == nil {
		m = metrics.Default
	}
	return &AgenteIA{
		port:             port,
		metrics:          m,
		EnviarChatFn:     EnviarChat,
		EnviarChatStream: EnviarChatStream,
		GerarEmbeddingFn: GerarEmbedding,
		SemanticCache:    NovoSemanticCache(SemanticCacheLimiar, SemanticCacheTTL, SemanticCacheMaxEntries),
	}
}

func erroToolJSON(mensagem string) string {
	bytesJSON, _ := json.Marshal(map[string]string{"erro": mensagem})
	return string(bytesJSON)
}

func FerramentasLoja() []Tool {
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
		{
			Type: "function",
			Function: FunctionDefinition{
				Name:        "obter_relatorio_executivo",
				Description: "Quando usar (Admin): para obter o relatório executivo completo da loja com receita confirmada/pendente em centavos, ticket médio, vendas por canal (sdk, shopify, woocommerce, mercado_livre, shopee, manual), série diária e oportunidades perdidas de busca. Parâmetro opcional: dias (integer de 1 a 90, padrão 30).",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"dias": map[string]any{
							"type":        "integer",
							"description": "Janela de dias para o relatório executivo (1 a 90, padrão 30).",
						},
					},
				},
			},
		},
	}
}

func (a *AgenteIA) ExecutarTool(ctx context.Context, nome string, argumentosJSON string) string {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return erroToolJSON("tenant_id obrigatório no contexto")
	}
	slog.Info("executando tool", "request_id", httpx.RequestIDDoContexto(ctx), "tenant_id", tenantID, "tool", nome)

	switch nome {
	case "obter_faturamento":
		res, err := a.port.ObterFaturamentoJSON(ctx)
		if err != nil {
			return erroToolJSON("falha ao consultar faturamento")
		}
		return res

	case "listar_pedidos":
		res, err := a.port.ListarPedidosJSON(ctx)
		if err != nil {
			return erroToolJSON("falha ao listar pedidos")
		}
		return res

	case "buscar_pedido_por_id":
		var args struct {
			PedidoID int64 `json:"pedido_id"`
		}
		if err := json.Unmarshal([]byte(argumentosJSON), &args); err != nil || args.PedidoID <= 0 {
			return erroToolJSON("parâmetro 'pedido_id' inválido; informe um inteiro positivo")
		}
		res, err := a.port.BuscarPedidoPorIDJSON(ctx, args.PedidoID)
		if err != nil {
			return erroToolJSON(fmt.Sprintf("pedido %d não encontrado", args.PedidoID))
		}
		return res

	case "consultar_politicas":
		var args struct {
			Pergunta string `json:"pergunta"`
		}
		if err := json.Unmarshal([]byte(argumentosJSON), &args); err != nil || strings.TrimSpace(args.Pergunta) == "" {
			return erroToolJSON("parâmetro 'pergunta' é obrigatório")
		}
		return ExecutarConsultaPoliticasJSON(ctx, a.port, a.GerarEmbeddingFn, args.Pergunta)

	case "obter_tendencias_busca":
		var args TendenciasArgs
		if strings.TrimSpace(argumentosJSON) != "" {
			if err := json.Unmarshal([]byte(argumentosJSON), &args); err != nil {
				return erroToolJSON("parâmetros inválidos para obter_tendencias_busca")
			}
		}
		return ExecutarTendenciasBuscaJSON(ctx, a.port, args)

	case "obter_relatorio_executivo":
		var args RelatorioExecutivoArgs
		if strings.TrimSpace(argumentosJSON) != "" {
			if err := json.Unmarshal([]byte(argumentosJSON), &args); err != nil {
				return erroToolJSON("parâmetros inválidos para obter_relatorio_executivo")
			}
		}
		return ExecutarRelatorioExecutivoJSON(ctx, a.port, args)

	default:
		return erroToolJSON(fmt.Sprintf("ferramenta desconhecida: %s", nome))
	}
}

func ExecutarRelatorioExecutivoJSON(ctx context.Context, port LojaToolsPort, args RelatorioExecutivoArgs) string {
	if args.Dias <= 0 {
		args.Dias = 30
	}
	if args.Dias > 90 {
		args.Dias = 90
	}
	res, err := port.GerarRelatorioExecutivoJSON(ctx, args.Dias)
	if err != nil {
		return erroToolJSON("falha ao gerar relatório executivo")
	}
	return res
}

func ExecutarTendenciasBuscaJSON(ctx context.Context, port LojaToolsPort, args TendenciasArgs) string {
	if args.Dias <= 0 {
		args.Dias = 7
	}
	if args.Limite <= 0 {
		args.Limite = 10
	}
	if args.Limite > 50 {
		args.Limite = 50
	}
	res, err := port.BuscarTendenciasJSON(ctx, args.Dias, args.Limite, args.SemResultado)
	if err != nil {
		return erroToolJSON("falha ao consultar tendências de busca")
	}
	return res
}

func ExecutarConsultaPoliticasJSON(
	ctx context.Context,
	port LojaToolsPort,
	gerarEmbedding func(context.Context, string) ([]float64, error),
	pergunta string,
) string {
	if strings.TrimSpace(pergunta) == "" {
		return erroToolJSON("parâmetro 'pergunta' é obrigatório")
	}

	chunks, err := port.CarregarIndicePoliticas(ctx, "")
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

	scoresFTS := port.BuscarScoresFullTextPoliticas(ctx, pergunta)
	resp, err := ConsultarPoliticasHibrido(
		ctx,
		pergunta,
		chunks,
		scoresFTS,
		gerarEmbedding,
		LimiarSimilaridadePadrao,
		TopKPoliticasPadrao,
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

// SugerirRespostaPerguntaML gera sugestão de resposta para pergunta de anúncio usando EXCLUSIVAMENTE o RAG de políticas do tenant (zero tools financeiras).
func (a *AgenteIA) SugerirRespostaPerguntaML(ctx context.Context, pergunta string) string {
	if a == nil || a.port == nil || strings.TrimSpace(pergunta) == "" {
		return ""
	}
	contextoPoliticas := ExecutarConsultaPoliticasJSON(ctx, a.port, a.GerarEmbeddingFn, pergunta)

	modelo := os.Getenv("GEMINI_MODEL")
	if modelo == "" {
		modelo = "gemini-3.8-flash"
	}

	req := ChatRequest{
		Model: modelo,
		Tools: nil,
		Messages: []Message{
			{
				Role:    "system",
				Content: "Você é um atendente de pré-venda no Mercado Livre. Responda de forma curta, educada e objetiva usando APENAS as informações de políticas/catálogo fornecidas abaixo. Nunca mencione faturamento, dados internos ou invente prazos/preços ausentes.",
			},
			{
				Role:    "user",
				Content: fmt.Sprintf("Contexto oficial da loja (JSON):\n%s\n\nPergunta do comprador no anúncio:\n%s", contextoPoliticas, pergunta),
			},
		},
	}

	resp, err := a.EnviarChatFn(ctx, req)
	if err != nil || len(resp.Choices) == 0 {
		slog.Warn("falha ao gerar sugestão IA para pergunta ML; salvando pergunta sem sugestão", "tenant_id", tenant.TenantIDDoContexto(ctx), "err", err)
		return ""
	}
	return strings.TrimSpace(resp.Choices[0].Message.Content)
}

func (a *AgenteIA) carregarHistorico(ctx context.Context, sessionID string) ([]Message, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" || a.port == nil {
		return nil, nil
	}
	registros, err := a.port.ListarMensagensSessao(ctx, sessionID, MaxHistoricoSessao)
	if err != nil {
		return nil, err
	}
	return SanearHistoricoSessao(registros), nil
}

func (a *AgenteIA) salvarHistorico(ctx context.Context, sessionID, pergunta, resposta string) {
	sessionID = strings.TrimSpace(sessionID)
	pergunta = strings.TrimSpace(pergunta)
	resposta = strings.TrimSpace(resposta)
	if sessionID == "" || pergunta == "" || resposta == "" || a.port == nil {
		return
	}
	if err := a.port.SalvarTurnoSessao(ctx, sessionID, pergunta, resposta); err != nil {
		slog.Warn("falha ao salvar histórico da sessão", "request_id", httpx.RequestIDDoContexto(ctx), "session_id", sessionID, "err", err)
	}
}

func normalizarMensagemAssistenteToolCalls(msgIA Message) Message {
	if strings.TrimSpace(msgIA.Role) == "" {
		msgIA.Role = "assistant"
	}
	if len(msgIA.ToolCalls) > 0 {
		for i := range msgIA.ToolCalls {
			if strings.TrimSpace(msgIA.ToolCalls[i].Type) == "" {
				msgIA.ToolCalls[i].Type = "function"
			}
			if strings.TrimSpace(msgIA.ToolCalls[i].ID) == "" {
				msgIA.ToolCalls[i].ID = fmt.Sprintf("call_%d", i+1)
			}
			if strings.TrimSpace(msgIA.ToolCalls[i].Function.Arguments) == "" {
				msgIA.ToolCalls[i].Function.Arguments = "{}"
			}
		}
	}
	return msgIA
}

func MarshalEventoSSE(dados any) string {
	b, _ := json.Marshal(dados)
	return string(b)
}

func (a *AgenteIA) Executar(ctx context.Context, prompt, sessionID string) (string, error) {
	inicio := time.Now()
	cacheStatus := "miss"
	statusFinal := "error"
	defer func() {
		a.metrics.ObservarAgente("sync", cacheStatus, statusFinal, time.Since(inicio))
	}()

	if ctx == nil {
		ctx = context.Background()
	}
	tenantID, err := tenant.ExigirTenantID(ctx)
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
	if a.SemanticCache != nil && a.GerarEmbeddingFn != nil {
		if v, embErr := a.GerarEmbeddingFn(ctx, prompt); embErr == nil && len(v) > 0 {
			vetorPergunta = v
			if cachedResp, score, hit := a.SemanticCache.Buscar(tenantID, sessionID, vetorPergunta); hit {
				cacheStatus = "hit"
				slog.Info("semantic cache hit",
					"request_id", httpx.RequestIDDoContexto(ctx),
					"tenant_id", tenantID,
					"session_id", sessionID,
					"score", score,
				)
				a.salvarHistorico(ctx, sessionID, prompt, cachedResp)
				statusFinal = "ok"
				return cachedResp, nil
			}
		}
	}

	if sessionID != "" {
		historico, err := a.carregarHistorico(ctx, sessionID)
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
		Tools:    FerramentasLoja(),
	}

	for turno := 0; turno < MaxTurnosAgente; turno++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		resp, err := a.EnviarChatFn(ctx, req)
		if err != nil {
			return "", err
		}

		msgIA := resp.Choices[0].Message
		if len(msgIA.ToolCalls) == 0 {
			if a.SemanticCache != nil && len(vetorPergunta) > 0 {
				a.SemanticCache.Salvar(tenantID, sessionID, prompt, vetorPergunta, msgIA.Content)
			}
			a.salvarHistorico(ctx, sessionID, prompt, msgIA.Content)
			statusFinal = "ok"
			return msgIA.Content, nil
		}

		msgIA = normalizarMensagemAssistenteToolCalls(msgIA)
		req.Messages = append(req.Messages, msgIA)
		for _, chamada := range msgIA.ToolCalls {
			resultadoJSON := a.ExecutarTool(ctx, chamada.Function.Name, chamada.Function.Arguments)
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
		a.metrics.ObservarAgente("stream", cacheStatus, statusFinal, time.Since(inicio))
	}()

	if ctx == nil {
		ctx = context.Background()
	}
	tenantID, err := tenant.ExigirTenantID(ctx)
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
	if a.SemanticCache != nil && a.GerarEmbeddingFn != nil {
		if v, embErr := a.GerarEmbeddingFn(ctx, prompt); embErr == nil && len(v) > 0 {
			vetorPergunta = v
			if cachedResp, score, hit := a.SemanticCache.Buscar(tenantID, sessionID, vetorPergunta); hit {
				cacheStatus = "hit"
				slog.Info("semantic cache hit",
					"request_id", httpx.RequestIDDoContexto(ctx),
					"tenant_id", tenantID,
					"session_id", sessionID,
					"score", score,
				)
				if onDelta != nil {
					if err := onDelta(cachedResp); err != nil {
						return "", err
					}
				}
				a.salvarHistorico(ctx, sessionID, prompt, cachedResp)
				statusFinal = "ok"
				return cachedResp, nil
			}
		}
	}

	if sessionID != "" {
		historico, err := a.carregarHistorico(ctx, sessionID)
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
		Tools:    FerramentasLoja(),
		Stream:   true,
	}

	for turno := 0; turno < MaxTurnosAgente; turno++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		msgIA, err := a.EnviarChatStream(ctx, req, onDelta)
		if err != nil {
			return "", err
		}

		if len(msgIA.ToolCalls) == 0 {
			if a.SemanticCache != nil && len(vetorPergunta) > 0 {
				a.SemanticCache.Salvar(tenantID, sessionID, prompt, vetorPergunta, msgIA.Content)
			}
			a.salvarHistorico(ctx, sessionID, prompt, msgIA.Content)
			statusFinal = "ok"
			return msgIA.Content, nil
		}

		msgIA = normalizarMensagemAssistenteToolCalls(msgIA)
		req.Messages = append(req.Messages, msgIA)
		for _, chamada := range msgIA.ToolCalls {
			resultadoJSON := a.ExecutarTool(ctx, chamada.Function.Name, chamada.Function.Arguments)
			req.Messages = append(req.Messages, Message{
				Role:       "tool",
				ToolCallID: chamada.ID,
				Content:    resultadoJSON,
			})
		}
	}

	return "", errors.New("limite máximo de iterações do agente atingido")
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
		a.metrics.ObservarAgente("stream", cacheStatus, statusFinal, time.Since(inicio))
	}()

	if ctx == nil {
		ctx = context.Background()
	}
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return err
	}

	emitir := func(event string, dados any) error {
		if emit == nil {
			return nil
		}
		return emit(event, MarshalEventoSSE(dados))
	}

	mensagens := []Message{
		{
			Role:    "system",
			Content: "Você é o assistente da loja. Para dúvidas sobre trocas, devoluções, garantia, prazos ou frete, use sempre a tool consultar_politicas. Ao responder com base nos trechos retornados, cite a origem (arquivo em 'source' e seção em 'secao'). Se a tool retornar encontrado=false ou indicar que não há informação cadastrada, informe isso ao usuário e nunca invente preços, prazos ou políticas.",
		},
	}

	sessionID = strings.TrimSpace(sessionID)

	var vetorPergunta []float64
	if a.SemanticCache != nil && a.GerarEmbeddingFn != nil {
		if v, embErr := a.GerarEmbeddingFn(ctx, pergunta); embErr == nil && len(v) > 0 {
			vetorPergunta = v
			if cachedResp, score, hit := a.SemanticCache.Buscar(tenantID, sessionID, vetorPergunta); hit {
				cacheStatus = "hit"
				slog.Info("semantic cache hit",
					"request_id", httpx.RequestIDDoContexto(ctx),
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
				a.salvarHistorico(ctx, sessionID, pergunta, cachedResp)
				if err := emitir("done", map[string]any{"cached": true}); err != nil {
					return err
				}
				statusFinal = "ok"
				return nil
			}
		}
	}

	if sessionID != "" {
		historico, err := a.carregarHistorico(ctx, sessionID)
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
		Tools:    FerramentasLoja(),
		Stream:   true,
	}

	for turno := 0; turno < MaxTurnosAgente; turno++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		msgIA, err := a.EnviarChatStream(ctx, req, func(delta string) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return emitir("delta", map[string]string{"text": delta})
		})
		if err != nil {
			return err
		}

		if len(msgIA.ToolCalls) == 0 {
			if a.SemanticCache != nil && len(vetorPergunta) > 0 {
				a.SemanticCache.Salvar(tenantID, sessionID, pergunta, vetorPergunta, msgIA.Content)
			}
			a.salvarHistorico(ctx, sessionID, pergunta, msgIA.Content)
			if err := emitir("done", map[string]any{"cached": false}); err != nil {
				return err
			}
			statusFinal = "ok"
			return nil
		}

		msgIA = normalizarMensagemAssistenteToolCalls(msgIA)
		req.Messages = append(req.Messages, msgIA)
		for _, chamada := range msgIA.ToolCalls {
			if err := emitir("status", map[string]string{
				"step": "executando_tool",
				"tool": chamada.Function.Name,
			}); err != nil {
				return err
			}
			resultadoJSON := a.ExecutarTool(ctx, chamada.Function.Name, chamada.Function.Arguments)
			req.Messages = append(req.Messages, Message{
				Role:       "tool",
				ToolCallID: chamada.ID,
				Content:    resultadoJSON,
			})
		}
	}

	return errors.New("limite máximo de iterações do agente atingido")
}
