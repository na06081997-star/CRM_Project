package store

import (
	"context"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/na06081997-star/CRM_Project/backend/internal/domain"
)

type mcpCtxKey struct{}

// WithMCPToken marks every audit entry written under ctx as done through
// this MCP token.
func WithMCPToken(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, mcpCtxKey{}, id)
}

func mcpTokenFrom(ctx context.Context) *uuid.UUID {
	if id, ok := ctx.Value(mcpCtxKey{}).(uuid.UUID); ok {
		return &id
	}
	return nil
}

const mcpCols = `t.id, t.name, t.user_id, u.full_name, u.role, t.scope, t.prefix, t.allowed_ips, t.created_by,
	t.created_at, t.expires_at, t.last_used_at, t.last_used_ip, t.revoked_at`

const mcpFrom = ` FROM mcp_tokens t JOIN users u ON u.id = t.user_id`

func scanMCPToken(r pgx.Row) (domain.MCPToken, error) {
	var t domain.MCPToken
	err := r.Scan(&t.ID, &t.Name, &t.UserID, &t.UserName, &t.UserRole, &t.Scope, &t.Prefix, &t.AllowedIPs, &t.CreatedBy,
		&t.CreatedAt, &t.ExpiresAt, &t.LastUsedAt, &t.LastUsedIP, &t.RevokedAt)
	return t, mapErr(err)
}

type MCPTokenInput struct {
	Name       string
	UserID     uuid.UUID
	Scope      domain.MCPScope
	Hash       []byte
	Prefix     string
	AllowedIPs []netip.Prefix
	CreatedBy  *uuid.UUID
	ExpiresAt  *time.Time
}

func (s *Store) CreateMCPToken(ctx context.Context, in MCPTokenInput) (domain.MCPToken, error) {
	var id uuid.UUID
	err := s.q.QueryRow(ctx, `INSERT INTO mcp_tokens (name, user_id, scope, token_hash, prefix, allowed_ips, created_by, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		in.Name, in.UserID, in.Scope, in.Hash, in.Prefix, in.AllowedIPs, in.CreatedBy, in.ExpiresAt).Scan(&id)
	if err != nil {
		return domain.MCPToken{}, mapErr(err)
	}
	return s.MCPTokenByID(ctx, id)
}

func (s *Store) MCPTokenByID(ctx context.Context, id uuid.UUID) (domain.MCPToken, error) {
	return scanMCPToken(s.q.QueryRow(ctx, `SELECT `+mcpCols+mcpFrom+` WHERE t.id = $1`, id))
}

func (s *Store) MCPTokenByHash(ctx context.Context, hash []byte) (domain.MCPToken, error) {
	return scanMCPToken(s.q.QueryRow(ctx, `SELECT `+mcpCols+mcpFrom+` WHERE t.token_hash = $1`, hash))
}

func (s *Store) ListMCPTokens(ctx context.Context) ([]domain.MCPToken, error) {
	rows, err := s.q.Query(ctx, `SELECT `+mcpCols+mcpFrom+` ORDER BY t.revoked_at IS NOT NULL, t.created_at DESC`)
	return collect(rows, err, scanMCPToken)
}

func (s *Store) RevokeMCPToken(ctx context.Context, id uuid.UUID, now time.Time) error {
	tag, err := s.q.Exec(ctx, `UPDATE mcp_tokens SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL`, id, now)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) TouchMCPToken(ctx context.Context, id uuid.UUID, ip string, now time.Time) error {
	_, err := s.q.Exec(ctx, `UPDATE mcp_tokens SET last_used_at = $2, last_used_ip = $3 WHERE id = $1`, id, now, ip)
	return mapErr(err)
}
