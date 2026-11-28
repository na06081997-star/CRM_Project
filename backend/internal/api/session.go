package api

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/na06081997-star/CRM_Project/backend/internal/service"
)

// The browser session lives in an HttpOnly cookie, out of reach of scripts.
// Changes also need the X-CSRF-Token header to echo the readable crm_csrf
// cookie (double submit): another site can make the browser send cookies but
// cannot read them.
const (
	sessionCookie = "crm_session"
	csrfCookie    = "crm_csrf"
	csrfHeader    = "X-CSRF-Token"
)

// secureCookies: Secure on the public https address. Traefik terminates TLS,
// so the backend recognises it by the Host, not the scheme. A local run on
// http://localhost keeps working with the example PUBLIC_URL.
func (s *Server) secureCookies(r *http.Request) bool {
	u, err := url.Parse(s.cfg.PublicURL)
	return err == nil && u.Scheme == "https" && strings.EqualFold(r.Host, u.Host)
}

func (s *Server) openSession(w http.ResponseWriter, r *http.Request, res service.SessionResult) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	secure := s.secureCookies(r)
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: res.Token, Path: "/", Expires: res.ExpiresAt,
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode})
	http.SetCookie(w, &http.Cookie{Name: csrfCookie, Value: base64.RawURLEncoding.EncodeToString(raw), Path: "/",
		Expires: res.ExpiresAt, Secure: secure, SameSite: http.SameSiteStrictMode})
	return nil
}

func (s *Server) clearSession(w http.ResponseWriter, r *http.Request) {
	secure := s.secureCookies(r)
	for _, name := range []string{sessionCookie, csrfCookie} {
		http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1, Expires: time.Unix(0, 0),
			HttpOnly: name == sessionCookie, Secure: secure, SameSite: http.SameSiteLaxMode})
	}
}

// sessionToken returns the request's token and whether it came from the cookie.
func sessionToken(r *http.Request) (string, bool) {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer "), false
	}
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		return c.Value, true
	}
	return "", false
}

func csrfOK(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	c, err := r.Cookie(csrfCookie)
	h := r.Header.Get(csrfHeader)
	return err == nil && c.Value != "" && subtle.ConstantTimeCompare([]byte(c.Value), []byte(h)) == 1
}
