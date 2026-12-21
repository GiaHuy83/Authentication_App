package httpadapter_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"dex-auth/internal/adapter/connector"
	"dex-auth/internal/adapter/connector/local"
	httpadapter "dex-auth/internal/adapter/http"
	"dex-auth/internal/adapter/storage/memory"
	"dex-auth/internal/crypto"
	"dex-auth/internal/domain"
	"dex-auth/internal/service"
)

func TestInboundWebhookVerifyForwardAuthAndPermissions(t *testing.T) {
	ctx := context.Background()
	store := memory.New()
	hash, _ := crypto.HashPassword("secret")
	_ = store.CreatePassword(ctx, domain.Password{
		Email: "alice@example.com", Hash: hash, Username: "Alice", UserID: "user-1",
	})
	_ = store.CreateClient(ctx, domain.Client{
		ID:                "orders-api",
		Secret:            "orders-secret",
		Name:              "Orders API",
		AllowedGrantTypes: []string{"password"},
		Permissions:       map[string][]string{"user-1": {"orders:read", "orders:write"}},
	})

	reg := connector.NewRegistry()
	_ = reg.Register(local.New("local", "Local", store))

	svc, err := service.NewAuthService(ctx, service.Options{
		Issuer:              "http://127.0.0.1:5556",
		PasswordConnectorID: "local",
	}, store, reg)
	if err != nil {
		t.Fatalf("NewAuthService: %v", err)
	}

	tok, err := svc.PasswordGrant(ctx, service.PasswordGrantInput{
		ClientID: "orders-api", ClientSecret: "orders-secret",
		Username: "alice@example.com", Password: "secret", Scope: "openid email",
	})
	if err != nil {
		t.Fatalf("PasswordGrant: %v", err)
	}

	srv := httpadapter.NewServer(svc, "Aegis Auth")

	// 1. Valid Bearer token + satisfied required_permission -> 200 OK + X-Auth-* headers.
	req := httptest.NewRequest(http.MethodGet, "/webhook/verify?required_permission=orders:read", nil)
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Auth-User-ID") != "user-1" || rec.Header().Get("X-Auth-Email") != "alice@example.com" {
		t.Fatalf("missing ForwardAuth headers: uid=%q email=%q", rec.Header().Get("X-Auth-User-ID"), rec.Header().Get("X-Auth-Email"))
	}

	// 2. Missing required permission -> 403 Forbidden.
	body, _ := json.Marshal(map[string]string{
		"token":               tok.AccessToken,
		"required_permission": "billing:delete",
	})
	req2 := httptest.NewRequest(http.MethodPost, "/webhook/verify", bytes.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for missing permission, got %d", rec2.Code)
	}

	// 3. Revoked token -> 401 Unauthorized.
	_ = svc.RevokeToken(ctx, "orders-api", "orders-secret", tok.AccessToken, "access_token")
	req3 := httptest.NewRequest(http.MethodGet, "/webhook/verify", nil)
	req3.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	rec3 := httptest.NewRecorder()
	srv.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for revoked token, got %d", rec3.Code)
	}
}
