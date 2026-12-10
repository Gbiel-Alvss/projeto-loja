package pedidos

import (
	"context"
	"errors"
	"strings"
	"sync"

	"api_gin/internal/platform/tenant"

	"gorm.io/gorm"
)

type Service struct {
	repo             *Repository
	cacheMu          sync.RWMutex
	faturamentoCache map[string]FaturamentoResponse
	onPedidoAlterado func(tenantID string)
}

func NovoService(repo *Repository) *Service {
	return &Service{
		repo:             repo,
		faturamentoCache: make(map[string]FaturamentoResponse),
	}
}

func (s *Service) SetOnPedidoAlterado(fn func(tenantID string)) {
	s.cacheMu.Lock()
	s.onPedidoAlterado = fn
	s.cacheMu.Unlock()
}

func (s *Service) invalidarCaches(tenantID string) {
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
		Frete:      FreteFixoCentavos,
		TotalFinal: total + FreteFixoCentavos,
	}
}

func (s *Service) ProcessarPedido(ctx context.Context, p Pedido) (ReciboResposta, error) {
	if p.ExternalID != nil && *p.ExternalID != "" {
		if existente, achou := s.repo.BuscarPedidoPorExternalID(ctx, *p.ExternalID); achou {
			return montarRecibo(existente), nil
		}
	}

	p.Status = "CONFIRMADO"
	if err := s.repo.SalvarPedido(ctx, &p); err != nil {
		if p.ExternalID != nil && *p.ExternalID != "" {
			if existente, achou := s.repo.BuscarPedidoPorExternalID(ctx, *p.ExternalID); achou {
				return montarRecibo(existente), nil
			}
		}
		return ReciboResposta{}, err
	}

	s.invalidarCaches(tenant.TenantIDDoContexto(ctx))
	return montarRecibo(p), nil
}

func (s *Service) ProcessarPedidoWebhook(ctx context.Context, input PedidoWebhookInput) (Pedido, string, error) {
	statusNormalizado := NormalizarStatusWebhook(input.Status)
	if !StatusValidos[statusNormalizado] {
		return Pedido{}, "", ErrStatusInvalido
	}
	input.Status = statusNormalizado

	pedido, acao, err := s.repo.ProcessarPedidoWebhook(ctx, input)
	if err != nil {
		return Pedido{}, "", err
	}
	if acao != "duplicado" {
		s.invalidarCaches(tenant.TenantIDDoContexto(ctx))
	}
	return pedido, acao, nil
}

func (s *Service) ProcessarPedidoSDK(ctx context.Context, req EventoPedidoRequest) (Pedido, bool, error) {
	pedido, duplicado, err := s.repo.ProcessarPedidoSDK(ctx, req)
	if err != nil {
		return Pedido{}, false, err
	}
	if !duplicado {
		s.invalidarCaches(tenant.TenantIDDoContexto(ctx))
	}
	return pedido, duplicado, nil
}

func (s *Service) ImportarPedidosCSV(ctx context.Context, canal string, linhas []LinhaPedidoCSV) (int, int, error) {
	importados, duplicados, err := s.repo.ImportarPedidosCSV(ctx, canal, linhas)
	if err != nil {
		return 0, 0, err
	}
	if importados > 0 {
		s.invalidarCaches(tenant.TenantIDDoContexto(ctx))
	}
	return importados, duplicados, nil
}

func (s *Service) AtualizarStatusPedido(ctx context.Context, id int64, novoStatus string) (Pedido, error) {
	statusNormalizado := strings.ToUpper(strings.TrimSpace(novoStatus))
	if !StatusValidos[statusNormalizado] {
		return Pedido{}, ErrStatusInvalido
	}

	pedido, err := s.repo.AtualizarStatusPedido(ctx, id, statusNormalizado)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Pedido{}, ErrPedidoNaoEncontrado
		}
		return Pedido{}, err
	}

	s.invalidarCaches(tenant.TenantIDDoContexto(ctx))
	return pedido, nil
}

func (s *Service) RemoverPedido(ctx context.Context, id int64) error {
	if err := s.repo.RemoverPedido(ctx, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrPedidoNaoEncontrado
		}
		return err
	}
	s.invalidarCaches(tenant.TenantIDDoContexto(ctx))
	return nil
}

func (s *Service) ListarPedidos(ctx context.Context) []Pedido {
	return s.repo.ListarPedidos(ctx)
}

func (s *Service) ListarPedidosPaginados(ctx context.Context, filtro FiltroPedidos) ([]Pedido, int64, FiltroPedidos, error) {
	if filtro.Page <= 0 {
		filtro.Page = PaginaPadrao
	}
	if filtro.Limit <= 0 {
		filtro.Limit = LimitePadraoPedidos
	}
	if filtro.Limit > LimiteMaximoPedidos {
		filtro.Limit = LimiteMaximoPedidos
	}

	filtro.Cliente = strings.TrimSpace(filtro.Cliente)
	if filtro.Status != "" {
		filtro.Status = strings.ToUpper(strings.TrimSpace(filtro.Status))
		if !StatusValidos[filtro.Status] {
			return nil, 0, filtro, ErrStatusInvalido
		}
	}

	pedidos, total, err := s.repo.ListarPedidosPaginados(ctx, filtro)
	if err != nil {
		return nil, 0, filtro, err
	}
	return pedidos, total, filtro, nil
}

func (s *Service) BuscarPedidoPorID(ctx context.Context, id int64) (Pedido, error) {
	if id <= 0 {
		return Pedido{}, ErrPedidoNaoEncontrado
	}
	pedido, achou := s.repo.BuscarPedidoPorID(ctx, id)
	if !achou {
		return Pedido{}, ErrPedidoNaoEncontrado
	}
	return pedido, nil
}

func (s *Service) ObterFaturamento(ctx context.Context) FaturamentoResponse {
	tenantID, err := tenant.ExigirTenantID(ctx)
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
		if p.Status == "CANCELADO" || p.Status == StatusPedidoSDK {
			continue
		}
		totalPedidos++
		for _, item := range p.Itens {
			total += item.Preco
		}
		total += FreteFixoCentavos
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
