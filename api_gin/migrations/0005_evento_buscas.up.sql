CREATE TABLE IF NOT EXISTS evento_buscas (
    id BIGSERIAL PRIMARY KEY,
    termo VARCHAR(100) NOT NULL,
    resultados_encontrados INTEGER NOT NULL DEFAULT 0,
    categoria VARCHAR(100) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_evento_buscas_termo
    ON evento_buscas (termo);

CREATE INDEX IF NOT EXISTS idx_evento_buscas_created_at
    ON evento_buscas (created_at);
