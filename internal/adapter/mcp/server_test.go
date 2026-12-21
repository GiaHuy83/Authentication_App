package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dex-auth/internal/adapter/mcp"
)

func TestMCPServerStdioInitializeToolsAndSetupClient(t *testing.T) {
	// Fake Auth App backend
	authApp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/console/api/clients":
			if r.Header.Get("Authorization") != "Bearer test-admin" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":     "capstone-web",
				"secret": "generated-sec-99",
				"name":   "Capstone Web",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer authApp.Close()

	srv := mcp.NewServer(mcp.Config{
		BaseURL:    authApp.URL,
		AdminToken: "test-admin",
	}, authApp.Client())

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"setup_app_client","arguments":{"id":"capstone-web","name":"Capstone Web","redirect_uris":["http://localhost:3000/callback"],"connector_id":"google"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"generate_integration_snippet","arguments":{"framework":"nextjs","client_id":"capstone-web","connector_id":"google"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"resources/read","params":{"uri":"aegis://ai-guide"}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.ServeStdio(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("ServeStdio failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 JSON-RPC responses (notification skipped), got %d:\n%s", len(lines), out.String())
	}

	// Verify initialize response
	if !strings.Contains(lines[0], "aegis-auth-mcp") {
		t.Fatalf("unexpected initialize response: %s", lines[0])
	}
	// Verify tools/list contains setup_app_client
	if !strings.Contains(lines[1], "setup_app_client") || !strings.Contains(lines[1], "register_webhook") {
		t.Fatalf("missing expected tools in tools/list: %s", lines[1])
	}
	// Verify setup_app_client returned env_vars and connector_id=google
	if !strings.Contains(lines[2], "generated-sec-99") || !strings.Contains(lines[2], "connector_id=google") {
		t.Fatalf("unexpected setup_app_client response: %s", lines[2])
	}
	// Verify snippet generator
	if !strings.Contains(lines[3], "Auth.js / NextAuth") {
		t.Fatalf("unexpected snippet response: %s", lines[3])
	}
	// Verify resources/read
	if !strings.Contains(lines[4], "aegis://ai-guide") {
		t.Fatalf("unexpected resources/read response: %s", lines[4])
	}
}

func TestMCPServerStreamableHTTPTransport(t *testing.T) {
	srv := mcp.NewServer(mcp.Config{
		BaseURL:    "https://authentication-app-2grm.onrender.com",
		AdminToken: "secret-mcp-token",
	}, nil)

	// 1. Missing Bearer token -> 401 Unauthorized.
	req1 := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	rec1 := httptest.NewRecorder()
	srv.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec1.Code)
	}

	// 2. Valid Bearer token -> 200 OK with tool list.
	req2 := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req2.Header.Set("Authorization", "Bearer secret-mcp-token")
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || !strings.Contains(rec2.Body.String(), "setup_app_client") {
		t.Fatalf("expected 200 with tools, got code=%d body=%s", rec2.Code, rec2.Body.String())
	}
}
