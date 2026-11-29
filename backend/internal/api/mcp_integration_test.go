//go:build integration

package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/na06081997-star/CRM_Project/backend/internal/api"
	"github.com/na06081997-star/CRM_Project/backend/internal/config"
	"github.com/na06081997-star/CRM_Project/backend/internal/db"
	"github.com/na06081997-star/CRM_Project/backend/internal/domain"
	"github.com/na06081997-star/CRM_Project/backend/internal/mailer"
	"github.com/na06081997-star/CRM_Project/backend/internal/mailer/mailtest"
	"github.com/na06081997-star/CRM_Project/backend/internal/notify"
	"github.com/na06081997-star/CRM_Project/backend/internal/realtime"
	"github.com/na06081997-star/CRM_Project/backend/internal/release"
	"github.com/na06081997-star/CRM_Project/backend/internal/service"
	"github.com/na06081997-star/CRM_Project/backend/internal/storage"
	"github.com/na06081997-star/CRM_Project/backend/internal/store"
)

type nopNotifier struct{}

func (nopNotifier) Send(context.Context, notify.Message) error { return nil }

type mcpClient struct {
	t     *testing.T
	srv   *httptest.Server
	token string
	ip    string
	n     int
}

// rpc sends one JSON-RPC request and returns the HTTP status and the decoded answer.
func (c *mcpClient) rpc(method string, params any) (int, map[string]any) {
	c.t.Helper()
	c.n++
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": c.n, "method": method, "params": params})
	req, _ := http.NewRequest(http.MethodPost, c.srv.URL+"/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("X-Real-Ip", c.ip)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	json.NewDecoder(res.Body).Decode(&out) //nolint:errcheck
	return res.StatusCode, out
}

// call runs a tool; it returns the decoded JSON payload, or the error text.
func (c *mcpClient) call(tool string, args map[string]any) (any, string) {
	c.t.Helper()
	code, out := c.rpc("tools/call", map[string]any{"name": tool, "arguments": args})
	if code != 200 || out["error"] != nil {
		c.t.Fatalf("%s: %d %v", tool, code, out)
	}
	res := out["result"].(map[string]any)
	text := res["content"].([]any)[0].(map[string]any)["text"].(string)
	if res["isError"] == true {
		return nil, text
	}
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		c.t.Fatalf("%s: payload is not JSON: %s", tool, text)
	}
	return v, ""
}

func (c *mcpClient) tools() map[string]bool {
	c.t.Helper()
	_, out := c.rpc("tools/list", nil)
	names := map[string]bool{}
	for _, t := range out["result"].(map[string]any)["tools"].([]any) {
		names[t.(map[string]any)["name"].(string)] = true
	}
	return names
}

func TestMCPEndpoint(t *testing.T) {
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("Asia/Jerusalem")
	cfg := &config.Config{Location: loc, AppName: "קהילה+", AuthMode: "password", JWTSecret: "api-test-jwt-0123456789abcdef0123456789",
		AuthCodeSecret: "api-test-code-0123456789abcdef0123456789", PublicURL: "https://crm.kehila-test.co.il", Auth: config.DefaultAuthPolicy()}
	files, _ := storage.NewS3("", "", "", "", "")
	st := store.New(pool)
	svc := service.New(cfg, st, nil, nopNotifier{}, files)
	smtp := mailtest.Start(t)
	m, _ := mailer.NewSMTP(mailer.Config{Host: "127.0.0.1", Port: smtp.Port(), TLS: mailer.TLSNone, From: "noreply@kehilaplus.com"})
	svc.SetMailer(m)
	t.Cleanup(svc.WaitBackground)
	if err := svc.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(api.NewServer(cfg, svc, realtime.NewHub(nil, nil), files, release.Info{}).Routes())
	t.Cleanup(srv.Close)

	user := func(email string) service.Actor {
		u, err := st.UserByEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		return service.Actor{User: u}
	}
	owner := user("matanya@matnas.local")
	yosef := user("yosef@matnas.local")
	newToken := func(name string, who service.Actor, scope domain.MCPScope) string {
		tok, err := svc.CreateMCPToken(ctx, owner, service.MCPTokenInput{Name: name, UserID: who.User.ID, Scope: scope, AllowedIPs: []string{"203.0.113.0/24"}})
		if err != nil {
			t.Fatal(err)
		}
		return tok.Token
	}
	full := &mcpClient{t: t, srv: srv, token: newToken("Claude owner", owner, domain.MCPFull), ip: "203.0.113.10"}
	read := &mcpClient{t: t, srv: srv, token: newToken("Read only", owner, domain.MCPRead), ip: "203.0.113.10"}
	coord := &mcpClient{t: t, srv: srv, token: newToken("Yosef assistant", yosef, domain.MCPFull), ip: "203.0.113.10"}

	// Locked: no token, wrong address, session-style or forged token, foreign browser origin.
	for name, c := range map[string]*mcpClient{
		"no token":      {t: t, srv: srv, ip: "203.0.113.10"},
		"wrong address": {t: t, srv: srv, token: full.token, ip: "192.0.2.50"},
		"forged":        {t: t, srv: srv, token: "crmmcp_" + strings.Repeat("x", 43), ip: "203.0.113.10"},
	} {
		if code, _ := c.rpc("tools/list", nil); code != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, code)
		}
	}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set("Authorization", "Bearer "+full.token)
	req.Header.Set("X-Real-Ip", full.ip)
	req.Header.Set("Origin", "https://evil.example")
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign origin: %v %v", err, res.StatusCode)
	}
	// An MCP token opens nothing in the regular API.
	if code, _, _ := call(t, srv, http.MethodGet, "/api/me", full.token, nil); code != http.StatusUnauthorized {
		t.Fatalf("MCP token on /api/me: %d", code)
	}

	code, init := full.rpc("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "test", "version": "1"}})
	res := init["result"].(map[string]any)
	if code != 200 || res["protocolVersion"] != "2025-06-18" || res["serverInfo"].(map[string]any)["name"] != "crm-kehila" {
		t.Fatalf("initialize: %d %v", code, init)
	}
	if _, out := full.rpc("nope/nope", nil); out["error"].(map[string]any)["code"].(float64) != -32601 {
		t.Fatalf("unknown method: %v", out)
	}

	// Scopes: a read-only token sees and runs read tools only.
	ro := read.tools()
	if !ro["analyze_requests"] || !ro["list_bookings"] || ro["review_request"] || ro["create_coordinator"] {
		t.Fatalf("read-only tools: %v", ro)
	}
	if _, msg := read.call("create_coordinator", map[string]any{"fullName": "x", "email": "x@kehila-test.co.il", "contract": "none"}); !strings.Contains(msg, "read-only") {
		t.Fatalf("read-only token wrote: %q", msg)
	}
	rw := full.tools()
	for _, n := range []string{"review_request", "create_coordinator", "send_password_reset", "set_user_active", "record_payment"} {
		if !rw[n] {
			t.Fatalf("full token misses %s", n)
		}
	}

	// A request waiting for review.
	room, err := st.ListRooms(ctx, store.RoomFilter{OnlyActive: true})
	if err != nil || len(room) == 0 {
		t.Fatal(err)
	}
	start := time.Now().In(loc).AddDate(0, 2, 0)
	start = time.Date(start.Year(), start.Month(), start.Day(), 10, 0, 0, 0, loc)
	for {
		c, err := svc.CheckConflicts(ctx, room[0].ID, start, start.Add(time.Hour), uuid.Nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(c) == 0 {
			break
		}
		start = start.AddDate(0, 0, 1)
	}
	pending, err := svc.SubmitRequest(ctx, user("dana@example.com"), service.RequestInput{RoomID: room[0].ID, Title: "יום הולדת", StartsAt: start, EndsAt: start.Add(time.Hour), Attendees: 20})
	if err != nil {
		t.Fatal(err)
	}

	analysis, msg := read.call("analyze_requests", nil)
	if msg != "" {
		t.Fatal(msg)
	}
	a := analysis.(map[string]any)
	if a["byStatus"].(map[string]any)["pending"].(float64) < 1 || len(a["pendingOldestFirst"].([]any)) < 1 {
		t.Fatalf("analysis: %v", a)
	}

	// The coordinator's token cannot do what the coordinator cannot do.
	if _, msg := coord.call("review_request", map[string]any{"id": pending.ID, "approve": true}); !strings.Contains(msg, "forbidden") {
		t.Fatalf("coordinator token reviewed a request: %q", msg)
	}
	if _, msg := full.call("review_request", map[string]any{"id": pending.ID, "approve": true, "typo": 1}); !strings.Contains(msg, "unknown field") {
		t.Fatalf("unknown argument accepted: %q", msg)
	}
	reviewed, msg := full.call("review_request", map[string]any{"id": pending.ID, "approve": true, "finalPrice": 450})
	if msg != "" || reviewed.(map[string]any)["status"] != "approved" || reviewed.(map[string]any)["bookingId"] == nil {
		t.Fatalf("review: %v %q", reviewed, msg)
	}

	// Create a coordinator (rakaz).
	made, msg := full.call("create_coordinator", map[string]any{"fullName": "נועה רכזת", "email": "noa@kehila-test.co.il", "phone": "050-1231234", "contract": "none"})
	if msg != "" {
		t.Fatal(msg)
	}
	if _, err := st.UserByEmail(ctx, "noa@kehila-test.co.il"); err != nil {
		t.Fatalf("coordinator not created: %v (%v)", err, made)
	}

	// Password reset goes out by e-mail; the answer carries no secret.
	shiri := user("shiri@matnas.local")
	if _, err := pool.Exec(ctx, `UPDATE users SET password_hash = 'x', activated_at = now(), email = 'shiri@kehila-test.co.il' WHERE id = $1`, shiri.User.ID); err != nil {
		t.Fatal(err)
	}
	inv, msg := full.call("send_password_reset", map[string]any{"userId": shiri.User.ID})
	if msg != "" {
		t.Fatal(msg)
	}
	if b, _ := json.Marshal(inv); strings.Contains(string(b), "/reset") {
		t.Fatalf("reset link leaked to the AI client: %s", b)
	}
	if mail := smtp.Last(t, "shiri@kehila-test.co.il"); !strings.Contains(mail.Text, "/reset#") {
		t.Fatalf("reset e-mail: %s", mail.Text)
	}

	// Disable then enable an account.
	if out, msg := full.call("set_user_active", map[string]any{"userId": yosef.User.ID, "active": false}); msg != "" || out.(map[string]any)["isActive"] != false {
		t.Fatalf("disable: %v %q", out, msg)
	}
	if code, _ := coord.rpc("tools/list", nil); code != http.StatusUnauthorized {
		t.Fatalf("token of a disabled account still works: %d", code)
	}

	// Audit: every call names the token, and the domain entries it caused too.
	calls, err := st.ListAudit(ctx, store.AuditFilter{Source: "mcp", Entity: "mcp", Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, e := range calls {
		if e.MCPTokenName != nil {
			seen[e.Action+"/"+*e.MCPTokenName] = true
			if e.Action == "review_request" && *e.MCPTokenName == "Yosef assistant" && e.Data["error"] == nil {
				t.Fatalf("a refused call must be audited with its error: %+v", e)
			}
		}
	}
	for _, want := range []string{"review_request/Claude owner", "review_request/Yosef assistant", "analyze_requests/Read only",
		"create_coordinator/Read only", "create_coordinator/Claude owner", "send_password_reset/Claude owner"} {
		if !seen[want] {
			t.Fatalf("tool calls audit misses %s: %v", want, seen)
		}
	}
	review, _ := st.ListAudit(ctx, store.AuditFilter{Entity: "request", EntityID: &pending.ID})
	tagged := false
	for _, e := range review {
		if e.MCPTokenName != nil && *e.MCPTokenName == "Claude owner" {
			tagged = true
		}
	}
	if !tagged {
		t.Fatalf("the review done through MCP is not tagged: %+v", review)
	}

	// Below the super admin, the journal leaves out MCP calls and tokens.
	hidden, err := st.ListAudit(ctx, store.AuditFilter{HideMCP: true, Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	if len(hidden) == 0 {
		t.Fatal("the filtered journal is empty")
	}
	for _, e := range hidden {
		if e.Entity == "mcp" || e.Entity == "mcp_token" {
			t.Fatalf("MCP entry visible below the super admin: %+v", e)
		}
	}
}
