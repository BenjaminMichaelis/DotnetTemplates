package db

import (
	"context"
	"io/fs"
	"log/slog"
	"time"
)

// MigrationsFS returns the embedded migrations, for tests that drive goose directly.
func MigrationsFS() (fs.FS, error) {
	return fs.Sub(migrationFiles, "migrations")
}

// MigrateFS applies the migrations in fsys with short timeouts, so tests can make
// a migration wait for a lock without slowing the test run.
func MigrateFS(
	ctx context.Context,
	databaseURL string,
	fsys fs.FS,
	logger *slog.Logger,
	lockTimeout string,
	attempts int,
	retryInterval time.Duration,
) error {
	return migrate(ctx, databaseURL, fsys, logger, migrationOptions{
		lockTimeout:   lockTimeout,
		attempts:      attempts,
		retryInterval: retryInterval,
	})
}

// HasNoTransaction exposes hasNoTransaction to the tests.
func HasNoTransaction(migration string) bool {
	return hasNoTransaction(migration)
}
