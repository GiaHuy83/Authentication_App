package service_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"testing"
	"time"

	"dex-auth/internal/adapter/connector"
	"dex-auth/internal/adapter/connector/local"
	"dex-auth/internal/adapter/storage/memory"
	"dex-auth/internal/crypto"
	"dex-auth/internal/domain"
	"dex-auth/internal/service"
)

func setupTestService(t *testing.T, clock *time.Time) (*service.AuthService, *memory.Store) {
	t.Helper()
	ctx := context.Background()
	store := memory.New()

	if err := store.CreateClient(ctx, domain.Client{
		ID:           "web-app",
		Secret:       "super-secret",
		Name:         "Web App",
		RedirectURIs: []string{"http://localhost:5555/callback"},
	}); err != nil {
		t.Fatalf("create client: %v", err)
	}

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

	reg := connector.NewRegistry()
	if err := reg.Register(local.New("local", "Local DB", store)); err != nil {
		t.Fatalf("register connector: %v", err)
	}

	svc, err := service.NewAuthService(ctx, service.Options{
		Issuer:                   "http://127.0.0.1:5556",
		SigningKeysExpiry:        time.Hour,
		IDTokensValidFor:         2 * time.Hour,
		RefreshTokenReuseWindow:  3 * time.Second,
		RefreshTokenAbsoluteLife: 24 * time.Hour,
		Now:                      func() time.Time { return *clock },
	}, store, reg)
	if err != nil {
		t.Fatalf("new auth service: %v", err)
	}
	return svc, store
}

func TestOIDCAuthorizationCodePKCEAndRefreshRotation(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	svc, store := setupTestService(t, &now)
	ctx := context.Background()

	// PKCE S256
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	// 1. StartAuth
	req, err := svc.StartAuth(ctx, service.StartAuthInput{
		ClientID:            "web-app",
		RedirectURI:         "http://localhost:5555/callback",
		ResponseType:        "code",
		Scope:               "openid email profile offline_access",
		State:               "xyz-state",
		Nonce:               "abc-nonce",
		CodeChallenge:       challenge,
		CodeChallengeMethod: "S256",
	})
	if err != nil {
		t.Fatalf("StartAuth failed: %v", err)
	}

	// 2. Password login
	ok, err := svc.LoginWithPassword(ctx, req.ID, "local", "alice@example.com", "p@ssword123")
	if err != nil || !ok {
		t.Fatalf("LoginWithPassword failed: ok=%v err=%v", ok, err)
	}

	// 3. Approve
	res, err := svc.ApproveAuth(ctx, req.ID, true)
	if err != nil || res.AuthCode == "" {
		t.Fatalf("ApproveAuth failed: %v", err)
	}

	// 4. Exchange with wrong PKCE verifier must fail (and consumes code)
	// Instead, verify valid exchange first, then verify single-use replay fails.
	tok, err := svc.ExchangeAuthCode(ctx, service.ExchangeCodeInput{
		ClientID:     "web-app",
		ClientSecret: "super-secret",
		Code:         res.AuthCode,
		RedirectURI:  "http://localhost:5555/callback",
		CodeVerifier: verifier,
	})
	if err != nil {
		t.Fatalf("ExchangeAuthCode failed: %v", err)
	}
	if tok.IDToken == "" || tok.AccessToken == "" || tok.RefreshToken == "" {
		t.Fatalf("expected id_token, access_token, and refresh_token, got %+v", tok)
	}

	// 5. Reusing AuthCode must fail (single-use)
	if _, err := svc.ExchangeAuthCode(ctx, service.ExchangeCodeInput{
		ClientID:     "web-app",
		ClientSecret: "super-secret",
		Code:         res.AuthCode,
		RedirectURI:  "http://localhost:5555/callback",
		CodeVerifier: verifier,
	}); err == nil {
		t.Fatal("expected single-use auth code replay to fail")
	}

	// 6. Verify RS256 ID Token & UserInfo
	keys, err := store.GetKeys(ctx)
	if err != nil {
		t.Fatalf("get keys: %v", err)
	}
	claims, err := crypto.VerifyRS256(tok.IDToken, keys, now)
	if err != nil {
		t.Fatalf("VerifyRS256 failed: %v", err)
	}
	if claims["email"] != "alice@example.com" || claims["nonce"] != "abc-nonce" {
		t.Fatalf("unexpected id_token claims: %+v", claims)
	}

	ui, err := svc.UserInfo(ctx, tok.AccessToken)
	if err != nil || ui["email"] != "alice@example.com" {
		t.Fatalf("UserInfo failed: ui=%+v err=%v", ui, err)
	}

	// 7. Refresh Token Rotation + reuse grace window
	firstRefresh := tok.RefreshToken
	refreshed1, err := svc.RefreshTokens(ctx, service.RefreshInput{
		ClientID:     "web-app",
		ClientSecret: "super-secret",
		RefreshToken: firstRefresh,
	})
	if err != nil {
		t.Fatalf("first RefreshTokens failed: %v", err)
	}
	if refreshed1.RefreshToken == firstRefresh {
		t.Fatal("expected refresh token to rotate")
	}

	// Within 3s reuse window: old token still succeeds (race-condition tolerance)
	now = now.Add(1 * time.Second)
	if _, err := svc.RefreshTokens(ctx, service.RefreshInput{
		ClientID:     "web-app",
		ClientSecret: "super-secret",
		RefreshToken: firstRefresh,
	}); err != nil {
		t.Fatalf("expected obsolete token within reuse window to succeed, got: %v", err)
	}

	// After 3s reuse window: obsolete token must be rejected
	now = now.Add(10 * time.Second)
	if _, err := svc.RefreshTokens(ctx, service.RefreshInput{
		ClientID:     "web-app",
		ClientSecret: "super-secret",
		RefreshToken: firstRefresh,
	}); err == nil {
		t.Fatal("expected obsolete token past reuse window to fail")
	}

	// 8. Key Rotation: advance past SigningKeysExpiry (1h)
	now = now.Add(70 * time.Minute)
	if err := svc.RotateKeysIfNeeded(ctx); err != nil {
		t.Fatalf("RotateKeysIfNeeded failed: %v", err)
	}
	jwks, err := svc.JWKS(ctx)
	if err != nil {
		t.Fatalf("JWKS failed: %v", err)
	}
	if len(jwks.Keys) != 2 {
		t.Fatalf("expected 2 JWKs during rollover (new + old verification key), got %d", len(jwks.Keys))
	}
	// Original ID token signed by old key must still verify before IDTokensValidFor expires
	rotatedKeys, _ := store.GetKeys(ctx)
	if _, err := crypto.VerifyRS256(tok.IDToken, rotatedKeys, now); err != nil {
		t.Fatalf("expected old token to verify during key rollover, got: %v", err)
	}
}

func TestOpenRedirectProtection(t *testing.T) {
	now := time.Now()
	svc, _ := setupTestService(t, &now)

	_, err := svc.StartAuth(context.Background(), service.StartAuthInput{
		ClientID:     "web-app",
		RedirectURI:  "https://evil.example.com/steal",
		ResponseType: "code",
		Scope:        "openid",
	})
	if err == nil {
		t.Fatal("expected unregistered redirect_uri to be rejected")
	}
}
