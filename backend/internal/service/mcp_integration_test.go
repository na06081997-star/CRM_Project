//go:build integration

package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/na06081997-star/CRM_Project/backend/internal/domain"
	"github.com/na06081997-star/CRM_Project/backend/internal/store"
)

func TestOnlySuperAdminsManageMCPTokens(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	owner := actor(t, st, "matanya@matnas.local")
	admin := actor(t, st, "shiri@matnas.local")
	yosef := actor(t, st, "yosef@matnas.local")
	in := MCPTokenInput{Name: "Claude", UserID: yosef.User.ID, Scope: domain.MCPRead, AllowedIPs: []string{"203.0.113.7"}}

	if _, err := svc.CreateMCPToken(ctx, admin, in); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("admin must not create MCP tokens, got %v", err)
	}
	if _, err := svc.ListMCPTokens(ctx, admin); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("admin must not list MCP tokens, got %v", err)
	}

	for name, bad := range map[string]MCPTokenInput{
		"no ip":         {Name: "x", UserID: yosef.User.ID, Scope: domain.MCPRead},
		"whole net":     {Name: "x", UserID: yosef.User.ID, Scope: domain.MCPRead, AllowedIPs: []string{"0.0.0.0/0"}},
		"garbage ip":    {Name: "x", UserID: yosef.User.ID, Scope: domain.MCPRead, AllowedIPs: []string{"10.0.0.300"}},
		"bad scope":     {Name: "x", UserID: yosef.User.ID, Scope: "admin", AllowedIPs: []string{"203.0.113.7"}},
		"no name":       {UserID: yosef.User.ID, Scope: domain.MCPRead, AllowedIPs: []string{"203.0.113.7"}},
		"too long life": {Name: "x", UserID: yosef.User.ID, Scope: domain.MCPRead, AllowedIPs: []string{"203.0.113.7"}, ExpiresInDays: 400},
	} {
		var ve *domain.ValidationError
		if _, err := svc.CreateMCPToken(ctx, owner, bad); !errors.As(err, &ve) {
			t.Errorf("%s: want a validation error, got %v", name, err)
		}
	}

	created, err := svc.CreateMCPToken(ctx, owner, MCPTokenInput{Name: "Claude", UserID: yosef.User.ID, Scope: domain.MCPRead,
		AllowedIPs: []string{"203.0.113.7", " 198.51.100.0/24 "}, ExpiresInDays: 30})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created.Token, "crmmcp_") || !strings.HasPrefix(created.Token, created.Prefix) || len(created.Token) != len("crmmcp_")+43 {
		t.Fatalf("token %q / prefix %q", created.Token, created.Prefix)
	}
	if created.UserName != yosef.User.FullName || len(created.AllowedIPs) != 2 || created.AllowedIPs[0].String() != "203.0.113.7/32" ||
		created.ExpiresAt == nil {
		t.Fatalf("stored token: %+v", created.MCPToken)
	}
	list, err := svc.ListMCPTokens(ctx, owner)
	if err != nil || len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("list: %v %+v", err, list)
	}

	if err := svc.RevokeMCPToken(ctx, admin, created.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("admin revoke: %v", err)
	}
	if err := svc.RevokeMCPToken(ctx, owner, created.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RevokeMCPToken(ctx, owner, created.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("second revoke: %v", err)
	}
	audit, _ := st.ListAudit(ctx, store.AuditFilter{Entity: "mcp_token"})
	if len(audit) != 2 || audit[0].Action != "revoke" || audit[1].Action != "create" || audit[1].ActorID == nil || *audit[1].ActorID != owner.User.ID {
		t.Fatalf("token audit: %+v", audit)
	}
}

func TestMCPAuthenticationChecksTokenAddressAndAccount(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	owner := actor(t, st, "matanya@matnas.local")
	yosef := actor(t, st, "yosef@matnas.local")
	tok, err := svc.CreateMCPToken(ctx, owner, MCPTokenInput{Name: "Claude", UserID: yosef.User.ID, Scope: domain.MCPFull,
		AllowedIPs: []string{"203.0.113.7", "198.51.100.0/24"}})
	if err != nil {
		t.Fatal(err)
	}

	a, got, err := svc.AuthenticateMCP(ctx, tok.Token, "198.51.100.42")
	if err != nil || a.User.ID != yosef.User.ID || got.ID != tok.ID || got.Scope != domain.MCPFull {
		t.Fatalf("allowed address: %v %+v", err, a.User)
	}
	if _, _, err := svc.AuthenticateMCP(ctx, tok.Token, "::ffff:203.0.113.7"); err != nil {
		t.Fatalf("IPv4-mapped address must match: %v", err)
	}
	after, _ := st.MCPTokenByID(ctx, tok.ID)
	if after.LastUsedAt == nil || after.LastUsedIP == nil {
		t.Fatalf("last use not recorded: %+v", after)
	}

	for name, secret := range map[string]string{"empty": "", "no prefix": tok.Token[len("crmmcp_"):], "unknown": "crmmcp_" + strings.Repeat("A", 43),
		"session-like": "eyJhbGciOiJIUzI1NiJ9.e30.x"} {
		if _, _, err := svc.AuthenticateMCP(ctx, secret, "203.0.113.7"); !errors.Is(err, domain.ErrUnauthorized) {
			t.Errorf("%s: %v", name, err)
		}
	}

	if _, _, err := svc.AuthenticateMCP(ctx, tok.Token, "192.0.2.1"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("address outside the list: %v", err)
	}
	denied, _ := st.ListAudit(ctx, store.AuditFilter{Action: "denied_ip"})
	if len(denied) != 1 || denied[0].MCPTokenName == nil || *denied[0].MCPTokenName != "Claude" || denied[0].Data["ip"] != "192.0.2.1" {
		t.Fatalf("refused address must be audited: %+v", denied)
	}

	// The account behind the token is disabled: the token stops working.
	if _, err := svc.SaveUser(ctx, owner, yosef.User.ID, UserInput{Username: yosef.User.Username, Email: yosef.User.Email,
		FullName: yosef.User.FullName, Phone: yosef.User.Phone, Role: yosef.User.Role, IsActive: false}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.AuthenticateMCP(ctx, tok.Token, "203.0.113.7"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("disabled account: %v", err)
	}

	// Expired.
	short, err := svc.CreateMCPToken(ctx, owner, MCPTokenInput{Name: "short", UserID: owner.User.ID, Scope: domain.MCPRead,
		AllowedIPs: []string{"203.0.113.7"}, ExpiresInDays: 1})
	if err != nil {
		t.Fatal(err)
	}
	svc.now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	if _, _, err := svc.AuthenticateMCP(ctx, short.Token, "203.0.113.7"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expired: %v", err)
	}
}

func TestAuditEntriesNameTheMCPToken(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	owner := actor(t, st, "matanya@matnas.local")
	tok, err := svc.CreateMCPToken(ctx, owner, MCPTokenInput{Name: "ChatGPT office", UserID: owner.User.ID, Scope: domain.MCPFull,
		AllowedIPs: []string{"203.0.113.7"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveCustomer(store.WithMCPToken(ctx, tok.ID), owner, [16]byte{}, store.CustomerInput{Name: "לקוח מה-AI", Kind: "private"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveCustomer(ctx, owner, [16]byte{}, store.CustomerInput{Name: "לקוח ידני", Kind: "private"}); err != nil {
		t.Fatal(err)
	}

	viaMCP, err := st.ListAudit(ctx, store.AuditFilter{Source: "mcp", Entity: "customer"})
	if err != nil || len(viaMCP) != 1 || viaMCP[0].MCPTokenName == nil || *viaMCP[0].MCPTokenName != "ChatGPT office" ||
		viaMCP[0].ActorName == nil || *viaMCP[0].ActorName != owner.User.FullName {
		t.Fatalf("mcp entries: %v %+v", err, viaMCP)
	}
	byHand, _ := st.ListAudit(ctx, store.AuditFilter{Source: "user", Entity: "customer", ActorID: &owner.User.ID})
	if len(byHand) != 1 || byHand[0].MCPTokenID != nil {
		t.Fatalf("user entries: %+v", byHand)
	}
	byToken, _ := st.ListAudit(ctx, store.AuditFilter{MCPTokenID: &tok.ID})
	if len(byToken) != 1 {
		t.Fatalf("by token: %+v", byToken)
	}
}
