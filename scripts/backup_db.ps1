<#
.SYNOPSIS
    Gera backup lógico compactado (pg_dump --format=custom) do PostgreSQL usando DATABASE_URL.
.EXAMPLE
    $env:DATABASE_URL="postgres://user:pass@host:5432/projeto_loja?sslmode=require"
    .\scripts\backup_db.ps1
#>
[CmdletBinding()]
param(
    [string]$OutputDir = "backups"
)

$ErrorActionPreference = "Stop"

$databaseUrl = $env:DATABASE_URL
if ([string]::IsNullOrWhiteSpace($databaseUrl)) {
    Write-Error "ERRO: Variável de ambiente DATABASE_URL não definida."
    exit 1
}

if (-not (Get-Command pg_dump -ErrorAction SilentlyContinue)) {
    Write-Error "ERRO: Utilitário 'pg_dump' não encontrado no PATH. Instale o PostgreSQL client tools."
    exit 1
}

if (-not (Test-Path -Path $OutputDir)) {
    New-Item -ItemType Directory -Path $OutputDir -Force | Out-Null
}

$timestamp = Get-Date -Format "yyyyMMdd_HHmmss"
$arquivo = Join-Path $OutputDir "backup_$timestamp.dump"

Write-Host "Iniciando backup do banco em $arquivo..." -ForegroundColor Cyan
& pg_dump --format=custom --no-owner --file="$arquivo" "$databaseUrl"
if ($LASTEXITCODE -ne 0) {
    Write-Error "Falha ao executar pg_dump (exit code $LASTEXITCODE)."
    exit $LASTEXITCODE
}

$tamanhoKB = [math]::Round((Get-Item $arquivo).Length / 1KB, 2)
Write-Host ""
Write-Host "Backup concluído com sucesso ($tamanhoKB KB): $arquivo" -ForegroundColor Green
Write-Host ""
Write-Host "Comando pronto para restauração:" -ForegroundColor Yellow
Write-Host "  pg_restore --clean --if-exists --no-owner --dbname=`"`$env:DATABASE_URL`" `"$arquivo`""
Write-Host ""
Write-Host "Upload opcional para Cloudflare R2 / S3:" -ForegroundColor Yellow
Write-Host "  aws s3 cp `"$arquivo`" `"s3://SEU_BUCKET_BACKUP/postgres/backup_$timestamp.dump`" --endpoint-url https://<ACCOUNT_ID>.r2.cloudflarestorage.com"
