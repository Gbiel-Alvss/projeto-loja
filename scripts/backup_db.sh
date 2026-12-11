#!/usr/bin/env bash
set -euo pipefail

OUTPUT_DIR="${1:-backups}"

if [[ -z "${DATABASE_URL:-}" ]]; then
  echo "ERRO: Variável de ambiente DATABASE_URL não definida." >&2
  exit 1
fi

if ! command -v pg_dump >/dev/null 2>&1; then
  echo "ERRO: Utilitário 'pg_dump' não encontrado no PATH." >&2
  exit 1
fi

mkdir -p "$OUTPUT_DIR"

TIMESTAMP="$(date +%Y%m%d_%H%M%S)"
ARQUIVO="${OUTPUT_DIR}/backup_${TIMESTAMP}.dump"

echo "Iniciando backup do banco em ${ARQUIVO}..."
pg_dump --format=custom --no-owner --file="${ARQUIVO}" "${DATABASE_URL}"

echo ""
echo "Backup concluído com sucesso: ${ARQUIVO}"
echo ""
echo "Comando pronto para restauração:"
echo "  pg_restore --clean --if-exists --no-owner --dbname=\"\$DATABASE_URL\" \"${ARQUIVO}\""
echo ""
echo "Upload opcional para Cloudflare R2 / S3:"
echo "  aws s3 cp \"${ARQUIVO}\" \"s3://SEU_BUCKET_BACKUP/postgres/backup_${TIMESTAMP}.dump\" --endpoint-url https://<ACCOUNT_ID>.r2.cloudflarestorage.com"
