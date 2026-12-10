package main

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"sync"
	"unicode"

	"gorm.io/gorm"
)

var (
	ErrPedidoNaoEncontrado = errors.New("pedido não encontrado")
	ErrStatusInvalido      = errors.New("status inválido; valores permitidos: CONFIRMADO, EM_PREPARACAO, ENVIADO, ENTREGUE, CANCELADO")
)

var statusValidos = map[string]bool{
	"CONFIRMADO":    true,
	"EM_PREPARACAO": true,
	"ENVIADO":       true,
	"ENTREGUE":      true,
	"CANCELADO":     true,
}

const (
	freteFixoCentavos        int64 = 1500
	limiarSimilaridadePadrao       = 0.55
	topKPoliticasPadrao            = 3
	maxHistoricoSessao             = 20
	paginaPadrao                   = 1
	limitePadraoPedidos            = 20
	limiteMaximoPedidos            = 100
)

type LojaService struct {
	repo             *PedidoRepository
	buscaWorker      *BuscaWorker
	cacheMu          sync.RWMutex
	faturamentoCache map[string]FaturamentoResponse
	onPedidoAlterado func(tenantID string)
}

func NovoLojaService(repo *PedidoRepository) *LojaService {
	return &LojaService{
		repo:             repo,
		buscaWorker:      NovoBuscaWorker(repo, buscaBufferPadrao),
		faturamentoCache: make(map[string]FaturamentoResponse),
	}
}

func (s *LojaService) BuscaWorker() *BuscaWorker {
	return s.buscaWorker
}

func (s *LojaService) RegistrarBusca(evento EventoBusca) bool {
	if s == nil || s.buscaWorker == nil {
		return false
	}
	return s.buscaWorker.RegistrarBusca(evento)
}

func (s *LojaService) BuscarTendencias(ctx context.Context, dias, limite int, semResultado bool) ([]TendenciaResultado, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.BuscarTendencias(ctx, dias, limite, semResultado)
}

func (s *LojaService) invalidarCaches(tenantID string) {
	s.cacheMu.Lock()
	if tenantID == "" {
		s.faturamentoCache = make(map[string]FaturamentoResponse)
	} else {
		delete(s.faturamentoCache, tenantID)
	}
	cb := s.onPedidoAlterado
	s.cacheMu.Unlock()

	if cb != nil {
		cb(tenantID)
	}
}

func montarRecibo(p Pedido) ReciboResposta {
	var total int64
	for _, item := range p.Itens {
		total += item.Preco
	}
	return ReciboResposta{
		ID:         p.ID,
		Status:     p.Status,
		TotalItems: total,
		Frete:      freteFixoCentavos,
		TotalFinal: total + freteFixoCentavos,
	}
}

func (s *LojaService) ProcessarPedido(ctx context.Context, p Pedido) (ReciboResposta, error) {
	if p.ExternalID != nil && *p.ExternalID != "" {
		if existente, achou := s.repo.BuscarPedidoPorExternalID(ctx, *p.ExternalID); achou {
			return montarRecibo(existente), nil
		}
	}

	p.Status = "CONFIRMADO"
	if err := s.repo.SalvarPedido(ctx, &p); err != nil {
		// Trata corrida concorrente de dois webhooks idênticos chegando ao mesmo tempo
		if p.ExternalID != nil && *p.ExternalID != "" {
			if existente, achou := s.repo.BuscarPedidoPorExternalID(ctx, *p.ExternalID); achou {
				return montarRecibo(existente), nil
			}
		}
		return ReciboResposta{}, err
	}

	s.invalidarCaches(tenantIDDoContexto(ctx))
	return montarRecibo(p), nil
}

func (s *LojaService) ProcessarPedidoWebhook(ctx context.Context, input PedidoWebhookInput) (Pedido, string, error) {
	statusNormalizado := normalizarStatusWebhook(input.Status)
	if !statusValidos[statusNormalizado] {
		return Pedido{}, "", ErrStatusInvalido
	}
	input.Status = statusNormalizado

	pedido, acao, err := s.repo.ProcessarPedidoWebhook(ctx, input)
	if err != nil {
		return Pedido{}, "", err
	}
	if acao != "duplicado" {
		s.invalidarCaches(tenantIDDoContexto(ctx))
	}
	return pedido, acao, nil
}

func (s *LojaService) ProcessarPedidoSDK(ctx context.Context, req EventoPedidoRequest) (Pedido, bool, error) {
	pedido, duplicado, err := s.repo.ProcessarPedidoSDK(ctx, req)
	if err != nil {
		return Pedido{}, false, err
	}
	if !duplicado {
		s.invalidarCaches(tenantIDDoContexto(ctx))
	}
	return pedido, duplicado, nil
}

func (s *LojaService) AtualizarStatusPedido(ctx context.Context, id int64, novoStatus string) (Pedido, error) {
	statusNormalizado := strings.ToUpper(strings.TrimSpace(novoStatus))
	if !statusValidos[statusNormalizado] {
		return Pedido{}, ErrStatusInvalido
	}

	pedido, err := s.repo.AtualizarStatusPedido(ctx, id, statusNormalizado)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Pedido{}, ErrPedidoNaoEncontrado
		}
		return Pedido{}, err
	}

	s.invalidarCaches(tenantIDDoContexto(ctx))
	return pedido, nil
}

func (s *LojaService) RemoverPedido(ctx context.Context, id int64) error {
	if err := s.repo.RemoverPedido(ctx, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrPedidoNaoEncontrado
		}
		return err
	}
	s.invalidarCaches(tenantIDDoContexto(ctx))
	return nil
}

func (s *LojaService) ListarPedidos(ctx context.Context) []Pedido {
	return s.repo.ListarPedidos(ctx)
}

func (s *LojaService) ListarPedidosPaginados(ctx context.Context, filtro FiltroPedidos) ([]Pedido, int64, FiltroPedidos, error) {
	if filtro.Page <= 0 {
		filtro.Page = paginaPadrao
	}
	if filtro.Limit <= 0 {
		filtro.Limit = limitePadraoPedidos
	}
	if filtro.Limit > limiteMaximoPedidos {
		filtro.Limit = limiteMaximoPedidos
	}

	filtro.Cliente = strings.TrimSpace(filtro.Cliente)
	if filtro.Status != "" {
		filtro.Status = strings.ToUpper(strings.TrimSpace(filtro.Status))
		if !statusValidos[filtro.Status] {
			return nil, 0, filtro, ErrStatusInvalido
		}
	}

	pedidos, total, err := s.repo.ListarPedidosPaginados(ctx, filtro)
	if err != nil {
		return nil, 0, filtro, err
	}
	return pedidos, total, filtro, nil
}

func (s *LojaService) BuscarPedidoPorID(ctx context.Context, id int64) (Pedido, error) {
	if id <= 0 {
		return Pedido{}, ErrPedidoNaoEncontrado
	}
	pedido, achou := s.repo.BuscarPedidoPorID(ctx, id)
	if !achou {
		return Pedido{}, ErrPedidoNaoEncontrado
	}
	return pedido, nil
}

func (s *LojaService) ObterFaturamento(ctx context.Context) FaturamentoResponse {
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return FaturamentoResponse{}
	}

	s.cacheMu.RLock()
	if cached, ok := s.faturamentoCache[tenantID]; ok {
		s.cacheMu.RUnlock()
		return cached
	}
	s.cacheMu.RUnlock()

	var total int64
	var totalPedidos int
	pedidos := s.repo.ListarPedidos(ctx)

	for _, p := range pedidos {
		if p.Status == "CANCELADO" {
			continue
		}
		totalPedidos++
		for _, item := range p.Itens {
			total += item.Preco
		}
		total += freteFixoCentavos
	}

	resultado := FaturamentoResponse{
		TotalPedidos:  totalPedidos,
		TotalFaturado: total,
	}

	s.cacheMu.Lock()
	if s.faturamentoCache == nil {
		s.faturamentoCache = make(map[string]FaturamentoResponse)
	}
	s.faturamentoCache[tenantID] = resultado
	s.cacheMu.Unlock()

	return resultado
}

func (s *LojaService) CarregarIndicePoliticas(ctx context.Context, caminho string) ([]ChunkPolitica, error) {
	return s.repo.CarregarIndicePoliticas(ctx, caminho)
}

func (s *LojaService) BuscarScoresFullTextPoliticas(ctx context.Context, pergunta string) map[string]float64 {
	return s.repo.BuscarScoresFullTextPoliticas(ctx, pergunta)
}

func tokenizarBuscaLexica(texto string) []string {
	tokens := strings.FieldsFunc(strings.ToLower(texto), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_'
	})
	var filtrados []string
	for _, tk := range tokens {
		tk = strings.Trim(tk, "-_")
		if len(tk) >= 3 || strings.ContainsAny(tk, "0123456789") {
			filtrados = append(filtrados, tk)
		}
	}
	return filtrados
}

func CalcularScoreLexico(pergunta, texto, secao string) float64 {
	tokensPergunta := tokenizarBuscaLexica(pergunta)
	if len(tokensPergunta) == 0 {
		return 0
	}

	alvo := strings.ToLower(secao + " " + texto)
	tokensAlvo := make(map[string]bool)
	for _, tk := range tokenizarBuscaLexica(alvo) {
		tokensAlvo[tk] = true
	}

	var hits float64
	var pesoTotal float64
	for _, tk := range tokensPergunta {
		peso := 1.0
		// Códigos exatos (protocolos, SKUs com dígitos ou hífen) recebem peso maior
		if strings.ContainsAny(tk, "0123456789-_") {
			peso = 2.0
		}
		pesoTotal += peso
		if tokensAlvo[tk] || (peso > 1.0 && strings.Contains(alvo, tk)) {
			hits += peso
		}
	}

	if pesoTotal == 0 {
		return 0
	}
	return hits / pesoTotal
}

func SimilaridadeCosseno(v1, v2 []float64) float64 {
	if len(v1) == 0 || len(v1) != len(v2) {
		return 0
	}
	var produto, norm1, norm2 float64
	for i := range v1 {
		produto += v1[i] * v2[i]
		norm1 += v1[i] * v1[i]
		norm2 += v2[i] * v2[i]
	}
	if norm1 == 0 || norm2 == 0 {
		return 0
	}
	return produto / (math.Sqrt(norm1) * math.Sqrt(norm2))
}

func (s *LojaService) ConsultarPoliticas(
	ctx context.Context,
	pergunta string,
	chunks []ChunkPolitica,
	gerarEmbedding func(context.Context, string) ([]float64, error),
	limiar float64,
	topK int,
) (RespostaPoliticas, error) {
	return s.ConsultarPoliticasHibrido(ctx, pergunta, chunks, nil, gerarEmbedding, limiar, topK)
}

func (s *LojaService) ConsultarPoliticasHibrido(
	ctx context.Context,
	pergunta string,
	chunks []ChunkPolitica,
	scoresFTS map[string]float64,
	gerarEmbedding func(context.Context, string) ([]float64, error),
	limiar float64,
	topK int,
) (RespostaPoliticas, error) {
	if strings.TrimSpace(pergunta) == "" {
		return RespostaPoliticas{}, errors.New("pergunta é obrigatória")
	}
	if len(chunks) == 0 {
		return RespostaPoliticas{
			Encontrado: false,
			Mensagem:   "Não há informação cadastrada na base de políticas da loja. Informe ao usuário que não há informação cadastrada e não invente preços, prazos ou políticas.",
		}, nil
	}

	vetorPergunta, err := gerarEmbedding(ctx, pergunta)
	if err != nil {
		return RespostaPoliticas{}, err
	}

	var resultados []ResultadoPolitica
	for _, chunk := range chunks {
		scoreVetorial := SimilaridadeCosseno(vetorPergunta, chunk.Embedding)
		scoreLexico := CalcularScoreLexico(pergunta, chunk.Texto, chunk.Secao)
		if fts, ok := scoresFTS[chunk.ID]; ok && fts > scoreLexico {
			scoreLexico = fts
		}

		notaFinal := scoreVetorial
		if scoreLexico > 0 {
			notaFinal = (0.6 * scoreVetorial) + (0.4 * scoreLexico)
			if scoreLexico >= 0.5 && notaFinal < limiar {
				// Garante que correspondência exata de código/SKU/protocolo apareça
				notaFinal = limiar
			}
		}

		if notaFinal >= limiar {
			resultados = append(resultados, ResultadoPolitica{
				Texto:        chunk.Texto,
				Source:       chunk.Source,
				Secao:        chunk.Secao,
				Categoria:    chunk.Categoria,
				Similaridade: notaFinal,
			})
		}
	}

	if len(resultados) == 0 {
		return RespostaPoliticas{
			Encontrado: false,
			Mensagem:   "Não há informação cadastrada sobre esse tema acima do limiar de similaridade. Informe ao usuário que não há informação cadastrada e não invente preços, prazos ou políticas.",
		}, nil
	}

	sort.Slice(resultados, func(i, j int) bool {
		return resultados[i].Similaridade > resultados[j].Similaridade
	})
	if topK > 0 && len(resultados) > topK {
		resultados = resultados[:topK]
	}

	return RespostaPoliticas{
		Encontrado: true,
		Trechos:    resultados,
	}, nil
}

func (s *LojaService) CarregarHistoricoSessao(ctx context.Context, sessionID string) ([]Message, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil, nil
	}

	registros, err := s.repo.ListarMensagensSessao(ctx, sessionID, maxHistoricoSessao)
	if err != nil {
		return nil, err
	}

	mensagens := make([]Message, 0, len(registros))
	for _, r := range registros {
		mensagens = append(mensagens, Message{
			Role:    r.Role,
			Content: r.Content,
		})
	}
	return mensagens, nil
}

func (s *LojaService) SalvarHistoricoSessao(ctx context.Context, sessionID, pergunta, resposta string) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil
	}
	return s.repo.SalvarTurnoSessao(ctx, sessionID, pergunta, resposta)
}
