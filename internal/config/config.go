package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"dex-auth/internal/adapter/connector"
	"dex-auth/internal/adapter/connector/oidc"
	"dex-auth/internal/adapter/grpcserver"
	redisrevocation "dex-auth/internal/adapter/revocation/redis"
	"dex-auth/internal/adapter/revocation/upstash"
	"dex-auth/internal/adapter/webhook"
	"dex-auth/internal/observability"
)

// Config holds the full runtime configuration for the Dex-style Auth server.
type Config struct {
	Issuer            string                  `json:"issuer"`
	ListenAddr        string                  `json:"listen_addr"`
	AdminListenAddr   string                  `json:"admin_listen_addr,omitempty"`
	AdminToken        string                  `json:"admin_token,omitempty"`
	SuperAdminEmails  []string                `json:"super_admin_emails,omitempty"` // emails allowed to view Monitoring Dashboard
	GRPC              grpcserver.Config       `json:"grpc,omitempty"`
	FrontendName      string                  `json:"frontend_name"`
	SkipApproval      bool                    `json:"skip_approval_screen"`
	EnablePasswordDB  bool                    `json:"enable_password_db"`
	PasswordConnector string                  `json:"password_connector,omitempty"` // e.g. "local" to enable grant_type=password (ROPC)
	EnableMockIdP     bool                    `json:"enable_mock_idp"`
	Logging           observability.LogConfig `json:"logging"`
	Storage           StorageConfig           `json:"storage"`
	Revocation        RevocationConfig        `json:"revocation"`
	Expiry            ExpiryConfig            `json:"expiry"`
	StaticClients     []ClientConfig          `json:"static_clients"`
	StaticPasswords   []PasswordConfig        `json:"static_passwords"`
	Connectors        []connector.Spec        `json:"connectors,omitempty"`
	OIDCConnectors    []oidc.Config           `json:"oidc_connectors,omitempty"` // legacy alias
	Webhooks          []webhook.Target        `json:"webhooks,omitempty"`
}

type RevocationConfig struct {
	Type    string                 `json:"type"` // memory | redis | upstash
	Redis   redisrevocation.Config `json:"redis,omitempty"`
	Upstash upstash.Config         `json:"upstash,omitempty"`
}

type StorageConfig struct {
	Type    string `json:"type"`              // memory | sqlite | postgres | mysql
	Driver  string `json:"driver,omitempty"`  // database/sql driver name (e.g., "pgx", "sqlite")
	DSN     string `json:"dsn,omitempty"`     // connection string
}

type ExpiryConfig struct {
	SigningKeys             string `json:"signing_keys"`
	IDTokens                string `json:"id_tokens"`
	AuthRequests            string `json:"auth_requests"`
	AuthCodes               string `json:"auth_codes"`
	DeviceRequests          string `json:"device_requests"`
	DevicePollInterval      string `json:"device_poll_interval"`
	RefreshTokenReuseWindow string `json:"refresh_token_reuse_window"`
	RefreshTokenLifetime    string `json:"refresh_token_lifetime"`
}

type ClientConfig struct {
	ID                string              `json:"id"`
	Secret            string              `json:"secret,omitempty"`
	Name              string              `json:"name"`
	Public            bool                `json:"public,omitempty"`
	RedirectURIs      []string            `json:"redirect_uris"`
	TrustedPeers      []string            `json:"trusted_peers,omitempty"`
	AllowedGrantTypes []string            `json:"allowed_grant_types,omitempty"`
	AllowedScopes     []string            `json:"allowed_scopes,omitempty"`
	Permissions       map[string][]string `json:"permissions,omitempty"`
}

type PasswordConfig struct {
	Email    string `json:"email"`
	Password string `json:"password,omitempty"` // plaintext convenience for dev; hashed on boot
	Hash     string `json:"hash,omitempty"`     // pre-hashed pbkdf2_sha256$...
	Username string `json:"username"`
	UserID   string `json:"user_id"`
}

// Default returns a ready-to-run local development configuration.
func Default() Config {
	return Config{
		Issuer:           "http://127.0.0.1:5556",
		ListenAddr:       "127.0.0.1:5556",
		AdminListenAddr:  "127.0.0.1:5557",
		AdminToken:       "dev-admin-token",
		FrontendName:      "Aegis Auth",
		SkipApproval:      false,
		EnablePasswordDB:  true,
		PasswordConnector: "local",
		EnableMockIdP:     true,
		Logging: observability.LogConfig{
			Level:     "info",
			Format:    "json",
			AddSource: false,
		},
		Storage: StorageConfig{
			Type: "memory",
		},
		Revocation: RevocationConfig{
			Type: "memory",
			Redis: redisrevocation.Config{
				Addr:      "127.0.0.1:6379",
				KeyPrefix: "aegis:",
			},
		},
		Expiry: ExpiryConfig{
			SigningKeys:             "6h",
			IDTokens:                "24h",
			AuthRequests:            "24h",
			AuthCodes:               "5m",
			DeviceRequests:          "5m",
			DevicePollInterval:      "5s",
			RefreshTokenReuseWindow: "3s",
			RefreshTokenLifetime:    "720h",
		},
		StaticClients: []ClientConfig{
			{
				ID:           "example-app",
				Secret:       "example-app-secret",
				Name:         "Example Web App",
				RedirectURIs: []string{"http://127.0.0.1:5555/callback"},
			},
			{
				ID:     "example-cli",
				Name:   "Example Public CLI",
				Public: true,
			},
		},
		StaticPasswords: []PasswordConfig{
			{
				Email:    "admin@example.com",
				Password: "password",
				Username: "admin",
				UserID:   "08a8684b-db88-4b73-90a9-3cd1661f5466",
			},
		},
	}
}

// Load reads a JSON config file (expanding ${ENV_VAR} references) or returns Default if path is empty.
// It also respects cloud PaaS environment variables such as PORT and RENDER_EXTERNAL_URL.
func Load(path string) (Config, error) {
	cfg := Default()
	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return Config{}, fmt.Errorf("read config %q: %w", path, err)
		}
		expanded := os.ExpandEnv(string(raw))
		if err := json.Unmarshal([]byte(expanded), &cfg); err != nil {
			return Config{}, fmt.Errorf("parse config %q: %w", path, err)
		}
	}
	applyCloudEnvOverrides(&cfg)
	return cfg, nil
}

func applyCloudEnvOverrides(cfg *Config) {
	if port := os.Getenv("PORT"); port != "" {
		cfg.ListenAddr = "0.0.0.0:" + port
	}
	if issuer := os.Getenv("DEX_ISSUER"); issuer != "" {
		cfg.Issuer = issuer
	} else if renderURL := os.Getenv("RENDER_EXTERNAL_URL"); renderURL != "" && cfg.Issuer == "http://127.0.0.1:5556" {
		cfg.Issuer = renderURL
	}
	if v, ok := os.LookupEnv("ADMIN_LISTEN_ADDR"); ok {
		cfg.AdminListenAddr = v
	}
	if v := os.Getenv("ADMIN_TOKEN"); v != "" {
		cfg.AdminToken = v
	}
	if v := os.Getenv("SUPER_ADMIN_EMAILS"); v != "" {
		parts := strings.Split(v, ",")
		cfg.SuperAdminEmails = nil
		for _, p := range parts {
			if e := strings.ToLower(strings.TrimSpace(p)); e != "" {
				cfg.SuperAdminEmails = append(cfg.SuperAdminEmails, e)
			}
		}
	}
	if dbURL := os.Getenv("DATABASE_URL"); dbURL != "" {
		cfg.Storage.Type = "postgres"
		cfg.Storage.Driver = "postgres"
		cfg.Storage.DSN = dbURL
	}
	if v := os.Getenv("UPSTASH_REDIS_REST_URL"); v != "" {
		cfg.Revocation.Type = "upstash"
		cfg.Revocation.Upstash.RestURL = v
		if tok := os.Getenv("UPSTASH_REDIS_REST_TOKEN"); tok != "" {
			cfg.Revocation.Upstash.RestToken = tok
		}
		if cfg.Revocation.Upstash.KeyPrefix == "" {
			cfg.Revocation.Upstash.KeyPrefix = "aegis:"
		}
	} else if v := os.Getenv("REDIS_ADDR"); v != "" {
		cfg.Revocation.Type = "redis"
		cfg.Revocation.Redis.Addr = v
		if pw := os.Getenv("REDIS_PASSWORD"); pw != "" {
			cfg.Revocation.Redis.Password = pw
		}
		if os.Getenv("REDIS_TLS") == "true" {
			cfg.Revocation.Redis.UseTLS = true
		}
	}
}

// ParseDuration parses a duration string with a fallback default.
func ParseDuration(raw string, fallback time.Duration) (time.Duration, error) {
	if raw == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid duration %q: %w", raw, err)
	}
	return d, nil
}
