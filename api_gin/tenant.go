package main

import (
	"context"
	"errors"
	"strings"
)

const defaultTenantID = "default"

var ErrTenantObrigatorio = errors.New("tenant_id obrigatório no contexto")

type ctxKeyTenantID struct{}

type AuthIdentity struct {
	TenantID string
	Role     string
}

func contextoComTenantID(ctx context.Context, tenantID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	tenantID = strings.TrimSpace(tenantID)
	return context.WithValue(ctx, ctxKeyTenantID{}, tenantID)
}

func tenantIDDoContexto(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if tenantID, ok := ctx.Value(ctxKeyTenantID{}).(string); ok {
		return strings.TrimSpace(tenantID)
	}
	return ""
}

func exigirTenantID(ctx context.Context) (string, error) {
	tenantID := tenantIDDoContexto(ctx)
	if tenantID == "" {
		return "", ErrTenantObrigatorio
	}
	return tenantID, nil
}
