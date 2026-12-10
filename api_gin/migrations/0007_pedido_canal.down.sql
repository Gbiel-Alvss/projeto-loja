DROP INDEX IF EXISTS idx_pedidos_tenant_canal_created;
ALTER TABLE pedidos DROP COLUMN IF EXISTS canal;
