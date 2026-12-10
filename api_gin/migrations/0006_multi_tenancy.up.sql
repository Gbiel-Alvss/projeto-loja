CREATE TABLE IF NOT EXISTS tenants (
    id VARCHAR(64) PRIMARY KEY,
    nome VARCHAR(120) NOT NULL,
    ativo BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO tenants (id, nome, ativo)
VALUES ('default', 'Loja Padrão', TRUE)
ON CONFLICT (id) DO NOTHING;

ALTER TABLE pedidos ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';
ALTER TABLE evento_buscas ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';
ALTER TABLE chunk_politicas ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';
ALTER TABLE mensagem_sessaos ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';
ALTER TABLE outbox_events ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(64) NOT NULL DEFAULT 'default';

CREATE INDEX IF NOT EXISTS idx_pedidos_tenant_id
    ON pedidos (tenant_id, id);

DROP INDEX IF EXISTS idx_pedidos_external_id;
CREATE UNIQUE INDEX IF NOT EXISTS idx_pedidos_tenant_external_id
    ON pedidos (tenant_id, external_id)
    WHERE external_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_evento_buscas_tenant_created_termo
    ON evento_buscas (tenant_id, created_at, termo);

CREATE INDEX IF NOT EXISTS idx_chunk_politicas_tenant_hash
    ON chunk_politicas (tenant_id, content_hash);

CREATE INDEX IF NOT EXISTS idx_mensagem_sessaos_tenant_session
    ON mensagem_sessaos (tenant_id, session_id);

CREATE INDEX IF NOT EXISTS idx_outbox_events_tenant_status
    ON outbox_events (tenant_id, status, created_at);
