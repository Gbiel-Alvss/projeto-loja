ALTER TABLE pedidos ADD COLUMN IF NOT EXISTS canal VARCHAR(50) NOT NULL DEFAULT 'manual';
ALTER TABLE pedidos ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

CREATE INDEX IF NOT EXISTS idx_pedidos_tenant_canal_created
    ON pedidos (tenant_id, canal, created_at);
