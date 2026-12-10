package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type EventoBuscaRepository interface {
	SalvarEventos(ctx context.Context, eventos []EventoBusca) error
	BuscarTendencias(ctx context.Context, dias int, limite int, semResultado bool) ([]TendenciaResultado, error)
}

var _ EventoBuscaRepository = (*PedidoRepository)(nil)

type PedidoRepository struct {
	db *gorm.DB
}

func NovoPedidoRepository(db *gorm.DB) *PedidoRepository {
	return &PedidoRepository{db: db}
}

func (r *PedidoRepository) dbCtx(ctx context.Context) *gorm.DB {
	if ctx == nil {
		ctx = context.Background()
	}
	return r.db.WithContext(ctx)
}

func iniciarBanco(databaseURL string) *gorm.DB {
	database, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		panic("Falha ao conectar no banco de dados Postgres: " + err.Error())
	}

	sqlDB, err := database.DB()
	if err != nil {
		panic("Falha ao obter sql.DB para migrações: " + err.Error())
	}

	if err := AplicarMigracoes(context.Background(), sqlDB, migrationsFS); err != nil {
		panic("Falha ao aplicar migrações SQL: " + err.Error())
	}

	return database
}

func fecharBanco(database *gorm.DB) error {
	if database == nil {
		return nil
	}
	sqlDB, err := database.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

func registrarEventoOutboxTx(tx *gorm.DB, tenantID, eventType string, aggregateID int64, dados any) error {
	payloadBytes, err := json.Marshal(dados)
	if err != nil {
		return err
	}
	evento := OutboxEvent{
		TenantID:    tenantID,
		EventType:   eventType,
		AggregateID: aggregateID,
		Payload:     string(payloadBytes),
		Status:      "PENDING",
	}
	return tx.Create(&evento).Error
}

func (r *PedidoRepository) SalvarPedido(ctx context.Context, p *Pedido) error {
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return err
	}
	p.TenantID = tenantID
	return r.dbCtx(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(p).Error; err != nil {
			return err
		}
		return registrarEventoOutboxTx(tx, tenantID, "pedido.criado", p.ID, p)
	})
}

func (r *PedidoRepository) ProcessarPedidoWebhook(ctx context.Context, input PedidoWebhookInput) (Pedido, string, error) {
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return Pedido{}, "", err
	}
	extID := strings.TrimSpace(input.ExternalID)
	if extID == "" {
		return Pedido{}, "", gorm.ErrInvalidData
	}

	novoStatus := normalizarStatusWebhook(input.Status)
	var resultado Pedido
	var acao string

	executar := func() error {
		return r.dbCtx(ctx).Transaction(func(tx *gorm.DB) error {
			var existente Pedido
			errBusca := tx.Preload("Itens").
				Where("tenant_id = ? AND external_id = ?", tenantID, extID).
				First(&existente).Error

			if errBusca != nil && !errors.Is(errBusca, gorm.ErrRecordNotFound) {
				return errBusca
			}

			if errors.Is(errBusca, gorm.ErrRecordNotFound) {
				extCopy := extID
				novo := Pedido{
					TenantID:   tenantID,
					ExternalID: &extCopy,
					Cliente:    input.Cliente,
					Status:     novoStatus,
					Itens: []Item{
						{
							Nome:  input.Produto,
							Preco: input.ValorCentavos,
						},
					},
				}
				if err := tx.Create(&novo).Error; err != nil {
					return err
				}
				if err := registrarEventoOutboxTx(tx, tenantID, "pedido.criado", novo.ID, map[string]any{
					"pedido_id":   novo.ID,
					"tenant_id":   tenantID,
					"external_id": extID,
					"status":      novo.Status,
					"provedor":    input.Provedor,
				}); err != nil {
					return err
				}
				resultado = novo
				acao = "criado"
				return nil
			}

			if existente.Status == novoStatus {
				resultado = existente
				acao = "duplicado"
				return nil
			}

			statusAnterior := existente.Status
			if err := tx.Model(&existente).Where("tenant_id = ?", tenantID).Update("status", novoStatus).Error; err != nil {
				return err
			}
			existente.Status = novoStatus
			if err := registrarEventoOutboxTx(tx, tenantID, "pedido.atualizado", existente.ID, map[string]any{
				"pedido_id":       existente.ID,
				"tenant_id":       tenantID,
				"external_id":     extID,
				"status_anterior": statusAnterior,
				"status":          novoStatus,
				"provedor":        input.Provedor,
			}); err != nil {
				return err
			}
			resultado = existente
			acao = "atualizado"
			return nil
		})
	}

	if err := executar(); err != nil {
		// Trata corrida concorrente de dois webhooks idênticos no mesmo (tenant_id, external_id)
		if existente, achou := r.BuscarPedidoPorExternalID(ctx, extID); achou {
			if existente.Status == novoStatus {
				return existente, "duplicado", nil
			}
			if retryErr := executar(); retryErr == nil {
				return resultado, acao, nil
			}
		}
		return Pedido{}, "", err
	}

	return resultado, acao, nil
}

const statusPedidoSDK = "pendente_confirmacao"

func (r *PedidoRepository) ProcessarPedidoSDK(ctx context.Context, req EventoPedidoRequest) (Pedido, bool, error) {
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return Pedido{}, false, err
	}
	extID := strings.TrimSpace(req.ExternalID)
	if extID == "" || req.ValorCentavos == nil || *req.ValorCentavos < 0 || req.Quantidade < 1 {
		return Pedido{}, false, gorm.ErrInvalidData
	}

	var resultado Pedido
	var duplicado bool

	err = r.dbCtx(ctx).Transaction(func(tx *gorm.DB) error {
		var existente Pedido
		errBusca := tx.Preload("Itens").
			Where("tenant_id = ? AND external_id = ?", tenantID, extID).
			First(&existente).Error

		if errBusca != nil && !errors.Is(errBusca, gorm.ErrRecordNotFound) {
			return errBusca
		}
		if errBusca == nil {
			// Protege contra duplicata e contra downgrade de pedido já confirmado via webhook
			resultado = existente
			duplicado = true
			return nil
		}

		extCopy := extID
		novo := Pedido{
			TenantID:   tenantID,
			ExternalID: &extCopy,
			Cliente:    strings.TrimSpace(req.Cliente),
			Status:     statusPedidoSDK,
			Itens: []Item{
				{
					Nome:  strings.TrimSpace(req.Produto),
					Preco: *req.ValorCentavos,
				},
			},
		}
		if err := tx.Create(&novo).Error; err != nil {
			return err
		}
		if err := registrarEventoOutboxTx(tx, tenantID, "pedido.sdk_capturado", novo.ID, map[string]any{
			"pedido_id":      novo.ID,
			"tenant_id":      tenantID,
			"external_id":    extID,
			"quantidade":     req.Quantidade,
			"valor_centavos": *req.ValorCentavos,
			"status":         statusPedidoSDK,
		}); err != nil {
			return err
		}

		resultado = novo
		duplicado = false
		return nil
	})
	if err != nil {
		if existente, achou := r.BuscarPedidoPorExternalID(ctx, extID); achou {
			return existente, true, nil
		}
		return Pedido{}, false, err
	}

	return resultado, duplicado, nil
}

func (r *PedidoRepository) ListarPedidos(ctx context.Context) []Pedido {
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return nil
	}
	var pedidos []Pedido
	r.dbCtx(ctx).Preload("Itens").Where("tenant_id = ?", tenantID).Find(&pedidos)
	return pedidos
}

func (r *PedidoRepository) ListarPedidosPaginados(ctx context.Context, filtro FiltroPedidos) ([]Pedido, int64, error) {
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return nil, 0, err
	}
	query := r.dbCtx(ctx).Model(&Pedido{}).Where("tenant_id = ?", tenantID)

	if filtro.Status != "" {
		query = query.Where("status = ?", filtro.Status)
	}
	if filtro.Cliente != "" {
		query = query.Where("LOWER(cliente) LIKE ?", "%"+strings.ToLower(filtro.Cliente)+"%")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (filtro.Page - 1) * filtro.Limit
	var pedidos []Pedido
	if err := query.Preload("Itens").Order("id asc").Limit(filtro.Limit).Offset(offset).Find(&pedidos).Error; err != nil {
		return nil, 0, err
	}

	return pedidos, total, nil
}

func (r *PedidoRepository) BuscarPedidoPorID(ctx context.Context, id int64) (Pedido, bool) {
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return Pedido{}, false
	}
	var pedido Pedido
	result := r.dbCtx(ctx).Preload("Itens").Where("tenant_id = ? AND id = ?", tenantID, id).First(&pedido)
	if result.Error != nil {
		return Pedido{}, false
	}
	return pedido, true
}

func (r *PedidoRepository) BuscarPedidoPorExternalID(ctx context.Context, externalID string) (Pedido, bool) {
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return Pedido{}, false
	}
	var pedido Pedido
	result := r.dbCtx(ctx).Preload("Itens").Where("tenant_id = ? AND external_id = ?", tenantID, externalID).First(&pedido)
	if result.Error != nil {
		return Pedido{}, false
	}
	return pedido, true
}

func (r *PedidoRepository) AtualizarStatusPedido(ctx context.Context, id int64, status string) (Pedido, error) {
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return Pedido{}, err
	}
	var pedido Pedido
	err = r.dbCtx(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Preload("Itens").Where("tenant_id = ? AND id = ?", tenantID, id).First(&pedido).Error; err != nil {
			return err
		}

		if err := tx.Model(&pedido).Where("tenant_id = ?", tenantID).Update("status", status).Error; err != nil {
			return err
		}

		pedido.Status = status
		return registrarEventoOutboxTx(tx, tenantID, "pedido.status_atualizado", pedido.ID, map[string]any{
			"pedido_id": pedido.ID,
			"tenant_id": tenantID,
			"status":    pedido.Status,
		})
	})
	if err != nil {
		return Pedido{}, err
	}
	return pedido, nil
}

func (r *PedidoRepository) RemoverPedido(ctx context.Context, id int64) error {
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return err
	}
	return r.dbCtx(ctx).Transaction(func(tx *gorm.DB) error {
		var pedido Pedido
		if err := tx.Where("tenant_id = ? AND id = ?", tenantID, id).First(&pedido).Error; err != nil {
			return err
		}

		if err := tx.Where("pedido_id = ?", id).Delete(&Item{}).Error; err != nil {
			return err
		}

		if err := tx.Where("tenant_id = ? AND id = ?", tenantID, id).Delete(&Pedido{}).Error; err != nil {
			return err
		}

		return registrarEventoOutboxTx(tx, tenantID, "pedido.removido", id, map[string]any{
			"pedido_id": id,
			"tenant_id": tenantID,
		})
	})
}

func (r *PedidoRepository) ListarOutboxPendentes(ctx context.Context, limite, maxTentativas int) ([]OutboxEvent, error) {
	if r == nil || r.db == nil {
		return nil, nil
	}
	var eventos []OutboxEvent
	err := r.dbCtx(ctx).
		Where("status = ? AND attempts < ?", "PENDING", maxTentativas).
		Order("id asc").
		Limit(limite).
		Find(&eventos).Error
	return eventos, err
}

func (r *PedidoRepository) MarcarOutboxProcessado(ctx context.Context, id int64) error {
	agora := time.Now().UTC()
	return r.dbCtx(ctx).
		Model(&OutboxEvent{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":       "PROCESSED",
			"processed_at": &agora,
			"last_error":   "",
		}).Error
}

func (r *PedidoRepository) RegistrarFalhaOutbox(ctx context.Context, id int64, tentativas int, errMsg string, maxTentativas int) error {
	novoStatus := "PENDING"
	if tentativas >= maxTentativas {
		novoStatus = "FAILED"
	}
	return r.dbCtx(ctx).
		Model(&OutboxEvent{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"attempts":   tentativas,
			"last_error": errMsg,
			"status":     novoStatus,
		}).Error
}

func (r *PedidoRepository) SalvarChunksPoliticas(ctx context.Context, chunks []ChunkPolitica) error {
	if r == nil || r.db == nil || len(chunks) == 0 {
		return nil
	}
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return err
	}
	for i := range chunks {
		chunks[i].TenantID = tenantID
	}
	return r.dbCtx(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&chunks).Error
}

func (r *PedidoRepository) CarregarIndicePoliticas(ctx context.Context, caminho string) ([]ChunkPolitica, error) {
	tenantID, err := exigirTenantID(ctx)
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

		var indice IndicePoliticas
		if err := json.Unmarshal(dados, &indice); err != nil {
			return nil, err
		}
		filtrados := make([]ChunkPolitica, 0, len(indice.Chunks))
		for _, ch := range indice.Chunks {
			if ch.TenantID == "" || ch.TenantID == tenantID {
				filtrados = append(filtrados, ch)
			}
		}
		return filtrados, nil
	}

	if r == nil || r.db == nil {
		return nil, nil
	}
	var chunks []ChunkPolitica
	if err := r.dbCtx(ctx).Where("tenant_id = ?", tenantID).Order("chunk_index asc").Find(&chunks).Error; err != nil {
		return nil, err
	}
	return chunks, nil
}

func (r *PedidoRepository) BuscarScoresFullTextPoliticas(ctx context.Context, pergunta string) map[string]float64 {
	if r == nil || r.db == nil || r.db.Dialector.Name() != "postgres" {
		return nil
	}
	tenantID, err := exigirTenantID(ctx)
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
	err = r.dbCtx(ctx).Raw(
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

func (r *PedidoRepository) ListarMensagensSessao(ctx context.Context, sessionID string, limite int) ([]MensagemSessao, error) {
	if r == nil || r.db == nil {
		return nil, nil
	}
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return nil, err
	}
	var mensagens []MensagemSessao
	query := r.dbCtx(ctx).Where("tenant_id = ? AND session_id = ?", tenantID, sessionID).Order("id desc")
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

func (r *PedidoRepository) SalvarTurnoSessao(ctx context.Context, sessionID, pergunta, resposta string) error {
	if r == nil || r.db == nil {
		return nil
	}
	tenantID, err := exigirTenantID(ctx)
	if err != nil {
		return err
	}
	registros := []MensagemSessao{
		{TenantID: tenantID, SessionID: sessionID, Role: "user", Content: pergunta},
		{TenantID: tenantID, SessionID: sessionID, Role: "assistant", Content: resposta},
	}
	return r.dbCtx(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Create(&registros).Error
	})
}

func (r *PedidoRepository) SalvarEventos(ctx context.Context, eventos []EventoBusca) error {
	if r == nil || r.db == nil || len(eventos) == 0 {
		return nil
	}
	ctxTenant := tenantIDDoContexto(ctx)
	for i := range eventos {
		eventos[i].TenantID = strings.TrimSpace(eventos[i].TenantID)
		if eventos[i].TenantID == "" {
			eventos[i].TenantID = ctxTenant
		}
		if eventos[i].TenantID == "" {
			return ErrTenantObrigatorio
		}
	}
	return r.dbCtx(ctx).Create(&eventos).Error
}

func (r *PedidoRepository) BuscarTendencias(ctx context.Context, dias int, limite int, semResultado bool) ([]TendenciaResultado, error) {
	if r == nil || r.db == nil {
		return nil, nil
	}
	tenantID, err := exigirTenantID(ctx)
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
