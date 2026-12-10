package tenant

import (
	"context"
	"errors"
	"strings"
)

const DefaultTenantID = "default"

var ErrTenantObrigatorio = errors.New("tenant_id obrigatório no contexto")

type ctxKeyTenantID struct{}

type AuthIdentity struct {
	TenantID string
	Role     string
}

func ContextoComTenantID(ctx context.Context, tenantID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	tenantID = strings.TrimSpace(tenantID)
	return context.WithValue(ctx, ctxKeyTenantID{}, tenantID)
}

func TenantIDDoContexto(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if tenantID, ok := ctx.Value(ctxKeyTenantID{}).(string); ok {
		return strings.TrimSpace(tenantID)
	}
	return ""
}

func ExigirTenantID(ctx context.Context) (string, error) {
	tenantID := TenantIDDoContexto(ctx)
	if tenantID == "" {
		return "", ErrTenantObrigatorio
	}
	return tenantID, nil
}
