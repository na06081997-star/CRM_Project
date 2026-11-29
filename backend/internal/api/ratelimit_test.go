package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPublicRateLimitPerClient(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l := newRateLimiter(3, time.Minute)
	l.now = func() time.Time { return now }
	h := l.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	hit := func(ip string) int {
		r := httptest.NewRequest("GET", "/api/public/contracts/x", nil)
		r.Header.Set("X-Real-Ip", ip)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for i := 0; i < 3; i++ {
		if c := hit("203.0.113.7"); c != http.StatusNoContent {
			t.Fatalf("request %d refused: %d", i+1, c)
		}
	}
	if c := hit("203.0.113.7"); c != http.StatusTooManyRequests {
		t.Fatalf("4th request in the window: %d, want 429", c)
	}
	if c := hit("198.51.100.1"); c != http.StatusNoContent {
		t.Fatalf("another client is limited too: %d", c)
	}
	now = now.Add(time.Minute)
	if c := hit("203.0.113.7"); c != http.StatusNoContent {
		t.Fatalf("after the window: %d", c)
	}
	// Expired clients are dropped: the table does not grow forever.
	now = now.Add(2 * time.Minute)
	hit("192.0.2.1")
	if n := l.size(); n != 1 {
		t.Fatalf("%d clients kept, want only the live one", n)
	}
}
