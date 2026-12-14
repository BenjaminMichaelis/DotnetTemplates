package telemetry_test

import (
	"context"
	"testing"
	"time"

	"example.com/goapi/internal/telemetry"
)

func TestSetupWithoutEndpointTurnsExportOff(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")

	logger, shutdown, err := telemetry.Setup(t.Context(), "goapi-test")
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if logger == nil {
		t.Fatal("Setup returned a nil logger")
	}
	if err := shutdown(t.Context()); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestSetupWithEndpointStartsAndStops(t *testing.T) {
	// Nothing listens here. The exporters connect lazily, so Setup still succeeds;
	// only the final flush in shutdown can fail, and it must stop at the deadline.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")

	logger, shutdown, err := telemetry.Setup(t.Context(), "goapi-test")
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	logger.InfoContext(t.Context(), "telemetry test")

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	started := time.Now()
	if err := shutdown(ctx); err != nil {
		t.Logf("shutdown without a collector: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("shutdown took %v, want it to stop at the context deadline", elapsed)
	}
}
