// Package telemetry sets up OpenTelemetry traces, metrics and logs.
//
// It is the Go counterpart of the .NET ServiceDefaults project: Aspire injects
// OTEL_EXPORTER_OTLP_ENDPOINT, OTEL_SERVICE_NAME and OTEL_RESOURCE_ATTRIBUTES,
// and the OpenTelemetry SDK reads them. When no endpoint is set (tests, plain
// `go run`), telemetry export is turned off and logs go to stderr only.
//
// The returned logger is passed to components explicitly instead of using
// slog's global default; the sloglint rule in .golangci.yml enforces this.
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

const metricInterval = 5 * time.Second

// ShutdownFunc flushes and stops the telemetry providers.
type ShutdownFunc func(context.Context) error

// Setup configures the global OpenTelemetry providers and returns the logger
// the service should pass to its components.
func Setup(ctx context.Context, serviceName string) (*slog.Logger, ShutdownFunc, error) {
	stderr := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})

	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{}))

	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" {
		return slog.New(stderr), func(context.Context) error { return nil }, nil
	}

	// serviceName is only a default: OTEL_SERVICE_NAME and OTEL_RESOURCE_ATTRIBUTES,
	// which Aspire sets, come later and take precedence.
	res, err := resource.New(ctx,
		resource.WithAttributes(semconv.ServiceName(serviceName)),
		resource.WithTelemetrySDK(),
		resource.WithHost(),
		resource.WithFromEnv())
	if err != nil {
		return nil, nil, fmt.Errorf("build telemetry resource: %w", err)
	}

	traceExporter, err := otlptracegrpc.New(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("create trace exporter: %w", err)
	}

	tracerProvider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExporter),
		sdktrace.WithResource(res))
	otel.SetTracerProvider(tracerProvider)

	metricExporter, err := otlpmetricgrpc.New(ctx)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("create metric exporter: %w", err), tracerProvider.Shutdown(ctx))
	}

	meterProvider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter, sdkmetric.WithInterval(metricInterval))),
		sdkmetric.WithResource(res))
	otel.SetMeterProvider(meterProvider)

	// Go runtime metrics (memory, goroutines, GC), like the .NET runtime metrics in ServiceDefaults.
	if runtimeErr := runtime.Start(runtime.WithMeterProvider(meterProvider)); runtimeErr != nil {
		return nil, nil, errors.Join(
			fmt.Errorf("start runtime metrics: %w", runtimeErr),
			tracerProvider.Shutdown(ctx),
			meterProvider.Shutdown(ctx))
	}

	logExporter, err := otlploggrpc.New(ctx)
	if err != nil {
		return nil, nil, errors.Join(
			fmt.Errorf("create log exporter: %w", err),
			tracerProvider.Shutdown(ctx),
			meterProvider.Shutdown(ctx))
	}

	loggerProvider := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(logExporter)),
		sdklog.WithResource(res))
	otel.SetLoggerProvider(loggerProvider)

	// Write every log record to stderr (the Aspire console view) and to OTLP
	// (the Aspire structured logs view).
	otelHandler := otelslog.NewHandler(serviceName, otelslog.WithLoggerProvider(loggerProvider))
	logger := slog.New(slog.NewMultiHandler(stderr, otelHandler))

	return logger, func(ctx context.Context) error {
		return errors.Join(
			tracerProvider.Shutdown(ctx),
			meterProvider.Shutdown(ctx),
			loggerProvider.Shutdown(ctx))
	}, nil
}
