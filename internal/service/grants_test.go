package service_test

import (
	"context"
	"testing"
	"time"

	"dex-auth/internal/adapter/connector"
	"dex-auth/internal/adapter/connector/local"
	"dex-auth/internal/adapter/storage/memory"
	"dex-auth/internal/crypto"
	"dex-auth/internal/domain"
	"dex-auth/internal/service"
)

func setupGrantsService(t *testing.T, clock *time.Time) (*service.AuthService, *memory.Store) {
	t.Helper()
	ctx := context.Background()
	store := memory.New()

	hash, err := crypto.HashPassword("p@ssword123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if err := store.CreatePassword(ctx, domain.Password{
		Email:    "alice@example.com",
		Hash:     hash,
		Username: "Alice",
		UserID:   "user-1",
	}); err != nil {
		t.Fatalf("create password: %v", err)
	}

	// Service A: Gateway allowed to use password + token-exchange grants with restricted scopes & permissions.
	if err := store.CreateClient(ctx, domain.Client{
		ID:                "gateway-service",
		Secret:            "gw-secret",
		Name:              "API Gateway",
		AllowedGrantTypes: []string{"password", "refresh_token", service.TokenExchangeGrantType},
		AllowedScopes:     []string{"openid", "email", "profile", "offline_access", "orders:read"},
		Permissions: map[string][]string{
			"user-1": {"orders:read", "orders:write"},
		},
	}); err != nil {
		t.Fatalf("create gateway client: %v", err)
	}

	// Service B: Billing service that trusts gateway-service for RFC 8693 token exchange.
	if err := store.CreateClient(ctx, domain.Client{
		ID:           "billing-service",
		Secret:       "bill-secret",
		Name:         "Billing Service",
		TrustedPeers: []string{"gateway-service"},
		AllowedScopes: []string{"openid", "billing:read"},
		Permissions: map[string][]string{
			"user-1": {"billing:read", "invoices:export"},
		},
	}); err != nil {
		t.Fatalf("create billing client: %v", err)
	}

	// Service C: Strict web client NOT allowed to use password grant.
	if err := store.CreateClient(ctx, domain.Client{
		ID:           "web-only",
		Secret:       "web-secret",
		Name:         "Web Only",
		RedirectURIs: []string{"http://localhost:3000/cb"},
	}); err != nil {
		t.Fatalf("create web-only client: %v", err)
	}

	reg := connector.NewRegistry()
	_ = reg.Register(local.New("local", "Local DB", store))

	svc, err := service.NewAuthService(ctx, service.Options{
		Issuer:              "http://127.0.0.1:5556",
		PasswordConnectorID: "local",
		Now:                 func() time.Time { return *clock },
	}, store, reg)
	if err != nil {
		t.Fatalf("NewAuthService: %v", err)
	}
	return svc, store
}

func TestPasswordGrantAndPerServicePermissions(t *testing.T) {
	now := time.Date(2026, 12, 21, 13, 0, 0, 0, time.UTC)
	svc, _ := setupGrantsService(t, &now)
	ctx := context.Background()

	// 1. Client without "password" in AllowedGrantTypes must be rejected.
	if _, err := svc.PasswordGrant(ctx, service.PasswordGrantInput{
		ClientID:     "web-only",
		ClientSecret: "web-secret",
		Username:     "alice@example.com",
		Password:     "p@ssword123",
		Scope:        "openid",
	}); err == nil {
		t.Fatal("expected web-only client to be rejected for password grant")
	}

	// 2. Requesting a disallowed scope must fail.
	if _, err := svc.PasswordGrant(ctx, service.PasswordGrantInput{
		ClientID:     "gateway-service",
		ClientSecret: "gw-secret",
		Username:     "alice@example.com",
		Password:     "p@ssword123",
		Scope:        "openid admin:delete_everything",
	}); err == nil {
		t.Fatal("expected disallowed scope to be rejected")
	}

	// 3. Valid password grant succeeds and embeds per-service permissions.
	tok, err := svc.PasswordGrant(ctx, service.PasswordGrantInput{
		ClientID:     "gateway-service",
		ClientSecret: "gw-secret",
		Username:     "alice@example.com",
		Password:     "p@ssword123",
		Scope:        "openid email orders:read",
	})
	if err != nil {
		t.Fatalf("PasswordGrant failed: %v", err)
	}

	info, err := svc.IntrospectToken(ctx, "gateway-service", "gw-secret", tok.AccessToken)
	if err != nil || !info.Active {
		t.Fatalf("expected active token, got info=%+v err=%v", info, err)
	}
	if len(info.Permissions) != 2 {
		t.Fatalf("expected 2 per-service permissions, got %v", info.Permissions)
	}
}

func TestTokenExchangeRFC8693AndTrustedPeers(t *testing.T) {
	now := time.Date(2026, 12, 21, 13, 30, 0, 0, time.UTC)
	svc, _ := setupGrantsService(t, &now)
	ctx := context.Background()

	// Obtain initial user access token at gateway-service.
	tok, err := svc.PasswordGrant(ctx, service.PasswordGrantInput{
		ClientID:     "gateway-service",
		ClientSecret: "gw-secret",
		Username:     "alice@example.com",
		Password:     "p@ssword123",
		Scope:        "openid email orders:read",
	})
	if err != nil {
		t.Fatalf("PasswordGrant: %v", err)
	}

	// 1. Exchange token for billing-service (trusted peer).
	exch, err := svc.TokenExchange(ctx, service.TokenExchangeInput{
		ClientID:     "gateway-service",
		ClientSecret: "gw-secret",
		SubjectToken: tok.AccessToken,
		Audience:     "billing-service",
		Scope:        "openid billing:read",
	})
	if err != nil {
		t.Fatalf("TokenExchange failed: %v", err)
	}
	if exch.IssuedTokenType != service.AccessTokenTypeURN || exch.AccessToken == "" {
		t.Fatalf("unexpected exchange response: %+v", exch)
	}

	// Verify delegated JWT claims: aud=billing-service, act.sub=gateway-service, billing permissions!
	claims, err := svc.VerifyActiveJWT(ctx, exch.AccessToken)
	if err != nil {
		t.Fatalf("VerifyActiveJWT failed: %v", err)
	}
	if claims["aud"] != "billing-service" {
		t.Fatalf("expected aud=billing-service, got %v", claims["aud"])
	}
	act, _ := claims["act"].(map[string]any)
	if act == nil || act["sub"] != "gateway-service" {
		t.Fatalf("expected RFC 8693 act.sub=gateway-service, got %v", claims["act"])
	}
	perms, _ := claims["permissions"].([]any)
	if len(perms) != 2 {
		t.Fatalf("expected billing-service permissions in delegated token, got %v", claims["permissions"])
	}

	// 2. Exchanging for an untrusted service (web-only) must fail.
	if _, err := svc.TokenExchange(ctx, service.TokenExchangeInput{
		ClientID:     "gateway-service",
		ClientSecret: "gw-secret",
		SubjectToken: tok.AccessToken,
		Audience:     "web-only",
	}); err == nil {
		t.Fatal("expected token exchange for untrusted peer to fail")
	}

	// 3. Revoking subject_token in Redis must block further token exchanges.
	_ = svc.RevokeToken(ctx, "gateway-service", "gw-secret", tok.AccessToken, "access_token")
	if _, err := svc.TokenExchange(ctx, service.TokenExchangeInput{
		ClientID:     "gateway-service",
		ClientSecret: "gw-secret",
		SubjectToken: tok.AccessToken,
		Audience:     "billing-service",
		Scope:        "openid billing:read",
	}); err == nil {
		t.Fatal("expected token exchange with revoked subject_token to fail")
	}
}
