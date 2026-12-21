package domain

import (
	"context"
	"net/http"
	"time"
)

// Storage defines the persistence port required by the Auth Service.
// Implementations must be safe for concurrent use by multiple goroutines.
type Storage interface {
	// Clients
	CreateClient(ctx context.Context, c Client) error
	UpdateClient(ctx context.Context, id string, updater func(c Client) (Client, error)) error
	GetClient(ctx context.Context, id string) (Client, error)
	ListClients(ctx context.Context) ([]Client, error)
	DeleteClient(ctx context.Context, id string) error

	// AuthRequests
	CreateAuthRequest(ctx context.Context, a AuthRequest) error
	GetAuthRequest(ctx context.Context, id string) (AuthRequest, error)
	UpdateAuthRequest(ctx context.Context, id string, updater func(a AuthRequest) (AuthRequest, error)) error
	DeleteAuthRequest(ctx context.Context, id string) error

	// AuthCodes (single-use)
	CreateAuthCode(ctx context.Context, c AuthCode) error
	ConsumeAuthCode(ctx context.Context, id string) (AuthCode, error)

	// RefreshTokens
	CreateRefreshToken(ctx context.Context, r RefreshToken) error
	GetRefreshToken(ctx context.Context, id string) (RefreshToken, error)
	ListRefreshTokens(ctx context.Context) ([]RefreshToken, error)
	UpdateRefreshToken(ctx context.Context, id string, updater func(r RefreshToken) (RefreshToken, error)) error
	DeleteRefreshToken(ctx context.Context, id string) error

	// OfflineSessions
	GetOfflineSession(ctx context.Context, userID, connID string) (OfflineSession, error)
	UpsertOfflineSession(ctx context.Context, userID, connID string, updater func(s OfflineSession) (OfflineSession, error)) error

	// Device Flow (RFC 8628)
	CreateDeviceRequest(ctx context.Context, d DeviceRequest) error
	GetDeviceRequest(ctx context.Context, userCode string) (DeviceRequest, error)
	DeleteDeviceRequest(ctx context.Context, userCode string) error
	CreateDeviceToken(ctx context.Context, t DeviceToken) error
	GetDeviceToken(ctx context.Context, deviceCode string) (DeviceToken, error)
	UpdateDeviceToken(ctx context.Context, deviceCode string, updater func(t DeviceToken) (DeviceToken, error)) error
	DeleteDeviceToken(ctx context.Context, deviceCode string) error

	// SigningKeys
	GetKeys(ctx context.Context) (SigningKeys, error)
	UpdateKeys(ctx context.Context, updater func(old SigningKeys) (SigningKeys, error)) error

	// Local Passwords
	CreatePassword(ctx context.Context, p Password) error
	UpdatePassword(ctx context.Context, email string, updater func(p Password) (Password, error)) error
	GetPassword(ctx context.Context, email string) (Password, error)
	ListPasswords(ctx context.Context) ([]Password, error)
	DeletePassword(ctx context.Context, email string) error

	// Dynamic Connectors (persisted upstream IdPs)
	CreateConnector(ctx context.Context, c ConnectorRecord) error
	GetConnector(ctx context.Context, id string) (ConnectorRecord, error)
	ListConnectors(ctx context.Context) ([]ConnectorRecord, error)
	DeleteConnector(ctx context.Context, id string) error

	// Garbage Collection
	GarbageCollect(ctx context.Context, now time.Time) (int, error)
}

// Connector is the base interface for all upstream/local identity providers.
type Connector interface {
	Info() ConnectorInfo
}

// PasswordConnector authenticates users directly via username/email and password (e.g., Local DB, LDAP).
type PasswordConnector interface {
	Connector
	Login(ctx context.Context, scopes []string, username, password string) (Identity, bool, error)
}

// CallbackConnector authenticates users via an external OAuth2/OIDC redirect callback.
type CallbackConnector interface {
	Connector
	LoginURL(scopes []string, callbackURL, state string) (string, error)
	HandleCallback(scopes []string, r *http.Request) (Identity, error)
}

// RefreshConnector optionally refreshes user claims/groups from upstream during refresh_token grants.
type RefreshConnector interface {
	Connector
	Refresh(ctx context.Context, scopes []string, identity Identity) (Identity, error)
}

// RevocationStore manages fast JWT blacklisting, global user logout timestamps,
// and user-to-refresh-token indexing (implemented by Redis in production or in-memory for dev/tests).
type RevocationStore interface {
	// BlacklistJWT marks a specific JWT ID (jti) as revoked until its natural expiration (ttl).
	BlacklistJWT(ctx context.Context, jti string, ttl time.Duration) error
	// IsJWTBlacklisted reports whether a JWT ID (jti) is currently blacklisted.
	IsJWTBlacklisted(ctx context.Context, jti string) (bool, error)

	// RevokeUserTokensBefore invalidates all JWTs issued at or before the given timestamp for userID.
	RevokeUserTokensBefore(ctx context.Context, userID string, before time.Time, ttl time.Duration) error
	// GetUserRevokedBefore returns the global logout cutoff timestamp for userID (zero time if none).
	GetUserRevokedBefore(ctx context.Context, userID string) (time.Time, error)

	// TrackUserRefreshToken indexes an active refresh token ID under a user for fast global revocation.
	TrackUserRefreshToken(ctx context.Context, userID, tokenID string, ttl time.Duration) error
	// UntrackUserRefreshToken removes a refresh token ID from a user's active index.
	UntrackUserRefreshToken(ctx context.Context, userID, tokenID string) error
	// ListUserRefreshTokenIDs returns all tracked refresh token IDs for a user.
	ListUserRefreshTokenIDs(ctx context.Context, userID string) ([]string, error)
	// ClearUserRefreshTokens clears the user's tracked refresh token set.
	ClearUserRefreshTokens(ctx context.Context, userID string) error

	// Ping checks backend health (used by /healthz/ready).
	Ping(ctx context.Context) error
}

// OrgStore persists Developer accounts (Google/GitHub login) and Organization memberships.
type OrgStore interface {
	UpsertDeveloper(ctx context.Context, d Developer) (Developer, error)
	GetDeveloperByID(ctx context.Context, id string) (Developer, error)
	GetDeveloperByEmail(ctx context.Context, email string) (Developer, error)

	CreateOrganization(ctx context.Context, org Organization) error
	ListOrganizationsByDeveloper(ctx context.Context, developerID string) ([]Organization, error)

	AddOrgMember(ctx context.Context, m OrgMember) error
	ListOrgMembers(ctx context.Context, orgID string) ([]OrgMember, error)
	RemoveOrgMember(ctx context.Context, orgID, developerID string) error
	IsOrgMember(ctx context.Context, orgID, developerID string) (bool, string, error)

	GetOrgConfig(ctx context.Context, orgID string) (OrgConfig, error)
	UpsertOrgConfig(ctx context.Context, cfg OrgConfig) error
}
