package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

const (
	alivePath          = "/alive"
	healthPath         = "/health"
	healthCheckTimeout = 5 * time.Second

	// MaxRequestBodyBytes is the largest request body the API reads (1 MiB).
	// Larger bodies get a 413 response instead of being read into memory.
	MaxRequestBodyBytes = 1 << 20
)

// Pinger reports whether a dependency, such as the database, is reachable.
type Pinger interface {
	Ping(ctx context.Context) error
}

// NewAPIHandler builds the HTTP handler for the API routes in openapi.yaml.
// Requests are validated against the spec before they reach TodoServer, and
// every error, including unknown routes, is returned as RFC 9457 problem details.
func NewAPIHandler(server StrictServerInterface, logger *slog.Logger) (http.Handler, error) {
	spec, err := GetSwagger()
	if err != nil {
		return nil, fmt.Errorf("load embedded OpenAPI spec: %w", err)
	}
	// Match requests on path only, so validation works behind any host name.
	spec.Servers = nil

	specJSON, err := spec.MarshalJSON()
	if err != nil {
		return nil, fmt.Errorf("serialize OpenAPI spec: %w", err)
	}

	badRequest := func(w http.ResponseWriter, r *http.Request, err error) {
		status, detail := requestProblem(err)
		writeProblem(w, r, logger, status, detail)
	}

	strict := NewStrictHandlerWithOptions(server, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc: badRequest,
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			// Log the cause, but never send internal error details to the caller.
			logger.ErrorContext(r.Context(), "request failed",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Any("error", err))
			writeProblem(w, r, logger, http.StatusInternalServerError, "")
		},
	})

	validator := nethttpmiddleware.OapiRequestValidatorWithOptions(spec, &nethttpmiddleware.Options{
		Options: openapi3filter.Options{
			// Keep the schema and the caller's value out of validation messages.
			SchemaValidationOptions: []openapi3.SchemaValidationOption{openapi3.DisableSchemaErrorDetails()},
		},
		ErrorHandlerWithOpts: func(_ context.Context, err error, w http.ResponseWriter, r *http.Request, opts nethttpmiddleware.ErrorHandlerOpts) {
			status, detail := requestProblem(err)
			if status == http.StatusBadRequest {
				status = opts.StatusCode
			}
			writeProblem(w, r, logger, status, detail)
		},
	})

	mux := http.NewServeMux()
	HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseRouter:       mux,
		ErrorHandlerFunc: badRequest,
		// The last middleware runs first.
		Middlewares: []MiddlewareFunc{validator, headAsGet},
	})

	mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, writeErr := w.Write(specJSON); writeErr != nil {
			logger.WarnContext(r.Context(), "writing OpenAPI spec failed", slog.Any("error", writeErr))
		}
	})

	return http.MaxBytesHandler(withProblemFallback(mux, logger), MaxRequestBodyBytes), nil
}

// headAsGet handles HEAD requests as GET. ServeMux routes HEAD to GET handlers,
// but the OpenAPI spec only lists GET, so the validator would reject HEAD.
// net/http leaves the body out of HEAD responses.
func headAsGet(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			r = r.Clone(r.Context())
			r.Method = http.MethodGet
		}
		next.ServeHTTP(w, r)
	})
}

// withProblemFallback answers requests that match no route with a 404 or 405
// problem details response, instead of ServeMux's plain-text defaults.
func withProblemFallback(mux *http.ServeMux, logger *slog.Logger) http.Handler {
	// Checked when a path exists but the request method does not, to build the Allow header.
	routeMethods := []string{
		http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}

		var allowed []string
		for _, method := range routeMethods {
			probe := r.Clone(r.Context())
			probe.Method = method
			if _, pattern := mux.Handler(probe); pattern != "" {
				allowed = append(allowed, method)
			}
		}

		if len(allowed) == 0 {
			writeProblem(w, r, logger, http.StatusNotFound, "")
			return
		}

		w.Header().Set("Allow", strings.Join(allowed, ", "))
		writeProblem(w, r, logger, http.StatusMethodNotAllowed, "")
	})
}

// RegisterHealthChecks adds the liveness and readiness endpoints, matching the
// .NET ServiceDefaults convention:
//   - /alive answers 200 while the process is running (liveness).
//   - /health also checks every dependency (readiness).
func RegisterHealthChecks(mux *http.ServeMux, logger *slog.Logger, dependencies ...Pinger) {
	mux.HandleFunc("GET "+alivePath, func(w http.ResponseWriter, r *http.Request) {
		writeHealth(w, r, logger, http.StatusOK, "Healthy")
	})

	mux.HandleFunc("GET "+healthPath, func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthCheckTimeout)
		defer cancel()

		for _, dependency := range dependencies {
			if err := dependency.Ping(ctx); err != nil {
				logger.WarnContext(ctx, "health check failed", slog.Any("error", err))
				writeHealth(w, r, logger, http.StatusServiceUnavailable, "Unhealthy")
				return
			}
		}

		writeHealth(w, r, logger, http.StatusOK, "Healthy")
	})
}

// Instrument wraps a handler with OpenTelemetry tracing and metrics.
// Health probes are left out so they do not flood the traces.
func Instrument(handler http.Handler, operation string) http.Handler {
	return otelhttp.NewHandler(handler, operation,
		otelhttp.WithFilter(func(r *http.Request) bool {
			return r.URL.Path != alivePath && r.URL.Path != healthPath
		}))
}

func writeHealth(w http.ResponseWriter, r *http.Request, logger *slog.Logger, status int, body string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	if _, err := w.Write([]byte(body)); err != nil {
		logger.WarnContext(r.Context(), "writing health response failed", slog.Any("error", err))
	}
}
