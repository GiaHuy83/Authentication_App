package connector

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"dex-auth/internal/adapter/connector/facebook"
	"dex-auth/internal/adapter/connector/github"
	"dex-auth/internal/adapter/connector/local"
	"dex-auth/internal/adapter/connector/mock"
	"dex-auth/internal/adapter/connector/oidc"
	"dex-auth/internal/domain"
)

// Spec is the unified config entry for any identity provider connector.
// New providers can be plugged into Factory without modifying core auth or HTTP layers.
type Spec struct {
	Type   string          `json:"type"`   // oidc | google | github | facebook | local | mock
	ID     string          `json:"id"`
	Name   string          `json:"name"`
	Config json.RawMessage `json:"config,omitempty"`
}

// Builder instantiates a domain.Connector from a Spec.
type Builder func(ctx context.Context, spec Spec) (domain.Connector, error)

// Factory maps connector types to their constructors (Open/Closed Principle).
type Factory struct {
	builders map[string]Builder
}

// NewDefaultFactory registers all built-in connector builders:
// local, mock, oidc, google (OIDC preset), github, and facebook.
func NewDefaultFactory(store domain.Storage, httpClient *http.Client) *Factory {
	f := &Factory{
		builders: make(map[string]Builder),
	}

	f.Register("local", func(_ context.Context, spec Spec) (domain.Connector, error) {
		return local.New(spec.ID, spec.Name, store), nil
	})

	f.Register("mock", func(_ context.Context, spec Spec) (domain.Connector, error) {
		return mock.New(spec.ID, spec.Name), nil
	})

	f.Register("oidc", func(ctx context.Context, spec Spec) (domain.Connector, error) {
		var cfg oidc.Config
		if len(spec.Config) > 0 {
			if err := json.Unmarshal(spec.Config, &cfg); err != nil {
				return nil, fmt.Errorf("parse oidc config for %s: %w", spec.ID, err)
			}
		}
		if cfg.ID == "" {
			cfg.ID = spec.ID
		}
		if cfg.Name == "" {
			cfg.Name = spec.Name
		}
		return oidc.New(ctx, cfg, httpClient)
	})

	// Google preset: standard OIDC auto-discovery with https://accounts.google.com.
	f.Register("google", func(ctx context.Context, spec Spec) (domain.Connector, error) {
		var cfg oidc.Config
		if len(spec.Config) > 0 {
			if err := json.Unmarshal(spec.Config, &cfg); err != nil {
				return nil, fmt.Errorf("parse google config for %s: %w", spec.ID, err)
			}
		}
		if cfg.ID == "" {
			cfg.ID = spec.ID
		}
		if cfg.ID == "" {
			cfg.ID = "google"
		}
		if cfg.Name == "" {
			cfg.Name = spec.Name
		}
		if cfg.Name == "" {
			cfg.Name = "Google"
		}
		if cfg.Issuer == "" {
			cfg.Issuer = "https://accounts.google.com"
		}
		if len(cfg.Scopes) == 0 {
			cfg.Scopes = []string{"openid", "email", "profile"}
		}
		return oidc.New(ctx, cfg, httpClient)
	})

	f.Register("github", func(_ context.Context, spec Spec) (domain.Connector, error) {
		var cfg github.Config
		if len(spec.Config) > 0 {
			if err := json.Unmarshal(spec.Config, &cfg); err != nil {
				return nil, fmt.Errorf("parse github config for %s: %w", spec.ID, err)
			}
		}
		return github.New(spec.ID, spec.Name, cfg, httpClient)
	})

	f.Register("facebook", func(_ context.Context, spec Spec) (domain.Connector, error) {
		var cfg facebook.Config
		if len(spec.Config) > 0 {
			if err := json.Unmarshal(spec.Config, &cfg); err != nil {
				return nil, fmt.Errorf("parse facebook config for %s: %w", spec.ID, err)
			}
		}
		return facebook.New(spec.ID, spec.Name, cfg, httpClient)
	})

	return f
}

// Register adds or overrides a connector builder for a given type (e.g., "zalo", "ldap", "saml").
func (f *Factory) Register(connType string, b Builder) {
	f.builders[strings.ToLower(strings.TrimSpace(connType))] = b
}

// Build constructs a domain.Connector from a Spec using the registered builder.
func (f *Factory) Build(ctx context.Context, spec Spec) (domain.Connector, error) {
	key := strings.ToLower(strings.TrimSpace(spec.Type))
	builder, ok := f.builders[key]
	if !ok {
		return nil, fmt.Errorf("unsupported connector type: %q", spec.Type)
	}
	return builder(ctx, spec)
}
