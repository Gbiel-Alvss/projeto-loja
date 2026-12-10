param(
    [Parameter(Position = 0)]
    [string]$Cliente = "default",

    [switch]$Force
)

$ErrorActionPreference = "Stop"

# Sanitiza o identificador do cliente/tenant (apenas letras minúsculas, números, _ e -)
$TenantID = ($Cliente.Trim().ToLower() -replace '[^a-z0-9_-]', '_')
if ([string]::IsNullOrWhiteSpace($TenantID)) {
    Write-Error "Nome de cliente inválido. Informe um identificador alfanumérico (ex.: loja_maria)."
    exit 1
}

$RepoRoot = Resolve-Path (Join-Path $PSScriptRoot "..")
$TargetFile = Join-Path $RepoRoot ".env.$TenantID"

if ((Test-Path $TargetFile) -and (-not $Force)) {
    Write-Error "Arquivo '$TargetFile' já existe. Use -Force para sobrescrever."
    exit 1
}

function New-SecureHexKey {
    param([int]$Bytes = 24)
    $buf = New-Object byte[] $Bytes
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    try {
        $rng.GetBytes($buf)
    } finally {
        $rng.Dispose()
    }
    return ([System.BitConverter]::ToString($buf) -replace '-', '').ToLower()
}

$AdminKey      = "adm_" + (New-SecureHexKey 24)
$MarketingKey  = "mkt_" + (New-SecureHexKey 24)
$FinanceiroKey = "fin_" + (New-SecureHexKey 24)
$TenantPubKey  = "pub_" + (New-SecureHexKey 24)
$WebhookSecret = "whs_" + (New-SecureHexKey 24)
$JwtSecret     = "jwt_" + (New-SecureHexKey 32)
$EncKey        = New-SecureHexKey 32
$AdminPass     = "Adm!" + (New-SecureHexKey 8)
$PgPassword    = "pg_"  + (New-SecureHexKey 16)

$Conteudo = @"
# ==============================================================================
# Configuração gerada automaticamente para o cliente/tenant: $TenantID
# NUNCA commite este arquivo no Git!
# ==============================================================================

# --- Banco de Dados PostgreSQL + pgvector ---
POSTGRES_USER=loja_$TenantID
POSTGRES_PASSWORD=$PgPassword
POSTGRES_DB=projeto_loja_$TenantID
DATABASE_URL=postgres://loja_${TenantID}:${PgPassword}@localhost:5432/projeto_loja_${TenantID}?sslmode=disable

# --- IA (Google Gemini) ---
# Preencha com a chave real do Google AI Studio antes de subir a API:
GEMINI_API_KEY=PREENCHER_GEMINI_API_KEY

# --- Autenticação & RBAC Multi-Tenant (chave:tenant_id:role) ---
API_AUTH_KEY=$AdminKey
API_AUTH_KEYS=${AdminKey}:${TenantID}:admin,${MarketingKey}:${TenantID}:marketing,${FinanceiroKey}:${TenantID}:financeiro

# --- Chave Pública do SDK / Eventos (header X-Tenant-Key) ---
TENANT_PUBLIC_KEY=$TenantPubKey
TENANT_PUBLIC_KEYS=${TenantPubKey}:${TenantID}

# --- Webhooks HMAC-SHA256 ---
WEBHOOK_SECRET=$WebhookSecret
WEBHOOK_SECRETS=${TenantID}:${WebhookSecret}

# --- Autenticação de Usuários (JWT) & Criptografia ---
JWT_SECRET=$JwtSecret
JWT_EXPIRATION_MINUTES=60
APP_ENCRYPTION_KEY=$EncKey
ADMIN_EMAIL=admin@${TenantID}.seudominio.com.br
ADMIN_PASSWORD=$AdminPass

# --- Operação, Hardening e Workers ---
GIN_MODE=release
PORT=8080
RATE_LIMIT_IA_PER_MIN=20
RATE_LIMIT_EVENTOS_PER_MIN=120
OUTBOX_POLL_INTERVAL=5s
OUTBOX_MAX_TENTATIVAS=5
CORS_ALLOWED_ORIGINS=https://painel.${TenantID}.seudominio.com.br

# --- Painel Web (Vite) ---
VITE_API_URL=https://api.${TenantID}.seudominio.com.br
VITE_DEMO_MODE=false
"@

Set-Content -Path $TargetFile -Value $Conteudo -Encoding UTF8

Write-Host ""
Write-Host "Arquivo gerado com sucesso: $TargetFile" -ForegroundColor Green
Write-Host ""
Write-Host "Próximos passos para ativar o cliente '$TenantID':" -ForegroundColor Cyan
Write-Host "  1. Edite $TargetFile e preencha GEMINI_API_KEY e as URLs de domínio/CORS."
Write-Host "  2. Copie para api_gin/.env (ou passe via --env-file no Docker) e suba o banco/API:"
Write-Host "       docker compose --env-file .env.$TenantID up -d"
Write-Host "  3. Indexe as políticas/documentos do cliente no RAG (etl_rag/):"
Write-Host "       python etl_rag/chunker.py --tenant-id $TenantID"
Write-Host "       python etl_rag/buscador.py --tenant-id $TenantID"
Write-Host "  4. Publique o painel web/ com VITE_DEMO_MODE=false e VITE_API_URL apontando para a API HTTPS."
Write-Host ""
