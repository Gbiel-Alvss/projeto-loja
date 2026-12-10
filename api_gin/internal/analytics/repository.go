package analytics

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"api_gin/internal/platform/tenant"

	"gorm.io/gorm"
)

var _ EventoBuscaRepository = (*Repository)(nil)

type Repository struct {
	db *gorm.DB
}

func NovoRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) dbCtx(ctx context.Context) *gorm.DB {
	if ctx == nil {
		ctx = context.Background()
	}
	return r.db.WithContext(ctx)
}

func (r *Repository) SalvarEventos(ctx context.Context, eventos []EventoBusca) error {
	if r == nil || r.db == nil || len(eventos) == 0 {
		return nil
	}
	ctxTenant := tenant.TenantIDDoContexto(ctx)
	for i := range eventos {
		eventos[i].TenantID = strings.TrimSpace(eventos[i].TenantID)
		if eventos[i].TenantID == "" {
			eventos[i].TenantID = ctxTenant
		}
		if eventos[i].TenantID == "" {
			return tenant.ErrTenantObrigatorio
		}
	}
	return r.dbCtx(ctx).Create(&eventos).Error
}

func (r *Repository) BuscarTendencias(ctx context.Context, dias int, limite int, semResultado bool) ([]TendenciaResultado, error) {
	if r == nil || r.db == nil {
		return nil, nil
	}
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return nil, err
	}
	if dias <= 0 {
		dias = 7
	}
	if limite <= 0 {
		limite = 10
	}

	desde := time.Now().Add(-time.Duration(dias) * 24 * time.Hour)
	query := r.dbCtx(ctx).
		Model(&EventoBusca{}).
		Select("termo, COUNT(*) AS total_buscas, COALESCE(AVG(resultados_encontrados), 0) AS media_resultados").
		Where("tenant_id = ? AND created_at >= ?", tenantID, desde)

	if semResultado {
		query = query.Where("resultados_encontrados = 0")
	}

	var resultados []TendenciaResultado
	err = query.
		Group("termo").
		Order("total_buscas DESC").
		Limit(limite).
		Scan(&resultados).Error
	if err != nil {
		return nil, err
	}
	return resultados, nil
}

func (r *Repository) GerarRelatorioExecutivo(ctx context.Context, dias int) (RelatorioExecutivoResponse, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return RelatorioExecutivoResponse{}, err
	}
	if dias <= 0 {
		dias = 30
	}
	if dias > 90 {
		dias = 90
	}

	agora := time.Now().UTC()
	inicio := agora.Add(-time.Duration(dias) * 24 * time.Hour)

	var pedidos []pedidoRelatorio
	if err := r.dbCtx(ctx).
		Preload("Itens").
		Where("tenant_id = ? AND created_at >= ?", tenantID, inicio).
		Find(&pedidos).Error; err != nil {
		return RelatorioExecutivoResponse{}, err
	}

	var eventosBusca []EventoBusca
	if err := r.dbCtx(ctx).
		Where("tenant_id = ? AND created_at >= ?", tenantID, inicio).
		Find(&eventosBusca).Error; err != nil {
		return RelatorioExecutivoResponse{}, err
	}

	var vendas RelatorioVendasResumo
	type canalAcum struct {
		totalPedidos int
		pedidosPagos int
		receitaConf  int64
	}
	porCanalMap := make(map[string]*canalAcum)
	serieMap := make(map[string]*RelatorioSerieDiariaItem)

	for i := dias - 1; i >= 0; i-- {
		diaStr := agora.AddDate(0, 0, -i).Format("2006-01-02")
		serieMap[diaStr] = &RelatorioSerieDiariaItem{Data: diaStr}
	}

	for _, p := range pedidos {
		vendas.TotalPedidos++
		var valorPedido int64
		for _, item := range p.Itens {
			valorPedido += item.Preco
		}

		canal := strings.ToLower(strings.TrimSpace(p.Canal))
		if canal == "" {
			canal = "manual"
		}
		ca, ok := porCanalMap[canal]
		if !ok {
			ca = &canalAcum{}
			porCanalMap[canal] = ca
		}
		ca.totalPedidos++

		diaPedido := p.CreatedAt.UTC().Format("2006-01-02")
		if p.CreatedAt.IsZero() {
			diaPedido = agora.Format("2006-01-02")
		}
		itemSerie, existeDia := serieMap[diaPedido]
		if !existeDia {
			itemSerie = &RelatorioSerieDiariaItem{Data: diaPedido}
			serieMap[diaPedido] = itemSerie
		}
		itemSerie.Pedidos++

		switch p.Status {
		case "CANCELADO":
			vendas.PedidosCancelados++
		case statusPedidoSDK:
			vendas.PedidosPendentes++
			vendas.ReceitaPendenteCentavos += valorPedido
		default:
			vendas.PedidosPagos++
			vendas.ReceitaConfirmadaCentavos += valorPedido
			ca.pedidosPagos++
			ca.receitaConf += valorPedido
			itemSerie.ReceitaCentavos += valorPedido
		}
	}

	if vendas.PedidosPagos > 0 {
		vendas.TicketMedioCentavos = vendas.ReceitaConfirmadaCentavos / int64(vendas.PedidosPagos)
	}

	porCanal := make([]RelatorioCanalResumo, 0, len(porCanalMap))
	for canal, ca := range porCanalMap {
		var ticket int64
		if ca.pedidosPagos > 0 {
			ticket = ca.receitaConf / int64(ca.pedidosPagos)
		}
		porCanal = append(porCanal, RelatorioCanalResumo{
			Canal:                     canal,
			TotalPedidos:              ca.totalPedidos,
			ReceitaConfirmadaCentavos: ca.receitaConf,
			TicketMedioCentavos:       ticket,
		})
	}
	sort.Slice(porCanal, func(i, j int) bool {
		if porCanal[i].ReceitaConfirmadaCentavos != porCanal[j].ReceitaConfirmadaCentavos {
			return porCanal[i].ReceitaConfirmadaCentavos > porCanal[j].ReceitaConfirmadaCentavos
		}
		return porCanal[i].Canal < porCanal[j].Canal
	})

	var totalBuscas int64
	var buscasSemResultado int64
	for _, ev := range eventosBusca {
		totalBuscas++
		if ev.ResultadosEncontrados == 0 {
			buscasSemResultado++
		}
		diaBusca := ev.CreatedAt.UTC().Format("2006-01-02")
		if itemSerie, ok := serieMap[diaBusca]; ok {
			itemSerie.Buscas++
		}
	}

	var taxaSemResultado float64
	if totalBuscas > 0 {
		taxaSemResultado = math.Round((float64(buscasSemResultado)/float64(totalBuscas))*10000) / 100
	}

	topTermos, err := r.BuscarTendencias(ctx, dias, 10, false)
	if err != nil {
		return RelatorioExecutivoResponse{}, err
	}
	if topTermos == nil {
		topTermos = []TendenciaResultado{}
	}

	topOportunidades, err := r.BuscarTendencias(ctx, dias, 10, true)
	if err != nil {
		return RelatorioExecutivoResponse{}, err
	}
	if topOportunidades == nil {
		topOportunidades = []TendenciaResultado{}
	}

	serieDiaria := make([]RelatorioSerieDiariaItem, 0, len(serieMap))
	for _, item := range serieMap {
		serieDiaria = append(serieDiaria, *item)
	}
	sort.Slice(serieDiaria, func(i, j int) bool {
		return serieDiaria[i].Data < serieDiaria[j].Data
	})

	return RelatorioExecutivoResponse{
		PeriodoDias: dias,
		Vendas:      vendas,
		PorCanal:    porCanal,
		Buscas: RelatorioBuscasResumo{
			TotalBuscas:         totalBuscas,
			BuscasSemResultado:  buscasSemResultado,
			TaxaSemResultadoPct: taxaSemResultado,
			TopTermos:           topTermos,
			TopOportunidades:    topOportunidades,
		},
		SerieDiaria: serieDiaria,
	}, nil
}
