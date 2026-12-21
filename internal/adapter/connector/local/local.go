package local

import (
	"context"
	"errors"

	"dex-auth/internal/crypto"
	"dex-auth/internal/domain"
)

// Connector implements domain.PasswordConnector backed by Dex's local Password storage.
type Connector struct {
	info  domain.ConnectorInfo
	store domain.Storage
}

// New creates a built-in Local Password DB connector.
func New(id, name string, store domain.Storage) *Connector {
	if id == "" {
		id = "local"
	}
	if name == "" {
		name = "Email & Password"
	}
	return &Connector{
		info: domain.ConnectorInfo{
			ID:   id,
			Type: "local",
			Name: name,
		},
		store: store,
	}
}

func (c *Connector) Info() domain.ConnectorInfo {
	return c.info
}

func (c *Connector) Login(ctx context.Context, _ []string, username, password string) (domain.Identity, bool, error) {
	pw, err := c.store.GetPassword(ctx, username)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Identity{}, false, nil
		}
		return domain.Identity{}, false, err
	}
	if !crypto.VerifyPassword(password, pw.Hash) {
		return domain.Identity{}, false, nil
	}
	return domain.Identity{
		UserID:            pw.UserID,
		Username:          pw.Username,
		PreferredUsername: pw.Username,
		Email:             pw.Email,
		EmailVerified:     true,
	}, true, nil
}
