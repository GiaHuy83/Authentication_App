package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"dex-auth/internal/crypto"
	"dex-auth/internal/domain"
)

const DeviceGrantType = "urn:ietf:params:oauth:grant-type:device_code"

// userCodeAlphabet excludes ambiguous characters (0, O, 1, I, L).
const userCodeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// StartDeviceAuth initiates an RFC 8628 Device Authorization Grant.
func (s *AuthService) StartDeviceAuth(ctx context.Context, clientID, clientSecret, scope string) (domain.DeviceCodeResponse, error) {
	client, err := s.authenticateClient(ctx, clientID, clientSecret)
	if err != nil {
		return domain.DeviceCodeResponse{}, err
	}

	scopes := strings.Fields(scope)
	if len(scopes) == 0 {
		scopes = []string{"openid"}
	}
	if !slices.Contains(scopes, "openid") {
		return domain.DeviceCodeResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidScope, "missing required openid scope")
	}
	if err := s.validateAudienceScopes(ctx, client.ID, scopes); err != nil {
		return domain.DeviceCodeResponse{}, err
	}

	deviceCode, err := crypto.RandomToken(32)
	if err != nil {
		return domain.DeviceCodeResponse{}, err
	}
	userCode, err := generateUserCode()
	if err != nil {
		return domain.DeviceCodeResponse{}, err
	}

	now := s.opts.Now()
	expiry := now.Add(s.opts.DeviceRequestsValidFor)
	intervalSec := int(s.opts.DevicePollInterval.Seconds())
	if intervalSec < 1 {
		intervalSec = 5
	}

	if err := s.store.CreateDeviceRequest(ctx, domain.DeviceRequest{
		UserCode:     userCode,
		DeviceCode:   deviceCode,
		ClientID:     client.ID,
		ClientSecret: client.Secret,
		Scopes:       scopes,
		Expiry:       expiry,
	}); err != nil {
		return domain.DeviceCodeResponse{}, err
	}

	if err := s.store.CreateDeviceToken(ctx, domain.DeviceToken{
		DeviceCode:          deviceCode,
		Status:              domain.DeviceTokenPending,
		Expiry:              expiry,
		LastRequestTime:     time.Time{},
		PollIntervalSeconds: intervalSec,
	}); err != nil {
		return domain.DeviceCodeResponse{}, err
	}

	verifyURI := s.opts.Issuer + "/device"
	return domain.DeviceCodeResponse{
		DeviceCode:              deviceCode,
		UserCode:                userCode,
		VerificationURI:         verifyURI,
		VerificationURIComplete: verifyURI + "?user_code=" + url.QueryEscape(userCode),
		ExpiresIn:               int64(s.opts.DeviceRequestsValidFor.Seconds()),
		Interval:                intervalSec,
	}, nil
}

// VerifyDeviceUserCode validates a user_code and spawns an interactive AuthRequest
// whose callback targets /device/callback with state=userCode.
func (s *AuthService) VerifyDeviceUserCode(ctx context.Context, rawUserCode string) (domain.AuthRequest, error) {
	userCode := normalizeUserCode(rawUserCode)
	dreq, err := s.store.GetDeviceRequest(ctx, userCode)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.AuthRequest{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "invalid or expired user code")
		}
		return domain.AuthRequest{}, err
	}
	if s.opts.Now().After(dreq.Expiry) {
		_ = s.store.DeleteDeviceRequest(ctx, userCode)
		return domain.AuthRequest{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeExpiredToken, "device code expired")
	}

	reqID, err := crypto.RandomToken(24)
	if err != nil {
		return domain.AuthRequest{}, err
	}
	authReq := domain.AuthRequest{
		ID:            reqID,
		ClientID:      dreq.ClientID,
		ResponseTypes: []string{"code"},
		Scopes:        dreq.Scopes,
		RedirectURI:   s.opts.Issuer + "/device/callback",
		State:         userCode,
		Expiry:        dreq.Expiry,
	}
	if err := s.store.CreateAuthRequest(ctx, authReq); err != nil {
		return domain.AuthRequest{}, err
	}
	return authReq, nil
}

// CompleteDeviceAuth exchanges the internal AuthCode from /device/callback, mints tokens,
// and marks the DeviceToken as approved so the polling device receives them.
func (s *AuthService) CompleteDeviceAuth(ctx context.Context, rawUserCode, authCodeID string) error {
	userCode := normalizeUserCode(rawUserCode)
	dreq, err := s.store.GetDeviceRequest(ctx, userCode)
	if err != nil {
		return domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "invalid or expired device session")
	}
	code, err := s.store.ConsumeAuthCode(ctx, authCodeID)
	if err != nil {
		return domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidGrant, "invalid device authorization code")
	}
	if s.opts.Now().After(code.Expiry) {
		return domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeExpiredToken, "device authorization expired")
	}

	accessToken, idToken, expiresIn, err := s.mintTokens(ctx, dreq.ClientID, code.ConnectorID, code.Claims, code.Scopes, code.Nonce)
	if err != nil {
		return err
	}
	resp := domain.TokenResponse{
		AccessToken: accessToken,
		TokenType:   "bearer",
		ExpiresIn:   expiresIn,
		IDToken:     idToken,
	}
	if slices.Contains(code.Scopes, "offline_access") {
		rawRefresh, err := s.createRefreshToken(ctx, dreq.ClientID, code.ConnectorID, code.ConnectorData, code.Claims, code.Scopes, code.Nonce)
		if err != nil {
			return err
		}
		resp.RefreshToken = rawRefresh
	}

	tokenJSON, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	if err := s.store.UpdateDeviceToken(ctx, dreq.DeviceCode, func(t domain.DeviceToken) (domain.DeviceToken, error) {
		t.Status = domain.DeviceTokenApproved
		t.Token = string(tokenJSON)
		return t, nil
	}); err != nil {
		return err
	}
	_ = s.store.DeleteDeviceRequest(ctx, userCode)
	return nil
}

// DenyDeviceAuth marks a DeviceToken as denied when the user rejects consent.
func (s *AuthService) DenyDeviceAuth(ctx context.Context, rawUserCode string) error {
	userCode := normalizeUserCode(rawUserCode)
	dreq, err := s.store.GetDeviceRequest(ctx, userCode)
	if err != nil {
		return nil
	}
	_ = s.store.UpdateDeviceToken(ctx, dreq.DeviceCode, func(t domain.DeviceToken) (domain.DeviceToken, error) {
		t.Status = domain.DeviceTokenDenied
		return t, nil
	})
	_ = s.store.DeleteDeviceRequest(ctx, userCode)
	return nil
}

// ExchangeDeviceCode handles RFC 8628 polling on POST /token.
func (s *AuthService) ExchangeDeviceCode(ctx context.Context, clientID, clientSecret, deviceCode string) (domain.TokenResponse, error) {
	if _, err := s.authenticateClient(ctx, clientID, clientSecret); err != nil {
		return domain.TokenResponse{}, err
	}
	if deviceCode == "" {
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "missing device_code")
	}

	dt, err := s.store.GetDeviceToken(ctx, deviceCode)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidGrant, "unknown device_code")
		}
		return domain.TokenResponse{}, err
	}

	now := s.opts.Now()
	if now.After(dt.Expiry) {
		_ = s.store.DeleteDeviceToken(ctx, deviceCode)
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeExpiredToken, "device_code expired")
	}

	switch dt.Status {
	case domain.DeviceTokenDenied:
		_ = s.store.DeleteDeviceToken(ctx, deviceCode)
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeAccessDenied, "user denied device authorization")

	case domain.DeviceTokenPending:
		tooFast := !dt.LastRequestTime.IsZero() && now.Sub(dt.LastRequestTime) < time.Duration(dt.PollIntervalSeconds)*time.Second
		_ = s.store.UpdateDeviceToken(ctx, deviceCode, func(t domain.DeviceToken) (domain.DeviceToken, error) {
			t.LastRequestTime = now
			if tooFast {
				t.PollIntervalSeconds += 5
			}
			return t, nil
		})
		if tooFast {
			return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeSlowDown, "polling too frequently")
		}
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeAuthorizationPending, "authorization pending")

	case domain.DeviceTokenApproved:
		_ = s.store.DeleteDeviceToken(ctx, deviceCode)
		var resp domain.TokenResponse
		if err := json.Unmarshal([]byte(dt.Token), &resp); err != nil {
			return domain.TokenResponse{}, err
		}
		return resp, nil

	default:
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusInternalServerError, domain.ErrCodeServerError, "unknown device token status")
	}
}

func generateUserCode() (string, error) {
	const total = 8
	b := make([]byte, total)
	max := big.NewInt(int64(len(userCodeAlphabet)))
	for i := range total {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = userCodeAlphabet[n.Int64()]
	}
	return string(b[:4]) + "-" + string(b[4:]), nil
}

func normalizeUserCode(raw string) string {
	cleaned := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(raw), "-", ""))
	if len(cleaned) == 8 {
		return cleaned[:4] + "-" + cleaned[4:]
	}
	return strings.ToUpper(strings.TrimSpace(raw))
}
