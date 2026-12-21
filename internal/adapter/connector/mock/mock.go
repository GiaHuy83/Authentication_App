package mock

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"dex-auth/internal/domain"
)

// Connector is a zero-config federated CallbackConnector + RefreshConnector
// useful for local development and testing OIDC redirect flows without external credentials.
type Connector struct {
	info     domain.ConnectorInfo
	identity domain.Identity
}

// New creates a mock federated connector returning a fixed demo identity.
func New(id, name string) *Connector {
	if id == "" {
		id = "mock"
	}
	if name == "" {
		name = "Mock Federated IdP"
	}
	return &Connector{
		info: domain.ConnectorInfo{
			ID:   id,
			Type: "mockCallback",
			Name: name,
		},
		identity: domain.Identity{
			UserID:            "mock-user-001",
			Username:          "Jane Doe",
			PreferredUsername: "janedoe",
			Email:             "jane.doe@example.com",
			EmailVerified:     true,
			Groups:            []string{"developers", "admins"},
		},
	}
}

func (c *Connector) Info() domain.ConnectorInfo {
	return c.info
}

func (c *Connector) LoginURL(_ []string, callbackURL, state string) (string, error) {
	u, err := url.Parse(callbackURL)
	if err != nil {
		return "", fmt.Errorf("parse callback url: %w", err)
	}
	q := u.Query()
	q.Set("state", state)
	q.Set("code", "mock-upstream-code")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (c *Connector) HandleCallback(_ []string, r *http.Request) (domain.Identity, error) {
	if r.URL.Query().Get("code") == "" {
		return domain.Identity{}, fmt.Errorf("missing mock callback code")
	}
	return c.identity, nil
}

func (c *Connector) Refresh(_ context.Context, _ []string, identity domain.Identity) (domain.Identity, error) {
	// Return fresh claims from upstream.
	identity.Groups = c.identity.Groups
	identity.Email = c.identity.Email
	return identity, nil
}
