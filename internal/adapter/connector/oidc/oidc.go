package oidc

import (
	"context"
	stdcrypto "crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"dex-auth/internal/domain"
)

// Config configures an upstream OIDC or OAuth2 connector (Google, GitHub, GitLab, Keycloak, Entra ID, etc.).
type Config struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Issuer       string   `json:"issuer,omitempty"` // If set, auto-discovers endpoints + jwks_uri via /.well-known/openid-configuration
	AuthURL      string   `json:"auth_url,omitempty"`
	TokenURL     string   `json:"token_url,omitempty"`
	UserInfoURL  string   `json:"userinfo_url,omitempty"`
	JWKSURL      string   `json:"jwks_url,omitempty"`
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret"`
	RedirectURI  string   `json:"redirect_uri"`
	Scopes       []string `json:"scopes,omitempty"`
	UserIDClaim  string   `json:"user_id_claim,omitempty"`
	EmailClaim   string   `json:"email_claim,omitempty"`
	NameClaim    string   `json:"name_claim,omitempty"`
	GroupsClaim  string   `json:"groups_claim,omitempty"`
}

// Connector implements domain.CallbackConnector and domain.RefreshConnector
// against any standard OAuth2 / OIDC upstream provider with real JWKS RS256 verification.
type Connector struct {
	info       domain.ConnectorInfo
	cfg        Config
	httpClient *http.Client

	jwksMu      sync.RWMutex
	jwksKeys    map[string]*rsa.PublicKey
	jwksFetched time.Time
}

// New constructs an OIDC/OAuth2 upstream connector. If Issuer is configured without
// explicit URLs, it fetches /.well-known/openid-configuration automatically.
func New(ctx context.Context, cfg Config, httpClient *http.Client) (*Connector, error) {
	if cfg.ID == "" || cfg.ClientID == "" {
		return nil, errors.New("oidc connector requires id and client_id")
	}
	if cfg.Name == "" {
		cfg.Name = cfg.ID
	}
	if len(cfg.Scopes) == 0 {
		cfg.Scopes = []string{"openid", "email", "profile"}
	}
	if cfg.UserIDClaim == "" {
		cfg.UserIDClaim = "sub"
	}
	if cfg.EmailClaim == "" {
		cfg.EmailClaim = "email"
	}
	if cfg.NameClaim == "" {
		cfg.NameClaim = "name"
	}
	if cfg.GroupsClaim == "" {
		cfg.GroupsClaim = "groups"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}

	if cfg.Issuer != "" && (cfg.AuthURL == "" || cfg.TokenURL == "") {
		if err := discoverEndpoints(ctx, httpClient, &cfg); err != nil {
			return nil, fmt.Errorf("oidc discovery for %s: %w", cfg.ID, err)
		}
	}
	if cfg.AuthURL == "" || cfg.TokenURL == "" {
		return nil, fmt.Errorf("oidc connector %s requires auth_url and token_url (or discoverable issuer)", cfg.ID)
	}

	return &Connector{
		info: domain.ConnectorInfo{
			ID:   cfg.ID,
			Type: "oidc",
			Name: cfg.Name,
		},
		cfg:        cfg,
		httpClient: httpClient,
	}, nil
}

func (c *Connector) Info() domain.ConnectorInfo {
	return c.info
}

func (c *Connector) LoginURL(_ []string, callbackURL, state string) (string, error) {
	u, err := url.Parse(c.cfg.AuthURL)
	if err != nil {
		return "", err
	}
	redirectURI := c.cfg.RedirectURI
	if redirectURI == "" {
		redirectURI = callbackURL
	}
	q := u.Query()
	q.Set("client_id", c.cfg.ClientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", "code")
	q.Set("scope", strings.Join(c.cfg.Scopes, " "))
	q.Set("state", state)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

type upstreamTokenResp struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	TokenType    string `json:"token_type"`
}

type connectorState struct {
	RefreshToken string `json:"refresh_token,omitempty"`
}

func (c *Connector) HandleCallback(_ []string, r *http.Request) (domain.Identity, error) {
	if errParam := r.URL.Query().Get("error"); errParam != "" {
		return domain.Identity{}, fmt.Errorf("upstream error %s: %s", errParam, r.URL.Query().Get("error_description"))
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		return domain.Identity{}, errors.New("missing authorization code in upstream callback")
	}

	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {c.cfg.ClientID},
		"client_secret": {c.cfg.ClientSecret},
	}
	if c.cfg.RedirectURI != "" {
		form.Set("redirect_uri", c.cfg.RedirectURI)
	}

	tok, err := c.postToken(r.Context(), form)
	if err != nil {
		return domain.Identity{}, err
	}
	return c.buildIdentity(r.Context(), tok)
}

func (c *Connector) Refresh(ctx context.Context, _ []string, identity domain.Identity) (domain.Identity, error) {
	var st connectorState
	if len(identity.ConnectorData) > 0 {
		_ = json.Unmarshal(identity.ConnectorData, &st)
	}
	if st.RefreshToken == "" {
		// Upstream did not issue a refresh token; keep existing identity.
		return identity, nil
	}

	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {st.RefreshToken},
		"client_id":     {c.cfg.ClientID},
		"client_secret": {c.cfg.ClientSecret},
	}
	tok, err := c.postToken(ctx, form)
	if err != nil {
		return domain.Identity{}, err
	}
	if tok.RefreshToken == "" {
		tok.RefreshToken = st.RefreshToken
	}
	return c.buildIdentity(ctx, tok)
}

func (c *Connector) postToken(ctx context.Context, form url.Values) (upstreamTokenResp, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return upstreamTokenResp{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return upstreamTokenResp{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return upstreamTokenResp{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return upstreamTokenResp{}, fmt.Errorf("upstream token endpoint returned %d: %s", resp.StatusCode, string(body))
	}

	var tok upstreamTokenResp
	if err := json.Unmarshal(body, &tok); err != nil {
		return upstreamTokenResp{}, fmt.Errorf("decode upstream token response: %w", err)
	}
	return tok, nil
}

func (c *Connector) buildIdentity(ctx context.Context, tok upstreamTokenResp) (domain.Identity, error) {
	claims := make(map[string]any)

	// 1. Verify and extract claims from upstream id_token (if present).
	if tok.IDToken != "" {
		var (
			parsed map[string]any
			err    error
		)
		if c.cfg.JWKSURL != "" {
			parsed, err = c.verifyUpstreamIDToken(ctx, tok.IDToken)
			if err != nil {
				return domain.Identity{}, fmt.Errorf("verify upstream id_token: %w", err)
			}
		} else {
			parsed, err = decodeJWTPayload(tok.IDToken)
			if err != nil {
				return domain.Identity{}, fmt.Errorf("decode upstream id_token: %w", err)
			}
		}
		for k, v := range parsed {
			claims[k] = v
		}
	}

	// 2. Enrich from userinfo_url (works for both OIDC and pure OAuth2 like GitHub).
	if c.cfg.UserInfoURL != "" && tok.AccessToken != "" {
		if ui, err := c.fetchUserInfo(ctx, tok.AccessToken); err == nil {
			for k, v := range ui {
				claims[k] = v
			}
		} else if len(claims) == 0 {
			return domain.Identity{}, err
		}
	}

	userID := claimString(claims, c.cfg.UserIDClaim)
	if userID == "" {
		userID = claimString(claims, "id")
	}
	if userID == "" {
		return domain.Identity{}, errors.New("upstream claims missing user id")
	}

	email := claimString(claims, c.cfg.EmailClaim)
	name := claimString(claims, c.cfg.NameClaim)
	pref := claimString(claims, "preferred_username")
	if pref == "" {
		pref = claimString(claims, "login") // GitHub compatibility
	}
	if name == "" {
		name = pref
	}
	emailVerified, _ := claims["email_verified"].(bool)

	var groups []string
	if rawGroups, ok := claims[c.cfg.GroupsClaim].([]any); ok {
		for _, g := range rawGroups {
			if s, ok := g.(string); ok {
				groups = append(groups, s)
			}
		}
	}

	connData, _ := json.Marshal(connectorState{RefreshToken: tok.RefreshToken})
	return domain.Identity{
		UserID:            userID,
		Username:          name,
		PreferredUsername: pref,
		Email:             email,
		EmailVerified:     emailVerified,
		Groups:            groups,
		ConnectorData:     connData,
	}, nil
}

func (c *Connector) fetchUserInfo(ctx context.Context, accessToken string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.UserInfoURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("upstream userinfo returned %d", resp.StatusCode)
	}
	var out map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func discoverEndpoints(ctx context.Context, client *http.Client, cfg *Config) error {
	urlStr := strings.TrimRight(cfg.Issuer, "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("discovery returned status %d", resp.StatusCode)
	}
	var doc struct {
		AuthURL     string `json:"authorization_endpoint"`
		TokenURL    string `json:"token_endpoint"`
		UserInfoURL string `json:"userinfo_endpoint"`
		JWKSURI     string `json:"jwks_uri"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc); err != nil {
		return err
	}
	if cfg.AuthURL == "" {
		cfg.AuthURL = doc.AuthURL
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = doc.TokenURL
	}
	if cfg.UserInfoURL == "" {
		cfg.UserInfoURL = doc.UserInfoURL
	}
	if cfg.JWKSURL == "" {
		cfg.JWKSURL = doc.JWKSURI
	}
	return nil
}

// verifyUpstreamIDToken verifies an upstream OIDC ID Token's RS256 signature against
// the upstream provider's JWKS endpoint, as well as exp, iss, and aud claims.
func (c *Connector) verifyUpstreamIDToken(ctx context.Context, rawJWT string) (map[string]any, error) {
	parts := strings.Split(rawJWT, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed upstream jwt")
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("invalid jwt header encoding")
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return nil, errors.New("invalid jwt header json")
	}
	if header.Alg != "RS256" {
		return nil, fmt.Errorf("unsupported upstream id_token alg: %s", header.Alg)
	}

	pub, err := c.getUpstreamPublicKey(ctx, header.Kid)
	if err != nil {
		return nil, err
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("invalid jwt signature encoding")
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(pub, stdcrypto.SHA256, digest[:], sigBytes); err != nil {
		return nil, errors.New("invalid upstream id_token signature")
	}

	claims, err := decodeJWTPayload(rawJWT)
	if err != nil {
		return nil, err
	}

	// Validate exp (30s clock skew tolerance).
	if expRaw, ok := claims["exp"].(float64); ok {
		if time.Now().Unix() > int64(expRaw)+30 {
			return nil, errors.New("upstream id_token expired")
		}
	}

	// Validate iss if configured.
	if c.cfg.Issuer != "" {
		iss, _ := claims["iss"].(string)
		if strings.TrimRight(iss, "/") != strings.TrimRight(c.cfg.Issuer, "/") {
			return nil, fmt.Errorf("upstream id_token issuer mismatch: got %q", iss)
		}
	}

	// Validate aud contains our client_id.
	if !audienceMatches(claims["aud"], c.cfg.ClientID) {
		return nil, errors.New("upstream id_token audience does not match client_id")
	}

	return claims, nil
}

func (c *Connector) getUpstreamPublicKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	c.jwksMu.RLock()
	if time.Since(c.jwksFetched) < 5*time.Minute && len(c.jwksKeys) > 0 {
		if pub, ok := lookupKey(c.jwksKeys, kid); ok {
			c.jwksMu.RUnlock()
			return pub, nil
		}
	}
	c.jwksMu.RUnlock()

	if err := c.refreshJWKS(ctx); err != nil {
		return nil, err
	}

	c.jwksMu.RLock()
	defer c.jwksMu.RUnlock()
	if pub, ok := lookupKey(c.jwksKeys, kid); ok {
		return pub, nil
	}
	return nil, fmt.Errorf("upstream signing key kid=%q not found in JWKS", kid)
}

func lookupKey(keys map[string]*rsa.PublicKey, kid string) (*rsa.PublicKey, bool) {
	if kid != "" {
		pub, ok := keys[kid]
		return pub, ok
	}
	if len(keys) == 1 {
		for _, pub := range keys {
			return pub, true
		}
	}
	return nil, false
}

func (c *Connector) refreshJWKS(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.JWKSURL, nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("upstream jwks returned status %d", resp.StatusCode)
	}
	var jwks struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&jwks); err != nil {
		return err
	}

	parsed := make(map[string]*rsa.PublicKey, len(jwks.Keys))
	for _, k := range jwks.Keys {
		if k.Kty != "RSA" || k.N == "" || k.E == "" {
			continue
		}
		nBytes, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			continue
		}
		eBytes, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			continue
		}
		eInt := int(new(big.Int).SetBytes(eBytes).Int64())
		if eInt <= 0 {
			continue
		}
		parsed[k.Kid] = &rsa.PublicKey{
			N: new(big.Int).SetBytes(nBytes),
			E: eInt,
		}
	}

	c.jwksMu.Lock()
	c.jwksKeys = parsed
	c.jwksFetched = time.Now()
	c.jwksMu.Unlock()
	return nil
}

func audienceMatches(aud any, clientID string) bool {
	switch v := aud.(type) {
	case string:
		return v == clientID
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == clientID {
				return true
			}
		}
	}
	return false
}

func decodeJWTPayload(jwtStr string) (map[string]any, error) {
	parts := strings.Split(jwtStr, ".")
	if len(parts) < 2 {
		return nil, errors.New("invalid jwt")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var claims map[string]any
	if err := json.Unmarshal(raw, &claims); err != nil {
		return nil, err
	}
	return claims, nil
}

func claimString(claims map[string]any, key string) string {
	v, ok := claims[key]
	if !ok || v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return s
	case float64:
		return fmt.Sprintf("%.0f", s)
	default:
		return fmt.Sprint(v)
	}
}
