CREATE TABLE IF NOT EXISTS regras_loja (
    tenant_id TEXT PRIMARY KEY,
    prazo_postagem TEXT NOT NULL DEFAULT '',
    emite_nota_fiscal TEXT NOT NULL DEFAULT '',
    horario_atendimento TEXT NOT NULL DEFAULT '',
    garantia_loja TEXT NOT NULL DEFAULT '',
    retirada_local TEXT NOT NULL DEFAULT '',
    tom_de_voz TEXT NOT NULL DEFAULT 'direto, educado e objetivo',
    observacoes_extras TEXT NOT NULL DEFAULT '',
    atualizado_em TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS respostas_aprendidas (
    id BIGSERIAL PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
    canal VARCHAR(32) NOT NULL DEFAULT 'mercadolivre',
    item_id VARCHAR(128) NOT NULL DEFAULT '',
    pergunta TEXT NOT NULL,
    resposta TEXT NOT NULL,
    hash_conteudo VARCHAR(64) NOT NULL UNIQUE,
    embedding TEXT NOT NULL DEFAULT '[]',
    embedding_vec halfvec(3072),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_respostas_aprendidas_tenant_canal_item
    ON respostas_aprendidas (tenant_id, canal, item_id);

CREATE INDEX IF NOT EXISTS idx_respostas_aprendidas_embedding_hnsw
    ON respostas_aprendidas USING hnsw (embedding_vec halfvec_cosine_ops);

ALTER TABLE marketplace_perguntas
    ADD COLUMN IF NOT EXISTS confianca VARCHAR(16) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS compliance_ajustado BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS compliance_motivos TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS produto_resumo TEXT NOT NULL DEFAULT '';
