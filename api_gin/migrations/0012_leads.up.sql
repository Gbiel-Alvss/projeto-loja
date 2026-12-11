CREATE TABLE IF NOT EXISTS leads (
    id BIGSERIAL PRIMARY KEY,
    nome TEXT NOT NULL,
    email TEXT NOT NULL,
    whatsapp TEXT NOT NULL DEFAULT '',
    empresa TEXT NOT NULL DEFAULT '',
    canais TEXT NOT NULL DEFAULT '',
    mensagem TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'novo',
    origem TEXT NOT NULL DEFAULT 'landing',
    consentimento_lgpd BOOLEAN NOT NULL DEFAULT FALSE,
    consentido_em TIMESTAMPTZ NOT NULL,
    ip_hash TEXT NOT NULL DEFAULT '',
    criado_em TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_leads_criado_em ON leads (criado_em DESC);
CREATE INDEX IF NOT EXISTS idx_leads_status_criado_em ON leads (status, criado_em DESC);
CREATE INDEX IF NOT EXISTS idx_leads_lower_email_criado_em ON leads (LOWER(email), criado_em DESC);
