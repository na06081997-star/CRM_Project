package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func scrape(t *testing.T, h http.Handler, ip, token string) (int, string) {
	t.Helper()
	r := httptest.NewRequest("GET", "/metrics", nil)
	r.Header.Set("X-Real-Ip", ip)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	body, _ := io.ReadAll(w.Body)
	return w.Code, string(body)
}

func TestMetricsOnlyForWhitelistedScrapers(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("metrics")) })
	allowed := []netip.Prefix{netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("198.51.100.7/32")}

	if code, _ := scrape(t, metricsAccess(nil, "")(ok), "203.0.113.5", ""); code != http.StatusNotFound {
		t.Fatalf("no whitelist must disable the endpoint, got %d", code)
	}
	open := metricsAccess(allowed, "")(ok)
	for ip, want := range map[string]int{"203.0.113.5": 200, "198.51.100.7": 200, "198.51.100.8": 404, "10.0.0.2": 404, "": 404} {
		if code, _ := scrape(t, open, ip, ""); code != want {
			t.Errorf("ip %q: %d, want %d", ip, code, want)
		}
	}
	guarded := metricsAccess(allowed, "s3cret-token")(ok)
	for token, want := range map[string]int{"": 401, "wrong": 401, "s3cret-token": 200} {
		if code, _ := scrape(t, guarded, "203.0.113.5", token); code != want {
			t.Errorf("token %q: %d, want %d", token, code, want)
		}
	}
	if code, _ := scrape(t, guarded, "192.0.2.1", "s3cret-token"); code != http.StatusNotFound {
		t.Errorf("a valid token from outside the whitelist must still be refused, got %d", code)
	}
}

func TestMetricsCountRequestsByRoutePattern(t *testing.T) {
	m := newMetrics(nil, nil)
	r := chi.NewRouter()
	r.Use(m.instrument)
	r.Get("/api/bookings/{id}", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotFound) })
	for _, id := range []string{"a", "b", "c"} {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/bookings/"+id, nil))
	}
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/random/"+strings.Repeat("x", 10), nil))

	_, body := scrape(t, metricsAccess([]netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}, "")(m.handler()), "127.0.0.1", "")
	for _, want := range []string{
		`crm_http_requests_total{method="GET",route="/api/bookings/{id}",status="404"} 3`,
		`crm_http_requests_total{method="GET",route="unmatched",status="404"} 1`,
		`crm_http_request_duration_seconds_count{method="GET",route="/api/bookings/{id}"} 3`,
		`go_goroutines`,
		`process_resident_memory_bytes`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(body, "/api/bookings/a") {
		t.Error("raw paths must not become labels (unbounded cardinality)")
	}
}
