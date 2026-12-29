package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/trace"

	"example.com/goapi/internal/db"
	"example.com/goapi/internal/httpapi"
)

// fakeQueries is an in-memory db.Querier, so handler tests need no database.
type fakeQueries struct {
	todos  map[int64]db.Todo
	nextID int64
	err    error
}

var _ db.Querier = (*fakeQueries)(nil)

func newFakeQueries() *fakeQueries {
	return &fakeQueries{todos: map[int64]db.Todo{}, nextID: 1}
}

func (f *fakeQueries) ListTodos(context.Context) ([]db.Todo, error) {
	if f.err != nil {
		return nil, f.err
	}
	todos := make([]db.Todo, 0, len(f.todos))
	for id := int64(1); id < f.nextID; id++ {
		if todo, ok := f.todos[id]; ok {
			todos = append(todos, todo)
		}
	}
	return todos, nil
}

func (f *fakeQueries) GetTodo(_ context.Context, id int64) (db.Todo, error) {
	if f.err != nil {
		return db.Todo{}, f.err
	}
	todo, ok := f.todos[id]
	if !ok {
		return db.Todo{}, pgx.ErrNoRows
	}
	return todo, nil
}

func (f *fakeQueries) CreateTodo(_ context.Context, title string) (db.Todo, error) {
	if f.err != nil {
		return db.Todo{}, f.err
	}
	now := time.Now().UTC()
	todo := db.Todo{ID: f.nextID, Title: title, CreatedAt: now, UpdatedAt: now}
	f.todos[todo.ID] = todo
	f.nextID++
	return todo, nil
}

func (f *fakeQueries) UpdateTodo(_ context.Context, arg db.UpdateTodoParams) (db.Todo, error) {
	if f.err != nil {
		return db.Todo{}, f.err
	}
	todo, ok := f.todos[arg.ID]
	if !ok {
		return db.Todo{}, pgx.ErrNoRows
	}
	todo.Title = arg.Title
	todo.Completed = arg.Completed
	f.todos[arg.ID] = todo
	return todo, nil
}

func (f *fakeQueries) DeleteTodo(_ context.Context, id int64) (int64, error) {
	if f.err != nil {
		return 0, f.err
	}
	if _, ok := f.todos[id]; !ok {
		return 0, nil
	}
	delete(f.todos, id)
	return 1, nil
}

func newTestHandler(t *testing.T, queries db.Querier) http.Handler {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	handler, err := httpapi.NewAPIHandler(httpapi.NewTodoServer(queries), logger)
	if err != nil {
		t.Fatalf("NewAPIHandler: %v", err)
	}
	return handler
}

func send(t *testing.T, handler http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequestWithContext(t.Context(), method, target, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func decodeProblem(t *testing.T, rec *httptest.ResponseRecorder) httpapi.Problem {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", got)
	}
	var problem httpapi.Problem
	if err := json.NewDecoder(rec.Body).Decode(&problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	return problem
}

func TestCreateThenGetTodo(t *testing.T) {
	t.Parallel()
	handler := newTestHandler(t, newFakeQueries())

	created := send(t, handler, http.MethodPost, "/api/todos", `{"title":"Write tests"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("POST status = %d, want %d; body %s", created.Code, http.StatusCreated, created.Body)
	}

	var todo httpapi.Todo
	if err := json.NewDecoder(created.Body).Decode(&todo); err != nil {
		t.Fatalf("decode todo: %v", err)
	}
	if todo.Title != "Write tests" || todo.Completed {
		t.Fatalf("created todo = %+v, want an open todo titled %q", todo, "Write tests")
	}

	got := send(t, handler, http.MethodGet, "/api/todos/1", "")
	if got.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", got.Code, http.StatusOK)
	}

	var fetched httpapi.Todo
	if err := json.NewDecoder(got.Body).Decode(&fetched); err != nil {
		t.Fatalf("decode fetched todo: %v", err)
	}
	if fetched != todo {
		t.Fatalf("fetched todo = %+v, want %+v", fetched, todo)
	}
}

func TestRequestErrorsAreProblemDetails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		method     string
		target     string
		body       string
		wantStatus int
	}{
		{"missing todo", http.MethodGet, "/api/todos/42", "", http.StatusNotFound},
		{"delete missing todo", http.MethodDelete, "/api/todos/42", "", http.StatusNotFound},
		{"update missing todo", http.MethodPut, "/api/todos/42", `{"title":"x","completed":true}`, http.StatusNotFound},
		{"id is not a number", http.MethodGet, "/api/todos/abc", "", http.StatusBadRequest},
		{"empty title", http.MethodPost, "/api/todos", `{"title":""}`, http.StatusBadRequest},
		{
			"title too long",
			http.MethodPost,
			"/api/todos",
			`{"title":"` + strings.Repeat("a", 201) + `"}`,
			http.StatusBadRequest,
		},
		{"missing title", http.MethodPost, "/api/todos", `{}`, http.StatusBadRequest},
		{"whitespace title", http.MethodPost, "/api/todos", `{"title":"   "}`, http.StatusBadRequest},
		{"unknown field", http.MethodPost, "/api/todos", `{"title":"x","owner":"me"}`, http.StatusBadRequest},
		{"malformed JSON", http.MethodPost, "/api/todos", `{"title":`, http.StatusBadRequest},
		{
			"body too large",
			http.MethodPost,
			"/api/todos",
			`{"title":"` + strings.Repeat("a", httpapi.MaxRequestBodyBytes) + `"}`,
			http.StatusRequestEntityTooLarge,
		},
		{"unknown route", http.MethodGet, "/api/nothing", "", http.StatusNotFound},
		{"wrong method", http.MethodPatch, "/api/todos", "", http.StatusMethodNotAllowed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			handler := newTestHandler(t, newFakeQueries())

			rec := send(t, handler, tt.method, tt.target, tt.body)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tt.wantStatus, rec.Body)
			}
			if problem := decodeProblem(t, rec); problem.Status != tt.wantStatus {
				t.Fatalf("problem status = %d, want %d", problem.Status, tt.wantStatus)
			}
		})
	}
}

func TestMethodNotAllowedListsAllowedMethods(t *testing.T) {
	t.Parallel()
	handler := newTestHandler(t, newFakeQueries())

	rec := send(t, handler, http.MethodPatch, "/api/todos", "")

	if got, want := rec.Header().Get("Allow"), "GET, HEAD, POST"; got != want {
		t.Fatalf("Allow = %q, want %q", got, want)
	}
}

func TestHeadIsAnsweredLikeGet(t *testing.T) {
	t.Parallel()
	handler := newTestHandler(t, newFakeQueries())

	rec := send(t, handler, http.MethodHead, "/api/todos", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, http.StatusOK, rec.Body)
	}
}

func TestValidationErrorsDoNotEchoInput(t *testing.T) {
	t.Parallel()
	secret := strings.Repeat("s3cret", 40) // Longer than the 200 character limit.

	tests := []struct {
		name       string
		body       string
		wantDetail string
	}{
		{"value too long", `{"title":"` + secret + `"}`, "/title: maximum string length is 200"},
		{"unknown property", `{"title":"x","` + secret + `":1}`, "/: unknown properties are not allowed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			handler := newTestHandler(t, newFakeQueries())

			rec := send(t, handler, http.MethodPost, "/api/todos", tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
			problem := decodeProblem(t, rec)
			if problem.Detail == nil || *problem.Detail != tt.wantDetail {
				t.Fatalf("problem detail = %v, want %q", problem.Detail, tt.wantDetail)
			}
		})
	}
}

func TestUnexpectedErrorsHideDetails(t *testing.T) {
	t.Parallel()
	queries := newFakeQueries()
	queries.err = errors.New("connection refused: secret-host:5432")
	handler := newTestHandler(t, queries)

	rec := send(t, handler, http.MethodGet, "/api/todos", "")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	problem := decodeProblem(t, rec)
	if problem.Detail != nil {
		t.Fatalf("problem detail = %q, want none so internal errors are not leaked", *problem.Detail)
	}
}

type pingerFunc func(context.Context) error

func (f pingerFunc) Ping(ctx context.Context) error { return f(ctx) }

func TestHealthChecks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		path       string
		pingErr    error
		wantStatus int
	}{
		{"alive ignores dependencies", "/alive", errors.New("database down"), http.StatusOK},
		{"health passes when dependencies are up", "/health", nil, http.StatusOK},
		{
			"health fails when a dependency is down",
			"/health",
			errors.New("database down"),
			http.StatusServiceUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mux := http.NewServeMux()
			httpapi.RegisterHealthChecks(
				mux,
				slog.New(slog.DiscardHandler),
				pingerFunc(func(context.Context) error { return tt.pingErr }),
			)

			rec := send(t, mux, http.MethodGet, tt.path, "")

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestProblemsCarryTheTraceparent(t *testing.T) {
	t.Parallel()
	handler := newTestHandler(t, newFakeQueries())
	spanContext := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: trace.TraceID{
			0x4b, 0xf9, 0x2f, 0x35, 0x77, 0xb3, 0x4d, 0xa6, 0xa3, 0xce, 0x92, 0x9d, 0x0e, 0x0e, 0x47, 0x36,
		},
		SpanID:     trace.SpanID{0x00, 0xf0, 0x67, 0xaa, 0x0b, 0xa9, 0x02, 0xb7},
		TraceFlags: trace.FlagsSampled,
	})
	ctx := trace.ContextWithSpanContext(t.Context(), spanContext)
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/todos/42", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	problem := decodeProblem(t, rec)
	const want = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	if problem.TraceID == nil || *problem.TraceID != want {
		t.Fatalf("problem traceId = %v, want %q", problem.TraceID, want)
	}
}

func TestProblemsHaveNoTraceIdWithoutATrace(t *testing.T) {
	t.Parallel()
	handler := newTestHandler(t, newFakeQueries())

	problem := decodeProblem(t, send(t, handler, http.MethodGet, "/api/todos/42", ""))

	if problem.TraceID != nil {
		t.Fatalf("problem traceId = %q, want none", *problem.TraceID)
	}
}
