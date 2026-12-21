package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"dex-auth/internal/domain"
)

// Config configures the dedicated GitHub OAuth2 connector (supports GitHub.com and GitHub Enterprise).
type Config struct {
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret"`
	RedirectURI  string   `json:"redirect_uri"`
	Scopes       []string `json:"scopes,omitempty"`
	LoadOrgs     bool     `json:"load_orgs,omitempty"` // if true, fetches /user/orgs into Identity.Groups

	// Optional endpoint overrides (for GitHub Enterprise or unit tests).
	AuthURL    string `json:"auth_url,omitempty"`
	TokenURL   string `json:"token_url,omitempty"`
	APIBaseURL string `json:"api_base_url,omitempty"`
}

// Connector implements domain.CallbackConnector for GitHub OAuth2,
// handling User-Agent requirements, private emails via /user/emails, and orgs via /user/orgs.
type Connector struct {
	info       domain.ConnectorInfo
	cfg        Config
	httpClient *http.Client
}

// New constructs a GitHub OAuth2 connector.
func New(id, name string, cfg Config, httpClient *http.Client) (*Connector, error) {
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, errors.New("github connector requires client_id and client_secret")
	}
	if id == "" {
		id = "github"
	}
	if name == "" {
		name = "GitHub"
	}
	if cfg.AuthURL == "" {
		cfg.AuthURL = "https://github.com/login/oauth/authorize"
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = "https://github.com/login/oauth/access_token"
	}
	if cfg.APIBaseURL == "" {
		cfg.APIBaseURL = "https://api.github.com"
	}
	cfg.APIBaseURL = strings.TrimRight(cfg.APIBaseURL, "/")
	if len(cfg.Scopes) == 0 {
		cfg.Scopes = []string{"read:user", "user:email"}
		if cfg.LoadOrgs {
			cfg.Scopes = append(cfg.Scopes, "read:org")
		}
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Connector{
		info: domain.ConnectorInfo{
			ID:   id,
			Type: "github",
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
	q.Set("scope", strings.Join(c.cfg.Scopes, " "))
	q.Set("state", state)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (c *Connector) HandleCallback(_ []string, r *http.Request) (domain.Identity, error) {
	if errParam := r.URL.Query().Get("error"); errParam != "" {
		return domain.Identity{}, fmt.Errorf("github error %s: %s", errParam, r.URL.Query().Get("error_description"))
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		return domain.Identity{}, errors.New("missing github authorization code")
	}

	accessToken, err := c.exchangeCode(r.Context(), code)
	if err != nil {
		return domain.Identity{}, err
	}

	user, err := c.fetchUser(r.Context(), accessToken)
	if err != nil {
		return domain.Identity{}, err
	}

	email := user.Email
	emailVerified := email != ""
	if email == "" {
		if primaryEmail, verified, err := c.fetchPrimaryEmail(r.Context(), accessToken); err == nil && primaryEmail != "" {
			email = primaryEmail
			emailVerified = verified
		}
	}

	var groups []string
	if c.cfg.LoadOrgs {
		if orgs, err := c.fetchOrgs(r.Context(), accessToken); err == nil {
			groups = orgs
		}
	}

	name := user.Name
	if name == "" {
		name = user.Login
	}

	return domain.Identity{
		UserID:            strconv.FormatInt(user.ID, 10),
		Username:          name,
		PreferredUsername: user.Login,
		Email:             email,
		EmailVerified:     emailVerified,
		Groups:            groups,
	}, nil
}

func (c *Connector) exchangeCode(ctx context.Context, code string) (string, error) {
	form := url.Values{
		"client_id":     {c.cfg.ClientID},
		"client_secret": {c.cfg.ClientSecret},
		"code":          {code},
	}
	if c.cfg.RedirectURI != "" {
		form.Set("redirect_uri", c.cfg.RedirectURI)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "dex-auth")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("github token exchange returned %d: %s", resp.StatusCode, string(body))
	}
	var out struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return "", err
	}
	if out.Error != "" || out.AccessToken == "" {
		return "", fmt.Errorf("github token error: %s", out.Error)
	}
	return out.AccessToken, nil
}

type githubUser struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (c *Connector) fetchUser(ctx context.Context, token string) (githubUser, error) {
	var u githubUser
	if err := c.getJSON(ctx, c.cfg.APIBaseURL+"/user", token, &u); err != nil {
		return githubUser{}, err
	}
	if u.ID == 0 {
		return githubUser{}, errors.New("github /user missing id")
	}
	return u, nil
}

func (c *Connector) fetchPrimaryEmail(ctx context.Context, token string) (string, bool, error) {
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := c.getJSON(ctx, c.cfg.APIBaseURL+"/user/emails", token, &emails); err != nil {
		return "", false, err
	}
	for _, e := range emails {
		if e.Primary && e.Verified {
			return e.Email, true, nil
		}
	}
	for _, e := range emails {
		if e.Primary {
			return e.Email, e.Verified, nil
		}
	}
	if len(emails) > 0 {
		return emails[0].Email, emails[0].Verified, nil
	}
	return "", false, nil
}

func (c *Connector) fetchOrgs(ctx context.Context, token string) ([]string, error) {
	var orgs []struct {
		Login string `json:"login"`
	}
	if err := c.getJSON(ctx, c.cfg.APIBaseURL+"/user/orgs", token, &orgs); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(orgs))
	for _, o := range orgs {
		if o.Login != "" {
			out = append(out, o.Login)
		}
	}
	return out, nil
}

func (c *Connector) getJSON(ctx context.Context, endpoint, token string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "dex-auth")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("github %s returned %d", endpoint, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(dst)
}
