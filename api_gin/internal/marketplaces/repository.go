package marketplaces

import (
	"context"
	"errors"
	"strings"
	"time"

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

func (r *Repository) SalvarConexao(ctx context.Context, conexao MarketplaceConexao) (MarketplaceConexao, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return MarketplaceConexao{}, err
	}
	conexao.TenantID = tenantID
	conexao.Provedor = strings.ToLower(strings.TrimSpace(conexao.Provedor))
	conexao.SellerID = strings.TrimSpace(conexao.SellerID)

	var existente MarketplaceConexao
	err = r.dbCtx(ctx).
		Where("tenant_id = ? AND provedor = ?", tenantID, conexao.Provedor).
		First(&existente).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := r.dbCtx(ctx).Create(&conexao).Error; err != nil {
				return MarketplaceConexao{}, err
			}
			return conexao, nil
		}
		return MarketplaceConexao{}, err
	}

	existente.SellerID = conexao.SellerID
	existente.AccessTokenEnc = conexao.AccessTokenEnc
	if conexao.RefreshTokenEnc != "" {
		existente.RefreshTokenEnc = conexao.RefreshTokenEnc
	}
	existente.ExpiresAt = conexao.ExpiresAt
	existente.Ativo = conexao.Ativo
	if err := r.dbCtx(ctx).Save(&existente).Error; err != nil {
		return MarketplaceConexao{}, err
	}
	return existente, nil
}

func (r *Repository) ListarConexoes(ctx context.Context) ([]MarketplaceConexao, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return nil, err
	}
	var lista []MarketplaceConexao
	err = r.dbCtx(ctx).
		Where("tenant_id = ?", tenantID).
		Order("provedor ASC").
		Find(&lista).Error
	return lista, err
}

// ListarConexoesAtivas lista todas as conexões ativas de marketplaces para reconciliação periódica em background.
func (r *Repository) ListarConexoesAtivas(ctx context.Context) ([]MarketplaceConexao, error) {
	if r == nil || r.db == nil {
		return nil, nil
	}
	var lista []MarketplaceConexao
	err := r.dbCtx(ctx).
		Where("ativo = ?", true).
		Order("id ASC").
		Find(&lista).Error
	return lista, err
}

func (r *Repository) BuscarConexao(ctx context.Context, provedor string) (MarketplaceConexao, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return MarketplaceConexao{}, err
	}
	var c MarketplaceConexao
	err = r.dbCtx(ctx).
		Where("tenant_id = ? AND provedor = ?", tenantID, strings.ToLower(strings.TrimSpace(provedor))).
		First(&c).Error
	return c, err
}

func (r *Repository) BuscarConexaoPorSeller(ctx context.Context, provedor, sellerID string) (MarketplaceConexao, error) {
	var c MarketplaceConexao
	err := r.dbCtx(ctx).
		Where("provedor = ? AND seller_id = ? AND ativo = ?", strings.ToLower(strings.TrimSpace(provedor)), strings.TrimSpace(sellerID), true).
		First(&c).Error
	return c, err
}

func (r *Repository) SalvarPerguntaIdempotente(ctx context.Context, p MarketplacePergunta) (MarketplacePergunta, bool, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return MarketplacePergunta{}, false, err
	}
	p.TenantID = tenantID
	p.Provedor = strings.ToLower(strings.TrimSpace(p.Provedor))
	p.ExternalQuestionID = strings.TrimSpace(p.ExternalQuestionID)
	if p.Status == "" {
		p.Status = "pendente"
	}

	var existente MarketplacePergunta
	err = r.dbCtx(ctx).
		Where("tenant_id = ? AND provedor = ? AND external_question_id = ?", tenantID, p.Provedor, p.ExternalQuestionID).
		First(&existente).Error
	if err == nil {
		return existente, true, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return MarketplacePergunta{}, false, err
	}

	if err := r.dbCtx(ctx).Create(&p).Error; err != nil {
		return MarketplacePergunta{}, false, err
	}
	return p, false, nil
}

func (r *Repository) ListarPerguntas(ctx context.Context, status string) ([]MarketplacePergunta, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return nil, err
	}
	q := r.dbCtx(ctx).Where("tenant_id = ?", tenantID)
	if s := strings.ToLower(strings.TrimSpace(status)); s != "" {
		q = q.Where("status = ?", s)
	}
	var lista []MarketplacePergunta
	err = q.Order("id DESC").Limit(100).Find(&lista).Error
	return lista, err
}

func (r *Repository) BuscarPerguntaPorID(ctx context.Context, id int64) (MarketplacePergunta, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return MarketplacePergunta{}, err
	}
	var p MarketplacePergunta
	err = r.dbCtx(ctx).Where("tenant_id = ? AND id = ?", tenantID, id).First(&p).Error
	return p, err
}

func (r *Repository) MarcarPerguntaRespondida(ctx context.Context, id int64, respostaFinal string) (MarketplacePergunta, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return MarketplacePergunta{}, err
	}
	var p MarketplacePergunta
	if err := r.dbCtx(ctx).Where("tenant_id = ? AND id = ?", tenantID, id).First(&p).Error; err != nil {
		return MarketplacePergunta{}, err
	}
	agora := time.Now().UTC()
	p.RespostaFinal = strings.TrimSpace(respostaFinal)
	p.Status = "respondida"
	p.RespondidaEm = &agora
	if err := r.dbCtx(ctx).Save(&p).Error; err != nil {
		return MarketplacePergunta{}, err
	}
	return p, nil
}
