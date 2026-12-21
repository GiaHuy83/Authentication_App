package facebook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"dex-auth/internal/domain"
)

// Config configures the dedicated Facebook OAuth2 / Graph API connector.
type Config struct {
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret"`
	RedirectURI  string   `json:"redirect_uri"`
	Scopes       []string `json:"scopes,omitempty"`

	// Optional endpoint overrides (for API version pinning or unit tests).
	AuthURL     string `json:"auth_url,omitempty"`
	TokenURL    string `json:"token_url,omitempty"`
	UserInfoURL string `json:"userinfo_url,omitempty"`
}

// Connector implements domain.CallbackConnector for Facebook Login (Graph API v19.0).
type Connector struct {
	info       domain.ConnectorInfo
	cfg        Config
	httpClient *http.Client
}

// New constructs a Facebook OAuth2 connector.
func New(id, name string, cfg Config, httpClient *http.Client) (*Connector, error) {
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, errors.New("facebook connector requires client_id and client_secret")
	}
	if id == "" {
		id = "facebook"
	}
	if name == "" {
		name = "Facebook"
	}
	if cfg.AuthURL == "" {
		cfg.AuthURL = "https://www.facebook.com/v19.0/dialog/oauth"
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = "https://graph.facebook.com/v19.0/oauth/access_token"
	}
	if cfg.UserInfoURL == "" {
		cfg.UserInfoURL = "https://graph.facebook.com/v19.0/me?fields=id,name,email"
	}
	if len(cfg.Scopes) == 0 {
		cfg.Scopes = []string{"email", "public_profile"}
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Connector{
		info: domain.ConnectorInfo{
			ID:   id,
			Type: "facebook",
			Name: name,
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
	q.Set("scope", strings.Join(c.cfg.Scopes, ","))
	q.Set("state", state)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (c *Connector) HandleCallback(_ []string, r *http.Request) (domain.Identity, error) {
	if errParam := r.URL.Query().Get("error"); errParam != "" {
		return domain.Identity{}, fmt.Errorf("facebook error %s: %s", errParam, r.URL.Query().Get("error_description"))
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		return domain.Identity{}, errors.New("missing facebook authorization code")
	}

	accessToken, err := c.exchangeCode(r.Context(), code)
	if err != nil {
		return domain.Identity{}, err
	}

	return c.fetchProfile(r.Context(), accessToken)
}

func (c *Connector) exchangeCode(ctx context.Context, code string) (string, error) {
	u, err := url.Parse(c.cfg.TokenURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("client_id", c.cfg.ClientID)
	q.Set("client_secret", c.cfg.ClientSecret)
	q.Set("code", code)
	if c.cfg.RedirectURI != "" {
		q.Set("redirect_uri", c.cfg.RedirectURI)
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("facebook token exchange returned %d: %s", resp.StatusCode, string(body))
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		return "", errors.New("facebook token response missing access_token")
	}
	return out.AccessToken, nil
}

func (c *Connector) fetchProfile(ctx context.Context, accessToken string) (domain.Identity, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.UserInfoURL, nil)
	if err != nil {
		return domain.Identity{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return domain.Identity{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return domain.Identity{}, fmt.Errorf("facebook graph /me returned %d", resp.StatusCode)
	}
	var profile struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&profile); err != nil {
		return domain.Identity{}, err
	}
	if profile.ID == "" {
		return domain.Identity{}, errors.New("facebook profile missing id")
	}
	return domain.Identity{
		UserID:            profile.ID,
		Username:          profile.Name,
		PreferredUsername: profile.Name,
		Email:             profile.Email,
		EmailVerified:     profile.Email != "",
	}, nil
}
