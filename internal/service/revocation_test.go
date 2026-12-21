package service_test

import (
	"context"
	"testing"
	"time"

	"dex-auth/internal/domain"
	"dex-auth/internal/service"
)

func issueTestTokens(t *testing.T, svc *service.AuthService) domain.TokenResponse {
	t.Helper()
	ctx := context.Background()
	req, err := svc.StartAuth(ctx, service.StartAuthInput{
		ClientID:     "web-app",
		RedirectURI:  "http://localhost:5555/callback",
		ResponseType: "code",
		Scope:        "openid email profile offline_access",
		State:        "st1",
	})
	if err != nil {
		t.Fatalf("StartAuth: %v", err)
	}
	ok, err := svc.LoginWithPassword(ctx, req.ID, "local", "alice@example.com", "p@ssword123")
	if err != nil || !ok {
		t.Fatalf("LoginWithPassword: ok=%v err=%v", ok, err)
	}
	res, err := svc.ApproveAuth(ctx, req.ID, true)
	if err != nil {
		t.Fatalf("ApproveAuth: %v", err)
	}
	tok, err := svc.ExchangeAuthCode(ctx, service.ExchangeCodeInput{
		ClientID:     "web-app",
		ClientSecret: "super-secret",
		Code:         res.AuthCode,
		RedirectURI:  "http://localhost:5555/callback",
	})
	if err != nil {
		t.Fatalf("ExchangeAuthCode: %v", err)
	}
	return tok
}

func TestJWTBlacklistRevokeAndIntrospect(t *testing.T) {
	now := time.Date(2026, 12, 21, 13, 0, 0, 0, time.UTC)
	svc, _ := setupTestService(t, &now)
	ctx := context.Background()

	tok := issueTestTokens(t, svc)

	// 1. Before revocation: introspect is active and UserInfo succeeds.
	info, err := svc.IntrospectToken(ctx, "web-app", "super-secret", tok.AccessToken)
	if err != nil || !info.Active || info.Jti == "" {
		t.Fatalf("expected active access token with jti, got info=%+v err=%v", info, err)
	}
	if _, err := svc.UserInfo(ctx, tok.AccessToken); err != nil {
		t.Fatalf("expected UserInfo to succeed before revoke: %v", err)
	}

	// 2. Revoke access_token (RFC 7009) -> blacklists jti in RevocationStore.
	if err := svc.RevokeToken(ctx, "web-app", "super-secret", tok.AccessToken, "access_token"); err != nil {
		t.Fatalf("RevokeToken(access_token) failed: %v", err)
	}

	// 3. After revocation: introspect active=false and UserInfo rejected!
	info, err = svc.IntrospectToken(ctx, "web-app", "super-secret", tok.AccessToken)
	if err != nil || info.Active {
		t.Fatalf("expected revoked access token to be inactive, got info=%+v err=%v", info, err)
	}
	if _, err := svc.UserInfo(ctx, tok.AccessToken); err == nil {
		t.Fatal("expected UserInfo to fail for blacklisted JWT")
	}

	// 4. Revoke refresh_token -> subsequent refresh must fail.
	if err := svc.RevokeToken(ctx, "web-app", "super-secret", tok.RefreshToken, "refresh_token"); err != nil {
		t.Fatalf("RevokeToken(refresh_token) failed: %v", err)
	}
	if _, err := svc.RefreshTokens(ctx, service.RefreshInput{
		ClientID:     "web-app",
		ClientSecret: "super-secret",
		RefreshToken: tok.RefreshToken,
	}); err == nil {
		t.Fatal("expected RefreshTokens to fail after refresh token revocation")
	}
}

func TestGlobalLogoutRevokeAllUserSessions(t *testing.T) {
	now := time.Date(2026, 12, 21, 14, 0, 0, 0, time.UTC)
	svc, _ := setupTestService(t, &now)
	ctx := context.Background()

	// Issue two separate sessions (e.g. phone + laptop) for alice ("user-1").
	sess1 := issueTestTokens(t, svc)
	sess2 := issueTestTokens(t, svc)

	// Trigger global logout across all devices.
	revokedCount, err := svc.RevokeAllUserSessions(ctx, "user-1")
	if err != nil {
		t.Fatalf("RevokeAllUserSessions failed: %v", err)
	}
	if revokedCount < 2 {
		t.Fatalf("expected at least 2 revoked refresh tokens, got %d", revokedCount)
	}

	// Both existing access tokens must now be rejected via revoked_before cutoff.
	if _, err := svc.UserInfo(ctx, sess1.AccessToken); err == nil {
		t.Fatal("expected sess1 access token to be rejected after global logout")
	}
	if _, err := svc.UserInfo(ctx, sess2.AccessToken); err == nil {
		t.Fatal("expected sess2 access token to be rejected after global logout")
	}

	// Both refresh tokens must also be deleted.
	if _, err := svc.RefreshTokens(ctx, service.RefreshInput{
		ClientID: "web-app", ClientSecret: "super-secret", RefreshToken: sess1.RefreshToken,
	}); err == nil {
		t.Fatal("expected sess1 refresh token to fail after global logout")
	}
	if _, err := svc.RefreshTokens(ctx, service.RefreshInput{
		ClientID: "web-app", ClientSecret: "super-secret", RefreshToken: sess2.RefreshToken,
	}); err == nil {
		t.Fatal("expected sess2 refresh token to fail after global logout")
	}

	// A brand new login AFTER the cutoff timestamp must succeed!
	now = now.Add(2 * time.Second)
	sess3 := issueTestTokens(t, svc)
	if _, err := svc.UserInfo(ctx, sess3.AccessToken); err != nil {
		t.Fatalf("expected new session after global logout to succeed, got: %v", err)
	}
}
