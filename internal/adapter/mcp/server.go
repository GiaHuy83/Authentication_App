package mcp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const protocolVersion = "2024-11-05"

// Config configures the MCP server's connection to the running Auth App.
type Config struct {
	BaseURL    string // e.g. "https://authentication-app-2grm.onrender.com"
	AdminToken string // Bearer token for /console/api/*
	GuidePath  string // optional path to AI_GUIDE.md for resources/read
}

// Server implements a Model Context Protocol (MCP) JSON-RPC 2.0 server over stdio
// so AI Agents can automatically onboard external apps to this Auth App.
type Server struct {
	cfg        Config
	httpClient *http.Client
}

// NewServer creates an MCP Server targeting cfg.BaseURL.
func NewServer(cfg Config, httpClient *http.Client) *Server {
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.BaseURL == "" {
		cfg.BaseURL = "http://127.0.0.1:5556"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &Server{
		cfg:        cfg,
		httpClient: httpClient,
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// NewInProcessClient returns an *http.Client that dispatches requests directly
// to an in-process http.Handler (zero network overhead, works reliably on Render/Docker).
func NewInProcessClient(handler http.Handler) *http.Client {
	return &http.Client{
		Transport: inProcessRoundTripper{handler: handler},
	}
}

type inProcessRoundTripper struct {
	handler http.Handler
}

func (rt inProcessRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := &inMemResponseWriter{
		header: make(http.Header),
		code:   http.StatusOK,
	}
	r2 := req.Clone(req.Context())
	r2.RequestURI = req.URL.RequestURI()
	rt.handler.ServeHTTP(rec, r2)
	return &http.Response{
		StatusCode: rec.code,
		Status:     fmt.Sprintf("%d %s", rec.code, http.StatusText(rec.code)),
		Header:     rec.header,
		Body:       io.NopCloser(bytes.NewReader(rec.body.Bytes())),
		Request:    req,
	}, nil
}

type inMemResponseWriter struct {
	header http.Header
	body   bytes.Buffer
	code   int
}

func (w *inMemResponseWriter) Header() http.Header         { return w.header }
func (w *inMemResponseWriter) WriteHeader(statusCode int)  { w.code = statusCode }
func (w *inMemResponseWriter) Write(b []byte) (int, error) { return w.body.Write(b) }

// ServeHTTP exposes the MCP server over Streamable HTTP transport (POST /mcp)
// so AI Agents can connect directly to Render without building a local binary.
// Protected by Bearer AdminToken when cfg.AdminToken is set.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.cfg.AdminToken != "" {
		const prefix = "Bearer "
		hdr := r.Header.Get("Authorization")
		if !strings.HasPrefix(hdr, prefix) || subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(hdr, prefix)), []byte(s.cfg.AdminToken)) != 1 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
	}

	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"name":            "aegis-auth-mcp",
			"protocolVersion": protocolVersion,
			"transport":       "streamable-http",
			"endpoint":        s.cfg.BaseURL + "/mcp",
		})
		return
	}

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req rpcRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
		})
		return
	}

	// JSON-RPC notification (no id): acknowledge with 202 Accepted.
	if len(req.ID) == 0 || string(req.ID) == "null" {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	resp := s.HandleRequest(r.Context(), req)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

// ServeStdio reads newline-delimited JSON-RPC 2.0 requests from r and writes responses to w.
func (s *Server) ServeStdio(ctx context.Context, r io.Reader, w io.Writer) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(w)

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
			})
			continue
		}

		// JSON-RPC notifications (no id) require no response.
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}

		resp := s.HandleRequest(ctx, req)
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

// HandleRequest dispatches a single MCP JSON-RPC request.
func (s *Server) HandleRequest(ctx context.Context, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": protocolVersion,
				"capabilities": map[string]any{
					"tools":     map[string]any{},
					"resources": map[string]any{},
				},
				"serverInfo": map[string]string{
					"name":    "aegis-auth-mcp",
					"version": "1.0.0",
				},
			},
		}

	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}

	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": toolDefinitions()},
		}

	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid params"}}
		}
		text, isErr := s.callTool(ctx, params.Name, params.Arguments)
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]string{
					{"type": "text", "text": text},
				},
				"isError": isErr,
			},
		}

	case "resources/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"resources": []map[string]string{
					{
						"uri":         "aegis://ai-guide",
						"name":        "Aegis/Dex Auth Integration Guide",
						"description": "Complete OIDC, PKCE, Webhook, RBAC, and Token Exchange integration reference",
						"mimeType":    "text/markdown",
					},
				},
			},
		}

	case "resources/read":
		var params struct {
			URI string `json:"uri"`
		}
		_ = json.Unmarshal(req.Params, &params)
		if params.URI != "aegis://ai-guide" {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "unknown resource uri"}}
		}
		content := s.readGuide()
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"contents": []map[string]string{
					{
						"uri":      "aegis://ai-guide",
						"mimeType": "text/markdown",
						"text":     content,
					},
				},
			},
		}

	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		}
	}
}

func (s *Server) readGuide() string {
	if s.cfg.GuidePath != "" {
		if raw, err := os.ReadFile(s.cfg.GuidePath); err == nil {
			return string(raw)
		}
	}
	return fmt.Sprintf("# Auth Server\nIssuer: %s\nDiscovery: %s/.well-known/openid-configuration\nVerify Webhook: %s/webhook/verify\n", s.cfg.BaseURL, s.cfg.BaseURL, s.cfg.BaseURL)
}

func (s *Server) callTool(ctx context.Context, name string, rawArgs json.RawMessage) (string, bool) {
	switch name {
	case "get_oidc_discovery":
		body, err := s.doHTTP(ctx, http.MethodGet, "/.well-known/openid-configuration", false, nil)
		if err != nil {
			return err.Error(), true
		}
		return body, false

	case "setup_app_client":
		var args struct {
			ID                string              `json:"id"`
			Name              string              `json:"name"`
			RedirectURIs      []string            `json:"redirect_uris"`
			Public            bool                `json:"public"`
			AllowedGrantTypes []string            `json:"allowed_grant_types"`
			AllowedScopes     []string            `json:"allowed_scopes"`
			TrustedPeers      []string            `json:"trusted_peers"`
			Permissions       map[string][]string `json:"permissions"`
			ConnectorID       string              `json:"connector_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return "invalid arguments: " + err.Error(), true
		}
		body, err := s.doHTTP(ctx, http.MethodPost, "/console/api/clients", true, map[string]any{
			"id":                  args.ID,
			"name":                args.Name,
			"redirect_uris":       args.RedirectURIs,
			"public":              args.Public,
			"allowed_grant_types": args.AllowedGrantTypes,
			"allowed_scopes":      args.AllowedScopes,
			"trusted_peers":       args.TrustedPeers,
			"permissions":         args.Permissions,
		})
		if err != nil {
			return err.Error(), true
		}
		var created map[string]any
		_ = json.Unmarshal([]byte(body), &created)
		cid, _ := created["id"].(string)
		csec, _ := created["secret"].(string)
		firstRedirect := ""
		if len(args.RedirectURIs) > 0 {
			firstRedirect = args.RedirectURIs[0]
		}
		authURL := fmt.Sprintf("%s/auth?client_id=%s&redirect_uri=%s&response_type=code&scope=openid+email+profile+offline_access",
			s.cfg.BaseURL, url.QueryEscape(cid), url.QueryEscape(firstRedirect))
		if args.ConnectorID != "" {
			authURL += "&connector_id=" + url.QueryEscape(args.ConnectorID)
		}
		out, _ := json.MarshalIndent(map[string]any{
			"client": created,
			"env_vars": map[string]string{
				"AUTH_ISSUER":       s.cfg.BaseURL,
				"AUTH_CLIENT_ID":    cid,
				"AUTH_CLIENT_SECRET": csec,
				"AUTH_REDIRECT_URI": firstRedirect,
				"AUTH_VERIFY_URL":   s.cfg.BaseURL + "/webhook/verify",
			},
			"sample_authorize_url": authURL,
		}, "", "  ")
		return string(out), false

	case "list_clients":
		body, err := s.doHTTP(ctx, http.MethodGet, "/console/api/clients", true, nil)
		if err != nil {
			return err.Error(), true
		}
		return body, false

	case "delete_client":
		var args struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || args.ID == "" {
			return "id is required", true
		}
		if _, err := s.doHTTP(ctx, http.MethodDelete, "/console/api/clients/"+url.PathEscape(args.ID), true, nil); err != nil {
			return err.Error(), true
		}
		return fmt.Sprintf(`{"deleted":true,"id":%q}`, args.ID), false

	case "get_service_permissions":
		var args struct {
			ClientID string `json:"client_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || args.ClientID == "" {
			return "client_id is required", true
		}
		body, err := s.doHTTP(ctx, http.MethodGet, "/console/api/clients/"+url.PathEscape(args.ClientID), true, nil)
		if err != nil {
			return err.Error(), true
		}
		return body, false

	case "configure_service_permissions":
		var args struct {
			ClientID          string              `json:"client_id"`
			AllowedGrantTypes []string            `json:"allowed_grant_types,omitempty"`
			AllowedScopes     []string            `json:"allowed_scopes,omitempty"`
			TrustedPeers      []string            `json:"trusted_peers,omitempty"`
			RolePermissions   map[string][]string `json:"role_permissions,omitempty"` // role name -> permissions (normalized to "group:<role>" unless "*" or already prefixed)
			Permissions       map[string][]string `json:"permissions,omitempty"`      // raw subject (userID / "group:<role>" / "*") -> permissions
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || args.ClientID == "" {
			return "client_id is required", true
		}
		mergedPerms := make(map[string][]string)
		for k, v := range args.Permissions {
			mergedPerms[k] = v
		}
		for role, perms := range args.RolePermissions {
			key := role
			if role != "*" && !strings.HasPrefix(role, "group:") {
				key = "group:" + role
			}
			mergedPerms[key] = perms
		}
		patch := map[string]any{}
		if args.AllowedGrantTypes != nil {
			patch["allowed_grant_types"] = args.AllowedGrantTypes
		}
		if args.AllowedScopes != nil {
			patch["allowed_scopes"] = args.AllowedScopes
		}
		if args.TrustedPeers != nil {
			patch["trusted_peers"] = args.TrustedPeers
		}
		if len(mergedPerms) > 0 {
			patch["permissions"] = mergedPerms
		}
		body, err := s.doHTTP(ctx, http.MethodPut, "/console/api/clients/"+url.PathEscape(args.ClientID), true, patch)
		if err != nil {
			return err.Error(), true
		}
		return body, false

	case "create_local_user":
		var args struct {
			Email    string `json:"email"`
			Username string `json:"username"`
			Password string `json:"password"`
			UserID   string `json:"user_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return "invalid arguments: " + err.Error(), true
		}
		body, err := s.doHTTP(ctx, http.MethodPost, "/console/api/passwords", true, args)
		if err != nil {
			return err.Error(), true
		}
		return body, false

	case "configure_connector":
		var args struct {
			Type         string   `json:"type"` // google | github | facebook | oidc
			ID           string   `json:"id"`
			Name         string   `json:"name"`
			ClientID     string   `json:"client_id"`
			ClientSecret string   `json:"client_secret"`
			Issuer       string   `json:"issuer"`
			Scopes       []string `json:"scopes"`
			LoadOrgs     bool     `json:"load_orgs"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return "invalid arguments: " + err.Error(), true
		}
		if args.ID == "" {
			args.ID = args.Type
		}
		cfgMap := map[string]any{
			"client_id":     args.ClientID,
			"client_secret": args.ClientSecret,
			"redirect_uri":  s.cfg.BaseURL + "/callback",
		}
		if args.Issuer != "" {
			cfgMap["issuer"] = args.Issuer
		}
		if len(args.Scopes) > 0 {
			cfgMap["scopes"] = args.Scopes
		}
		if args.LoadOrgs {
			cfgMap["load_orgs"] = true
		}
		body, err := s.doHTTP(ctx, http.MethodPost, "/console/api/connectors", true, map[string]any{
			"type":   args.Type,
			"id":     args.ID,
			"name":   args.Name,
			"config": cfgMap,
		})
		if err != nil {
			return err.Error(), true
		}
		return body + "\nNOTE: Add " + s.cfg.BaseURL + "/callback to your upstream provider's Authorized Redirect URIs.", false

	case "register_webhook":
		var args struct {
			ID     string   `json:"id"`
			URL    string   `json:"url"`
			Secret string   `json:"secret"`
			Events []string `json:"events"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return "invalid arguments: " + err.Error(), true
		}
		if len(args.Events) == 0 {
			args.Events = []string{"*"}
		}
		body, err := s.doHTTP(ctx, http.MethodPost, "/console/api/webhooks", true, args)
		if err != nil {
			return err.Error(), true
		}
		return body, false

	case "verify_token":
		var args struct {
			Token              string `json:"token"`
			RequiredPermission string `json:"required_permission"`
			RequiredScope      string `json:"required_scope"`
			RequiredAudience   string `json:"required_audience"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || args.Token == "" {
			return "token is required", true
		}
		body, err := s.doHTTP(ctx, http.MethodPost, "/webhook/verify", false, args)
		if err != nil {
			return err.Error(), true
		}
		return body, false

	case "generate_integration_snippet":
		var args struct {
			Framework   string `json:"framework"` // nextjs | express | go | fastapi | nginx
			ClientID    string `json:"client_id"`
			RedirectURI string `json:"redirect_uri"`
			ConnectorID string `json:"connector_id"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return "invalid arguments: " + err.Error(), true
		}
		return buildSnippet(s.cfg.BaseURL, args.Framework, args.ClientID, args.RedirectURI, args.ConnectorID), false

	default:
		return "unknown tool: " + name, true
	}
}

func (s *Server) doHTTP(ctx context.Context, method, path string, useAdmin bool, payload any) (string, error) {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return "", err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.cfg.BaseURL+path, bodyReader)
	if err != nil {
		return "", err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if useAdmin && s.cfg.AdminToken != "" {
		req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d from %s: %s", resp.StatusCode, path, strings.TrimSpace(string(rawResp)))
	}
	return string(rawResp), nil
}

func buildSnippet(issuer, framework, clientID, redirectURI, connectorID string) string {
	if clientID == "" {
		clientID = "my-app"
	}
	if redirectURI == "" {
		redirectURI = "http://localhost:3000/api/auth/callback"
	}
	extraParam := ""
	if connectorID != "" {
		extraParam = fmt.Sprintf(`connector_id: "%s",`, connectorID)
	}
	switch strings.ToLower(strings.TrimSpace(framework)) {
	case "nextjs", "nextauth", "authjs":
		return fmt.Sprintf(`// Auth.js / NextAuth custom OIDC provider
{
  id: "aegis-auth",
  name: "Sign in",
  type: "oidc",
  issuer: "%s",
  clientId: process.env.AUTH_CLIENT_ID, // %s
  clientSecret: process.env.AUTH_CLIENT_SECRET,
  authorization: { params: { scope: "openid email profile offline_access", %s } },
}`, issuer, clientID, extraParam)

	case "express", "node", "nodejs":
		return fmt.Sprintf(`// Express middleware verifying Bearer token via Inbound Webhook (/webhook/verify)
export function requireAuth(requiredPermission = "") {
  return async (req, res, next) => {
    const auth = req.headers.authorization || "";
    const r = await fetch("%s/webhook/verify" + (requiredPermission ? "?required_permission=" + encodeURIComponent(requiredPermission) : ""), {
      headers: { Authorization: auth },
    });
    if (!r.ok) return res.status(r.status).json(await r.json());
    req.user = await r.json();
    next();
  };
}`, issuer)

	case "fastapi", "python":
		return fmt.Sprintf(`# FastAPI dependency calling Inbound Webhook (/webhook/verify)
import httpx
from fastapi import Depends, HTTPException, Request

async def require_auth(request: Request, required_permission: str = ""):
    auth = request.headers.get("Authorization", "")
    async with httpx.AsyncClient() as client:
        r = await client.get("%s/webhook/verify", params={"required_permission": required_permission}, headers={"Authorization": auth})
    if r.status_code != 200:
        raise HTTPException(status_code=r.status_code, detail=r.json())
    return r.json()`, issuer)

	case "nginx":
		return fmt.Sprintf(`# Nginx auth_request integration
location = /_auth {
    internal;
    proxy_pass %s/webhook/verify?required_permission=orders:read;
    proxy_pass_request_body off;
    proxy_set_header Content-Length "";
    proxy_set_header Authorization $http_authorization;
}
location /api/ {
    auth_request /_auth;
    auth_request_set $auth_uid $upstream_http_x_auth_user_id;
    auth_request_set $auth_email $upstream_http_x_auth_email;
    proxy_set_header X-Auth-User-ID $auth_uid;
    proxy_set_header X-Auth-Email $auth_email;
    proxy_pass http://backend:8080;
}`, issuer)

	default:
		return fmt.Sprintf(`// Generic OIDC Settings
Issuer:       %s
Discovery:    %s/.well-known/openid-configuration
ClientID:     %s
RedirectURI:  %s
VerifyURL:    %s/webhook/verify`, issuer, issuer, clientID, redirectURI, issuer)
	}
}

func toolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "get_oidc_discovery",
			"description": "Fetch live OIDC discovery metadata (issuer, auth, token, jwks, revoke, introspect endpoints) from the Auth App.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "setup_app_client",
			"description": "Register a new external app as an OAuth2/OIDC Client with redirect URIs, allowed grant types, scopes, and per-service RBAC permissions; returns client_id, client_secret, .env vars, and authorize URL.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"name", "redirect_uris"},
				"properties": map[string]any{
					"id":                  map[string]any{"type": "string", "description": "Optional client_id (auto-generated if omitted)"},
					"name":                map[string]any{"type": "string", "description": "Human-readable app name"},
					"redirect_uris":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Allowed OAuth2 callback URLs"},
					"public":              map[string]any{"type": "boolean", "description": "True for SPA/Mobile/CLI (uses PKCE, no client_secret)"},
					"allowed_grant_types": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"allowed_scopes":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"trusted_peers":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"permissions":         map[string]any{"type": "object", "description": "Per-service RBAC map of userID/group/'*' to permission strings"},
					"connector_id":        map[string]any{"type": "string", "description": "Optional connector_id (e.g. 'google') to pre-fill sample authorize URL"},
				},
			},
		},
		{
			"name":        "list_clients",
			"description": "List all registered OAuth2/OIDC clients on the Auth App.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "delete_client",
			"description": "Delete an OAuth2/OIDC client by client_id.",
			"inputSchema": map[string]any{
				"type":       "object",
				"required":   []string{"id"},
				"properties": map[string]any{"id": map[string]any{"type": "string"}},
			},
		},
		{
			"name":        "get_service_permissions",
			"description": "Inspect a registered service/client's current allowed_grant_types, allowed_scopes, trusted_peers, and RBAC role permissions.",
			"inputSchema": map[string]any{
				"type":       "object",
				"required":   []string{"client_id"},
				"properties": map[string]any{"client_id": map[string]any{"type": "string"}},
			},
		},
		{
			"name":        "configure_service_permissions",
			"description": "Sync roles, fine-grained RBAC permissions, allowed_grant_types, allowed_scopes, and trusted_peers discovered from a developer's codebase into an OAuth2 client/service.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"client_id"},
				"properties": map[string]any{
					"client_id":           map[string]any{"type": "string", "description": "Target OAuth2 client/service ID"},
					"allowed_grant_types": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "e.g. ['authorization_code','refresh_token','password','urn:ietf:params:oauth:grant-type:token-exchange']"},
					"allowed_scopes":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Restrict allowed OAuth scopes for this service"},
					"trusted_peers":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Client IDs allowed to exchange tokens targeting this service"},
					"role_permissions":    map[string]any{"type": "object", "description": "Map of role name -> permission list (e.g. {'admin': ['orders:read','orders:write'], 'customer': ['orders:read']})"},
					"permissions":         map[string]any{"type": "object", "description": "Raw RBAC map of user_id / 'group:<role>' / '*' -> permission list"},
				},
			},
		},
		{
			"name":        "create_local_user",
			"description": "Create a local email/password user account on the Auth App.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"email", "password"},
				"properties": map[string]any{
					"email":    map[string]any{"type": "string"},
					"username": map[string]any{"type": "string"},
					"password": map[string]any{"type": "string"},
					"user_id":  map[string]any{"type": "string"},
				},
			},
		},
		{
			"name":        "configure_connector",
			"description": "Dynamically register an upstream social/OIDC identity provider (google, github, facebook, oidc) on the Auth App.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"type", "client_id", "client_secret"},
				"properties": map[string]any{
					"type":          map[string]any{"type": "string", "enum": []string{"google", "github", "facebook", "oidc"}},
					"id":            map[string]any{"type": "string"},
					"name":          map[string]any{"type": "string"},
					"client_id":     map[string]any{"type": "string"},
					"client_secret": map[string]any{"type": "string"},
					"issuer":        map[string]any{"type": "string", "description": "Required for generic oidc connector"},
					"scopes":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"load_orgs":     map[string]any{"type": "boolean", "description": "GitHub only: load orgs into groups claim"},
				},
			},
		},
		{
			"name":        "register_webhook",
			"description": "Register an external app's URL to receive HMAC-SHA256 signed auth events (auth.login.success, token.issued, token.revoked, session.global_logout).",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"url"},
				"properties": map[string]any{
					"id":     map[string]any{"type": "string"},
					"url":    map[string]any{"type": "string"},
					"secret": map[string]any{"type": "string"},
					"events": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				},
			},
		},
		{
			"name":        "verify_token",
			"description": "Verify an access token against /webhook/verify (checks RS256, expiry, Redis blacklist, global logout, and optional required_permission).",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"token"},
				"properties": map[string]any{
					"token":               map[string]any{"type": "string"},
					"required_permission": map[string]any{"type": "string"},
					"required_scope":      map[string]any{"type": "string"},
					"required_audience":   map[string]any{"type": "string"},
				},
			},
		},
		{
			"name":        "generate_integration_snippet",
			"description": "Generate ready-to-paste integration code for an external app (nextjs, express, fastapi, nginx, or generic).",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"framework"},
				"properties": map[string]any{
					"framework":    map[string]any{"type": "string", "enum": []string{"nextjs", "express", "fastapi", "nginx", "generic"}},
					"client_id":    map[string]any{"type": "string"},
					"redirect_uri": map[string]any{"type": "string"},
					"connector_id": map[string]any{"type": "string"},
				},
			},
		},
	}
}
