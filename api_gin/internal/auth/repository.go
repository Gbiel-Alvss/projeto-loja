package auth

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"api_gin/internal/platform/tenant"

	"golang.org/x/crypto/bcrypt"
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

func (r *Repository) BuscarUsuarioPorEmail(ctx context.Context, email string) (Usuario, error) {
	var u Usuario
	norm := strings.ToLower(strings.TrimSpace(email))
	err := r.dbCtx(ctx).Where("LOWER(email) = ?", norm).First(&u).Error
	return u, err
}

func (r *Repository) CriarUsuario(ctx context.Context, u Usuario) (Usuario, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return Usuario{}, err
	}
	u.TenantID = tenantID
	u.Email = strings.ToLower(strings.TrimSpace(u.Email))
	u.Nome = strings.TrimSpace(u.Nome)
	u.Role = strings.ToLower(strings.TrimSpace(u.Role))
	if err := r.dbCtx(ctx).Create(&u).Error; err != nil {
		return Usuario{}, err
	}
	return u, nil
}

func (r *Repository) ListarUsuarios(ctx context.Context) ([]Usuario, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return nil, err
	}
	var lista []Usuario
	err = r.dbCtx(ctx).Where("tenant_id = ?", tenantID).Order("id ASC").Find(&lista).Error
	return lista, err
}

func (r *Repository) BuscarUsuarioPorID(ctx context.Context, id int64) (Usuario, error) {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return Usuario{}, err
	}
	var u Usuario
	err = r.dbCtx(ctx).Where("tenant_id = ? AND id = ?", tenantID, id).First(&u).Error
	return u, err
}

func (r *Repository) AtualizarUsuario(ctx context.Context, u Usuario) error {
	tenantID, err := tenant.ExigirTenantID(ctx)
	if err != nil {
		return err
	}
	u.TenantID = tenantID
	return r.dbCtx(ctx).
		Model(&Usuario{}).
		Where("tenant_id = ? AND id = ?", tenantID, u.ID).
		Updates(map[string]any{
			"role":       strings.ToLower(strings.TrimSpace(u.Role)),
			"ativo":      u.Ativo,
			"senha_hash": u.SenhaHash,
			"updated_at": time.Now().UTC(),
		}).Error
}

func (r *Repository) GarantirAdminInicial(ctx context.Context, email, senha string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || senha == "" {
		return nil
	}
	if _, err := r.BuscarUsuarioPorEmail(ctx, email); err == nil {
		return nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(senha), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	ctxDefault := tenant.ContextoComTenantID(ctx, tenant.DefaultTenantID)
	_, err = r.CriarUsuario(ctxDefault, Usuario{
		Nome:      "Administrador",
		Email:     email,
		SenhaHash: string(hash),
		Role:      "admin",
		Ativo:     true,
	})
	if err != nil {
		return err
	}
	slog.Info("usuário admin inicial criado no tenant default", "email", email)
	return nil
}
