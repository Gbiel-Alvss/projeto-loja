package pedidos

import (
	"context"
	"errors"
	"strings"
	"time"

	"api_gin/internal/outbox"
	"api_gin/internal/platform/tenant"

	"gorm.io/gorm"
)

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

func (r *Repository) SalvarPedido(ctx context.Context, p *Pedido) error {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return err
	}
	p.TenantID = tenantID
	if strings.TrimSpace(p.Canal) == "" {
		p.Canal = "manual"
	} else {
		p.Canal = strings.ToLower(strings.TrimSpace(p.Canal))
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	return r.dbCtx(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(p).Error; err != nil {
			return err
		}
		return outbox.RegistrarEventoTx(tx, tenantID, "pedido.criado", p.ID, p)
	})
}

func (r *Repository) ProcessarPedidoWebhook(ctx context.Context, input PedidoWebhookInput) (Pedido, string, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return Pedido{}, "", err
	}
	extID := strings.TrimSpace(input.ExternalID)
	if extID == "" {
		return Pedido{}, "", gorm.ErrInvalidData
	}

	novoStatus := NormalizarStatusWebhook(input.Status)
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
				canalWebhook := strings.ToLower(strings.TrimSpace(input.Provedor))
				if canalWebhook == "" {
					canalWebhook = "generic"
				}
				novo := Pedido{
					TenantID:   tenantID,
					ExternalID: &extCopy,
					Cliente:    input.Cliente,
					Status:     novoStatus,
					Canal:      canalWebhook,
					CreatedAt:  time.Now().UTC(),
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
				if err := outbox.RegistrarEventoTx(tx, tenantID, "pedido.criado", novo.ID, map[string]any{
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
			if err := outbox.RegistrarEventoTx(tx, tenantID, "pedido.atualizado", existente.ID, map[string]any{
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

func (r *Repository) ProcessarPedidoSDK(ctx context.Context, req EventoPedidoRequest) (Pedido, bool, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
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
			resultado = existente
			duplicado = true
			return nil
		}

		extCopy := extID
		novo := Pedido{
			TenantID:   tenantID,
			ExternalID: &extCopy,
			Cliente:    strings.TrimSpace(req.Cliente),
			Status:     StatusPedidoSDK,
			Canal:      "sdk",
			CreatedAt:  time.Now().UTC(),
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
		if err := outbox.RegistrarEventoTx(tx, tenantID, "pedido.sdk_capturado", novo.ID, map[string]any{
			"pedido_id":      novo.ID,
			"tenant_id":      tenantID,
			"external_id":    extID,
			"quantidade":     req.Quantidade,
			"valor_centavos": *req.ValorCentavos,
			"status":         StatusPedidoSDK,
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

func (r *Repository) ImportarPedidosCSV(ctx context.Context, canal string, linhas []LinhaPedidoCSV) (int, int, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return 0, 0, err
	}
	if len(linhas) == 0 {
		return 0, 0, nil
	}

	importados := 0
	duplicados := 0
	agora := time.Now().UTC()

	err = r.dbCtx(ctx).Transaction(func(tx *gorm.DB) error {
		for _, linha := range linhas {
			var existente Pedido
			errBusca := tx.Where("tenant_id = ? AND external_id = ?", tenantID, linha.ExternalID).First(&existente).Error
			if errBusca == nil {
				duplicados++
				continue
			}
			if !errors.Is(errBusca, gorm.ErrRecordNotFound) {
				return errBusca
			}

			extCopy := linha.ExternalID
			novo := Pedido{
				TenantID:   tenantID,
				ExternalID: &extCopy,
				Cliente:    linha.Cliente,
				Status:     linha.Status,
				Canal:      canal,
				CreatedAt:  agora,
				Itens: []Item{
					{
						Nome:  linha.Produto,
						Preco: linha.ValorCentavos,
					},
				},
			}
			if err := tx.Create(&novo).Error; err != nil {
				return err
			}
			if err := outbox.RegistrarEventoTx(tx, tenantID, "pedido.csv_importado", novo.ID, map[string]any{
				"pedido_id":   novo.ID,
				"tenant_id":   tenantID,
				"external_id": linha.ExternalID,
				"canal":       canal,
				"status":      novo.Status,
			}); err != nil {
				return err
			}
			importados++
		}
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	return importados, duplicados, nil
}

func (r *Repository) ListarPedidos(ctx context.Context) []Pedido {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return nil
	}
	var pedidos []Pedido
	r.dbCtx(ctx).Preload("Itens").Where("tenant_id = ?", tenantID).Find(&pedidos)
	return pedidos
}

func (r *Repository) ListarPedidosPaginados(ctx context.Context, filtro FiltroPedidos) ([]Pedido, int64, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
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

func (r *Repository) BuscarPedidoPorID(ctx context.Context, id int64) (Pedido, bool) {
	tenantID, err := tenant.ExigirTenantID(ctx)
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

func (r *Repository) BuscarPedidoPorExternalID(ctx context.Context, externalID string) (Pedido, bool) {
	tenantID, err := tenant.ExigirTenantID(ctx)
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

func (r *Repository) AtualizarStatusPedido(ctx context.Context, id int64, status string) (Pedido, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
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
		return outbox.RegistrarEventoTx(tx, tenantID, "pedido.status_atualizado", pedido.ID, map[string]any{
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

func (r *Repository) RemoverPedido(ctx context.Context, id int64) error {
	tenantID, err := tenant.ExigirTenantID(ctx)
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

		return outbox.RegistrarEventoTx(tx, tenantID, "pedido.removido", id, map[string]any{
			"pedido_id": id,
			"tenant_id": tenantID,
		})
	})
}
