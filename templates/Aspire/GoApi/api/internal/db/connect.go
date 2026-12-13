// Package db holds the database access code: the sqlc-generated queries,
// the embedded goose migrations, and the connection pool setup.
package db

//go:generate go tool -modfile=../../tools/go.mod sqlc generate -f ../../sqlc.yaml

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Connect opens a pgx connection pool with OpenTelemetry tracing and metrics.
func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}

	cfg.ConnConfig.Tracer = otelpgx.NewTracer()

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create connection pool: %w", err)
	}

	if err := otelpgx.RecordStats(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("record pool stats: %w", err)
	}

	return pool, nil
}

// Migrate applies every pending migration in internal/db/migrations.
func Migrate(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
	migrations, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("open embedded migrations: %w", err)
	}

	sqlDB := stdlib.OpenDBFromPool(pool)
	defer func() {
		if closeErr := sqlDB.Close(); closeErr != nil {
			logger.WarnContext(ctx, "closing migration connection failed", slog.Any("error", closeErr))
		}
	}()

	// The session lock stops two copies (for example two API replicas) migrating at once.
	// It holds a PostgreSQL advisory lock on one connection, so it needs a direct connection:
	// behind a transaction-mode pooler such as PgBouncer, use lock.NewPostgresTableLocker instead.
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return fmt.Errorf("create migration lock: %w", err)
	}

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("create migration provider: %w", err)
	}

	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}

	for _, result := range results {
		logger.InfoContext(ctx, "applied migration",
			slog.String("source", result.Source.Path),
			slog.Duration("duration", result.Duration))
	}

	if len(results) == 0 {
		logger.InfoContext(ctx, "database is up to date")
	}

	return nil
}
