package httpapi

import "time"

// SetClock replaces the limiter's clock, so tests can move time forward.
func SetClock(l *RateLimiter, now func() time.Time) {
	l.now = now
}
