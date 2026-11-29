package service

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/na06081997-star/CRM_Project/backend/internal/domain"
	"github.com/na06081997-star/CRM_Project/backend/internal/store"
)

const mcpTokenPrefix = "crmmcp_"

type MCPTokenInput struct {
	Name          string          `json:"name"`
	UserID        uuid.UUID       `json:"userId"`
	Scope         domain.MCPScope `json:"scope"`
	AllowedIPs    []string        `json:"allowedIps"`
	ExpiresInDays int             `json:"expiresInDays"` // 0 = no expiry
}

// MCPTokenCreated carries the secret, shown once and never stored.
type MCPTokenCreated struct {
	domain.MCPToken
	Token string `json:"token"`
}

// MCP access is managed by super administrators only, whatever the permission table says.
func requireSuperAdmin(actor Actor) error {
	if !actor.User.IsActive || actor.User.Role != domain.RoleSuperAdmin {
		return domain.ErrForbidden
	}
	return nil
}

func parseAllowedIPs(raw []string) ([]netip.Prefix, bool) {
	out := make([]netip.Prefix, 0, len(raw))
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		var p netip.Prefix
		if strings.Contains(s, "/") {
			var err error
			if p, err = netip.ParsePrefix(s); err != nil {
				return nil, false
			}
		} else {
			a, err := netip.ParseAddr(s)
			if err != nil {
				return nil, false
			}
			a = a.Unmap()
			p = netip.PrefixFrom(a, a.BitLen())
		}
		if p.Bits() == 0 {
			return nil, false
		}
		out = append(out, p.Masked())
	}
	return out, true
}

func (s *Service) CreateMCPToken(ctx context.Context, actor Actor, in MCPTokenInput) (MCPTokenCreated, error) {
	if err := requireSuperAdmin(actor); err != nil {
		return MCPTokenCreated{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	v := domain.NewValidation()
	if in.Name == "" || len([]rune(in.Name)) > 80 {
		v.Add("name", "שם הטוקן חובה (עד 80 תווים)")
	}
	if in.Scope != domain.MCPRead && in.Scope != domain.MCPFull {
		v.Add("scope", "יש לבחור קריאה בלבד או גישה מלאה")
	}
	ips, ok := parseAllowedIPs(in.AllowedIPs)
	switch {
	case !ok:
		v.Add("allowedIps", "כתובת IP או טווח CIDR לא תקין (0.0.0.0/0 אסור)")
	case len(ips) == 0:
		v.Add("allowedIps", "יש להזין לפחות כתובת IP אחת")
	case len(ips) > 50:
		v.Add("allowedIps", "עד 50 כתובות")
	}
	if in.ExpiresInDays < 0 || in.ExpiresInDays > 365 {
		v.Add("expiresInDays", "תוקף בין 1 ל-365 ימים, או ללא תפוגה")
	}
	u, err := s.store.UserByID(ctx, in.UserID)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		v.Add("userId", "משתמש לא נמצא")
	case err != nil:
		return MCPTokenCreated{}, err
	case !u.IsActive:
		v.Add("userId", "המשתמש מושבת")
	}
	if err := v.OrNil(); err != nil {
		return MCPTokenCreated{}, err
	}
	raw, _, err := newSecret()
	if err != nil {
		return MCPTokenCreated{}, err
	}
	secret := mcpTokenPrefix + raw
	var expires *time.Time
	if in.ExpiresInDays > 0 {
		t := s.now().Add(time.Duration(in.ExpiresInDays) * 24 * time.Hour)
		expires = &t
	}
	tok, err := s.store.CreateMCPToken(ctx, store.MCPTokenInput{Name: in.Name, UserID: u.ID, Scope: in.Scope,
		Hash: hashSecret(secret), Prefix: secret[:len(mcpTokenPrefix)+4], AllowedIPs: ips, CreatedBy: actor.ID(), ExpiresAt: expires})
	if err != nil {
		return MCPTokenCreated{}, err
	}
	s.audit(ctx, actor, "mcp_token", tok.ID, "create", map[string]any{"name": tok.Name, "user": u.FullName,
		"scope": tok.Scope, "allowedIps": in.AllowedIPs, "expiresAt": expires})
	return MCPTokenCreated{MCPToken: tok, Token: secret}, nil
}

func (s *Service) ListMCPTokens(ctx context.Context, actor Actor) ([]domain.MCPToken, error) {
	if err := requireSuperAdmin(actor); err != nil {
		return nil, err
	}
	return s.store.ListMCPTokens(ctx)
}

func (s *Service) RevokeMCPToken(ctx context.Context, actor Actor, id uuid.UUID) error {
	if err := requireSuperAdmin(actor); err != nil {
		return err
	}
	if err := s.store.RevokeMCPToken(ctx, id, s.now()); err != nil {
		return err
	}
	s.audit(ctx, actor, "mcp_token", id, "revoke", nil)
	return nil
}

// AuthenticateMCP opens an MCP call: a live token, used from one of its
// addresses, for an active account. Every refusal looks the same to the caller.
func (s *Service) AuthenticateMCP(ctx context.Context, secret, ip string) (Actor, domain.MCPToken, error) {
	raw, ok := strings.CutPrefix(secret, mcpTokenPrefix)
	if !ok || !validSecret(raw) {
		return Actor{}, domain.MCPToken{}, domain.ErrUnauthorized
	}
	tok, err := s.store.MCPTokenByHash(ctx, hashSecret(secret))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			err = domain.ErrUnauthorized
		}
		return Actor{}, domain.MCPToken{}, err
	}
	now := s.now()
	if tok.RevokedAt != nil || (tok.ExpiresAt != nil && !tok.ExpiresAt.After(now)) {
		return Actor{}, domain.MCPToken{}, domain.ErrUnauthorized
	}
	addr, err := netip.ParseAddr(ip)
	allowed := false
	if err == nil {
		addr = addr.Unmap()
		for _, p := range tok.AllowedIPs {
			if p.Contains(addr) {
				allowed = true
				break
			}
		}
	}
	if !allowed {
		if err := s.store.Audit(store.WithMCPToken(ctx, tok.ID), nil, "mcp_token", &tok.ID, "denied_ip", map[string]any{"ip": ip}); err != nil {
			return Actor{}, domain.MCPToken{}, err
		}
		return Actor{}, domain.MCPToken{}, domain.ErrUnauthorized
	}
	u, err := s.store.UserByID(ctx, tok.UserID)
	if err != nil || !u.IsActive {
		return Actor{}, domain.MCPToken{}, domain.ErrUnauthorized
	}
	if err := s.store.TouchMCPToken(ctx, tok.ID, ip, now); err != nil {
		return Actor{}, domain.MCPToken{}, err
	}
	return Actor{User: u}, tok, nil
}
