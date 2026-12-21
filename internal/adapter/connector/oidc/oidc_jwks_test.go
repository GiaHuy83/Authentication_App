package oidc_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"dex-auth/internal/adapter/connector/oidc"
	"dex-auth/internal/crypto"
)

func TestOIDCConnectorVerifiesUpstreamJWKS(t *testing.T) {
	kid, priv, err := crypto.GenerateRSAKey()
	if err != nil {
		t.Fatalf("GenerateRSAKey: %v", err)
	}
	_, roguePriv, err := crypto.GenerateRSAKey()
	if err != nil {
		t.Fatalf("GenerateRSAKey rogue: %v", err)
	}

	var upstreamURL string
	var tokenToReturn string

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"authorization_endpoint": upstreamURL + "/authorize",
				"token_endpoint":         upstreamURL + "/token",
				"jwks_uri":               upstreamURL + "/keys",
			})
		case "/keys":
			_ = json.NewEncoder(w).Encode(crypto.JWKS{
				Keys: []crypto.JWK{crypto.PublicKeyToJWK(kid, &priv.PublicKey)},
			})
		case "/token":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"access_token": "up-access-1",
				"id_token":     tokenToReturn,
				"token_type":   "Bearer",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	upstreamURL = upstream.URL

	conn, err := oidc.New(context.Background(), oidc.Config{
		ID:           "verified-oidc",
		Name:         "Verified OIDC",
		Issuer:       upstreamURL,
		ClientID:     "my-dex-client",
		ClientSecret: "my-dex-secret",
		RedirectURI:  "http://127.0.0.1:5556/callback",
	}, upstream.Client())
	if err != nil {
		t.Fatalf("oidc.New: %v", err)
	}

	// 1. Valid RSA-signed upstream id_token must pass JWKS verification.
	validIDToken, err := crypto.SignRS256(kid, priv, map[string]any{
		"iss":            upstreamURL,
		"sub":            "verified-user-99",
		"aud":            "my-dex-client",
		"exp":            time.Now().Add(time.Hour).Unix(),
		"email":          "verified@company.com",
		"email_verified": true,
		"name":           "Verified User",
	})
	if err != nil {
		t.Fatalf("SignRS256: %v", err)
	}
	tokenToReturn = validIDToken

	req := httptest.NewRequest(http.MethodGet, "/callback?code=ok-code&state=st", nil)
	id, err := conn.HandleCallback([]string{"openid", "email"}, req)
	if err != nil {
		t.Fatalf("expected valid RS256 upstream id_token to succeed, got: %v", err)
	}
	if id.UserID != "verified-user-99" || id.Email != "verified@company.com" {
		t.Fatalf("unexpected identity: %+v", id)
	}

	// 2. Forged id_token signed by a rogue RSA key MUST be rejected!
	forgedIDToken, err := crypto.SignRS256(kid, roguePriv, map[string]any{
		"iss":   upstreamURL,
		"sub":   "admin-forged",
		"aud":   "my-dex-client",
		"exp":   time.Now().Add(time.Hour).Unix(),
		"email": "attacker@evil.com",
	})
	if err != nil {
		t.Fatalf("SignRS256 forged: %v", err)
	}
	tokenToReturn = forgedIDToken

	req2 := httptest.NewRequest(http.MethodGet, "/callback?code=bad-code&state=st", nil)
	if _, err := conn.HandleCallback([]string{"openid", "email"}, req2); err == nil {
		t.Fatal("expected forged upstream id_token to be rejected by JWKS verification")
	}
}
