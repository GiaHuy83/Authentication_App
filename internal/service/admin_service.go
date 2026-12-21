package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"dex-auth/internal/adapter/connector"
	"dex-auth/internal/adapter/webhook"
	"dex-auth/internal/crypto"
	"dex-auth/internal/domain"
)

// VersionInfo describes the running Dex Auth server build.
type VersionInfo struct {
	Server string `json:"server"`
	API    int    `json:"api"`
}

// AdminService implements Dex's runtime Management API (equivalent to api/v2/api.proto).
type AdminService struct {
	store   domain.Storage
	authSvc *AuthService
	factory *connector.Factory
	version string
}

// NewAdminService constructs an AdminService backed by the shared Storage and AuthService.
func NewAdminService(store domain.Storage, authSvc *AuthService, version string) *AdminService {
	if version == "" {
		version = "1.0.0-clean"
	}
	return &AdminService{
		store:   store,
		authSvc: authSvc,
		factory: connector.NewDefaultFactory(store, nil),
		version: version,
	}
}

// SetConnectorFactory overrides the connector factory (useful in tests with custom HTTP clients).
func (a *AdminService) SetConnectorFactory(f *connector.Factory) {
	if f != nil {
		a.factory = f
	}
}

// --- OAuth2 Clients ---

func (a *AdminService) CreateClient(ctx context.Context, c domain.Client) (domain.Client, error) {
	if c.ID == "" {
		id, err := crypto.RandomToken(16)
		if err != nil {
			return domain.Client{}, err
		}
		c.ID = id
	}
	if !c.Public && c.Secret == "" {
		sec, err := crypto.RandomToken(24)
		if err != nil {
			return domain.Client{}, err
		}
		c.Secret = sec
	}
	if err := a.store.CreateClient(ctx, c); err != nil {
		return domain.Client{}, err
	}
	a.authSvc.audit.Event(ctx, "admin.client.created", slog.String("client_id", c.ID))
	return c, nil
}

func (a *AdminService) UpdateClient(ctx context.Context, id string, patch domain.Client) (domain.Client, error) {
	var updated domain.Client
	err := a.store.UpdateClient(ctx, id, func(old domain.Client) (domain.Client, error) {
		if patch.Name != "" {
			old.Name = patch.Name
		}
		if patch.LogoURL != "" {
			old.LogoURL = patch.LogoURL
		}
		if patch.RedirectURIs != nil {
			old.RedirectURIs = patch.RedirectURIs
		}
		if patch.TrustedPeers != nil {
			old.TrustedPeers = patch.TrustedPeers
		}
		if patch.Secret != "" {
			old.Secret = patch.Secret
		}
		if patch.AllowedGrantTypes != nil {
			old.AllowedGrantTypes = patch.AllowedGrantTypes
		}
		if patch.AllowedScopes != nil {
			old.AllowedScopes = patch.AllowedScopes
		}
		if patch.Permissions != nil {
			old.Permissions = patch.Permissions
		}
		updated = old
		return old, nil
	})
	return updated, err
}

func (a *AdminService) GetClient(ctx context.Context, id string) (domain.Client, error) {
	return a.store.GetClient(ctx, id)
}

func (a *AdminService) ListClients(ctx context.Context) ([]domain.Client, error) {
	return a.store.ListClients(ctx)
}

func (a *AdminService) DeleteClient(ctx context.Context, id string) error {
	if err := a.store.DeleteClient(ctx, id); err != nil {
		return err
	}
	a.authSvc.audit.Event(ctx, "admin.client.deleted", slog.String("client_id", id))
	return nil
}

// --- Local Passwords ---

func (a *AdminService) CreatePasswordForOrg(ctx context.Context, orgID, email, username, userID, plaintextPassword, preHashed string) (domain.Password, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return domain.Password{}, errors.New("email is required")
	}
	if userID == "" {
		id, err := crypto.RandomToken(16)
		if err != nil {
			return domain.Password{}, err
		}
		userID = id
	}
	hash := preHashed
	if hash == "" {
		if plaintextPassword == "" {
			return domain.Password{}, errors.New("password or hash is required")
		}
		var err error
		hash, err = crypto.HashPassword(plaintextPassword)
		if err != nil {
			return domain.Password{}, err
		}
	}
	pw := domain.Password{
		Email:    email,
		OrgID:    orgID,
		Hash:     hash,
		Username: username,
		UserID:   userID,
	}
	if err := a.store.CreatePassword(ctx, pw); err != nil {
		return domain.Password{}, err
	}
	pw.Hash = "" // never return hash in API responses
	return pw, nil
}

func (a *AdminService) CreatePassword(ctx context.Context, email, username, userID, plaintextPassword, preHashed string) (domain.Password, error) {
	return a.CreatePasswordForOrg(ctx, "", email, username, userID, plaintextPassword, preHashed)
}

func (a *AdminService) UpdatePassword(ctx context.Context, email, newUsername, newPlaintextPassword string) (domain.Password, error) {
	var newHash string
	if newPlaintextPassword != "" {
		var err error
		newHash, err = crypto.HashPassword(newPlaintextPassword)
		if err != nil {
			return domain.Password{}, err
		}
	}
	var updated domain.Password
	err := a.store.UpdatePassword(ctx, email, func(old domain.Password) (domain.Password, error) {
		if newUsername != "" {
			old.Username = newUsername
		}
		if newHash != "" {
			old.Hash = newHash
		}
		updated = old
		return old, nil
	})
	updated.Hash = ""
	return updated, err
}

func (a *AdminService) ListPasswords(ctx context.Context) ([]domain.Password, error) {
	list, err := a.store.ListPasswords(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].Hash = ""
	}
	return list, nil
}

func (a *AdminService) DeletePassword(ctx context.Context, email string) error {
	return a.store.DeletePassword(ctx, email)
}

func (a *AdminService) VerifyPassword(ctx context.Context, email, password string) (bool, error) {
	pw, err := a.store.GetPassword(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return crypto.VerifyPassword(password, pw.Hash), nil
}

// --- Refresh Tokens ---

// RefreshTokenSummary is a safe view of an active refresh token for admin listing.
type RefreshTokenSummary struct {
	ID          string `json:"id"`
	ClientID    string `json:"client_id"`
	UserID      string `json:"user_id"`
	Email       string `json:"email,omitempty"`
	ConnectorID string `json:"connector_id"`
	CreatedAt   int64  `json:"created_at"`
	LastUsed    int64  `json:"last_used"`
}

func (a *AdminService) ListRefreshTokens(ctx context.Context, userID string) ([]RefreshTokenSummary, error) {
	all, err := a.store.ListRefreshTokens(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]RefreshTokenSummary, 0, len(all))
	for _, rt := range all {
		if userID != "" && rt.Claims.UserID != userID {
			continue
		}
		out = append(out, RefreshTokenSummary{
			ID:          rt.ID,
			ClientID:    rt.ClientID,
			UserID:      rt.Claims.UserID,
			Email:       rt.Claims.Email,
			ConnectorID: rt.ConnectorID,
			CreatedAt:   rt.CreatedAt.Unix(),
			LastUsed:    rt.LastUsed.Unix(),
		})
	}
	return out, nil
}

func (a *AdminService) RevokeRefreshToken(ctx context.Context, tokenID string) error {
	if tokenID == "" {
		return fmt.Errorf("token_id is required")
	}
	if rt, err := a.store.GetRefreshToken(ctx, tokenID); err == nil {
		_ = a.authSvc.revocation.UntrackUserRefreshToken(ctx, rt.Claims.UserID, tokenID)
		_ = a.authSvc.removeOfflineSessionRef(ctx, rt.Claims.UserID, rt.ConnectorID, rt.ClientID)
	}
	if err := a.store.DeleteRefreshToken(ctx, tokenID); err != nil {
		return err
	}
	a.authSvc.audit.Event(ctx, "admin.refresh_token.revoked", slog.String("refresh_token_id", tokenID))
	return nil
}

// RevokeAllUserSessions performs a global logout for a user across all devices & clients.
func (a *AdminService) RevokeAllUserSessions(ctx context.Context, userID string) (int, error) {
	return a.authSvc.RevokeAllUserSessions(ctx, userID)
}

// BlacklistJWT manually blacklists a specific JWT ID (jti) in Redis for ttl.
func (a *AdminService) BlacklistJWT(ctx context.Context, jti string, ttl time.Duration) error {
	return a.authSvc.BlacklistJWTByID(ctx, jti, ttl)
}

// --- Outbound Webhooks ---

func (a *AdminService) ListWebhooks() []webhook.Target {
	if a.authSvc.webhooks == nil {
		return nil
	}
	return a.authSvc.webhooks.List()
}

func (a *AdminService) RegisterWebhook(t webhook.Target) error {
	if a.authSvc.webhooks == nil {
		return errors.New("webhook dispatcher is not initialized")
	}
	return a.authSvc.webhooks.Register(t)
}

func (a *AdminService) DeleteWebhook(id string) error {
	if a.authSvc.webhooks == nil || !a.authSvc.webhooks.Delete(id) {
		return domain.ErrNotFound
	}
	return nil
}

// --- Dynamic Connectors (Google, GitHub, Facebook, OIDC) ---

// ConnectorView represents a live connector (marking whether it is persisted in Storage).
type ConnectorView struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Name       string `json:"name"`
	Persistent bool   `json:"persistent"`
}

func (a *AdminService) ListConnectors(ctx context.Context) ([]ConnectorView, error) {
	persisted, _ := a.store.ListConnectors(ctx)
	persistedSet := make(map[string]struct{}, len(persisted))
	for _, rec := range persisted {
		persistedSet[rec.ID] = struct{}{}
	}
	live := a.authSvc.connectors.List()
	out := make([]ConnectorView, 0, len(live))
	for _, info := range live {
		_, isPersisted := persistedSet[info.ID]
		out = append(out, ConnectorView{
			ID:         info.ID,
			Type:       info.Type,
			Name:       info.Name,
			Persistent: isPersisted,
		})
	}
	return out, nil
}

// CreateConnector validates & builds an upstream connector, persists it to Storage,
// and hot-registers it into the live Connector Registry without restarting the server.
func (a *AdminService) CreateConnector(ctx context.Context, spec connector.Spec) (ConnectorView, error) {
	spec.ID = strings.TrimSpace(spec.ID)
	spec.Type = strings.ToLower(strings.TrimSpace(spec.Type))
	if spec.ID == "" {
		spec.ID = spec.Type
	}
	if spec.ID == "" || spec.Type == "" {
		return ConnectorView{}, errors.New("connector id and type are required")
	}

	// Build first so invalid config or unreachable OIDC discovery fails before saving.
	conn, err := a.factory.Build(ctx, spec)
	if err != nil {
		return ConnectorView{}, err
	}
	info := conn.Info()

	rec := domain.ConnectorRecord{
		ID:     info.ID,
		Type:   spec.Type,
		Name:   info.Name,
		Config: []byte(spec.Config),
	}
	if err := a.store.CreateConnector(ctx, rec); err != nil {
		return ConnectorView{}, err
	}
	if err := a.authSvc.connectors.Upsert(conn); err != nil {
		_ = a.store.DeleteConnector(ctx, rec.ID)
		return ConnectorView{}, err
	}
	a.authSvc.audit.Event(ctx, "admin.connector.created",
		slog.String("connector_id", info.ID),
		slog.String("connector_type", spec.Type),
	)
	return ConnectorView{
		ID:         info.ID,
		Type:       info.Type,
		Name:       info.Name,
		Persistent: true,
	}, nil
}

// DeleteConnector removes a persisted connector from Storage and the live Registry.
func (a *AdminService) DeleteConnector(ctx context.Context, id string) error {
	if id == "" {
		return errors.New("connector id is required")
	}
	if err := a.store.DeleteConnector(ctx, id); err != nil {
		return err
	}
	a.authSvc.connectors.Delete(id)
	a.authSvc.audit.Event(ctx, "admin.connector.deleted", slog.String("connector_id", id))
	return nil
}

// --- Runtime Auth / Token Verification (for gRPC microservices) ---

// VerifyTokenResult is returned by gRPC VerifyToken for external microservices.
type VerifyTokenResult struct {
	Valid       bool     `json:"valid"`
	Reason      string   `json:"reason,omitempty"`
	Sub         string   `json:"sub,omitempty"`
	UserID      string   `json:"user_id,omitempty"`
	Email       string   `json:"email,omitempty"`
	Name        string   `json:"name,omitempty"`
	ClientID    string   `json:"client_id,omitempty"`
	Scope       string   `json:"scope,omitempty"`
	Groups      []string `json:"groups,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
	Exp         int64    `json:"exp,omitempty"`
	Iat         int64    `json:"iat,omitempty"`
	Jti         string   `json:"jti,omitempty"`
}

// VerifyToken validates an RS256 JWT (signature, exp, Redis blacklist, global logout)
// and optionally checks required RBAC permissions for a calling microservice.
func (a *AdminService) VerifyToken(ctx context.Context, rawToken string, requiredPermissions []string) VerifyTokenResult {
	if rawToken == "" {
		return VerifyTokenResult{Valid: false, Reason: "missing token"}
	}
	claims, err := a.authSvc.VerifyActiveJWT(ctx, rawToken)
	if err != nil {
		return VerifyTokenResult{Valid: false, Reason: err.Error()}
	}

	res := VerifyTokenResult{Valid: true}
	res.Sub, _ = claims["sub"].(string)
	res.UserID, _ = claims["uid"].(string)
	res.Email, _ = claims["email"].(string)
	res.Name, _ = claims["name"].(string)
	res.ClientID, _ = claims["client_id"].(string)
	res.Scope, _ = claims["scope"].(string)
	res.Jti, _ = claims["jti"].(string)
	if v, ok := claims["exp"].(float64); ok {
		res.Exp = int64(v)
	}
	if v, ok := claims["iat"].(float64); ok {
		res.Iat = int64(v)
	}
	if rawGroups, ok := claims["groups"].([]any); ok {
		for _, g := range rawGroups {
			if s, ok := g.(string); ok {
				res.Groups = append(res.Groups, s)
			}
		}
	}
	if rawPerms, ok := claims["permissions"].([]any); ok {
		for _, p := range rawPerms {
			if s, ok := p.(string); ok {
				res.Permissions = append(res.Permissions, s)
			}
		}
	}

	if len(requiredPermissions) > 0 {
		permSet := make(map[string]struct{}, len(res.Permissions))
		hasWildcard := false
		for _, p := range res.Permissions {
			if p == "*" {
				hasWildcard = true
			}
			permSet[p] = struct{}{}
		}
		if !hasWildcard {
			for _, req := range requiredPermissions {
				if _, ok := permSet[req]; !ok {
					res.Valid = false
					res.Reason = "missing required permission: " + req
					return res
				}
			}
		}
	}
	return res
}

// IntrospectToken delegates RFC 7662 introspection to AuthService.
func (a *AdminService) IntrospectToken(ctx context.Context, clientID, clientSecret, rawToken string) (domain.TokenIntrospectionResponse, error) {
	return a.authSvc.IntrospectToken(ctx, clientID, clientSecret, rawToken)
}

// --- System ---

func (a *AdminService) GetVersion() VersionInfo {
	return VersionInfo{Server: a.version, API: 2}
}

func (a *AdminService) GetDiscovery() domain.DiscoveryDocument {
	return a.authSvc.Discovery()
}
