CREATE TABLE IF NOT EXISTS pedidos (
    id BIGSERIAL PRIMARY KEY,
    external_id VARCHAR(128) UNIQUE,
    cliente TEXT NOT NULL,
    status VARCHAR(64) NOT NULL DEFAULT 'CONFIRMADO'
);

CREATE TABLE IF NOT EXISTS items (
    id BIGSERIAL PRIMARY KEY,
    pedido_id BIGINT NOT NULL REFERENCES pedidos(id) ON DELETE CASCADE,
    nome TEXT NOT NULL,
    preco BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS mensagem_sessaos (
    id BIGSERIAL PRIMARY KEY,
    session_id VARCHAR(255) NOT NULL,
    role VARCHAR(50) NOT NULL,
    content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_mensagem_sessaos_session_id ON mensagem_sessaos (session_id);

CREATE TABLE IF NOT EXISTS chunk_politicas (
    id VARCHAR(64) PRIMARY KEY,
    content_hash VARCHAR(64),
    texto TEXT NOT NULL,
    source VARCHAR(255),
    secao VARCHAR(255),
    categoria VARCHAR(100),
    chunk_index INTEGER NOT NULL DEFAULT 0,
    updated_at VARCHAR(64),
    embedding TEXT
);

CREATE INDEX IF NOT EXISTS idx_chunk_politicas_content_hash ON chunk_politicas (content_hash);
