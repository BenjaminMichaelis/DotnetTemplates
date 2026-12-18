package db_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
	"github.com/pressly/goose/v3"

	"example.com/goapi/internal/db"
)

// TestMigrationsRollBack applies the migrations one at a time and, after each one,
// rolls it back and applies it again, so every -- +goose Down section is tested.
func TestMigrationsRollBack(t *testing.T) {
	t.Parallel()
	databaseURL := startPostgres(t)
	ctx := t.Context()

	migrations, err := db.MigrationsFS()
	if err != nil {
		t.Fatalf("open migrations: %v", err)
	}

	sqlDB, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations)
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}

	var previous int64
	for {
		result, upErr := provider.UpByOne(ctx)
		if errors.Is(upErr, goose.ErrNoNextVersion) {
			break
		}
		if upErr != nil {
			t.Fatalf("up: %v", upErr)
		}
		version := result.Source.Version

		if _, err := provider.DownTo(ctx, previous); err != nil {
			t.Fatalf("down from %d: %v", version, err)
		}
		if _, err := provider.UpTo(ctx, version); err != nil {
			t.Fatalf("up to %d again after rolling it back: %v", version, err)
		}
		previous = version
	}

	if previous == 0 {
		t.Fatal("no migrations were applied")
	}
	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatalf("roll back every migration: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("apply every migration again: %v", err)
	}
}

const createWidgets = "00001_create_widgets.sql"

// lockTestMigrations creates a table, then alters it. The ALTER needs an exclusive
// lock, so it waits while another connection holds a lock on the table.
func lockTestMigrations() fstest.MapFS {
	return fstest.MapFS{
		createWidgets: {Data: []byte(
			"-- +goose Up\nCREATE TABLE widgets (id BIGINT PRIMARY KEY);\n" +
				"-- +goose Down\nDROP TABLE widgets;\n")},
		"00002_add_widget_name.sql": {Data: []byte(
			"-- +goose Up\nALTER TABLE widgets ADD COLUMN name TEXT;\n" +
				"-- +goose Down\nALTER TABLE widgets DROP COLUMN name;\n")},
	}
}

// lockWidgets applies the first test migration, then holds a lock on widgets in an
// open transaction. The returned function releases it and is safe to call from another
// goroutine; test cleanup also calls it, and waits for it, before closing the connection.
func lockWidgets(t *testing.T, databaseURL string) func() {
	t.Helper()
	ctx := t.Context()

	first := fstest.MapFS{createWidgets: lockTestMigrations()[createWidgets]}
	if err := db.MigrateFS(ctx, databaseURL, first, slog.New(slog.DiscardHandler), "5s", 1, 0); err != nil {
		t.Fatalf("create widgets: %v", err)
	}

	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.WithoutCancel(ctx)) })

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := tx.Exec(ctx, "LOCK TABLE widgets IN ACCESS SHARE MODE"); err != nil {
		t.Fatalf("lock widgets: %v", err)
	}

	// sync.Once makes cleanup wait for a release already running on a timer goroutine,
	// so the rollback and the Close below never use the connection at the same time.
	var once sync.Once
	release := func() {
		once.Do(func() { _ = tx.Rollback(context.WithoutCancel(ctx)) })
	}
	// Cleanups run last-registered first: this runs before the conn.Close above.
	t.Cleanup(release)

	return release
}

// releaseOnRetry passes records to the next handler and calls release when
// migrate logs a retry, so the second attempt finds the lock free.
type releaseOnRetry struct {
	slog.Handler

	release func()
}

func (h releaseOnRetry) Handle(ctx context.Context, record slog.Record) error {
	if strings.Contains(record.Message, "retrying") {
		h.release()
	}
	return h.Handler.Handle(ctx, record)
}

func (h releaseOnRetry) WithAttrs(attrs []slog.Attr) slog.Handler {
	return releaseOnRetry{Handler: h.Handler.WithAttrs(attrs), release: h.release}
}

func (h releaseOnRetry) WithGroup(name string) slog.Handler {
	return releaseOnRetry{Handler: h.Handler.WithGroup(name), release: h.release}
}

func TestMigrateRetriesWhenALockTimesOut(t *testing.T) {
	t.Parallel()
	databaseURL := startPostgres(t)
	release := lockWidgets(t, databaseURL)

	// The lock is released only once the first attempt has timed out and migrate
	// logs a retry, so the test doesn't depend on how long setup takes.
	var logs bytes.Buffer
	logger := slog.New(releaseOnRetry{Handler: slog.NewTextHandler(&logs, nil), release: release})
	if err := db.MigrateFS(
		t.Context(),
		databaseURL,
		lockTestMigrations(),
		logger,
		"100ms",
		3,
		50*time.Millisecond,
	); err != nil {
		t.Fatalf("migrate: %v; logs:\n%s", err, logs.String())
	}
	if !strings.Contains(logs.String(), "retrying") {
		t.Fatalf("migrate did not log a retry; logs:\n%s", logs.String())
	}
}

func TestMigrateDoesNotRetryANoTransactionMigration(t *testing.T) {
	t.Parallel()
	databaseURL := startPostgres(t)
	lockWidgets(t, databaseURL)

	// Outside a transaction, statements before the one that timed out stay committed,
	// so running the migration again could repeat them.
	migrations := lockTestMigrations()
	migrations["00002_add_widget_name.sql"] = &fstest.MapFile{Data: []byte(
		"-- +goose NO TRANSACTION\n-- +goose Up\nALTER TABLE widgets ADD COLUMN name TEXT;\n" +
			"-- +goose Down\nALTER TABLE widgets DROP COLUMN name;\n")}

	var logs bytes.Buffer
	err := db.MigrateFS(
		t.Context(),
		databaseURL,
		migrations,
		slog.New(slog.NewTextHandler(&logs, nil)),
		"100ms",
		5,
		50*time.Millisecond,
	)

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "55P03" {
		t.Fatalf("migrate error = %v, want a lock timeout (SQLSTATE 55P03)", err)
	}
	if strings.Contains(logs.String(), "retrying") {
		t.Fatalf("migrate retried a NO TRANSACTION migration; logs:\n%s", logs.String())
	}
}

func TestMigrateLogsMigrationsAppliedBeforeAFailure(t *testing.T) {
	t.Parallel()
	databaseURL := startPostgres(t)

	migrations := fstest.MapFS{
		"00001_create_gadgets.sql": {Data: []byte(
			"-- +goose Up\nCREATE TABLE gadgets (id BIGINT PRIMARY KEY);\n" +
				"-- +goose Down\nDROP TABLE gadgets;\n")},
		"00002_broken.sql": {Data: []byte(
			"-- +goose Up\nALTER TABLE missing_table ADD COLUMN name TEXT;\n" +
				"-- +goose Down\nSELECT 1;\n")},
	}

	var logs bytes.Buffer
	err := db.MigrateFS(
		t.Context(),
		databaseURL,
		migrations,
		slog.New(slog.NewTextHandler(&logs, nil)),
		"5s",
		1,
		0,
	)
	if err == nil {
		t.Fatal("migrate succeeded, want an error from 00002_broken.sql")
	}
	if !strings.Contains(logs.String(), "00001_create_gadgets.sql") {
		t.Fatalf("the migration applied before the failure was not logged; logs:\n%s", logs.String())
	}
}

func TestMigrateGivesUpWhenALockIsHeld(t *testing.T) {
	t.Parallel()
	databaseURL := startPostgres(t)
	lockWidgets(t, databaseURL)

	err := db.MigrateFS(
		t.Context(),
		databaseURL,
		lockTestMigrations(),
		slog.New(slog.DiscardHandler),
		"100ms",
		2,
		50*time.Millisecond,
	)

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "55P03" {
		t.Fatalf("migrate error = %v, want a lock timeout (SQLSTATE 55P03)", err)
	}
}
