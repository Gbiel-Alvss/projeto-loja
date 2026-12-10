package outbox

import (
	"context"
	"time"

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

func (r *Repository) ListarPendentes(ctx context.Context, limite, maxTentativas int) ([]OutboxEvent, error) {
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

func (r *Repository) MarcarProcessado(ctx context.Context, id int64) error {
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

func (r *Repository) RegistrarFalha(ctx context.Context, id int64, tentativas int, errMsg string, maxTentativas int) error {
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

func (r *Repository) ContarPorStatus(ctx context.Context) (int64, int64, error) {
	if r == nil || r.db == nil {
		return 0, 0, nil
	}
	var pendentes int64
	if err := r.dbCtx(ctx).Model(&OutboxEvent{}).Where("status = ?", "PENDING").Count(&pendentes).Error; err != nil {
		return 0, 0, err
	}
	var falhas int64
	if err := r.dbCtx(ctx).Model(&OutboxEvent{}).Where("status = ?", "FAILED").Count(&falhas).Error; err != nil {
		return 0, 0, err
	}
	return pendentes, falhas, nil
}
