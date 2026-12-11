package leads

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
)

type Repository struct {
	db *gorm.DB
}

func NovoRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Criar(ctx context.Context, lead *Lead) error {
	return r.db.WithContext(ctx).Create(lead).Error
}

func (r *Repository) ExisteRecentePorEmail(ctx context.Context, email string, desde time.Time) (bool, error) {
	emailNorm := strings.ToLower(strings.TrimSpace(email))
	if emailNorm == "" {
		return false, nil
	}
	var count int64
	err := r.db.WithContext(ctx).
		Model(&Lead{}).
		Where("LOWER(email) = ? AND criado_em >= ?", emailNorm, desde).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *Repository) Listar(ctx context.Context, status string, page, limit int) ([]Lead, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	query := r.db.WithContext(ctx).Model(&Lead{})
	statusNorm := strings.ToLower(strings.TrimSpace(status))
	if statusNorm != "" {
		query = query.Where("status = ?", statusNorm)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var lista []Lead
	offset := (page - 1) * limit
	if err := query.Order("criado_em DESC, id DESC").Limit(limit).Offset(offset).Find(&lista).Error; err != nil {
		return nil, 0, err
	}
	if lista == nil {
		lista = []Lead{}
	}
	return lista, total, nil
}

func (r *Repository) AtualizarStatus(ctx context.Context, id int64, novoStatus string) (Lead, error) {
	statusNorm := strings.ToLower(strings.TrimSpace(novoStatus))
	if !StatusValido(statusNorm) {
		return Lead{}, ErrStatusInvalido
	}

	var existente Lead
	if err := r.db.WithContext(ctx).First(&existente, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Lead{}, ErrLeadNaoEncontrado
		}
		return Lead{}, err
	}

	if err := r.db.WithContext(ctx).
		Model(&Lead{}).
		Where("id = ?", id).
		Update("status", statusNorm).Error; err != nil {
		return Lead{}, err
	}
	existente.Status = statusNorm
	return existente, nil
}
