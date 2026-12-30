// Command api runs the HTTP API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"example.com/goapi/internal/config"
	"example.com/goapi/internal/db"
	"example.com/goapi/internal/httpapi"
	"example.com/goapi/internal/telemetry"
)

const (
	serviceName           = "goapi-api"
	telemetryFlushTimeout = 5 * time.Second
)

// Server timeouts. Without them a slow or idle client can hold a connection open forever.
const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 2 * time.Minute
)

func main() {
	if err := run(); err != nil {
		os.Exit(1) // run has already logged the error.
	}
}

// run starts the service and logs any error that stops it, so the error
// also reaches the Aspire dashboard before telemetry shuts down.
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// After the first signal, restore the default behavior so a second Ctrl+C exits immediately.
	context.AfterFunc(ctx, stop)

	// Used only for errors that happen before telemetry is set up.
	startupLogger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	cfg, err := config.Load()
	if err != nil {
		startupLogger.Error("api failed to start", slog.Any("error", err))
		return err
	}

	logger, shutdownTelemetry, err := telemetry.Setup(ctx, serviceName)
	if err != nil {
		startupLogger.Error("api failed to start", slog.Any("error", err))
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

	if err := serveAPI(ctx, cfg, logger); err != nil {
		logger.ErrorContext(ctx, "api stopped", slog.Any("error", err))
		return err
	}

	return nil
}

func serveAPI(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	if cfg.MigrateOnStartup {
		if err := db.Migrate(ctx, cfg.DatabaseURL, logger); err != nil {
			return err
		}
	}

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	apiHandler, err := httpapi.NewAPIHandler(httpapi.NewTodoServer(db.New(pool)), logger)
	if err != nil {
		return err
	}

	mux := http.NewServeMux()
	mux.Handle("/", apiHandler)
	if cfg.APIReference {
		httpapi.RegisterAPIReference(mux, logger)
	}

	servers := []*http.Server{}
	if cfg.HealthPort == 0 {
		// No dedicated health port: serve the probes next to the API.
		httpapi.RegisterHealthChecks(mux, logger, pool)
	} else {
		// Serve probes only on HEALTH_PORT so the public ingress cannot reach them.
		healthMux := http.NewServeMux()
		httpapi.RegisterHealthChecks(healthMux, logger, pool)
		servers = append(servers, newServer(cfg.Host, cfg.HealthPort, httpapi.Recover(healthMux, logger)))
	}

	// Outermost first: tracing, so the rest is part of the request's trace; panic
	// recovery, so a panic becomes a logged 500; then the per-client rate limit.
	limiter := httpapi.NewRateLimiter(cfg.RateLimitPerMinute, cfg.TrustForwardedFor, logger)
	handler := httpapi.Instrument(httpapi.Recover(limiter.Wrap(mux), logger), "api")
	servers = append(servers, newServer(cfg.Host, cfg.Port, handler))

	return serve(ctx, logger, cfg.ShutdownTimeout, servers)
}

// newServer creates a server with timeouts. Request contexts are not tied to the
// shutdown signal, so in-flight requests can finish during a graceful shutdown.
func newServer(host string, port int, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              net.JoinHostPort(host, strconv.Itoa(port)),
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}

// serve runs every server until ctx is cancelled or one of them fails,
// then gives in-flight requests up to shutdownTimeout to finish.
func serve(ctx context.Context, logger *slog.Logger, shutdownTimeout time.Duration, servers []*http.Server) error {
	// Bind every port first, so a port that is in use fails startup straight away.
	listeners := make([]net.Listener, 0, len(servers))
	for _, server := range servers {
		listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", server.Addr)
		if err != nil {
			for _, opened := range listeners {
				_ = opened.Close() // Already failing; the listen error is the one to report.
			}
			return fmt.Errorf("listen on %s: %w", server.Addr, err)
		}
		listeners = append(listeners, listener)
	}

	group, groupCtx := errgroup.WithContext(ctx)

	for i, server := range servers {
		group.Go(func() error {
			logger.InfoContext(ctx, "listening", slog.String("address", listeners[i].Addr().String()))
			if err := server.Serve(listeners[i]); err != nil && !errors.Is(err, http.ErrServerClosed) {
				return fmt.Errorf("serve %s: %w", server.Addr, err)
			}
			return nil
		})
	}

	group.Go(func() error {
		<-groupCtx.Done()

		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()

		var errs []error
		for _, server := range servers {
			if err := server.Shutdown(shutdownCtx); err != nil {
				// Requests still running after the timeout are cut off, so that
				// their database connections are released and the pool can close.
				errs = append(errs, fmt.Errorf("shut down %s: %w", server.Addr, err), server.Close())
			}
		}
		return errors.Join(errs...)
	})

	if err := group.Wait(); err != nil {
		return fmt.Errorf("run servers: %w", err)
	}

	return nil
}
