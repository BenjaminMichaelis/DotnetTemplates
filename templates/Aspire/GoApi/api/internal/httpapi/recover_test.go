package httpapi_test

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/goapi/internal/httpapi"
)

func TestPanicBecomesLoggedProblem(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	handler := httpapi.Recover(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("secret internal state")
	}), logger)

	rec := send(t, handler, http.MethodGet, "/api/todos", "")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	problem := decodeProblem(t, rec)
	if problem.Detail != nil {
		t.Fatalf("problem detail = %q, want none so the panic value is not leaked", *problem.Detail)
	}
	for _, want := range []string{"request panicked", "secret internal state", "recover_test.go"} {
		if !strings.Contains(logs.String(), want) {
			t.Fatalf("log = %q, want it to contain %q", logs.String(), want)
		}
	}
}

func TestPanicAfterResponseStartsAbortsIt(t *testing.T) {
	t.Parallel()
	handler := httpapi.Recover(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		panic("too late for a 500")
	}), slog.New(slog.DiscardHandler))

	if got := recoverServe(t, handler); !errors.Is(got, http.ErrAbortHandler) {
		t.Fatalf("panic = %v, want http.ErrAbortHandler so the client sees a cut-off response", got)
	}
}

func TestAbortHandlerPanicIsPassedOn(t *testing.T) {
	t.Parallel()
	handler := httpapi.Recover(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}), slog.New(slog.DiscardHandler))

	if got := recoverServe(t, handler); !errors.Is(got, http.ErrAbortHandler) {
		t.Fatalf("panic = %v, want http.ErrAbortHandler", got)
	}
}

// recoverServe serves one request and returns the error the handler panicked with.
func recoverServe(t *testing.T, handler http.Handler) (err error) {
	t.Helper()
	defer func() {
		if recovered, ok := recover().(error); ok {
			err = recovered
		}
	}()
	handler.ServeHTTP(httptest.NewRecorder(),
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/todos", nil))

	return nil
}

func TestRecoverKeepsFlusher(t *testing.T) {
	t.Parallel()
	handler := httpapi.Recover(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("the writer Recover passes on is not an http.Flusher")
		}
		_, _ = w.Write([]byte("data: hello\n\n"))
		flusher.Flush()
	}), slog.New(slog.DiscardHandler))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/events", nil))
	if !rec.Flushed {
		t.Fatal("the response was not flushed")
	}
}
