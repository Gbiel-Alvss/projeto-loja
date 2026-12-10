package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sort"
	"strings"
	"time"

	"api_gin/migrations"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type PoolConfig struct {
	MaxOpenConns           int
	MaxIdleConns           int
	ConnMaxLifetimeMinutes int
}

// IniciarBanco abre conexão PostgreSQL via GORM, configura o pool e aplica as migrations SQL.
func IniciarBanco(databaseURL string, pool PoolConfig) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("falha ao conectar no banco de dados Postgres: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("falha ao obter sql.DB: %w", err)
	}

	ConfigurarPool(sqlDB, pool)

	if err := AplicarMigracoes(context.Background(), sqlDB, migrations.FS); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("falha ao aplicar migrações SQL: %w", err)
	}

	return db, nil
}

// ConfigurarPool aplica os parâmetros de pool de conexões em sql.DB.
func ConfigurarPool(sqlDB *sql.DB, pool PoolConfig) {
	if sqlDB == nil {
		return
	}
	maxOpen := pool.MaxOpenConns
	if maxOpen <= 0 {
		maxOpen = 25
	}
	maxIdle := pool.MaxIdleConns
	if maxIdle <= 0 {
		maxIdle = 10
	}
	if maxIdle > maxOpen {
		maxIdle = maxOpen
	}
	lifetimeMin := pool.ConnMaxLifetimeMinutes
	if lifetimeMin <= 0 {
		lifetimeMin = 30
	}

	sqlDB.SetMaxOpenConns(maxOpen)
	sqlDB.SetMaxIdleConns(maxIdle)
	sqlDB.SetConnMaxLifetime(time.Duration(lifetimeMin) * time.Minute)
}

// PingContext verifica a disponibilidade real do banco respeitando o contexto.
func PingContext(ctx context.Context, db *gorm.DB) error {
	if db == nil {
		return errors.New("conexão de banco de dados ausente")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

// FecharBanco fecha o pool subjacente de sql.DB.
func FecharBanco(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

func garantirTabelaSchemaMigrations(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version VARCHAR(255) PRIMARY KEY,
			applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)
	`)
	return err
}

func resolverDirMigracoes(fsys fs.FS) string {
	if _, err := fs.Stat(fsys, "migrations"); err == nil {
		return "migrations"
	}
	return "."
}

func listarArquivosUp(fsys fs.FS) (string, []string, error) {
	dir := resolverDirMigracoes(fsys)
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return "", nil, err
	}

	var ups []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".up.sql") {
			ups = append(ups, entry.Name())
		}
	}
	sort.Strings(ups)
	return dir, ups, nil
}

func migracaoJaAplicada(ctx context.Context, db *sql.DB, version string) (bool, error) {
	var count int
	err := db.QueryRowContext(ctx, "SELECT COUNT(1) FROM schema_migrations WHERE version = $1", version).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func AplicarMigracoes(ctx context.Context, db *sql.DB, fsys fs.FS) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := garantirTabelaSchemaMigrations(ctx, db); err != nil {
		return fmt.Errorf("erro ao criar tabela schema_migrations: %w", err)
	}

	dir, arquivos, err := listarArquivosUp(fsys)
	if err != nil {
		return fmt.Errorf("erro ao listar migrações: %w", err)
	}

	for _, nome := range arquivos {
		version := strings.TrimSuffix(nome, ".up.sql")
		aplicada, err := migracaoJaAplicada(ctx, db, version)
		if err != nil {
			return fmt.Errorf("erro ao verificar migração %s: %w", version, err)
		}
		if aplicada {
			continue
		}

		caminho := nome
		if dir != "." {
			caminho = dir + "/" + nome
		}
		conteudo, err := fs.ReadFile(fsys, caminho)
		if err != nil {
			return fmt.Errorf("erro ao ler migração %s: %w", nome, err)
		}

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("erro ao iniciar transação para %s: %w", version, err)
		}

		if _, err := tx.ExecContext(ctx, string(conteudo)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("erro ao executar migração %s: %w", version, err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", version); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("erro ao registrar migração %s: %w", version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("erro ao confirmar migração %s: %w", version, err)
		}

		slog.Info("migração SQL aplicada", "version", version)
	}

	return nil
}

func ReverterUltimaMigracao(ctx context.Context, db *sql.DB, fsys fs.FS) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := garantirTabelaSchemaMigrations(ctx, db); err != nil {
		return "", err
	}

	var version string
	err := db.QueryRowContext(ctx, "SELECT version FROM schema_migrations ORDER BY version DESC LIMIT 1").Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	dir := resolverDirMigracoes(fsys)
	downFile := version + ".down.sql"
	if dir != "." {
		downFile = dir + "/" + downFile
	}
	conteudo, err := fs.ReadFile(fsys, downFile)
	if err != nil {
		return "", fmt.Errorf("erro ao ler rollback %s: %w", downFile, err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, string(conteudo)); err != nil {
		_ = tx.Rollback()
		return "", fmt.Errorf("erro ao executar rollback %s: %w", version, err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM schema_migrations WHERE version = $1", version); err != nil {
		_ = tx.Rollback()
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}

	slog.Info("migração SQL revertida", "version", version)
	return version, nil
}
