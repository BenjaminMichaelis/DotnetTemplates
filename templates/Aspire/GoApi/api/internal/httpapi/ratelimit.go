package httpapi

import (
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// rateLimitWindow is the period RATE_LIMIT_PER_MINUTE is measured over. A client's
// bucket refills completely in this time, so an entry idle this long can be dropped.
const rateLimitWindow = time.Minute

// RateLimiter limits how many requests each client can make, using a token bucket
// per client IP address (per /64 network for IPv6, where one client usually holds
// a whole range). A client can send perMinute requests at once, then perMinute per
// minute, evenly spread. Requests over the limit get a 429 problem response with a
// Retry-After header. Health probes are never limited.
//
// The counts live in memory, so each replica limits on its own. The AppHost runs
// one replica; with more, put the limit in a gateway in front of the API instead.
type RateLimiter struct {
	logger            *slog.Logger
	perMinute         int
	trustForwardedFor bool
	now               func() time.Time

	mu        sync.Mutex
	clients   map[netip.Prefix]*rateClient
	nextPrune time.Time
}

type rateClient struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// NewRateLimiter creates a limiter that allows perMinute requests per minute from
// each client. A perMinute of 0 or less turns limiting off.
//
// With trustForwardedFor, the client address is the rightmost X-Forwarded-For
// entry, which is the one the proxy in front of the API added. Only set it behind
// such a proxy (Azure Container Apps' ingress is one): otherwise any client could
// pick its own address. Earlier entries are never used, since clients can send them.
func NewRateLimiter(perMinute int, trustForwardedFor bool, logger *slog.Logger) *RateLimiter {
	return &RateLimiter{
		logger:            logger,
		perMinute:         perMinute,
		trustForwardedFor: trustForwardedFor,
		now:               time.Now,
		clients:           map[netip.Prefix]*rateClient{},
	}
}

// Wrap applies the limit to every request next handles, except /alive. /health
// counts toward the limit, because it runs a database query: with no
// HEALTH_PORT it is public, and exempting it would let anyone query the
// database without limit. Probes on HEALTH_PORT never pass through here.
func (l *RateLimiter) Wrap(next http.Handler) http.Handler {
	if l.perMinute <= 0 {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == alivePath {
			next.ServeHTTP(w, r)
			return
		}

		client, ok := l.clientKey(r)
		if !ok {
			// Without an address there is nothing to count against.
			next.ServeHTTP(w, r)
			return
		}

		if wait := l.reserve(client); wait > 0 {
			seconds := int(math.Ceil(wait.Seconds()))
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			writeProblem(w, r, l.logger, http.StatusTooManyRequests,
				fmt.Sprintf("Too many requests. Try again in %d seconds.", seconds))
			return
		}

		next.ServeHTTP(w, r)
	})
}

// reserve takes a token from the client's bucket and returns zero, or returns how
// long the client must wait for one without taking it.
func (l *RateLimiter) reserve(client netip.Prefix) time.Duration {
	now := l.now()

	l.mu.Lock()
	defer l.mu.Unlock()

	l.prune(now)

	entry, ok := l.clients[client]
	if !ok {
		perSecond := rate.Limit(float64(l.perMinute) / rateLimitWindow.Seconds())
		entry = &rateClient{limiter: rate.NewLimiter(perSecond, l.perMinute)}
		l.clients[client] = entry
	}
	entry.lastSeen = now

	reservation := entry.limiter.ReserveN(now, 1)
	wait := reservation.DelayFrom(now)
	if wait > 0 {
		reservation.CancelAt(now)
	}

	return wait
}

// prune drops clients idle for a whole window, whose buckets are full again, so
// the map doesn't grow with every address ever seen. It runs at most once a window.
// The caller holds l.mu.
func (l *RateLimiter) prune(now time.Time) {
	if now.Before(l.nextPrune) {
		return
	}
	for client, entry := range l.clients {
		if now.Sub(entry.lastSeen) >= rateLimitWindow {
			delete(l.clients, client)
		}
	}
	l.nextPrune = now.Add(rateLimitWindow)
}

// clientKey returns the network a request is counted against: the client's
// address for IPv4, and its /64 network for IPv6.
func (l *RateLimiter) clientKey(r *http.Request) (netip.Prefix, bool) {
	addr, ok := l.clientAddr(r)
	if !ok {
		return netip.Prefix{}, false
	}
	addr = addr.Unmap()

	bits := 32
	if addr.Is6() {
		bits = 64
	}
	prefix, err := addr.Prefix(bits)

	return prefix, err == nil
}

func (l *RateLimiter) clientAddr(r *http.Request) (netip.Addr, bool) {
	if l.trustForwardedFor {
		if addr, ok := rightmostForwardedFor(r); ok {
			return addr, true
		}
	}

	addrPort, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}, false
	}

	return addrPort.Addr(), true
}

// rightmostForwardedFor returns the last address in the X-Forwarded-For headers:
// the one the nearest proxy added.
func rightmostForwardedFor(r *http.Request) (netip.Addr, bool) {
	values := r.Header.Values("X-Forwarded-For")
	if len(values) == 0 {
		return netip.Addr{}, false
	}
	last := values[len(values)-1]
	if i := strings.LastIndexByte(last, ','); i >= 0 {
		last = last[i+1:]
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(last))

	return addr, err == nil
}
