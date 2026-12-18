// Package db holds the database access code: the sqlc-generated queries,
// the embedded goose migrations, and the connection pool setup.
package db

//go:generate go tool -modfile=../../tools/go.mod sqlc generate -f ../../sqlc.yaml

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"strings"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Timeouts for the API's own connections, so a slow query or a blocked lock fails
// instead of holding a request open. A value set in DATABASE_URL (for example
// ?statement_timeout=60s) takes precedence.
const (
	queryStatementTimeout = "30s"
	queryLockTimeout      = "5s"
)

// Migrations get no statement timeout, since a migration on a large table can take
// a while, but each one gives up waiting for a table lock after migrationLockTimeout.
// Without that, a migration queued behind a long-running query would block every
// query that comes after it. goose runs each migration in a transaction, so one that
// times out is rolled back and can be retried. A -- +goose NO TRANSACTION migration may
// have committed some statements before it timed out, so it is not retried.
const (
	migrationLockTimeout   = "5s"
	migrationAttempts      = 5
	migrationRetryInterval = 2 * time.Second
)

// lockNotAvailable is the PostgreSQL error code for a lock_timeout.
const lockNotAvailable = "55P03"

// Connect opens a pgx connection pool with OpenTelemetry tracing and metrics.
func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}

	setDefault(cfg.ConnConfig.RuntimeParams, "statement_timeout", queryStatementTimeout)
	setDefault(cfg.ConnConfig.RuntimeParams, "lock_timeout", queryLockTimeout)

	pool, err := newPool(ctx, cfg)
	if err != nil {
		return nil, err
	}

	// Only the API's long-lived pool reports pool metrics: otelpgx can't unregister them,
	// so a short-lived pool such as the migration one would keep reporting after it closes.
	if err := otelpgx.RecordStats(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("record pool stats: %w", err)
	}

	return pool, nil
}

// newPool opens a pool that traces its queries.
func newPool(ctx context.Context, cfg *pgxpool.Config) (*pgxpool.Pool, error) {
	cfg.ConnConfig.Tracer = otelpgx.NewTracer()

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create connection pool: %w", err)
	}

	return pool, nil
}

func setDefault(params map[string]string, name, value string) {
	if _, ok := params[name]; !ok {
		params[name] = value
	}
}

// migrationOptions holds the settings tests shorten.
type migrationOptions struct {
	lockTimeout   string
	attempts      int
	retryInterval time.Duration
}

// Migrate applies every pending migration in internal/db/migrations.
// It opens its own connections, with the migration timeouts above.
func Migrate(ctx context.Context, databaseURL string, logger *slog.Logger) error {
	migrations, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("open embedded migrations: %w", err)
	}

	return migrate(ctx, databaseURL, migrations, logger, migrationOptions{
		lockTimeout:   migrationLockTimeout,
		attempts:      migrationAttempts,
		retryInterval: migrationRetryInterval,
	})
}

func migrate(
	ctx context.Context,
	databaseURL string,
	migrations fs.FS,
	logger *slog.Logger,
	opts migrationOptions,
) error {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return fmt.Errorf("parse database url: %w", err)
	}
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "0"
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = opts.lockTimeout

	pool, err := newPool(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()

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

	return upWithRetry(ctx, provider, migrations, logger, opts)
}

// upWithRetry applies the pending migrations. If a migration that runs in a transaction
// gives up waiting for a lock, goose rolls it back; this waits a little longer each time
// and tries again.
func upWithRetry(
	ctx context.Context,
	provider *goose.Provider,
	migrations fs.FS,
	logger *slog.Logger,
	opts migrationOptions,
) error {
	for attempt := 1; ; attempt++ {
		results, err := provider.Up(ctx)
		// When a migration fails, goose returns no results; the migrations it applied
		// before that one are in the error, and they stay applied.
		if partial, ok := errors.AsType[*goose.PartialError](err); ok {
			results = partial.Applied
		}
		logApplied(ctx, logger, results)
		if err == nil {
			if len(results) == 0 {
				logger.InfoContext(ctx, "database is up to date")
			}
			return nil
		}

		if !retryable(migrations, err) || attempt >= opts.attempts {
			return fmt.Errorf("apply migrations: %w", err)
		}

		wait := opts.retryInterval * time.Duration(attempt)
		logger.WarnContext(ctx, "migration timed out waiting for a lock; retrying",
			slog.Int("attempt", attempt),
			slog.Duration("wait", wait),
			slog.Any("error", err))

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("apply migrations: %w", ctx.Err())
		case <-timer.C:
		}
	}
}

func logApplied(ctx context.Context, logger *slog.Logger, results []*goose.MigrationResult) {
	for _, result := range results {
		if result.Error == nil {
			logger.InfoContext(ctx, "applied migration",
				slog.String("source", result.Source.Path),
				slog.Duration("duration", result.Duration))
		}
	}
}

// retryable reports whether err is a lock timeout in a SQL migration that runs in a
// transaction, so goose has rolled it back and running it again is safe.
func retryable(migrations fs.FS, err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != lockNotAvailable {
		return false
	}

	var partial *goose.PartialError
	if !errors.As(err, &partial) || partial.Failed == nil || partial.Failed.Source == nil ||
		partial.Failed.Source.Type != goose.TypeSQL {
		return false
	}

	contents, readErr := fs.ReadFile(migrations, partial.Failed.Source.Path)
	if readErr != nil {
		return false
	}

	return !hasNoTransaction(string(contents))
}

// hasNoTransaction reports whether a SQL migration has a -- +goose NO TRANSACTION
// annotation. It reads annotations the way goose v3 does: a line that starts with "--"
// and contains "+goose", with the "--" and "+goose" removed and the rest compared
// ignoring case.
func hasNoTransaction(migration string) bool {
	for line := range strings.Lines(migration) {
		line = strings.TrimRight(line, "\r\n")
		if !strings.HasPrefix(line, "--") || !strings.Contains(line, "+goose") {
			continue
		}
		annotation := strings.Replace(strings.ReplaceAll(line, "--", ""), "+goose", "", 1)
		if strings.EqualFold(strings.TrimSpace(annotation), "NO TRANSACTION") {
			return true
		}
	}
	return false
}
