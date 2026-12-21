package domain

import (
	"crypto/rsa"
	"time"
)

// Claims represents normalized user identity attributes issued in tokens.
type Claims struct {
	UserID            string   `json:"user_id"`
	Username          string   `json:"username,omitempty"`
	PreferredUsername string   `json:"preferred_username,omitempty"`
	Email             string   `json:"email,omitempty"`
	EmailVerified     bool     `json:"email_verified,omitempty"`
	Groups            []string `json:"groups,omitempty"`
}

// Identity is returned by a Connector after authenticating a user.
type Identity struct {
	UserID            string
	Username          string
	PreferredUsername string
	Email             string
	EmailVerified     bool
	Groups            []string
	ConnectorData     []byte
}

// ToClaims converts an Identity into token Claims.
func (i Identity) ToClaims() Claims {
	return Claims{
		UserID:            i.UserID,
		Username:          i.Username,
		PreferredUsername: i.PreferredUsername,
		Email:             i.Email,
		EmailVerified:     i.EmailVerified,
		Groups:            i.Groups,
	}
}

// PKCE holds Proof Key for Code Exchange parameters (RFC 7636).
type PKCE struct {
	CodeChallenge       string `json:"code_challenge,omitempty"`
	CodeChallengeMethod string `json:"code_challenge_method,omitempty"`
}

// Client represents a registered OAuth2/OIDC client application (service)
// along with its per-service grant type restrictions, allowed scopes, and RBAC permissions.
type Client struct {
	ID                string              `json:"id"`
	OrgID             string              `json:"org_id,omitempty"`
	Secret            string              `json:"secret,omitempty"`
	RedirectURIs      []string            `json:"redirect_uris"`
	TrustedPeers      []string            `json:"trusted_peers,omitempty"`
	Public            bool                `json:"public,omitempty"`
	Name              string              `json:"name"`
	LogoURL           string              `json:"logo_url,omitempty"`
	AllowedGrantTypes []string            `json:"allowed_grant_types,omitempty"` // e.g. ["authorization_code","refresh_token","password","urn:ietf:params:oauth:grant-type:token-exchange"]
	AllowedScopes     []string            `json:"allowed_scopes,omitempty"`      // if non-empty, restricts requested scopes for this service
	Permissions       map[string][]string `json:"permissions,omitempty"`         // per-service RBAC: subject (userID / group / "*") -> granted permissions
}

// AuthRequest tracks an in-flight interactive OAuth2/OIDC authorization flow.
type AuthRequest struct {
	ID                  string
	ClientID            string
	ResponseTypes       []string
	Scopes              []string
	RedirectURI         string
	Nonce               string
	State               string
	ForceApprovalPrompt bool
	LoggedIn            bool
	Claims              Claims
	Expiry              time.Time
	ConnectorID         string
	ConnectorData       []byte
	PKCE                PKCE
}

// AuthCode is a short-lived, single-use authorization code.
type AuthCode struct {
	ID            string
	ClientID      string
	RedirectURI   string
	Nonce         string
	Scopes        []string
	ConnectorID   string
	ConnectorData []byte
	Claims        Claims
	Expiry        time.Time
	PKCE          PKCE
}

// RefreshToken supports long-lived sessions with token rotation and reuse grace period.
type RefreshToken struct {
	ID            string
	Token         string
	ObsoleteToken string
	CreatedAt     time.Time
	LastUsed      time.Time
	ClientID      string
	ConnectorID   string
	ConnectorData []byte
	Claims        Claims
	Scopes        []string
	Nonce         string
}

// RefreshTokenRef links an OfflineSession to a RefreshToken for a specific client.
type RefreshTokenRef struct {
	ID        string
	ClientID  string
	CreatedAt time.Time
	LastUsed  time.Time
}

// OfflineSession maps (UserID, ConnID) to active refresh tokens across clients.
type OfflineSession struct {
	UserID        string
	ConnID        string
	Refresh       map[string]*RefreshTokenRef // keyed by ClientID
	ConnectorData []byte
}

// VerificationKey represents a public key kept valid during key rotation rollover.
type VerificationKey struct {
	KeyID     string
	PublicKey *rsa.PublicKey
	Expiry    time.Time
}

// SigningKeys holds the active RSA key pair and non-expired verification keys.
type SigningKeys struct {
	KeyID            string
	PrivateKey       *rsa.PrivateKey
	PublicKey        *rsa.PublicKey
	VerificationKeys []VerificationKey
	NextRotation     time.Time
}

// Password represents a local user credential in the built-in password database.
type Password struct {
	Email    string `json:"email"`
	OrgID    string `json:"org_id,omitempty"`
	Hash     string `json:"hash"` // format: pbkdf2_sha256$<iterations>$<salt_b64>$<dk_b64>
	Username string `json:"username"`
	UserID   string `json:"user_id"`
}

// ConnectorInfo describes a registered identity connector for UI display.
type ConnectorInfo struct {
	ID    string `json:"id"`
	OrgID string `json:"org_id,omitempty"`
	Type  string `json:"type"`
	Name  string `json:"name"`
}

// ConnectorRecord persists a dynamically configured upstream IdP connector in Storage.
type ConnectorRecord struct {
	ID     string `json:"id"`
	OrgID  string `json:"org_id,omitempty"`
	Type   string `json:"type"`
	Name   string `json:"name"`
	Config []byte `json:"config,omitempty"`
}

// TokenResponse is the standard OAuth2/OIDC /token JSON response.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	IDToken      string `json:"id_token,omitempty"`
}

// DeviceTokenStatus tracks the state of a Device Authorization Grant (RFC 8628).
type DeviceTokenStatus string

const (
	DeviceTokenPending  DeviceTokenStatus = "pending"
	DeviceTokenApproved DeviceTokenStatus = "approved"
	DeviceTokenDenied   DeviceTokenStatus = "denied"
)

// DeviceRequest stores an in-flight RFC 8628 device authorization request keyed by UserCode.
type DeviceRequest struct {
	UserCode     string
	DeviceCode   string
	ClientID     string
	ClientSecret string
	Scopes       []string
	Expiry       time.Time
}

// DeviceToken stores the polling state and resulting token for a DeviceCode.
type DeviceToken struct {
	DeviceCode          string
	Status              DeviceTokenStatus
	Token               string // JSON-encoded TokenResponse once approved
	Expiry              time.Time
	LastRequestTime     time.Time
	PollIntervalSeconds int
	PKCE                PKCE
}

// DeviceCodeResponse is returned by POST /device/code (RFC 8628).
type DeviceCodeResponse struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete,omitempty"`
	ExpiresIn               int64  `json:"expires_in"`
	Interval                int    `json:"interval"`
}

// TokenIntrospectionResponse is returned by POST /introspect (RFC 7662).
type TokenIntrospectionResponse struct {
	Active      bool     `json:"active"`
	Scope       string   `json:"scope,omitempty"`
	ClientID    string   `json:"client_id,omitempty"`
	Username    string   `json:"username,omitempty"`
	Email       string   `json:"email,omitempty"`
	TokenType   string   `json:"token_type,omitempty"`
	Exp         int64    `json:"exp,omitempty"`
	Iat         int64    `json:"iat,omitempty"`
	Sub         string   `json:"sub,omitempty"`
	Aud         any      `json:"aud,omitempty"`
	Iss         string   `json:"iss,omitempty"`
	Jti         string   `json:"jti,omitempty"`
	Groups      []string `json:"groups,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}

// Developer represents a developer account signing into the Identity Console via Google/GitHub/OIDC.
type Developer struct {
	ID             string    `json:"id"`
	Email          string    `json:"email"`
	Name           string    `json:"name"`
	Provider       string    `json:"provider"`
	ProviderUserID string    `json:"provider_user_id"`
	CreatedAt      time.Time `json:"created_at"`
	LastLoginAt    time.Time `json:"last_login_at"`
}

// Organization represents a workspace/tenant owning OAuth2 clients and team members.
type Organization struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	OwnerID   string    `json:"owner_id"`
	CreatedAt time.Time `json:"created_at"`
}

// OrgMember links a Developer to an Organization with a role (owner | admin | member).
type OrgMember struct {
	OrgID       string    `json:"org_id"`
	DeveloperID string    `json:"developer_id"`
	Email       string    `json:"email"`
	Name        string    `json:"name,omitempty"`
	Role        string    `json:"role"`
	JoinedAt    time.Time `json:"joined_at"`
}

// OrgConfig stores per-organization branding and OAuth2/OIDC settings isolated per tenant.
type OrgConfig struct {
	OrgID                  string    `json:"org_id"`
	FrontendName           string    `json:"frontend_name"`
	LogoURL                string    `json:"logo_url,omitempty"`
	SkipApprovalScreen     bool      `json:"skip_approval_screen"`
	IDTokenTTLSeconds      int64     `json:"id_token_ttl_seconds"`
	RefreshTokenTTLSeconds int64     `json:"refresh_token_ttl_seconds"`
	AllowedOrigins         []string  `json:"allowed_origins,omitempty"`
	UpdatedAt              time.Time `json:"updated_at"`
}

// DiscoveryDocument is served at /.well-known/openid-configuration.
type DiscoveryDocument struct {
	Issuer                            string   `json:"issuer"`
	AuthorizationEndpoint             string   `json:"authorization_endpoint"`
	TokenEndpoint                     string   `json:"token_endpoint"`
	JWKSURI                           string   `json:"jwks_uri"`
	UserInfoEndpoint                  string   `json:"userinfo_endpoint"`
	DeviceAuthorizationEndpoint       string   `json:"device_authorization_endpoint,omitempty"`
	RevocationEndpoint                string   `json:"revocation_endpoint,omitempty"`
	IntrospectionEndpoint             string   `json:"introspection_endpoint,omitempty"`
	EndSessionEndpoint                string   `json:"end_session_endpoint,omitempty"`
	ResponseTypesSupported            []string `json:"response_types_supported"`
	SubjectTypesSupported             []string `json:"subject_types_supported"`
	IDTokenSigningAlgValuesSupported  []string `json:"id_token_signing_alg_values_supported"`
	ScopesSupported                   []string `json:"scopes_supported"`
	TokenEndpointAuthMethodsSupported []string `json:"token_endpoint_auth_methods_supported"`
	ClaimsSupported                   []string `json:"claims_supported"`
	GrantTypesSupported               []string `json:"grant_types_supported"`
	CodeChallengeMethodsSupported     []string `json:"code_challenge_methods_supported"`
}
