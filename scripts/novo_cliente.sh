#!/usr/bin/env bash
set -euo pipefail

FORCE=0
CLIENTE="default"

for arg in "$@"; do
  case "$arg" in
    --force|-f)
      FORCE=1
      ;;
    -h|--help)
      echo "Uso: $0 [nome_cliente] [--force]"
      exit 0
      ;;
    *)
      CLIENTE="$arg"
      ;;
  esac
done

TENANT_ID="$(printf '%s' "$CLIENTE" | tr '[:upper:]' '[:lower:]' | sed 's/[^a-z0-9_-]/_/g')"
if [ -z "$TENANT_ID" ]; then
  echo "Erro: nome de cliente inválido. Informe um identificador alfanumérico (ex.: loja_maria)." >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
TARGET_FILE="$REPO_ROOT/.env.$TENANT_ID"

if [ -f "$TARGET_FILE" ] && [ "$FORCE" -ne 1 ]; then
  echo "Erro: arquivo '$TARGET_FILE' já existe. Use --force para sobrescrever." >&2
  exit 1
fi

gen_hex() {
  local bytes="${1:-24}"
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex "$bytes"
  else
    od -An -tx1 -N "$bytes" /dev/urandom | tr -d ' \n'
  fi
}

ADMIN_KEY="adm_$(gen_hex 24)"
MKT_KEY="mkt_$(gen_hex 24)"
FIN_KEY="fin_$(gen_hex 24)"
TENANT_PUB_KEY="pub_$(gen_hex 24)"
WEBHOOK_SECRET="whs_$(gen_hex 24)"
JWT_SECRET="jwt_$(gen_hex 32)"
APP_ENCRYPTION_KEY="$(gen_hex 32)"
ADMIN_PASSWORD="Adm!$(gen_hex 8)"
PG_PASSWORD="pg_$(gen_hex 16)"

cat > "$TARGET_FILE" <<EOF
# ==============================================================================
# Configuração gerada automaticamente para o cliente/tenant: ${TENANT_ID}
# NUNCA commite este arquivo no Git!
# ==============================================================================

# --- Banco de Dados PostgreSQL + pgvector ---
POSTGRES_USER=loja_${TENANT_ID}
POSTGRES_PASSWORD=${PG_PASSWORD}
POSTGRES_DB=projeto_loja_${TENANT_ID}
DATABASE_URL=postgres://loja_${TENANT_ID}:${PG_PASSWORD}@localhost:5432/projeto_loja_${TENANT_ID}?sslmode=disable

# --- IA (Google Gemini) ---
# Preencha com a chave real do Google AI Studio antes de subir a API:
GEMINI_API_KEY=PREENCHER_GEMINI_API_KEY

# --- Autenticação & RBAC Multi-Tenant (chave:tenant_id:role) ---
API_AUTH_KEY=${ADMIN_KEY}
API_AUTH_KEYS=${ADMIN_KEY}:${TENANT_ID}:admin,${MKT_KEY}:${TENANT_ID}:marketing,${FIN_KEY}:${TENANT_ID}:financeiro

# --- Chave Pública do SDK / Eventos (header X-Tenant-Key) ---
TENANT_PUBLIC_KEY=${TENANT_PUB_KEY}
TENANT_PUBLIC_KEYS=${TENANT_PUB_KEY}:${TENANT_ID}

# --- Webhooks HMAC-SHA256 ---
WEBHOOK_SECRET=${WEBHOOK_SECRET}
WEBHOOK_SECRETS=${TENANT_ID}:${WEBHOOK_SECRET}

# --- Autenticação de Usuários (JWT) & Criptografia ---
JWT_SECRET=${JWT_SECRET}
JWT_EXPIRATION_MINUTES=60
APP_ENCRYPTION_KEY=${APP_ENCRYPTION_KEY}
ADMIN_EMAIL=admin@${TENANT_ID}.seudominio.com.br
ADMIN_PASSWORD=${ADMIN_PASSWORD}

# --- Operação, Hardening e Workers ---
GIN_MODE=release
PORT=8080
RATE_LIMIT_IA_PER_MIN=20
RATE_LIMIT_EVENTOS_PER_MIN=120
OUTBOX_POLL_INTERVAL=5s
OUTBOX_MAX_TENTATIVAS=5
CORS_ALLOWED_ORIGINS=https://painel.${TENANT_ID}.seudominio.com.br

# --- Painel Web (Vite) ---
VITE_API_URL=https://api.${TENANT_ID}.seudominio.com.br
VITE_DEMO_MODE=false
EOF

chmod 600 "$TARGET_FILE" 2>/dev/null || true

echo ""
echo "Arquivo gerado com sucesso: $TARGET_FILE"
echo ""
echo "Próximos passos para ativar o cliente '$TENANT_ID':"
echo "  1. Edite $TARGET_FILE e preencha GEMINI_API_KEY e as URLs de domínio/CORS."
echo "  2. Suba o banco e a API com:"
echo "       docker compose --env-file .env.${TENANT_ID} up -d"
echo "  3. Indexe as políticas/documentos do cliente no RAG (etl_rag/):"
echo "       python etl_rag/chunker.py --tenant-id ${TENANT_ID}"
echo "       python etl_rag/buscador.py --tenant-id ${TENANT_ID}"
echo "  4. Publique o painel web/ com VITE_DEMO_MODE=false e VITE_API_URL apontando para a API HTTPS."
echo ""
