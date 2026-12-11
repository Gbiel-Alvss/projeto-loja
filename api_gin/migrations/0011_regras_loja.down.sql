ALTER TABLE marketplace_perguntas
    DROP COLUMN IF EXISTS produto_resumo,
    DROP COLUMN IF EXISTS compliance_motivos,
    DROP COLUMN IF EXISTS compliance_ajustado,
    DROP COLUMN IF EXISTS confianca;

DROP INDEX IF EXISTS idx_respostas_aprendidas_embedding_hnsw;
DROP INDEX IF EXISTS idx_respostas_aprendidas_tenant_canal_item;
DROP TABLE IF EXISTS respostas_aprendidas;
DROP TABLE IF EXISTS regras_loja;
