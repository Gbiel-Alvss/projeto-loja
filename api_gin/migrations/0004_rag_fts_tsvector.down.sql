DROP INDEX IF EXISTS idx_chunk_politicas_texto_tsv;

ALTER TABLE chunk_politicas
    DROP COLUMN IF EXISTS texto_tsv;
