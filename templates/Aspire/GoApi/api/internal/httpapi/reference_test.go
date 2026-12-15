package httpapi_test

import (
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"example.com/goapi/internal/httpapi"
)

func TestAPIReferenceServesScalarPage(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.Handle("/", newTestHandler(t, newFakeQueries()))
	httpapi.RegisterAPIReference(mux, slog.New(slog.DiscardHandler))

	rec := send(t, mux, http.MethodGet, httpapi.APIReferencePath, "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want text/html; charset=utf-8", got)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"cdn.jsdelivr.net/npm/@scalar/api-reference@",
		`integrity="sha384-`,
		"url: '/openapi.json'",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page does not contain %q", want)
		}
	}
}

func TestAPIReferenceIsOffUnlessRegistered(t *testing.T) {
	t.Parallel()

	rec := send(t, newTestHandler(t, newFakeQueries()), http.MethodGet, httpapi.APIReferencePath, "")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}
