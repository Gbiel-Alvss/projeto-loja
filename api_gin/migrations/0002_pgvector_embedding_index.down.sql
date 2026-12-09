DROP INDEX IF EXISTS idx_chunk_politicas_embedding_hnsw;

ALTER TABLE chunk_politicas
    DROP COLUMN IF EXISTS embedding_vec;
