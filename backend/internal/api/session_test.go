package api

import (
	"net/http/httptest"
	"testing"

	"github.com/na06081997-star/CRM_Project/backend/internal/config"
)

// Secure cookies on the public https host; a local http://localhost run with
// the example .env still signs in.
func TestSessionCookieSecureOnThePublicHost(t *testing.T) {
	for _, c := range []struct {
		public, host string
		want         bool
	}{
		{"https://crm.example.org", "crm.example.org", true},
		{"https://crm.example.org", "localhost", false},
		{"https://crm.example.org", "localhost:5173", false},
		{"http://localhost", "localhost", false},
	} {
		s := &Server{cfg: &config.Config{PublicURL: c.public}}
		r := httptest.NewRequest("POST", "/api/auth/verify", nil)
		r.Host = c.host
		if got := s.secureCookies(r); got != c.want {
			t.Errorf("PUBLIC_URL=%s host=%s: secure=%v, want %v", c.public, c.host, got, c.want)
		}
	}
}
