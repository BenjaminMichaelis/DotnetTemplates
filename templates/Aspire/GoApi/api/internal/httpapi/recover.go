package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
)

// Recover turns a panic in a handler into a logged 500 problem response.
//
// Without it, net/http still recovers the panic, but it logs the stack trace to
// the standard log package (so it never reaches slog or the Aspire dashboard) and
// drops the connection without a response. See the net/http Handler docs.
//
// A panic with [http.ErrAbortHandler] is a deliberate abort, so it is passed on. If
// the handler already started its response, the status can't change any more, so
// Recover logs the panic and aborts the connection instead of sending a 500.
func Recover(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tracked := &trackingWriter{ResponseWriter: w}
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			if err, ok := recovered.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(recovered)
			}

			logger.ErrorContext(r.Context(), "request panicked",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Any("panic", recovered),
				slog.String("stack", string(debug.Stack())))

			if tracked.started {
				panic(http.ErrAbortHandler)
			}
			writeProblem(w, r, logger, http.StatusInternalServerError, "")
		}()

		next.ServeHTTP(tracked, r)
	})
}

// trackingWriter records whether the response has started, so Recover knows
// whether it can still send a 500.
type trackingWriter struct {
	http.ResponseWriter

	started bool
}

func (w *trackingWriter) WriteHeader(status int) {
	w.started = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *trackingWriter) Write(b []byte) (int, error) {
	w.started = true

	return w.ResponseWriter.Write(b) //nolint:wrapcheck // A plain pass-through, like the wrapped writer.
}

// Flush keeps [http.Flusher] working for code that checks for it directly, such
// as a server-sent events handler: an embedded interface hides the wrapped
// writer's other methods. Flushing sends the headers, so the response has started.
func (w *trackingWriter) Flush() {
	w.started = true
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap lets [http.ResponseController] reach the underlying writer, for example
// to set deadlines or hijack the connection.
func (w *trackingWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
