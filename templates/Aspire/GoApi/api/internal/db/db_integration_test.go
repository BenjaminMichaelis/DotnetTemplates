package db_test

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"example.com/goapi/internal/db"
)

// startDatabase runs PostgreSQL in a container, applies the migrations and
// returns a connection pool. It needs Docker; `go test -short` skips it.
func startDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test: needs Docker")
	}
	ctx := t.Context()

	container, err := postgres.Run(ctx, "postgres:18-alpine",
		postgres.WithDatabase("goapi"),
		postgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}

	databaseURL, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}

	pool, err := db.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	logger := slog.New(slog.DiscardHandler)
	if err := db.Migrate(ctx, pool, logger); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// Running the migrations again must be a no-op.
	if err := db.Migrate(ctx, pool, logger); err != nil {
		t.Fatalf("migrate again: %v", err)
	}

	return pool
}

func TestTodoQueries(t *testing.T) {
	t.Parallel()
	pool := startDatabase(t)
	ctx := t.Context()
	queries := db.New(pool)

	created, err := queries.CreateTodo(ctx, "Ship it")
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	updated, err := queries.UpdateTodo(ctx, db.UpdateTodoParams{ID: created.ID, Title: "Shipped", Completed: true})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if !updated.Completed || updated.Title != "Shipped" {
		t.Fatalf("updated todo = %+v, want a completed todo titled Shipped", updated)
	}

	deleted, err := queries.DeleteTodo(ctx, created.ID)
	if err != nil || deleted != 1 {
		t.Fatalf("delete = (%d, %v), want (1, nil)", deleted, err)
	}

	_, err = queries.GetTodo(ctx, created.ID)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("get deleted todo error = %v, want pgx.ErrNoRows", err)
	}
}

func TestTitleConstraint(t *testing.T) {
	t.Parallel()
	pool := startDatabase(t)

	// The CHECK constraint in the migration rejects empty titles.
	if _, err := db.New(pool).CreateTodo(t.Context(), ""); err == nil {
		t.Fatal("creating a todo with an empty title succeeded, want a constraint error")
	}
}
