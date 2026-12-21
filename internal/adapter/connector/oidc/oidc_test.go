package oidc_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"dex-auth/internal/adapter/connector/oidc"
)

func TestOIDCConnectorDiscoveryCallbackAndRefresh(t *testing.T) {
	var upstreamURL string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"authorization_endpoint": upstreamURL + "/authorize",
				"token_endpoint":         upstreamURL + "/token",
				"userinfo_endpoint":      upstreamURL + "/userinfo",
			})
		case "/token":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"access_token":  "up-access-123",
				"refresh_token": "up-refresh-456",
				"token_type":    "Bearer",
			})
		case "/userinfo":
			if r.Header.Get("Authorization") != "Bearer up-access-123" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sub":                "google-uid-42",
				"email":              "dev@company.com",
				"email_verified":     true,
				"name":               "Dev User",
				"preferred_username": "devuser",
				"groups":             []string{"platform", "sre"},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	upstreamURL = upstream.URL

	conn, err := oidc.New(context.Background(), oidc.Config{
		ID:           "corp-oidc",
		Name:         "Corp OIDC",
		Issuer:       upstreamURL,
		ClientID:     "dex-client",
		ClientSecret: "dex-secret",
		RedirectURI:  "http://127.0.0.1:5556/callback",
	}, upstream.Client())
	if err != nil {
		t.Fatalf("oidc.New failed: %v", err)
	}

	loginURL, err := conn.LoginURL([]string{"openid", "email"}, "http://127.0.0.1:5556/callback", "state-1")
	if err != nil || loginURL == "" {
		t.Fatalf("LoginURL failed: url=%q err=%v", loginURL, err)
	}

	cbReq := httptest.NewRequest(http.MethodGet, "/callback?code=up-code-1&state=state-1", nil)
	identity, err := conn.HandleCallback([]string{"openid", "email", "groups"}, cbReq)
	if err != nil {
		t.Fatalf("HandleCallback failed: %v", err)
	}
	if identity.UserID != "google-uid-42" || identity.Email != "dev@company.com" || len(identity.Groups) != 2 {
		t.Fatalf("unexpected identity: %+v", identity)
	}

	refreshed, err := conn.Refresh(context.Background(), []string{"openid", "email", "groups"}, identity)
	if err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}
	if refreshed.UserID != "google-uid-42" {
		t.Fatalf("unexpected refreshed identity: %+v", refreshed)
	}
}
