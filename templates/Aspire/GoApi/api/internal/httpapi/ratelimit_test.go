package httpapi_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.com/goapi/internal/httpapi"
)

// limited returns a handler that answers 204 behind a limiter of perMinute, and a clock to move.
func limited(perMinute int, trustForwardedFor bool) (http.Handler, *time.Time) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	limiter := httpapi.NewRateLimiter(perMinute, trustForwardedFor, slog.New(slog.DiscardHandler))
	httpapi.SetClock(limiter, func() time.Time { return now })

	return limiter.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})), &now
}

func request(t *testing.T, handler http.Handler, path, remoteAddr, forwardedFor string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	req.RemoteAddr = remoteAddr
	if forwardedFor != "" {
		req.Header.Set("X-Forwarded-For", forwardedFor)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	return rec
}

func TestRateLimitRejectsWithRetryAfter(t *testing.T) {
	t.Parallel()
	handler, _ := limited(2, false)

	for range 2 {
		if rec := request(t, handler, "/api/todos", "192.0.2.1:1000", ""); rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d within the limit, want %d", rec.Code, http.StatusNoContent)
		}
	}
	rec := request(t, handler, "/api/todos", "192.0.2.1:1000", "")

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}
	// 2 per minute refills one request every 30 seconds.
	if got := rec.Header().Get("Retry-After"); got != "30" {
		t.Fatalf("Retry-After = %q, want 30", got)
	}
	decodeProblem(t, rec)
}

func TestRateLimitRefillsOverTime(t *testing.T) {
	t.Parallel()
	handler, now := limited(1, false)

	request(t, handler, "/api/todos", "192.0.2.1:1000", "")
	if rec := request(t, handler, "/api/todos", "192.0.2.1:1000", ""); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}
	*now = now.Add(time.Minute)

	if rec := request(t, handler, "/api/todos", "192.0.2.1:1000", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d after a minute, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestRateLimitCountsClientsSeparately(t *testing.T) {
	t.Parallel()
	handler, _ := limited(1, false)

	request(t, handler, "/api/todos", "192.0.2.1:1000", "")

	if rec := request(t, handler, "/api/todos", "192.0.2.2:1000", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d for another client, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestRateLimitGroupsIPv6By64(t *testing.T) {
	t.Parallel()
	handler, _ := limited(1, false)

	request(t, handler, "/api/todos", "[2001:db8:1:1::1]:1000", "")

	if rec := request(t, handler, "/api/todos", "[2001:db8:1:1::2]:1000", ""); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d for the same /64, want %d", rec.Code, http.StatusTooManyRequests)
	}
	if rec := request(t, handler, "/api/todos", "[2001:db8:1:2::1]:1000", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d for another /64, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestRateLimitSkipsAlive(t *testing.T) {
	t.Parallel()
	handler, _ := limited(1, false)

	request(t, handler, "/api/todos", "192.0.2.1:1000", "")
	for range 3 {
		if rec := request(t, handler, "/alive", "192.0.2.1:1000", ""); rec.Code != http.StatusNoContent {
			t.Fatalf("/alive status = %d, want %d", rec.Code, http.StatusNoContent)
		}
	}
}

func TestRateLimitCountsPublicHealth(t *testing.T) {
	t.Parallel()
	handler, _ := limited(1, false)

	request(t, handler, "/api/todos", "192.0.2.1:1000", "")
	if rec := request(t, handler, "/health", "192.0.2.1:1000", ""); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("/health status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}
}

func TestRateLimitOffWhenZero(t *testing.T) {
	t.Parallel()
	handler, _ := limited(0, false)

	for range 5 {
		if rec := request(t, handler, "/api/todos", "192.0.2.1:1000", ""); rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
		}
	}
}

func TestRateLimitForwardedFor(t *testing.T) {
	t.Parallel()

	t.Run("trusted proxy: the rightmost entry is the client", func(t *testing.T) {
		t.Parallel()
		handler, _ := limited(1, true)

		// Both requests come through the same proxy, but from different clients.
		// The first entries are whatever the client sent, so they don't count.
		request(t, handler, "/api/todos", "10.0.0.1:1000", "203.0.113.9, 198.51.100.1")

		if rec := request(t, handler, "/api/todos", "10.0.0.1:1000", "203.0.113.9, 198.51.100.2"); rec.Code !=
			http.StatusNoContent {
			t.Fatalf("status = %d for another client, want %d", rec.Code, http.StatusNoContent)
		}
		if rec := request(t, handler, "/api/todos", "10.0.0.1:1000", "1.1.1.1, 198.51.100.1"); rec.Code !=
			http.StatusTooManyRequests {
			t.Fatalf("status = %d for a client faking earlier entries, want %d", rec.Code, http.StatusTooManyRequests)
		}
	})

	t.Run("no trusted proxy: the header is ignored", func(t *testing.T) {
		t.Parallel()
		handler, _ := limited(1, false)

		request(t, handler, "/api/todos", "192.0.2.1:1000", "198.51.100.1")

		if rec := request(t, handler, "/api/todos", "192.0.2.1:1000", "198.51.100.2"); rec.Code !=
			http.StatusTooManyRequests {
			t.Fatalf("status = %d for a client changing the header, want %d", rec.Code, http.StatusTooManyRequests)
		}
	})
}
