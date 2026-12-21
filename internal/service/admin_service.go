package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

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
		version: version,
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

func (a *AdminService) CreatePassword(ctx context.Context, email, username, userID, plaintextPassword, preHashed string) (domain.Password, error) {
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

// --- System ---

func (a *AdminService) GetVersion() VersionInfo {
	return VersionInfo{Server: a.version, API: 2}
}

func (a *AdminService) GetDiscovery() domain.DiscoveryDocument {
	return a.authSvc.Discovery()
}
