package analytics

import "context"

type Service struct {
	repo        *Repository
	buscaWorker *BuscaWorker
}

func NovoService(repo *Repository) *Service {
	return &Service{
		repo:        repo,
		buscaWorker: NovoBuscaWorker(repo, BuscaBufferPadrao),
	}
}

func (s *Service) BuscaWorker() *BuscaWorker {
	return s.buscaWorker
}

func (s *Service) RegistrarBusca(evento EventoBusca) bool {
	if s == nil || s.buscaWorker == nil {
		return false
	}
	return s.buscaWorker.RegistrarBusca(evento)
}

func (s *Service) BuscarTendencias(ctx context.Context, dias, limite int, semResultado bool) ([]TendenciaResultado, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.BuscarTendencias(ctx, dias, limite, semResultado)
}

func (s *Service) GerarRelatorioExecutivo(ctx context.Context, dias int) (RelatorioExecutivoResponse, error) {
	if s == nil || s.repo == nil {
		return RelatorioExecutivoResponse{}, nil
	}
	return s.repo.GerarRelatorioExecutivo(ctx, dias)
}
