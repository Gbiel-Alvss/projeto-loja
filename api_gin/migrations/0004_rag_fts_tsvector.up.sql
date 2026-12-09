ALTER TABLE chunk_politicas
    ADD COLUMN IF NOT EXISTS texto_tsv tsvector
    GENERATED ALWAYS AS (
        to_tsvector('portuguese', coalesce(secao, '') || ' ' || coalesce(texto, ''))
    ) STORED;

CREATE INDEX IF NOT EXISTS idx_chunk_politicas_texto_tsv
    ON chunk_politicas USING GIN (texto_tsv);
