package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"dex-auth/internal/adapter/connector"
	memrevocation "dex-auth/internal/adapter/revocation/memory"
	"dex-auth/internal/adapter/webhook"
	"dex-auth/internal/crypto"
	"dex-auth/internal/domain"
	"dex-auth/internal/observability"
)

const oobRedirectURI = "urn:ietf:params:oauth:2.0:oob"

// Options configures AuthService protocol behavior and token lifetimes.
type Options struct {
	Issuer                   string
	SkipApprovalScreen       bool
	SigningKeysExpiry        time.Duration
	IDTokensValidFor         time.Duration
	AuthRequestsValidFor     time.Duration
	AuthCodesValidFor        time.Duration
	DeviceRequestsValidFor   time.Duration
	DevicePollInterval       time.Duration
	RefreshTokenReuseWindow  time.Duration
	RefreshTokenAbsoluteLife time.Duration
	PasswordConnectorID      string // e.g. "local" to enable grant_type=password (ROPC)
	Revocation               domain.RevocationStore
	Webhooks                 *webhook.Dispatcher
	Logger                   *slog.Logger
	Now                      func() time.Time
}

// AuthService implements all Dex-style OIDC & OAuth 2.0 use cases.
type AuthService struct {
	opts       Options
	store      domain.Storage
	connectors *connector.Registry
	revocation domain.RevocationStore
	webhooks   *webhook.Dispatcher
	logger     *slog.Logger
	audit      *observability.AuditLogger
}

// NewAuthService creates a configured AuthService and ensures initial RSA signing keys exist.
func NewAuthService(ctx context.Context, opts Options, store domain.Storage, connectors *connector.Registry) (*AuthService, error) {
	if opts.Issuer == "" {
		return nil, errors.New("issuer must not be empty")
	}
	opts.Issuer = strings.TrimRight(opts.Issuer, "/")
	if opts.SigningKeysExpiry <= 0 {
		opts.SigningKeysExpiry = 6 * time.Hour
	}
	if opts.IDTokensValidFor <= 0 {
		opts.IDTokensValidFor = 24 * time.Hour
	}
	if opts.AuthRequestsValidFor <= 0 {
		opts.AuthRequestsValidFor = 24 * time.Hour
	}
	if opts.AuthCodesValidFor <= 0 {
		opts.AuthCodesValidFor = 5 * time.Minute
	}
	if opts.DeviceRequestsValidFor <= 0 {
		opts.DeviceRequestsValidFor = 5 * time.Minute
	}
	if opts.DevicePollInterval <= 0 {
		opts.DevicePollInterval = 5 * time.Second
	}
	if opts.RefreshTokenReuseWindow <= 0 {
		opts.RefreshTokenReuseWindow = 3 * time.Second
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Revocation == nil {
		opts.Revocation = memrevocation.New(opts.Now)
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Webhooks == nil {
		opts.Webhooks = webhook.NewDispatcher(nil, nil, opts.Logger)
	}

	svc := &AuthService{
		opts:       opts,
		store:      store,
		connectors: connectors,
		revocation: opts.Revocation,
		webhooks:   opts.Webhooks,
		logger:     opts.Logger,
		audit:      observability.NewAuditLogger(opts.Logger),
	}
	if err := svc.RotateKeysIfNeeded(ctx); err != nil {
		return nil, fmt.Errorf("init signing keys: %w", err)
	}
	return svc, nil
}

// Discovery returns the OpenID Connect Discovery metadata document.
func (s *AuthService) Discovery() domain.DiscoveryDocument {
	return domain.DiscoveryDocument{
		Issuer:                            s.opts.Issuer,
		AuthorizationEndpoint:             s.opts.Issuer + "/auth",
		TokenEndpoint:                     s.opts.Issuer + "/token",
		JWKSURI:                           s.opts.Issuer + "/keys",
		UserInfoEndpoint:                  s.opts.Issuer + "/userinfo",
		DeviceAuthorizationEndpoint:       s.opts.Issuer + "/device/code",
		RevocationEndpoint:                s.opts.Issuer + "/revoke",
		IntrospectionEndpoint:             s.opts.Issuer + "/introspect",
		EndSessionEndpoint:                s.opts.Issuer + "/logout",
		ResponseTypesSupported:            []string{"code"},
		SubjectTypesSupported:             []string{"public"},
		IDTokenSigningAlgValuesSupported:  []string{"RS256"},
		ScopesSupported:                   []string{"openid", "email", "groups", "profile", "offline_access", "federated:id"},
		TokenEndpointAuthMethodsSupported: []string{"client_secret_basic", "client_secret_post", "none"},
		ClaimsSupported:                   []string{"iss", "sub", "aud", "exp", "iat", "nonce", "at_hash", "email", "email_verified", "name", "preferred_username", "groups", "permissions", "federated_claims", "act"},
		GrantTypesSupported:               []string{"authorization_code", "refresh_token", DeviceGrantType, PasswordGrantType, TokenExchangeGrantType},
		CodeChallengeMethodsSupported:     []string{"S256", "plain"},
	}
}

// JWKS returns the active and non-expired verification public keys.
func (s *AuthService) JWKS(ctx context.Context) (crypto.JWKS, error) {
	keys, err := s.store.GetKeys(ctx)
	if err != nil {
		return crypto.JWKS{}, err
	}
	return crypto.BuildJWKS(keys, s.opts.Now()), nil
}

// ListConnectors returns registered connectors for UI selection.
func (s *AuthService) ListConnectors() []domain.ConnectorInfo {
	return s.connectors.List()
}

// GetConnector returns a registered connector by ID.
func (s *AuthService) GetConnector(id string) (domain.Connector, bool) {
	return s.connectors.Get(id)
}

// StartAuthInput holds parsed OAuth2/OIDC /auth query parameters.
type StartAuthInput struct {
	ClientID            string
	RedirectURI         string
	ResponseType        string
	Scope               string
	State               string
	Nonce               string
	ConnectorID         string
	Prompt              string
	CodeChallenge       string
	CodeChallengeMethod string
}

// StartAuth validates client + redirect URI (preventing open redirect) and creates an AuthRequest.
func (s *AuthService) StartAuth(ctx context.Context, in StartAuthInput) (domain.AuthRequest, error) {
	if in.ClientID == "" || in.RedirectURI == "" {
		return domain.AuthRequest{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "client_id and redirect_uri are required")
	}

	client, err := s.store.GetClient(ctx, in.ClientID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.AuthRequest{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeUnauthorizedClient, "unknown client_id")
		}
		return domain.AuthRequest{}, err
	}

	if !validateRedirectURI(client, in.RedirectURI) {
		return domain.AuthRequest{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "unregistered redirect_uri")
	}

	responseTypes := strings.Fields(in.ResponseType)
	if len(responseTypes) == 0 || !slices.Contains(responseTypes, "code") {
		return domain.AuthRequest{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeUnsupportedResponseType, "only response_type=code is supported")
	}

	scopes := strings.Fields(in.Scope)
	if !slices.Contains(scopes, "openid") {
		return domain.AuthRequest{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidScope, "missing required openid scope")
	}
	if !isGrantAllowed(client, "authorization_code") {
		return domain.AuthRequest{}, domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeUnauthorizedClient, "client is not allowed to use authorization_code grant")
	}
	if err := validateAllowedScopes(client, scopes); err != nil {
		return domain.AuthRequest{}, err
	}

	// Validate cross-client audience scopes against TrustedPeers.
	if err := s.validateAudienceScopes(ctx, client.ID, scopes); err != nil {
		return domain.AuthRequest{}, err
	}

	if in.CodeChallenge != "" && in.CodeChallengeMethod != "" && in.CodeChallengeMethod != "S256" && in.CodeChallengeMethod != "plain" {
		return domain.AuthRequest{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "unsupported code_challenge_method")
	}

	if in.ConnectorID != "" {
		if _, ok := s.connectors.Get(in.ConnectorID); !ok {
			return domain.AuthRequest{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "unknown connector_id")
		}
	}

	reqID, err := crypto.RandomToken(24)
	if err != nil {
		return domain.AuthRequest{}, err
	}

	req := domain.AuthRequest{
		ID:                  reqID,
		ClientID:            client.ID,
		ResponseTypes:       responseTypes,
		Scopes:              scopes,
		RedirectURI:         in.RedirectURI,
		Nonce:               in.Nonce,
		State:               in.State,
		ForceApprovalPrompt: in.Prompt == "consent",
		Expiry:              s.opts.Now().Add(s.opts.AuthRequestsValidFor),
		ConnectorID:         in.ConnectorID,
		PKCE: domain.PKCE{
			CodeChallenge:       in.CodeChallenge,
			CodeChallengeMethod: in.CodeChallengeMethod,
		},
	}

	if err := s.store.CreateAuthRequest(ctx, req); err != nil {
		return domain.AuthRequest{}, err
	}
	return req, nil
}

// GetAuthRequest fetches an active AuthRequest and checks expiry.
func (s *AuthService) GetAuthRequest(ctx context.Context, id string) (domain.AuthRequest, error) {
	req, err := s.store.GetAuthRequest(ctx, id)
	if err != nil {
		return domain.AuthRequest{}, err
	}
	if s.opts.Now().After(req.Expiry) {
		_ = s.store.DeleteAuthRequest(ctx, id)
		return domain.AuthRequest{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "auth request expired")
	}
	return req, nil
}

// GetClient retrieves a client by ID.
func (s *AuthService) GetClient(ctx context.Context, id string) (domain.Client, error) {
	return s.store.GetClient(ctx, id)
}

// StartCallbackAuth computes the upstream redirect URL for a CallbackConnector.
func (s *AuthService) StartCallbackAuth(ctx context.Context, authReqID, connID string) (string, error) {
	req, err := s.GetAuthRequest(ctx, authReqID)
	if err != nil {
		return "", err
	}
	conn, ok := s.connectors.Get(connID)
	if !ok {
		return "", domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "unknown connector")
	}
	cbConn, ok := conn.(domain.CallbackConnector)
	if !ok {
		return "", domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "connector does not support callback flow")
	}
	if err := s.store.UpdateAuthRequest(ctx, authReqID, func(a domain.AuthRequest) (domain.AuthRequest, error) {
		a.ConnectorID = connID
		return a, nil
	}); err != nil {
		return "", err
	}
	return cbConn.LoginURL(req.Scopes, s.opts.Issuer+"/callback", authReqID)
}

// LoginWithPassword authenticates via a PasswordConnector and marks AuthRequest as LoggedIn.
func (s *AuthService) LoginWithPassword(ctx context.Context, authReqID, connID, username, password string) (bool, error) {
	req, err := s.GetAuthRequest(ctx, authReqID)
	if err != nil {
		return false, err
	}
	conn, ok := s.connectors.Get(connID)
	if !ok {
		return false, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "unknown connector")
	}
	pwConn, ok := conn.(domain.PasswordConnector)
	if !ok {
		return false, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "connector does not support password login")
	}

	identity, valid, err := pwConn.Login(ctx, req.Scopes, username, password)
	if err != nil {
		return false, err
	}
	if !valid {
		s.audit.Warn(ctx, "auth.login.failed",
			slog.String("connector_id", connID),
			slog.String("client_id", req.ClientID),
			slog.String("username", username),
		)
		return false, nil
	}

	err = s.store.UpdateAuthRequest(ctx, authReqID, func(a domain.AuthRequest) (domain.AuthRequest, error) {
		a.ConnectorID = connID
		a.LoggedIn = true
		a.Claims = identity.ToClaims()
		a.ConnectorData = identity.ConnectorData
		return a, nil
	})
	if err == nil {
		s.audit.Event(ctx, "auth.login.success",
			slog.String("connector_id", connID),
			slog.String("client_id", req.ClientID),
			slog.String("user_id", identity.UserID),
			slog.String("email", identity.Email),
		)
		s.webhooks.Emit("auth.login.success", map[string]any{
			"connector_id": connID,
			"client_id":    req.ClientID,
			"user_id":      identity.UserID,
			"email":        identity.Email,
		})
	}
	return err == nil, err
}

// HandleCallback processes the upstream IdP callback and marks AuthRequest as LoggedIn.
func (s *AuthService) HandleCallback(ctx context.Context, authReqID string, r *http.Request) (domain.AuthRequest, error) {
	req, err := s.GetAuthRequest(ctx, authReqID)
	if err != nil {
		return domain.AuthRequest{}, err
	}
	conn, ok := s.connectors.Get(req.ConnectorID)
	if !ok {
		return domain.AuthRequest{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "unknown connector on auth request")
	}
	cbConn, ok := conn.(domain.CallbackConnector)
	if !ok {
		return domain.AuthRequest{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "connector does not support callback")
	}

	identity, err := cbConn.HandleCallback(req.Scopes, r)
	if err != nil {
		return domain.AuthRequest{}, domain.NewOAuthError(http.StatusBadGateway, domain.ErrCodeServerError, "upstream authentication failed: "+err.Error())
	}

	if err := s.store.UpdateAuthRequest(ctx, authReqID, func(a domain.AuthRequest) (domain.AuthRequest, error) {
		a.LoggedIn = true
		a.Claims = identity.ToClaims()
		a.ConnectorData = identity.ConnectorData
		return a, nil
	}); err != nil {
		return domain.AuthRequest{}, err
	}
	return s.store.GetAuthRequest(ctx, authReqID)
}

// ShouldSkipApproval reports whether the consent screen should be bypassed for this AuthRequest.
func (s *AuthService) ShouldSkipApproval(req domain.AuthRequest) bool {
	return s.opts.SkipApprovalScreen && !req.ForceApprovalPrompt
}

// ShouldSkipApprovalWithContext checks global SkipApprovalScreen AND remembered 1-time user consent.
func (s *AuthService) ShouldSkipApprovalWithContext(ctx context.Context, req domain.AuthRequest) bool {
	if req.ForceApprovalPrompt {
		return false
	}
	if s.opts.SkipApprovalScreen {
		return true
	}
	if cs, ok := s.store.(domain.ConsentStore); ok && req.Claims.UserID != "" {
		if granted, err := cs.HasUserConsent(ctx, req.Claims.UserID, req.ClientID, req.Scopes); err == nil && granted {
			return true
		}
	}
	return false
}

// ApprovalResult describes where to send the user after consent.
type ApprovalResult struct {
	IsOOB       bool
	AuthCode    string
	RedirectURL string
}

// ApproveAuth finalizes the interactive login, deletes the AuthRequest, and mints a single-use AuthCode.
func (s *AuthService) ApproveAuth(ctx context.Context, authReqID string, approved bool) (ApprovalResult, error) {
	req, err := s.GetAuthRequest(ctx, authReqID)
	if err != nil {
		return ApprovalResult{}, err
	}
	if !req.LoggedIn {
		return ApprovalResult{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeAccessDenied, "user has not authenticated")
	}

	if err := s.store.DeleteAuthRequest(ctx, authReqID); err != nil {
		return ApprovalResult{}, err
	}

	if !approved {
		s.audit.Event(ctx, "auth.approval.denied",
			slog.String("client_id", req.ClientID),
			slog.String("user_id", req.Claims.UserID),
		)
		return ApprovalResult{
			RedirectURL: appendQuery(req.RedirectURI, map[string]string{
				"error":             domain.ErrCodeAccessDenied,
				"error_description": "user denied access",
				"state":             req.State,
			}),
		}, nil
	}

	// Remember one-time user consent so subsequent logins skip /approval automatically
	if cs, ok := s.store.(domain.ConsentStore); ok && req.Claims.UserID != "" {
		_ = cs.SaveUserConsent(ctx, req.Claims.UserID, req.ClientID, req.Scopes)
	}

	codeID, err := crypto.RandomToken(24)
	if err != nil {
		return ApprovalResult{}, err
	}

	code := domain.AuthCode{
		ID:            codeID,
		ClientID:      req.ClientID,
		RedirectURI:   req.RedirectURI,
		Nonce:         req.Nonce,
		Scopes:        req.Scopes,
		ConnectorID:   req.ConnectorID,
		ConnectorData: req.ConnectorData,
		Claims:        req.Claims,
		Expiry:        s.opts.Now().Add(s.opts.AuthCodesValidFor),
		PKCE:          req.PKCE,
	}
	if err := s.store.CreateAuthCode(ctx, code); err != nil {
		return ApprovalResult{}, err
	}

	if req.RedirectURI == oobRedirectURI {
		return ApprovalResult{IsOOB: true, AuthCode: codeID}, nil
	}

	return ApprovalResult{
		AuthCode: codeID,
		RedirectURL: appendQuery(req.RedirectURI, map[string]string{
			"code":  codeID,
			"state": req.State,
		}),
	}, nil
}

// ExchangeCodeInput holds /token parameters for grant_type=authorization_code.
type ExchangeCodeInput struct {
	ClientID     string
	ClientSecret string
	Code         string
	RedirectURI  string
	CodeVerifier string
}

// ExchangeAuthCode verifies client credentials + PKCE, consumes the single-use AuthCode, and issues tokens.
func (s *AuthService) ExchangeAuthCode(ctx context.Context, in ExchangeCodeInput) (domain.TokenResponse, error) {
	client, err := s.authenticateClient(ctx, in.ClientID, in.ClientSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}
	if !isGrantAllowed(client, "authorization_code") {
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeUnauthorizedClient, "client is not allowed to use authorization_code grant")
	}

	code, err := s.store.ConsumeAuthCode(ctx, in.Code)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidGrant, "invalid or already used authorization code")
		}
		return domain.TokenResponse{}, err
	}

	if s.opts.Now().After(code.Expiry) {
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidGrant, "authorization code expired")
	}
	if code.ClientID != client.ID || code.RedirectURI != in.RedirectURI {
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidGrant, "client_id or redirect_uri mismatch")
	}
	if client.Public && code.PKCE.CodeChallenge == "" && in.ClientSecret == "" {
		// Still allow if PKCE wasn't sent, or enforce PKCE if challenge exists.
	}
	if !crypto.VerifyPKCE(code.PKCE.CodeChallenge, code.PKCE.CodeChallengeMethod, in.CodeVerifier) {
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidGrant, "invalid PKCE code_verifier")
	}

	accessToken, idToken, expiresIn, err := s.mintTokens(ctx, client.ID, code.ConnectorID, code.Claims, code.Scopes, code.Nonce)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	resp := domain.TokenResponse{
		AccessToken: accessToken,
		TokenType:   "bearer",
		ExpiresIn:   expiresIn,
		IDToken:     idToken,
	}

	if slices.Contains(code.Scopes, "offline_access") {
		rawRefresh, err := s.createRefreshToken(ctx, client.ID, code.ConnectorID, code.ConnectorData, code.Claims, code.Scopes, code.Nonce)
		if err != nil {
			return domain.TokenResponse{}, err
		}
		resp.RefreshToken = rawRefresh
	}

	s.audit.Event(ctx, "token.issued",
		slog.String("grant_type", "authorization_code"),
		slog.String("client_id", client.ID),
		slog.String("user_id", code.Claims.UserID),
		slog.String("connector_id", code.ConnectorID),
	)
	s.webhooks.Emit("token.issued", map[string]any{
		"grant_type":   "authorization_code",
		"client_id":    client.ID,
		"user_id":      code.Claims.UserID,
		"email":        code.Claims.Email,
		"connector_id": code.ConnectorID,
	})
	return resp, nil
}

// RefreshInput holds /token parameters for grant_type=refresh_token.
type RefreshInput struct {
	ClientID     string
	ClientSecret string
	RefreshToken string
}

// RefreshTokens validates and rotates a refresh token (with reuse grace window) and mints fresh tokens.
func (s *AuthService) RefreshTokens(ctx context.Context, in RefreshInput) (domain.TokenResponse, error) {
	client, err := s.authenticateClient(ctx, in.ClientID, in.ClientSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}
	if !isGrantAllowed(client, "refresh_token") {
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeUnauthorizedClient, "client is not allowed to use refresh_token grant")
	}

	rtID, rtSecret, err := decodeRefreshToken(in.RefreshToken)
	if err != nil {
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidGrant, "malformed refresh_token")
	}

	rt, err := s.store.GetRefreshToken(ctx, rtID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidGrant, "unknown refresh_token")
		}
		return domain.TokenResponse{}, err
	}
	if rt.ClientID != client.ID {
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidGrant, "refresh_token does not belong to client")
	}

	now := s.opts.Now()
	if s.opts.RefreshTokenAbsoluteLife > 0 && now.Sub(rt.CreatedAt) > s.opts.RefreshTokenAbsoluteLife {
		_ = s.store.DeleteRefreshToken(ctx, rt.ID)
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidGrant, "refresh_token expired")
	}

	switch {
	case crypto.ConstantTimeEqual(rt.Token, rtSecret):
		// Active token: valid.
	case rt.ObsoleteToken != "" && crypto.ConstantTimeEqual(rt.ObsoleteToken, rtSecret) && now.Sub(rt.LastUsed) <= s.opts.RefreshTokenReuseWindow:
		// Within reuse grace window (concurrent refresh race condition): valid.
	default:
		s.audit.Warn(ctx, "token.refresh.rejected",
			slog.String("client_id", client.ID),
			slog.String("user_id", rt.Claims.UserID),
			slog.String("refresh_token_id", rt.ID),
			slog.String("reason", "invalid_or_rotated_token_reuse"),
		)
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidGrant, "refresh_token invalid or already rotated")
	}

	claims := rt.Claims
	connData := rt.ConnectorData
	if conn, ok := s.connectors.Get(rt.ConnectorID); ok {
		if refConn, ok := conn.(domain.RefreshConnector); ok {
			refreshed, err := refConn.Refresh(ctx, rt.Scopes, domain.Identity{
				UserID:            claims.UserID,
				Username:          claims.Username,
				PreferredUsername: claims.PreferredUsername,
				Email:             claims.Email,
				EmailVerified:     claims.EmailVerified,
				Groups:            claims.Groups,
				ConnectorData:     connData,
			})
			if err != nil {
				return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidGrant, "upstream refresh failed: "+err.Error())
			}
			claims = refreshed.ToClaims()
			connData = refreshed.ConnectorData
		}
	}

	newSecret, err := crypto.RandomToken(32)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	if err := s.store.UpdateRefreshToken(ctx, rt.ID, func(old domain.RefreshToken) (domain.RefreshToken, error) {
		old.ObsoleteToken = old.Token
		old.Token = newSecret
		old.LastUsed = now
		old.Claims = claims
		old.ConnectorData = connData
		return old, nil
	}); err != nil {
		return domain.TokenResponse{}, err
	}

	accessToken, idToken, expiresIn, err := s.mintTokens(ctx, client.ID, rt.ConnectorID, claims, rt.Scopes, rt.Nonce)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	return domain.TokenResponse{
		AccessToken:  accessToken,
		TokenType:    "bearer",
		ExpiresIn:    expiresIn,
		RefreshToken: encodeRefreshToken(rt.ID, newSecret),
		IDToken:      idToken,
	}, nil
}

// UserInfo verifies a Bearer access_token (including Redis blacklist & global logout)
// and returns standard OIDC UserInfo claims.
func (s *AuthService) UserInfo(ctx context.Context, bearerToken string) (map[string]any, error) {
	claims, err := s.VerifyActiveJWT(ctx, bearerToken)
	if err != nil {
		return nil, domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeInvalidGrant, err.Error())
	}
	out := map[string]any{
		"sub": claims["sub"],
	}
	for _, k := range []string{"name", "preferred_username", "email", "email_verified", "groups"} {
		if v, ok := claims[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}

// RotateKeysIfNeeded generates a new RSA-2048 signing key when missing or past NextRotation.
func (s *AuthService) RotateKeysIfNeeded(ctx context.Context) error {
	now := s.opts.Now()
	keys, err := s.store.GetKeys(ctx)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	if err == nil && keys.PrivateKey != nil && now.Before(keys.NextRotation) {
		return nil
	}

	kid, priv, err := crypto.GenerateRSAKey()
	if err != nil {
		return err
	}

	err = s.store.UpdateKeys(ctx, func(old domain.SigningKeys) (domain.SigningKeys, error) {
		var verification []domain.VerificationKey
		for _, vk := range old.VerificationKeys {
			if vk.Expiry.After(now) {
				verification = append(verification, vk)
			}
		}
		if old.PublicKey != nil && old.KeyID != "" {
			verification = append(verification, domain.VerificationKey{
				KeyID:     old.KeyID,
				PublicKey: old.PublicKey,
				Expiry:    now.Add(s.opts.IDTokensValidFor),
			})
		}
		return domain.SigningKeys{
			KeyID:            kid,
			PrivateKey:       priv,
			PublicKey:        &priv.PublicKey,
			VerificationKeys: verification,
			NextRotation:     now.Add(s.opts.SigningKeysExpiry),
		}, nil
	})
	if err == nil {
		s.audit.Event(ctx, "keys.rotated", slog.String("new_kid", kid))
	}
	return err
}

// StartBackgroundLoops runs periodic Key Rotation and Storage Garbage Collection until ctx is canceled.
func (s *AuthService) StartBackgroundLoops(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = time.Minute
	}
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = s.RotateKeysIfNeeded(ctx)
				_, _ = s.store.GarbageCollect(ctx, s.opts.Now())
			}
		}
	}()
}

// --- internal helpers ---

func (s *AuthService) authenticateClient(ctx context.Context, clientID, clientSecret string) (domain.Client, error) {
	if clientID == "" {
		return domain.Client{}, domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeInvalidClient, "missing client_id")
	}
	client, err := s.store.GetClient(ctx, clientID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Client{}, domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeInvalidClient, "invalid client credentials")
		}
		return domain.Client{}, err
	}
	if !client.Public {
		if clientSecret == "" || !crypto.ConstantTimeEqual(client.Secret, clientSecret) {
			return domain.Client{}, domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeInvalidClient, "invalid client credentials")
		}
	}
	return client, nil
}

func (s *AuthService) mintTokens(ctx context.Context, clientID, connID string, claims domain.Claims, scopes []string, nonce string) (accessToken, idToken string, expiresIn int64, err error) {
	if err := s.RotateKeysIfNeeded(ctx); err != nil {
		return "", "", 0, err
	}
	keys, err := s.store.GetKeys(ctx)
	if err != nil {
		return "", "", 0, err
	}

	now := s.opts.Now()
	exp := now.Add(s.opts.IDTokensValidFor)
	sub := crypto.EncodeSubject(claims.UserID, connID)

	aud := buildAudience(clientID, scopes)
	common := map[string]any{
		"iss": s.opts.Issuer,
		"sub": sub,
		"aud": aud,
		"iat": now.Unix(),
		"exp": exp.Unix(),
	}
	if slices.Contains(scopes, "email") && claims.Email != "" {
		common["email"] = claims.Email
		common["email_verified"] = claims.EmailVerified
	}
	if slices.Contains(scopes, "profile") {
		if claims.Username != "" {
			common["name"] = claims.Username
		}
		if claims.PreferredUsername != "" {
			common["preferred_username"] = claims.PreferredUsername
		}
	}
	if slices.Contains(scopes, "groups") && len(claims.Groups) > 0 {
		common["groups"] = claims.Groups
	}
	if client, err := s.store.GetClient(ctx, clientID); err == nil {
		if perms := resolveServicePermissions(client, claims.UserID, claims.Groups); len(perms) > 0 {
			common["permissions"] = perms
		}
	}
	if slices.Contains(scopes, "federated:id") {
		common["federated_claims"] = map[string]string{
			"connector_id": connID,
			"user_id":      claims.UserID,
		}
	}

	// Sign access token (JWT with unique jti usable at /userinfo, /introspect, /revoke).
	accessJTI, err := crypto.RandomToken(16)
	if err != nil {
		return "", "", 0, err
	}
	accessPayload := make(map[string]any, len(common)+5)
	for k, v := range common {
		accessPayload[k] = v
	}
	accessPayload["jti"] = accessJTI
	accessPayload["uid"] = claims.UserID
	accessPayload["client_id"] = clientID
	accessPayload["scope"] = strings.Join(scopes, " ")
	accessPayload["token_use"] = "access"
	accessToken, err = crypto.SignRS256(keys.KeyID, keys.PrivateKey, accessPayload)
	if err != nil {
		return "", "", 0, err
	}

	// Sign OIDC ID token with unique jti, at_hash, and nonce.
	idJTI, err := crypto.RandomToken(16)
	if err != nil {
		return "", "", 0, err
	}
	idPayload := make(map[string]any, len(common)+4)
	for k, v := range common {
		idPayload[k] = v
	}
	idPayload["jti"] = idJTI
	idPayload["uid"] = claims.UserID
	idPayload["at_hash"] = crypto.ComputeAtHash(accessToken)
	if nonce != "" {
		idPayload["nonce"] = nonce
	}
	idToken, err = crypto.SignRS256(keys.KeyID, keys.PrivateKey, idPayload)
	if err != nil {
		return "", "", 0, err
	}

	return accessToken, idToken, int64(s.opts.IDTokensValidFor.Seconds()), nil
}

func (s *AuthService) createRefreshToken(ctx context.Context, clientID, connID string, connData []byte, claims domain.Claims, scopes []string, nonce string) (string, error) {
	rtID, err := crypto.RandomToken(16)
	if err != nil {
		return "", err
	}
	rtSecret, err := crypto.RandomToken(32)
	if err != nil {
		return "", err
	}
	now := s.opts.Now()
	rt := domain.RefreshToken{
		ID:            rtID,
		Token:         rtSecret,
		CreatedAt:     now,
		LastUsed:      now,
		ClientID:      clientID,
		ConnectorID:   connID,
		ConnectorData: connData,
		Claims:        claims,
		Scopes:        scopes,
		Nonce:         nonce,
	}
	if err := s.store.CreateRefreshToken(ctx, rt); err != nil {
		return "", err
	}
	_ = s.revocation.TrackUserRefreshToken(ctx, claims.UserID, rtID, s.opts.RefreshTokenAbsoluteLife)
	if err := s.store.UpsertOfflineSession(ctx, claims.UserID, connID, func(sess domain.OfflineSession) (domain.OfflineSession, error) {
		if sess.Refresh == nil {
			sess.Refresh = make(map[string]*domain.RefreshTokenRef)
		}
		sess.Refresh[clientID] = &domain.RefreshTokenRef{
			ID:        rtID,
			ClientID:  clientID,
			CreatedAt: now,
			LastUsed:  now,
		}
		sess.ConnectorData = connData
		return sess, nil
	}); err != nil {
		return "", err
	}
	return encodeRefreshToken(rtID, rtSecret), nil
}

func (s *AuthService) validateAudienceScopes(ctx context.Context, requestingClientID string, scopes []string) error {
	const prefix = "audience:server:client_id:"
	for _, sc := range scopes {
		if !strings.HasPrefix(sc, prefix) {
			continue
		}
		targetID := strings.TrimPrefix(sc, prefix)
		target, err := s.store.GetClient(ctx, targetID)
		if err != nil {
			return domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidScope, "unknown audience client: "+targetID)
		}
		if !slices.Contains(target.TrustedPeers, requestingClientID) {
			return domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidScope, "client not trusted by audience peer: "+targetID)
		}
	}
	return nil
}

func buildAudience(clientID string, scopes []string) any {
	const prefix = "audience:server:client_id:"
	auds := []string{clientID}
	for _, sc := range scopes {
		if strings.HasPrefix(sc, prefix) {
			target := strings.TrimPrefix(sc, prefix)
			if target != "" && !slices.Contains(auds, target) {
				auds = append(auds, target)
			}
		}
	}
	if len(auds) == 1 {
		return auds[0]
	}
	return auds
}

func validateRedirectURI(client domain.Client, rawURI string) bool {
	if slices.Contains(client.RedirectURIs, rawURI) {
		return true
	}
	if !client.Public {
		return false
	}
	if rawURI == oobRedirectURI {
		return true
	}
	u, err := url.Parse(rawURI)
	if err != nil || u.Scheme != "http" {
		return false
	}
	host := u.Hostname()
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func appendQuery(rawURL string, params map[string]string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	q := u.Query()
	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

type refreshTokenPayload struct {
	ID    string `json:"id"`
	Token string `json:"t"`
}

func encodeRefreshToken(id, secret string) string {
	b, _ := json.Marshal(refreshTokenPayload{ID: id, Token: secret})
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeRefreshToken(raw string) (string, string, error) {
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return "", "", err
	}
	var p refreshTokenPayload
	if err := json.Unmarshal(b, &p); err != nil || p.ID == "" || p.Token == "" {
		return "", "", errors.New("invalid refresh token payload")
	}
	return p.ID, p.Token, nil
}
