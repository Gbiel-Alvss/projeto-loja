package main

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestMigrationsFS_ContemArquivosUpEDown(t *testing.T) {
	arquivosEsperados := []string{
		"migrations/0001_initial_schema.up.sql",
		"migrations/0001_initial_schema.down.sql",
		"migrations/0002_pgvector_embedding_index.up.sql",
		"migrations/0002_pgvector_embedding_index.down.sql",
		"migrations/0003_outbox_events.up.sql",
		"migrations/0003_outbox_events.down.sql",
		"migrations/0004_rag_fts_tsvector.up.sql",
		"migrations/0004_rag_fts_tsvector.down.sql",
		"migrations/0005_evento_buscas.up.sql",
		"migrations/0005_evento_buscas.down.sql",
		"migrations/0006_multi_tenancy.up.sql",
		"migrations/0006_multi_tenancy.down.sql",
	}

	for _, caminho := range arquivosEsperados {
		conteudo, err := fs.ReadFile(migrationsFS, caminho)
		if err != nil {
			t.Fatalf("esperava arquivo embutido %s: %v", caminho, err)
		}
		if len(strings.TrimSpace(string(conteudo))) == 0 {
			t.Fatalf("arquivo de migração %s está vazio", caminho)
		}
	}

	pgvectorUp, _ := fs.ReadFile(migrationsFS, "migrations/0002_pgvector_embedding_index.up.sql")
	texto := strings.ToLower(string(pgvectorUp))
	if !strings.Contains(texto, "create extension if not exists vector") || !strings.Contains(texto, "using hnsw") {
		t.Fatalf("esperava extensão pgvector e índice HNSW em 0002_pgvector_embedding_index.up.sql")
	}
}

func TestAplicarEReverterMigracoes(t *testing.T) {
	gormDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("erro ao abrir SQLite em memória: %v", err)
	}
	sqlDB, err := gormDB.DB()
	if err != nil {
		t.Fatalf("erro ao obter sql.DB: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	fsys := fstest.MapFS{
		"migrations/0001_init.up.sql":   {Data: []byte(`CREATE TABLE pedidos_teste (id INTEGER PRIMARY KEY, nome TEXT NOT NULL);`)},
		"migrations/0001_init.down.sql": {Data: []byte(`DROP TABLE pedidos_teste;`)},
		"migrations/0002_col.up.sql":    {Data: []byte(`ALTER TABLE pedidos_teste ADD COLUMN status TEXT DEFAULT 'CONFIRMADO';`)},
		"migrations/0002_col.down.sql":  {Data: []byte(`ALTER TABLE pedidos_teste DROP COLUMN status;`)},
	}

	ctx := context.Background()
	if err := AplicarMigracoes(ctx, sqlDB, fsys); err != nil {
		t.Fatalf("erro ao aplicar migrações: %v", err)
	}

	// Idempotência: aplicar novamente não deve falhar nem duplicar registro
	if err := AplicarMigracoes(ctx, sqlDB, fsys); err != nil {
		t.Fatalf("erro na segunda execução idempotente: %v", err)
	}

	var totalAplicadas int
	if err := sqlDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&totalAplicadas); err != nil {
		t.Fatalf("erro ao consultar schema_migrations: %v", err)
	}
	if totalAplicadas != 2 {
		t.Fatalf("esperava 2 migrações registradas, obteve %d", totalAplicadas)
	}

	// Reverte a 0002
	revertida, err := ReverterUltimaMigracao(ctx, sqlDB, fsys)
	if err != nil || revertida != "0002_col" {
		t.Fatalf("esperava reverter 0002_col, obteve %q err=%v", revertida, err)
	}

	// Reverte a 0001
	revertida2, err := ReverterUltimaMigracao(ctx, sqlDB, fsys)
	if err != nil || revertida2 != "0001_init" {
		t.Fatalf("esperava reverter 0001_init, obteve %q err=%v", revertida2, err)
	}

	// Sem migrações pendentes para reverter
	revertidaVazia, err := ReverterUltimaMigracao(ctx, sqlDB, fsys)
	if err != nil || revertidaVazia != "" {
		t.Fatalf("esperava vazio sem migrações aplicadas, obteve %q err=%v", revertidaVazia, err)
	}
}
