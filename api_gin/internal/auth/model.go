package auth

import "time"

type Tenant struct {
	ID        string    `json:"id" gorm:"primaryKey;size:64"`
	Nome      string    `json:"nome" gorm:"size:120;not null"`
	Ativo     bool      `json:"ativo" gorm:"not null;default:true"`
	CreatedAt time.Time `json:"created_at"`
}

type Usuario struct {
	ID        int64     `json:"id" gorm:"primaryKey"`
	TenantID  string    `json:"-" gorm:"size:64;not null;default:default;index:idx_usuarios_tenant_role"`
	Nome      string    `json:"nome" gorm:"size:120;not null"`
	Email     string    `json:"email" gorm:"size:255;not null;uniqueIndex"`
	SenhaHash string    `json:"-" gorm:"type:text;not null"`
	Role      string    `json:"role" gorm:"size:32;not null;default:marketing;index:idx_usuarios_tenant_role"`
	Ativo     bool      `json:"ativo" gorm:"not null;default:true"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Usuario) TableName() string {
	return "usuarios"
}

type UsuarioPublico struct {
	ID       int64  `json:"id"`
	Nome     string `json:"nome"`
	Email    string `json:"email"`
	Role     string `json:"role"`
	TenantID string `json:"tenant_id"`
}

type LoginRequest struct {
	Email string `json:"email" binding:"required,email,max=255"`
	Senha string `json:"senha" binding:"required,min=1,max=200"`
}

type LoginResponse struct {
	Token     string         `json:"token"`
	ExpiresIn int            `json:"expires_in"`
	Usuario   UsuarioPublico `json:"usuario"`
}

type AlterarSenhaRequest struct {
	SenhaAtual string `json:"senha_atual" binding:"required,min=1,max=200"`
	NovaSenha  string `json:"nova_senha" binding:"required,min=8,max=200"`
}

type CriarUsuarioRequest struct {
	Nome  string `json:"nome" binding:"required,max=120"`
	Email string `json:"email" binding:"required,email,max=255"`
	Senha string `json:"senha" binding:"required,min=8,max=200"`
	Role  string `json:"role" binding:"required"`
}

type AtualizarUsuarioRequest struct {
	Ativo *bool   `json:"ativo,omitempty"`
	Role  *string `json:"role,omitempty"`
}

type IntegracoesChavesResponse struct {
	TenantID                 string `json:"tenant_id"`
	TenantPublicKey          string `json:"tenant_public_key"`
	WebhookSecretMascarado   string `json:"webhook_secret_mascarado"`
	WebhookSecretConfigurado bool   `json:"webhook_secret_configurado"`
}

type JWTClaims struct {
	Sub      int64  `json:"sub"`
	TenantID string `json:"tenant_id"`
	Role     string `json:"role"`
	Nome     string `json:"nome"`
	Email    string `json:"email"`
	Exp      int64  `json:"exp"`
	Iat      int64  `json:"iat"`
}
