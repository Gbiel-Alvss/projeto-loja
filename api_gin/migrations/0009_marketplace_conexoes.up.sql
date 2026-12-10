CREATE TABLE IF NOT EXISTS marketplace_conexoes (
    id BIGSERIAL PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
    provedor VARCHAR(32) NOT NULL,
    seller_id VARCHAR(128) NOT NULL,
    access_token_enc TEXT NOT NULL,
    refresh_token_enc TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ,
    ativo BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_marketplace_conexoes_tenant_provedor
    ON marketplace_conexoes (tenant_id, provedor);

CREATE INDEX IF NOT EXISTS idx_marketplace_conexoes_provedor_seller
    ON marketplace_conexoes (provedor, seller_id);

CREATE TABLE IF NOT EXISTS marketplace_perguntas (
    id BIGSERIAL PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
    provedor VARCHAR(32) NOT NULL,
    external_question_id VARCHAR(128) NOT NULL,
    item_id VARCHAR(128) NOT NULL DEFAULT '',
    pergunta TEXT NOT NULL,
    sugestao_ia TEXT NOT NULL DEFAULT '',
    resposta_final TEXT NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'pendente',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    respondida_em TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_marketplace_perguntas_tenant_ext
    ON marketplace_perguntas (tenant_id, provedor, external_question_id);

CREATE INDEX IF NOT EXISTS idx_marketplace_perguntas_tenant_status_created
    ON marketplace_perguntas (tenant_id, status, created_at);
