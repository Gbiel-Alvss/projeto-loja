package app

import (
	"context"
	"encoding/json"
	"os"
	"strings"

	"api_gin/internal/analytics"
	"api_gin/internal/ia"
	"api_gin/internal/marketplaces"
	"api_gin/internal/pedidos"
	"api_gin/internal/platform/tenant"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	_ ia.LojaToolsPort            = (*IALojaPort)(nil)
	_ marketplaces.PedidoIngestor = (*MarketplacePedidoAdapter)(nil)
)

// IALojaPort implementa ia.LojaToolsPort conectando internal/ia aos serviços de domínio e persistência de RAG/sessão.
type IALojaPort struct {
	db        *gorm.DB
	pedidos   *pedidos.Service
	analytics *analytics.Service
}

func NovoIALojaPort(db *gorm.DB, p *pedidos.Service, a *analytics.Service) *IALojaPort {
	return &IALojaPort{db: db, pedidos: p, analytics: a}
}

func (p *IALojaPort) dbCtx(ctx context.Context) *gorm.DB {
	if ctx == nil {
		ctx = context.Background()
	}
	return p.db.WithContext(ctx)
}

func (p *IALojaPort) ObterFaturamentoJSON(ctx context.Context) (string, error) {
	rel := p.pedidos.ObterFaturamento(ctx)
	b, err := json.Marshal(rel)
	return string(b), err
}

func (p *IALojaPort) ListarPedidosJSON(ctx context.Context) (string, error) {
	lista := p.pedidos.ListarPedidos(ctx)
	b, err := json.Marshal(lista)
	return string(b), err
}

func (p *IALojaPort) BuscarPedidoPorIDJSON(ctx context.Context, id int64) (string, error) {
	ped, err := p.pedidos.BuscarPedidoPorID(ctx, id)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(ped)
	return string(b), err
}

func (p *IALojaPort) BuscarTendenciasJSON(ctx context.Context, dias, limite int, semResultado bool) (string, error) {
	tendencias, err := p.analytics.BuscarTendencias(ctx, dias, limite, semResultado)
	if err != nil {
		return "", err
	}
	if tendencias == nil {
		tendencias = []analytics.TendenciaResultado{}
	}
	b, err := json.Marshal(map[string]any{
		"dias":          dias,
		"limite":        limite,
		"sem_resultado": semResultado,
		"tendencias":    tendencias,
	})
	return string(b), err
}

func (p *IALojaPort) GerarRelatorioExecutivoJSON(ctx context.Context, dias int) (string, error) {
	rel, err := p.analytics.GerarRelatorioExecutivo(ctx, dias)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(rel)
	return string(b), err
}

func (p *IALojaPort) SalvarChunksPoliticas(ctx context.Context, chunks []ia.ChunkPolitica) error {
	if p == nil || p.db == nil || len(chunks) == 0 {
		return nil
	}
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return err
	}
	for i := range chunks {
		chunks[i].TenantID = tenantID
	}
	return p.dbCtx(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&chunks).Error
}

func (p *IALojaPort) CarregarIndicePoliticas(ctx context.Context, caminho string) ([]ia.ChunkPolitica, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return nil, err
	}
	if caminho == "" {
		caminho = os.Getenv("RAG_INDEX_PATH")
	}
	if caminho != "" {
		dados, err := os.ReadFile(caminho)
		if err != nil {
			return nil, err
		}

		var indice ia.IndicePoliticas
		if err := json.Unmarshal(dados, &indice); err != nil {
			return nil, err
		}
		filtrados := make([]ia.ChunkPolitica, 0, len(indice.Chunks))
		for _, ch := range indice.Chunks {
			if ch.TenantID == "" || ch.TenantID == tenantID {
				filtrados = append(filtrados, ch)
			}
		}
		return filtrados, nil
	}

	if p == nil || p.db == nil {
		return nil, nil
	}
	var chunks []ia.ChunkPolitica
	if err := p.dbCtx(ctx).Where("tenant_id = ?", tenantID).Order("chunk_index asc").Find(&chunks).Error; err != nil {
		return nil, err
	}
	return chunks, nil
}

func (p *IALojaPort) BuscarScoresFullTextPoliticas(ctx context.Context, pergunta string) map[string]float64 {
	if p == nil || p.db == nil || p.db.Dialector.Name() != "postgres" {
		return nil
	}
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return nil
	}
	pergunta = strings.TrimSpace(pergunta)
	if pergunta == "" {
		return nil
	}

	type ftsRow struct {
		ID   string
		Rank float64
	}
	var rows []ftsRow
	err = p.dbCtx(ctx).Raw(
		`SELECT id, ts_rank(texto_tsv, plainto_tsquery('portuguese', ?)) AS rank
		 FROM chunk_politicas
		 WHERE tenant_id = ? AND texto_tsv @@ plainto_tsquery('portuguese', ?)
		 ORDER BY rank DESC
		 LIMIT 20`,
		pergunta, tenantID, pergunta,
	).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil
	}

	maxRank := rows[0].Rank
	if maxRank <= 0 {
		maxRank = 1
	}
	scores := make(map[string]float64, len(rows))
	for _, row := range rows {
		scores[row.ID] = row.Rank / maxRank
	}
	return scores
}

func (p *IALojaPort) ListarMensagensSessao(ctx context.Context, sessionID string, limite int) ([]ia.MensagemSessao, error) {
	if p == nil || p.db == nil {
		return nil, nil
	}
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return nil, err
	}
	var mensagens []ia.MensagemSessao
	query := p.dbCtx(ctx).Where("tenant_id = ? AND session_id = ?", tenantID, sessionID).Order("id desc")
	if limite > 0 {
		query = query.Limit(limite)
	}
	if err := query.Find(&mensagens).Error; err != nil {
		return nil, err
	}

	for i, j := 0, len(mensagens)-1; i < j; i, j = i+1, j-1 {
		mensagens[i], mensagens[j] = mensagens[j], mensagens[i]
	}
	return mensagens, nil
}

func (p *IALojaPort) SalvarTurnoSessao(ctx context.Context, sessionID, pergunta, resposta string) error {
	if p == nil || p.db == nil {
		return nil
	}
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return err
	}
	registros := []ia.MensagemSessao{
		{TenantID: tenantID, SessionID: sessionID, Role: "user", Content: pergunta},
		{TenantID: tenantID, SessionID: sessionID, Role: "assistant", Content: resposta},
	}
	return p.dbCtx(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Create(&registros).Error
	})
}

// MarketplacePedidoAdapter adapta pedidos.Service para marketplaces.PedidoIngestor.
type MarketplacePedidoAdapter struct {
	pedidos *pedidos.Service
}

func (a *MarketplacePedidoAdapter) ProcessarPedidoMarketplace(ctx context.Context, input marketplaces.PedidoWebhookInput) (any, string, error) {
	return a.pedidos.ProcessarPedidoWebhook(ctx, pedidos.PedidoWebhookInput{
		ExternalID:    input.ExternalID,
		Cliente:       input.Cliente,
		Produto:       input.Produto,
		Quantidade:    input.Quantidade,
		ValorCentavos: input.ValorCentavos,
		Status:        input.Status,
		Provedor:      input.Provedor,
	})
}
