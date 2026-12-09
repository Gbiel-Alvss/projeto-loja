package main

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"sort"
	"strings"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

func garantirTabelaSchemaMigrations(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version VARCHAR(255) PRIMARY KEY,
			applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)
	`)
	return err
}

func listarArquivosUp(fsys fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(fsys, "migrations")
	if err != nil {
		return nil, err
	}

	var ups []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".up.sql") {
			ups = append(ups, entry.Name())
		}
	}
	sort.Strings(ups)
	return ups, nil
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

	arquivos, err := listarArquivosUp(fsys)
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

		conteudo, err := fs.ReadFile(fsys, path.Join("migrations", nome))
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

	downFile := path.Join("migrations", version+".down.sql")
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
