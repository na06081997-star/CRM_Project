package api

import (
	"net/http"
	"strconv"
	"sync"
	"time"
)

// rateLimiter allows each client IP max requests per fixed window. It guards
// the unauthenticated routes that take a token or an id in the URL.
type rateLimiter struct {
	mu        sync.Mutex
	max       int
	window    time.Duration
	clients   map[string]*rateWindow
	lastPrune time.Time
	now       func() time.Time
}

type rateWindow struct {
	start time.Time
	count int
}

func newRateLimiter(max int, window time.Duration) *rateLimiter {
	return &rateLimiter{max: max, window: window, clients: map[string]*rateWindow{}, now: time.Now}
}

// allow reports whether the client may proceed, or how long it must wait.
func (l *rateLimiter) allow(ip string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastPrune) >= l.window {
		for k, w := range l.clients {
			if now.Sub(w.start) >= l.window {
				delete(l.clients, k)
			}
		}
		l.lastPrune = now
	}
	w, ok := l.clients[ip]
	if !ok || now.Sub(w.start) >= l.window {
		l.clients[ip] = &rateWindow{start: now, count: 1}
		return true, 0
	}
	if w.count >= l.max {
		return false, w.start.Add(l.window).Sub(now)
	}
	w.count++
	return true, 0
}

func (l *rateLimiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.clients)
}

func (l *rateLimiter) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok, wait := l.allow(clientIP(r))
		if !ok {
			secs := int(wait.Seconds()) + 1
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			writeJSON(w, http.StatusTooManyRequests, errorBody{
				Error: "rate_limited", Message: "יותר מדי בקשות, נסו שוב בעוד רגע", RetryAfter: secs})
			return
		}
		next.ServeHTTP(w, r)
	})
}
