CREATE EXTENSION IF NOT EXISTS vector;

ALTER TABLE chunk_politicas
    ADD COLUMN IF NOT EXISTS embedding_vec halfvec(3072);

CREATE INDEX IF NOT EXISTS idx_chunk_politicas_embedding_hnsw
    ON chunk_politicas USING hnsw (embedding_vec halfvec_cosine_ops);
