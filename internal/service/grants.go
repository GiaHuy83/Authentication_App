package service

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"dex-auth/internal/crypto"
	"dex-auth/internal/domain"
)

const (
	PasswordGrantType      = "password"
	TokenExchangeGrantType = "urn:ietf:params:oauth:grant-type:token-exchange"
	AccessTokenTypeURN     = "urn:ietf:params:oauth:token-type:access_token"
)

// PasswordGrantInput holds /token parameters for grant_type=password (ROPC).
type PasswordGrantInput struct {
	ClientID     string
	ClientSecret string
	Username     string
	Password     string
	Scope        string
}

// PasswordGrant implements OAuth 2.0 Resource Owner Password Credentials (RFC 6749 Section 4.3).
// Requires explicit opt-in via Options.PasswordConnectorID and client.AllowedGrantTypes containing "password".
func (s *AuthService) PasswordGrant(ctx context.Context, in PasswordGrantInput) (domain.TokenResponse, error) {
	if s.opts.PasswordConnectorID == "" {
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeUnsupportedGrantType, "password grant is disabled")
	}

	client, err := s.authenticateClient(ctx, in.ClientID, in.ClientSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}
	if !isGrantAllowed(client, PasswordGrantType) {
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeUnauthorizedClient, "client is not allowed to use password grant")
	}

	if in.Username == "" || in.Password == "" {
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "username and password are required")
	}

	scopes := strings.Fields(in.Scope)
	if len(scopes) == 0 {
		scopes = []string{"openid", "email", "profile"}
	}
	if err := validateAllowedScopes(client, scopes); err != nil {
		return domain.TokenResponse{}, err
	}
	if err := s.validateAudienceScopes(ctx, client.ID, scopes); err != nil {
		return domain.TokenResponse{}, err
	}

	conn, ok := s.connectors.Get(s.opts.PasswordConnectorID)
	if !ok {
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusInternalServerError, domain.ErrCodeServerError, "configured password connector not found")
	}
	pwConn, ok := conn.(domain.PasswordConnector)
	if !ok {
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusInternalServerError, domain.ErrCodeServerError, "configured password connector does not support password login")
	}

	identity, valid, err := pwConn.Login(ctx, scopes, in.Username, in.Password)
	if err != nil {
		return domain.TokenResponse{}, err
	}
	if !valid {
		s.audit.Warn(ctx, "auth.login.failed",
			slog.String("grant_type", PasswordGrantType),
			slog.String("client_id", client.ID),
			slog.String("username", in.Username),
		)
		return domain.TokenResponse{}, domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeInvalidGrant, "invalid username or password")
	}

	claims := identity.ToClaims()
	accessToken, idToken, expiresIn, err := s.mintTokens(ctx, client.ID, s.opts.PasswordConnectorID, claims, scopes, "")
	if err != nil {
		return domain.TokenResponse{}, err
	}

	resp := domain.TokenResponse{
		AccessToken: accessToken,
		TokenType:   "bearer",
		ExpiresIn:   expiresIn,
		IDToken:     idToken,
	}
	if slices.Contains(scopes, "offline_access") {
		rawRefresh, err := s.createRefreshToken(ctx, client.ID, s.opts.PasswordConnectorID, identity.ConnectorData, claims, scopes, "")
		if err != nil {
			return domain.TokenResponse{}, err
		}
		resp.RefreshToken = rawRefresh
	}

	s.audit.Event(ctx, "token.issued",
		slog.String("grant_type", PasswordGrantType),
		slog.String("client_id", client.ID),
		slog.String("user_id", claims.UserID),
	)
	return resp, nil
}

// TokenExchangeInput holds /token parameters for RFC 8693 OAuth 2.0 Token Exchange.
type TokenExchangeInput struct {
	ClientID         string
	ClientSecret     string
	SubjectToken     string
	SubjectTokenType string
	Audience         string
	Scope            string
}

// TokenExchangeResponse is the RFC 8693 Section 2.2.1 response.
type TokenExchangeResponse struct {
	AccessToken     string `json:"access_token"`
	IssuedTokenType string `json:"issued_token_type"`
	TokenType       string `json:"token_type"`
	ExpiresIn       int64  `json:"expires_in"`
	Scope           string `json:"scope,omitempty"`
}

// TokenExchange implements RFC 8693 OAuth 2.0 Token Exchange (service-to-service delegation).
// Verifies the incoming subject_token (signature + exp + Redis blacklist + global logout),
// verifies TrustedPeers for the target audience service, and mints a delegated JWT with
// target-service RBAC permissions and an RFC 8693 "act" (actor) claim.
func (s *AuthService) TokenExchange(ctx context.Context, in TokenExchangeInput) (TokenExchangeResponse, error) {
	actorClient, err := s.authenticateClient(ctx, in.ClientID, in.ClientSecret)
	if err != nil {
		return TokenExchangeResponse{}, err
	}
	if !isGrantAllowed(actorClient, TokenExchangeGrantType) {
		return TokenExchangeResponse{}, domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeUnauthorizedClient, "client is not allowed to use token-exchange grant")
	}
	if in.SubjectToken == "" {
		return TokenExchangeResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "subject_token is required")
	}

	// Verify subject_token (checks RS256, expiry, Redis jti blacklist, and global logout).
	subClaims, err := s.VerifyActiveJWT(ctx, in.SubjectToken)
	if err != nil {
		return TokenExchangeResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidGrant, "invalid subject_token: "+err.Error())
	}

	// Determine target audience service and enforce TrustedPeers.
	targetClient := actorClient
	if in.Audience != "" && in.Audience != actorClient.ID {
		target, err := s.store.GetClient(ctx, in.Audience)
		if err != nil {
			return TokenExchangeResponse{}, domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidRequest, "unknown target audience service: "+in.Audience)
		}
		if !slices.Contains(target.TrustedPeers, actorClient.ID) {
			return TokenExchangeResponse{}, domain.NewOAuthError(http.StatusUnauthorized, domain.ErrCodeUnauthorizedClient, "calling service is not in target service trusted_peers")
		}
		targetClient = target
	}

	// Determine scopes (down-scope if requested, validate against target service AllowedScopes).
	var scopes []string
	if in.Scope != "" {
		scopes = strings.Fields(in.Scope)
	} else if rawSc, ok := subClaims["scope"].(string); ok {
		scopes = strings.Fields(rawSc)
	}
	if len(scopes) == 0 {
		scopes = []string{"openid"}
	}
	if err := validateAllowedScopes(targetClient, scopes); err != nil {
		return TokenExchangeResponse{}, err
	}

	if err := s.RotateKeysIfNeeded(ctx); err != nil {
		return TokenExchangeResponse{}, err
	}
	keys, err := s.store.GetKeys(ctx)
	if err != nil {
		return TokenExchangeResponse{}, err
	}

	now := s.opts.Now()
	exp := now.Add(s.opts.IDTokensValidFor)
	jti, err := crypto.RandomToken(16)
	if err != nil {
		return TokenExchangeResponse{}, err
	}

	uid, _ := subClaims["uid"].(string)
	var groups []string
	if rawGroups, ok := subClaims["groups"].([]any); ok {
		for _, g := range rawGroups {
			if gs, ok := g.(string); ok {
				groups = append(groups, gs)
			}
		}
	}

	payload := map[string]any{
		"iss":       s.opts.Issuer,
		"sub":       subClaims["sub"],
		"aud":       targetClient.ID,
		"iat":       now.Unix(),
		"exp":       exp.Unix(),
		"jti":       jti,
		"uid":       uid,
		"client_id": actorClient.ID,
		"scope":     strings.Join(scopes, " "),
		"token_use": "access",
		"act": map[string]string{
			"sub": actorClient.ID,
		},
	}
	for _, k := range []string{"email", "email_verified", "name", "preferred_username"} {
		if v, ok := subClaims[k]; ok {
			payload[k] = v
		}
	}
	if len(groups) > 0 {
		payload["groups"] = groups
	}
	if perms := resolveServicePermissions(targetClient, uid, groups); len(perms) > 0 {
		payload["permissions"] = perms
	}

	delegatedJWT, err := crypto.SignRS256(keys.KeyID, keys.PrivateKey, payload)
	if err != nil {
		return TokenExchangeResponse{}, err
	}

	s.audit.Event(ctx, "token.exchanged",
		slog.String("actor_client", actorClient.ID),
		slog.String("target_audience", targetClient.ID),
		slog.String("user_id", uid),
	)

	return TokenExchangeResponse{
		AccessToken:     delegatedJWT,
		IssuedTokenType: AccessTokenTypeURN,
		TokenType:       "bearer",
		ExpiresIn:       int64(s.opts.IDTokensValidFor.Seconds()),
		Scope:           strings.Join(scopes, " "),
	}, nil
}

// --- Per-service grant & RBAC permission helpers ---

func isGrantAllowed(client domain.Client, grantType string) bool {
	if len(client.AllowedGrantTypes) == 0 {
		// Safe defaults: standard interactive & device grants only.
		// Sensitive grants (password, token-exchange) require explicit opt-in.
		return grantType == "authorization_code" || grantType == "refresh_token" || grantType == DeviceGrantType
	}
	return slices.Contains(client.AllowedGrantTypes, "*") || slices.Contains(client.AllowedGrantTypes, grantType)
}

func validateAllowedScopes(client domain.Client, requested []string) error {
	if len(client.AllowedScopes) == 0 || slices.Contains(client.AllowedScopes, "*") {
		return nil
	}
	for _, sc := range requested {
		if !slices.Contains(client.AllowedScopes, sc) {
			return domain.NewOAuthError(http.StatusBadRequest, domain.ErrCodeInvalidScope, "scope not allowed for client: "+sc)
		}
	}
	return nil
}

// resolveServicePermissions computes fine-grained RBAC permissions granted to a user/groups for a specific client/service.
func resolveServicePermissions(client domain.Client, userID string, groups []string) []string {
	if len(client.Permissions) == 0 {
		return nil
	}
	seen := make(map[string]struct{})
	var out []string
	add := func(list []string) {
		for _, p := range list {
			if _, ok := seen[p]; !ok {
				seen[p] = struct{}{}
				out = append(out, p)
			}
		}
	}
	add(client.Permissions["*"])
	if userID != "" {
		add(client.Permissions[userID])
	}
	for _, g := range groups {
		add(client.Permissions["group:"+g])
		add(client.Permissions[g])
	}
	return out
}
