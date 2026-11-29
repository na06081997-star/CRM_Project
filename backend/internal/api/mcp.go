package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/na06081997-star/CRM_Project/backend/internal/domain"
	"github.com/na06081997-star/CRM_Project/backend/internal/service"
	"github.com/na06081997-star/CRM_Project/backend/internal/store"
)

// MCP over Streamable HTTP, stateless: every POST carries one JSON-RPC
// message and gets a JSON answer. No SSE stream is offered.

var mcpVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type mcpContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type mcpCallResult struct {
	Content []mcpContent `json:"content"`
	IsError bool         `json:"isError"`
}

func (s *Server) mcpHandler() http.Handler {
	limit := newRateLimiter(120, time.Minute)
	return recoverer(limit.middleware(http.HandlerFunc(s.serveMCP)))
}

func (s *Server) sameOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	o, err1 := url.Parse(origin)
	p, err2 := url.Parse(s.cfg.PublicURL)
	return err1 == nil && err2 == nil && p.Host != "" && strings.EqualFold(o.Scheme+"://"+o.Host, p.Scheme+"://"+p.Host)
}

func (s *Server) serveMCP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.sameOrigin(r.Header.Get("Origin")) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	secret, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	actor, tok, err := s.svc.AuthenticateMCP(r.Context(), strings.TrimSpace(secret), clientIP(r))
	if err != nil {
		if !errors.Is(err, domain.ErrUnauthorized) {
			slog.Error("mcp: authenticate", "err", err)
		}
		w.Header().Set("WWW-Authenticate", `Bearer realm="mcp"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req rpcRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil || req.JSONRPC != "2.0" || req.Method == "" {
		writeJSON(w, http.StatusBadRequest, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32600, Message: "invalid request"}})
		return
	}
	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	ctx := store.WithMCPToken(r.Context(), tok.ID)
	result, rerr := s.mcpDispatch(ctx, actor, tok, req)
	writeJSON(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result, Error: rerr})
}

func (s *Server) mcpDispatch(ctx context.Context, actor service.Actor, tok domain.MCPToken, req rpcRequest) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(req.Params, &p) //nolint:errcheck
		version := mcpVersions[0]
		if slices.Contains(mcpVersions, p.ProtocolVersion) {
			version = p.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "crm-kehila", "title": "CRM קהילה+", "version": s.build.Version},
			"instructions": fmt.Sprintf("CRM of a community center (Hebrew data). You act as %s (%s), token scope %q. "+
				"Dates are ISO 8601; times are Asia/Jerusalem unless an offset is given. Every call is audited.",
				actor.User.FullName, actor.User.Role, tok.Scope),
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		list := []map[string]any{}
		for _, t := range mcpTools {
			if t.Write && tok.Scope != domain.MCPFull {
				continue
			}
			list = append(list, map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.Schema,
				"annotations": map[string]any{"readOnlyHint": !t.Write, "destructiveHint": t.Write}})
		}
		return map[string]any{"tools": list}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{Code: -32602, Message: "invalid params"}
		}
		return s.mcpCall(ctx, actor, tok, p.Name, p.Arguments)
	}
	return nil, &rpcError{Code: -32601, Message: "method not found"}
}

func (s *Server) mcpCall(ctx context.Context, actor service.Actor, tok domain.MCPToken, name string, args json.RawMessage) (any, *rpcError) {
	i := slices.IndexFunc(mcpTools, func(t mcpTool) bool { return t.Name == name })
	if i < 0 {
		return nil, &rpcError{Code: -32602, Message: "unknown tool: " + name}
	}
	t := mcpTools[i]
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage("{}")
	}
	var out any
	var err error
	if t.Write && tok.Scope != domain.MCPFull {
		err = errReadOnlyToken
	} else {
		out, err = t.Run(ctx, s, actor, args)
	}
	s.auditMCPCall(ctx, actor, tok.ID, name, args, err)
	if err != nil {
		return mcpCallResult{Content: []mcpContent{{Type: "text", Text: s.mcpErrorText(name, err)}}, IsError: true}, nil
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, &rpcError{Code: -32603, Message: "internal error"}
	}
	return mcpCallResult{Content: []mcpContent{{Type: "text", Text: string(raw)}}}, nil
}

var errReadOnlyToken = errors.New("this token is read-only")

func (s *Server) auditMCPCall(ctx context.Context, actor service.Actor, tokenID uuid.UUID, name string, args json.RawMessage, callErr error) {
	data := map[string]any{"tool": name}
	if len(args) <= 2048 {
		data["args"] = args
	} else {
		data["args"] = string(args[:2048]) + "…"
	}
	if callErr != nil {
		data["error"] = callErr.Error()
	}
	if err := s.svc.Store().Audit(ctx, actor.ID(), "mcp", &tokenID, name, data); err != nil {
		slog.Error("mcp: audit", "tool", name, "err", err)
	}
}

func (s *Server) mcpErrorText(tool string, err error) string {
	var ve *domain.ValidationError
	var ce *domain.ConflictError
	var ae *domain.AuthError
	switch {
	case errors.Is(err, errReadOnlyToken), errors.Is(err, errBadRequest):
		return err.Error()
	case errors.As(err, &ae):
		return ae.Message
	case errors.As(err, &ve):
		raw, _ := json.Marshal(ve.Fields)
		return "validation failed: " + string(raw)
	case errors.As(err, &ce):
		raw, _ := json.Marshal(ce.Conflicts)
		return "conflicts with existing bookings: " + string(raw)
	case errors.Is(err, domain.ErrNotFound):
		return "not found"
	case errors.Is(err, domain.ErrForbidden):
		return "forbidden: the token's user lacks this permission"
	}
	slog.Error("mcp: tool failed", "tool", tool, "err", err)
	return "internal error"
}
