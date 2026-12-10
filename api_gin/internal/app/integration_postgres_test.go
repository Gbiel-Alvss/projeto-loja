//go:build integration

package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	_ "github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func abrirPostgresIntegracao(t *testing.T) (*gorm.DB, *sql.DB) {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("DATABASE_URL"))
	}
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL e DATABASE_URL não definidas; pulando teste de integração PostgreSQL")
	}

	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("DSN PostgreSQL inválido: %v", err)
	}

	// Cria um banco temporário isolado para rodar todas as migrations 0001..0010 do zero sem afetar dados locais.
	tempDBName := fmt.Sprintf("projeto_loja_itest_%d", time.Now().UnixNano())
	adminDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("erro ao abrir conexão administrativa PostgreSQL: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := adminDB.PingContext(ctx); err != nil {
		_ = adminDB.Close()
		t.Fatalf("PostgreSQL indisponível: %v", err)
	}
	if _, err := adminDB.ExecContext(ctx, "CREATE DATABASE "+tempDBName); err != nil {
		_ = adminDB.Close()
		t.Fatalf("erro ao criar banco temporário %s: %v", tempDBName, err)
	}

	parsedTemp := *parsed
	parsedTemp.Path = "/" + tempDBName
	tempDSN := parsedTemp.String()

	gormDB, err := gorm.Open(postgres.Open(tempDSN), &gorm.Config{})
	if err != nil {
		_, _ = adminDB.Exec("DROP DATABASE IF EXISTS " + tempDBName + " WITH (FORCE)")
		_ = adminDB.Close()
		t.Fatalf("erro ao conectar GORM no banco temporário %s: %v", tempDBName, err)
	}
	sqlDB, err := gormDB.DB()
	if err != nil {
		_, _ = adminDB.Exec("DROP DATABASE IF EXISTS " + tempDBName + " WITH (FORCE)")
		_ = adminDB.Close()
		t.Fatalf("erro ao obter sql.DB: %v", err)
	}

	t.Cleanup(func() {
		_ = sqlDB.Close()
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer dropCancel()
		_, _ = adminDB.ExecContext(dropCtx, "DROP DATABASE IF EXISTS "+tempDBName+" WITH (FORCE)")
		_ = adminDB.Close()
	})

	return gormDB, sqlDB
}

func TestIntegracaoPostgres_MigrationsMultiTenancyUTF8PgvectorEFTS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("JWT_SECRET", "itest-jwt-secret-postgres-010")
	t.Setenv("APP_ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")

	db, sqlDB := abrirPostgresIntegracao(t)
	ctx := context.Background()

	// 1. Aplica migrations 0001..0010 do zero no PostgreSQL real
	if err := AplicarMigracoes(ctx, sqlDB, migrationsFS); err != nil {
		t.Fatalf("falha ao aplicar migrations 0001..0010 no PostgreSQL: %v", err)
	}

	var totalMigracoes int
	if err := sqlDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&totalMigracoes); err != nil {
		t.Fatalf("erro ao contar schema_migrations: %v", err)
	}
	if totalMigracoes < 10 {
		t.Fatalf("esperava ao menos 10 migrations aplicadas (0001..0010), obteve %d", totalMigracoes)
	}

	// Confirma extensão pgvector e índice único LOWER(email)
	var extName string
	if err := sqlDB.QueryRowContext(ctx, "SELECT extname FROM pg_extension WHERE extname = 'vector'").Scan(&extName); err != nil || extName != "vector" {
		t.Fatalf("extensão pgvector não instalada: ext=%q err=%v", extName, err)
	}
	var idxEmail string
	if err := sqlDB.QueryRowContext(ctx, "SELECT indexname FROM pg_indexes WHERE tablename = 'usuarios' AND indexname = 'idx_usuarios_email_lower'").Scan(&idxEmail); err != nil {
		t.Fatalf("índice único idx_usuarios_email_lower ausente: %v", err)
	}

	// 2. Instancia camadas reais sobre PostgreSQL
	application := New(db, appMetrics)
	repo := &testRepoFacade{app: application}
	service := &testServiceFacade{app: application}
	handler := application

	identities := map[string]AuthIdentity{
		"key-a-admin": {TenantID: "tenant_a", Role: "admin"},
		"key-b-admin": {TenantID: "tenant_b", Role: "admin"},
	}
	pubKeys := map[string]string{
		"pub-a": "tenant_a",
		"pub-b": "tenant_b",
	}
	whSecrets := map[string]string{
		"tenant_a": "whs-itest-a",
		"tenant_b": "whs-itest-b",
	}
	router := setupRouterCompleto(handler, identities, pubKeys, "whs-itest-a", whSecrets, NovoRateLimiter(60, time.Minute), NovoRateLimiter(60, time.Minute))

	ctxA := contextoComTenantID(ctx, "tenant_a")
	ctxB := contextoComTenantID(ctx, "tenant_b")

	// 3. Pedidos com UTF-8 + OutboxWorker + isolamento cross-tenant (404)
	recA, err := service.ProcessarPedido(ctxA, Pedido{
		Cliente: "José Conceição",
		Canal:   "manual",
		Itens:   []Item{{Nome: "Café & Açúcar Orgânico", Preco: 18500}},
	})
	if err != nil {
		t.Fatalf("erro ao criar pedido tenant_a no Postgres: %v", err)
	}
	if _, err := service.ProcessarPedido(ctxB, Pedido{
		Cliente: "Bruno Loja B",
		Canal:   "manual",
		Itens:   []Item{{Nome: "Monitor 4K", Preco: 199900}},
	}); err != nil {
		t.Fatalf("erro ao criar pedido tenant_b no Postgres: %v", err)
	}

	// Cross-tenant GET /pedidos?id=<recA.ID> com token de tenant_b -> 404
	reqCross := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/pedidos?id=%d", recA.ID), nil)
	reqCross.Header.Set("Authorization", "Bearer key-b-admin")
	wCross := httptest.NewRecorder()
	router.ServeHTTP(wCross, reqCross)
	if wCross.Code != http.StatusNotFound {
		t.Fatalf("acesso cross-tenant no Postgres esperava 404, obteve %d", wCross.Code)
	}

	// OutboxWorker processa eventos PENDING no PostgreSQL
	outboxWorker := NovoOutboxWorker(repo)
	outboxWorker.SetDespachar(func(context.Context, OutboxEvent) error { return nil })
	if err := outboxWorker.ProcessarLote(ctx); err != nil {
		t.Fatalf("OutboxWorker.ProcessarLote falhou no Postgres: %v", err)
	}
	pendentes, falhas, err := repo.ContarOutboxPorStatus(ctx)
	if err != nil || pendentes != 0 || falhas != 0 {
		t.Fatalf("esperava outbox zerado após ProcessarLote, obteve pendentes=%d falhas=%d err=%v", pendentes, falhas, err)
	}

	// 4. BuscaWorker + UTF-8 ("teclado mecânico", "café & açúcar") isolado por tenant
	buscaWorker := service.BuscaWorker()
	buscaWorker.Iniciar()
	buscaWorker.RegistrarBusca(EventoBusca{TenantID: "tenant_a", Termo: "  Teclado Mecânico  ", ResultadosEncontrados: 0, Categoria: "periféricos"})
	buscaWorker.RegistrarBusca(EventoBusca{TenantID: "tenant_a", Termo: "Café & Açúcar", ResultadosEncontrados: 0, Categoria: "mercado"})
	buscaWorker.RegistrarBusca(EventoBusca{TenantID: "tenant_b", Termo: "Cadeira Ergonômica", ResultadosEncontrados: 0, Categoria: "móveis"})
	buscaWorker.Encerrar()

	tendA, err := service.BuscarTendencias(ctxA, 7, 10, true)
	if err != nil || len(tendA) != 2 {
		t.Fatalf("esperava 2 tendências para tenant_a no Postgres, obteve %+v err=%v", tendA, err)
	}
	for _, tr := range tendA {
		if !utf8.ValidString(tr.Termo) || strings.ContainsRune(tr.Termo, '\uFFFD') {
			t.Fatalf("termo UTF-8 corrompido no Postgres: %q", tr.Termo)
		}
		if tr.Termo == "cadeira ergonômica" {
			t.Fatalf("vazamento cross-tenant em tendências: %+v", tendA)
		}
	}

	// 5. marketplace_conexoes com AES-256-GCM isolado por tenant
	chaveAES, _ := DecodificarChaveAES(os.Getenv("APP_ENCRYPTION_KEY"))
	tokEnc, err := EncryptToken("ml-token-real-postgres", chaveAES)
	if err != nil {
		t.Fatalf("EncryptToken falhou: %v", err)
	}
	if _, err := repo.SalvarMarketplaceConexao(ctxA, MarketplaceConexao{
		TenantID: "tenant_a", Provedor: provedorMercadoLivre, SellerID: "998877", AccessTokenEnc: tokEnc, Ativo: true,
	}); err != nil {
		t.Fatalf("erro ao salvar marketplace_conexoes no Postgres: %v", err)
	}
	cxsB, err := repo.ListarMarketplaceConexoes(ctxB)
	if err != nil || len(cxsB) != 0 {
		t.Fatalf("tenant_b não deveria ver conexões de tenant_a: %+v err=%v", cxsB, err)
	}

	// 6. usuarios + índice LOWER(email) + login JWT + GerarRelatorioExecutivo
	if _, err := repo.CriarUsuario(ctxA, Usuario{
		Nome:      "Maria Gestora",
		Email:     "maria.itest@loja.com",
		SenhaHash: mustBcrypt(t, "SenhaPostgres123"),
		Role:      "admin",
		Ativo:     true,
	}); err != nil {
		t.Fatalf("erro ao criar usuário no Postgres: %v", err)
	}
	// Índice único LOWER(email) deve bloquear duplicidade com maiúsculas
	if _, err := repo.CriarUsuario(ctxB, Usuario{
		Nome:      "Outra Maria",
		Email:     "MARIA.ITEST@LOJA.COM",
		SenhaHash: mustBcrypt(t, "OutraSenha123"),
		Role:      "admin",
		Ativo:     true,
	}); err == nil {
		t.Fatalf("esperava erro de unicidade em LOWER(email) no PostgreSQL")
	}

	codeLogin, loginResp, bodyLogin := fazerLoginTeste(t, router, "MARIA.ITEST@loja.com", "SenhaPostgres123")
	if codeLogin != http.StatusOK || loginResp.Token == "" || loginResp.Usuario.TenantID != "tenant_a" {
		t.Fatalf("login JWT no Postgres falhou: code=%d body=%s", codeLogin, bodyLogin)
	}

	// Relatório executivo via JWT de tenant_a não mistura dados de tenant_b
	reqRel := httptest.NewRequest(http.MethodGet, "/analytics/relatorio?dias=30", nil)
	reqRel.Header.Set("Authorization", "Bearer "+loginResp.Token)
	wRel := httptest.NewRecorder()
	router.ServeHTTP(wRel, reqRel)
	if wRel.Code != http.StatusOK {
		t.Fatalf("GET /analytics/relatorio via JWT no Postgres esperava 200, obteve %d: %s", wRel.Code, wRel.Body.String())
	}
	var rel RelatorioExecutivoResponse
	if err := json.Unmarshal(wRel.Body.Bytes(), &rel); err != nil {
		t.Fatalf("erro ao decodificar relatório: %v", err)
	}
	if rel.Vendas.TotalPedidos != 1 || rel.Vendas.ReceitaConfirmadaCentavos != 18500 || rel.Buscas.TotalBuscas != 2 {
		t.Fatalf("relatório de tenant_a no Postgres divergiu (ou vazou tenant_b): %+v", rel)
	}

	// 7. Busca híbrida (pgvector + tsvector FTS) isolada por tenant_id
	vecA := make([]string, 3072)
	vecB := make([]string, 3072)
	for i := 0; i < 3072; i++ {
		vecA[i] = "0"
		vecB[i] = "0"
	}
	vecA[0] = "1"
	vecB[1] = "1"
	vecAStr := "[" + strings.Join(vecA, ",") + "]"
	vecBStr := "[" + strings.Join(vecB, ",") + "]"

	insertChunkSQL := `
		INSERT INTO chunk_politicas (id, tenant_id, content_hash, texto, source, secao, categoria, chunk_index, updated_at, embedding, embedding_vec)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11::vector)
	`
	if _, err := sqlDB.ExecContext(ctx, insertChunkSQL,
		"chk-a-1", "tenant_a", "hash-a-1", "Troca de teclado mecânico e café & açúcar em até 30 dias corridos.",
		"politicas_a.md", "Trocas", "politicas", 0, time.Now().UTC().Format(time.RFC3339), "[1,0]", vecAStr,
	); err != nil {
		t.Fatalf("erro ao inserir chunk pgvector tenant_a: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx, insertChunkSQL,
		"chk-b-1", "tenant_b", "hash-b-1", "Troca exclusiva da Loja B em até 7 dias para teclado mecânico.",
		"politicas_b.md", "Trocas", "politicas", 0, time.Now().UTC().Format(time.RFC3339), "[0,1]", vecBStr,
	); err != nil {
		t.Fatalf("erro ao inserir chunk pgvector tenant_b: %v", err)
	}

	// FTS (tsvector em português) filtrado por tenant_a não retorna chk-b-1
	scoresA := repo.BuscarScoresFullTextPoliticas(ctxA, "teclado mecânico açúcar")
	if scoresA["chk-a-1"] <= 0 {
		t.Fatalf("esperava score FTS > 0 para chk-a-1 no Postgres, obteve %+v", scoresA)
	}
	if _, vazou := scoresA["chk-b-1"]; vazou {
		t.Fatalf("FTS vazou chunk de tenant_b para tenant_a: %+v", scoresA)
	}

	// Consulta vetorial real pgvector (<=>) isolada por tenant_a
	var topID string
	var distancia float64
	if err := sqlDB.QueryRowContext(ctx, `
		SELECT id, (embedding_vec <=> $1::vector) AS dist
		FROM chunk_politicas
		WHERE tenant_id = $2
		ORDER BY embedding_vec <=> $1::vector
		LIMIT 1
	`, vecAStr, "tenant_a").Scan(&topID, &distancia); err != nil {
		t.Fatalf("erro na consulta vetorial pgvector: %v", err)
	}
	if topID != "chk-a-1" || distancia > 0.001 {
		t.Fatalf("pgvector retornou chunk inesperado: id=%q dist=%f", topID, distancia)
	}
}
