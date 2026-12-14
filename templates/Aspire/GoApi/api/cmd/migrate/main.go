// Command migrate applies the database migrations and exits.
// Under `aspire run` it runs before the API starts, like the EF Core migrations
// resource in the .NET templates. When deployed, the API applies them at startup
// instead (see MIGRATE_ON_STARTUP in internal/config).
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/goapi/internal/config"
	"example.com/goapi/internal/db"
	"example.com/goapi/internal/telemetry"
)

const (
	serviceName           = "goapi-migrate"
	telemetryFlushTimeout = 5 * time.Second
)

func main() {
	if err := run(); err != nil {
		os.Exit(1) // run has already logged the error.
	}
}

// run applies the migrations and logs any error, so the error also reaches
// the Aspire dashboard before telemetry shuts down.
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// After the first signal, restore the default behavior so a second Ctrl+C exits immediately.
	context.AfterFunc(ctx, stop)

	// Used only for errors that happen before telemetry is set up.
	startupLogger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	cfg, err := config.Load()
	if err != nil {
		startupLogger.Error("migration failed", slog.Any("error", err))
		return err
	}

	logger, shutdownTelemetry, err := telemetry.Setup(ctx, serviceName)
	if err != nil {
		startupLogger.Error("migration failed", slog.Any("error", err))
		return fmt.Errorf("set up telemetry: %w", err)
	}
	defer func() {
		// Bound the final flush, so an unreachable collector can't delay the exit.
		flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), telemetryFlushTimeout)
		defer cancel()
		if shutdownErr := shutdownTelemetry(flushCtx); shutdownErr != nil {
			logger.WarnContext(ctx, "telemetry shutdown failed", slog.Any("error", shutdownErr))
		}
	}()

	if err := migrate(ctx, cfg, logger); err != nil {
		logger.ErrorContext(ctx, "migration failed", slog.Any("error", err))
		return err
	}

	return nil
}

func migrate(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	return db.Migrate(ctx, pool, logger)
}
