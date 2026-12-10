DROP INDEX IF EXISTS idx_outbox_events_tenant_status;
DROP INDEX IF EXISTS idx_mensagem_sessaos_tenant_session;
DROP INDEX IF EXISTS idx_chunk_politicas_tenant_hash;
DROP INDEX IF EXISTS idx_evento_buscas_tenant_created_termo;
DROP INDEX IF EXISTS idx_pedidos_tenant_external_id;
DROP INDEX IF EXISTS idx_pedidos_tenant_id;

ALTER TABLE outbox_events DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE mensagem_sessaos DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE chunk_politicas DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE evento_buscas DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE pedidos DROP COLUMN IF EXISTS tenant_id;

DROP TABLE IF EXISTS tenants;
