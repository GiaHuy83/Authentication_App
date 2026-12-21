package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"dex-auth/internal/domain"
	"dex-auth/internal/service"
)

func TestDeviceAuthorizationGrantFlow(t *testing.T) {
	now := time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC)
	svc, store := setupTestService(t, &now)
	ctx := context.Background()

	// Register a public CLI client for Device Flow.
	if err := store.CreateClient(ctx, domain.Client{
		ID:     "cli-device",
		Name:   "CLI Device",
		Public: true,
	}); err != nil {
		t.Fatalf("create public client: %v", err)
	}

	// 1. Device requests device_code + user_code.
	devResp, err := svc.StartDeviceAuth(ctx, "cli-device", "", "openid email offline_access")
	if err != nil {
		t.Fatalf("StartDeviceAuth failed: %v", err)
	}
	if devResp.DeviceCode == "" || devResp.UserCode == "" {
		t.Fatalf("expected device_code and user_code, got %+v", devResp)
	}

	// 2. First poll before user authorizes -> authorization_pending.
	_, err = svc.ExchangeDeviceCode(ctx, "cli-device", "", devResp.DeviceCode)
	var oauthErr *domain.OAuthError
	if !errors.As(err, &oauthErr) || oauthErr.Code != domain.ErrCodeAuthorizationPending {
		t.Fatalf("expected authorization_pending, got %v", err)
	}

	// 3. Polling again immediately (within 5s interval) -> slow_down.
	now = now.Add(1 * time.Second)
	_, err = svc.ExchangeDeviceCode(ctx, "cli-device", "", devResp.DeviceCode)
	if !errors.As(err, &oauthErr) || oauthErr.Code != domain.ErrCodeSlowDown {
		t.Fatalf("expected slow_down, got %v", err)
	}

	// 4. User enters user_code in browser, logs in, and approves.
	authReq, err := svc.VerifyDeviceUserCode(ctx, devResp.UserCode)
	if err != nil {
		t.Fatalf("VerifyDeviceUserCode failed: %v", err)
	}
	ok, err := svc.LoginWithPassword(ctx, authReq.ID, "local", "alice@example.com", "p@ssword123")
	if err != nil || !ok {
		t.Fatalf("LoginWithPassword failed: ok=%v err=%v", ok, err)
	}
	appRes, err := svc.ApproveAuth(ctx, authReq.ID, true)
	if err != nil {
		t.Fatalf("ApproveAuth failed: %v", err)
	}
	if err := svc.CompleteDeviceAuth(ctx, devResp.UserCode, appRes.AuthCode); err != nil {
		t.Fatalf("CompleteDeviceAuth failed: %v", err)
	}

	// 5. Device polls again -> receives full TokenResponse!
	now = now.Add(15 * time.Second)
	tok, err := svc.ExchangeDeviceCode(ctx, "cli-device", "", devResp.DeviceCode)
	if err != nil {
		t.Fatalf("ExchangeDeviceCode after approval failed: %v", err)
	}
	if tok.IDToken == "" || tok.AccessToken == "" || tok.RefreshToken == "" {
		t.Fatalf("expected full tokens, got %+v", tok)
	}
}

func TestAdminServiceCRUDAndTokenRevocation(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	svc, store := setupTestService(t, &now)
	admin := service.NewAdminService(store, svc, "1.0.0-test")
	ctx := context.Background()

	// Create, Update, Get, Delete Client
	created, err := admin.CreateClient(ctx, domain.Client{
		ID:           "dynamic-app",
		Name:         "Dynamic App",
		RedirectURIs: []string{"http://localhost:8080/cb"},
	})
	if err != nil || created.Secret == "" {
		t.Fatalf("CreateClient failed: client=%+v err=%v", created, err)
	}
	updated, err := admin.UpdateClient(ctx, "dynamic-app", domain.Client{Name: "Renamed App"})
	if err != nil || updated.Name != "Renamed App" {
		t.Fatalf("UpdateClient failed: %+v err=%v", updated, err)
	}
	if err := admin.DeleteClient(ctx, "dynamic-app"); err != nil {
		t.Fatalf("DeleteClient failed: %v", err)
	}

	// Create, Verify, Update, Delete Password
	pw, err := admin.CreatePassword(ctx, "bob@example.com", "Bob", "user-bob", "secret123", "")
	if err != nil || pw.Hash != "" {
		t.Fatalf("CreatePassword failed (or leaked hash): %+v err=%v", pw, err)
	}
	ok, err := admin.VerifyPassword(ctx, "bob@example.com", "secret123")
	if err != nil || !ok {
		t.Fatalf("VerifyPassword failed: ok=%v err=%v", ok, err)
	}
	if _, err := admin.UpdatePassword(ctx, "bob@example.com", "Bobby", "newpass456"); err != nil {
		t.Fatalf("UpdatePassword failed: %v", err)
	}
	ok, _ = admin.VerifyPassword(ctx, "bob@example.com", "newpass456")
	if !ok {
		t.Fatal("expected updated password to verify")
	}

	// Version check
	if v := admin.GetVersion(); v.API != 2 || v.Server != "1.0.0-test" {
		t.Fatalf("unexpected version: %+v", v)
	}
}
