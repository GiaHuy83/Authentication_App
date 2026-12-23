package sqlstore

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"dex-auth/internal/domain"
)

// Dialect controls SQL placeholder style (? vs $1).
type Dialect string

const (
	DialectSQLite   Dialect = "sqlite"
	DialectMySQL    Dialect = "mysql"
	DialectPostgres Dialect = "postgres"
)

// Store implements domain.Storage on top of Go's standard database/sql.
type Store struct {
	db            *sql.DB
	dialect       Dialect
	skipEphemeral bool
}

// New wraps an open *sql.DB with the chosen SQL dialect.
func New(db *sql.DB, dialect Dialect) *Store {
	if dialect == "" {
		dialect = DialectSQLite
	}
	return &Store{db: db, dialect: dialect}
}

// SetSkipEphemeral configures Migrate() to only create/upgrade the 9 persistent tables
// (used when ephemeral OIDC sessions/tokens live in Upstash Redis via hybrid.Store).
func (s *Store) SetSkipEphemeral(skip bool) {
	s.skipEphemeral = skip
}

// rebind converts ? placeholders to $1, $2, ... for PostgreSQL.
func (s *Store) rebind(query string) string {
	if s.dialect != DialectPostgres {
		return query
	}
	var b strings.Builder
	idx := 1
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(idx))
			idx++
		} else {
			b.WriteByte(query[i])
		}
	}
	return b.String()
}

// Migrate creates all required tables idempotently.
func (s *Store) Migrate(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS clients (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL DEFAULT '',
			secret TEXT NOT NULL,
			redirect_uris TEXT NOT NULL,
			trusted_peers TEXT NOT NULL,
			public BOOLEAN NOT NULL,
			name TEXT NOT NULL,
			logo_url TEXT NOT NULL,
			allowed_grant_types TEXT NOT NULL DEFAULT '[]',
			allowed_scopes TEXT NOT NULL DEFAULT '[]',
			permissions TEXT NOT NULL DEFAULT '{}'
		)`,
		`CREATE TABLE IF NOT EXISTS signing_keys (
			id TEXT PRIMARY KEY,
			payload TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS passwords (
			email TEXT PRIMARY KEY,
			org_id TEXT NOT NULL DEFAULT '',
			hash TEXT NOT NULL,
			username TEXT NOT NULL,
			user_id TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS connectors (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL DEFAULT '',
			type TEXT NOT NULL,
			name TEXT NOT NULL,
			config TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS webhooks (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL DEFAULT '',
			url TEXT NOT NULL,
			secret TEXT NOT NULL DEFAULT '',
			events TEXT NOT NULL DEFAULT '["*"]'
		)`,
		`CREATE TABLE IF NOT EXISTS developers (
			id TEXT PRIMARY KEY,
			email TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			provider TEXT NOT NULL,
			provider_user_id TEXT NOT NULL,
			created_at BIGINT NOT NULL,
			last_login_at BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS organizations (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			slug TEXT NOT NULL UNIQUE,
			owner_id TEXT NOT NULL,
			created_at BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS org_members (
			org_id TEXT NOT NULL,
			developer_id TEXT NOT NULL,
			email TEXT NOT NULL,
			name TEXT NOT NULL,
			role TEXT NOT NULL,
			joined_at BIGINT NOT NULL,
			PRIMARY KEY (org_id, developer_id)
		)`,
		`CREATE TABLE IF NOT EXISTS org_configs (
			org_id TEXT PRIMARY KEY,
			frontend_name TEXT NOT NULL DEFAULT 'Aegis Auth',
			logo_url TEXT NOT NULL DEFAULT '',
			skip_approval_screen BOOLEAN NOT NULL DEFAULT FALSE,
			id_token_ttl_seconds BIGINT NOT NULL DEFAULT 86400,
			refresh_token_ttl_seconds BIGINT NOT NULL DEFAULT 2592000,
			allowed_origins TEXT NOT NULL DEFAULT '[]',
			updated_at BIGINT NOT NULL
		)`,
	}
	ephemeralStmts := []string{
		`CREATE TABLE IF NOT EXISTS auth_requests (
			id TEXT PRIMARY KEY,
			payload TEXT NOT NULL,
			expiry BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS auth_codes (
			id TEXT PRIMARY KEY,
			payload TEXT NOT NULL,
			expiry BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS refresh_tokens (
			id TEXT PRIMARY KEY,
			payload TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS offline_sessions (
			session_key TEXT PRIMARY KEY,
			payload TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS device_requests (
			user_code TEXT PRIMARY KEY,
			payload TEXT NOT NULL,
			expiry BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS device_tokens (
			device_code TEXT PRIMARY KEY,
			payload TEXT NOT NULL,
			expiry BIGINT NOT NULL
		)`,
	}
	if !s.skipEphemeral {
		stmts = append(stmts, ephemeralStmts...)
	}
	for _, stmt := range stmts {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	// Idempotent column upgrades for existing PostgreSQL deployments.
	if s.dialect == DialectPostgres {
		upgrades := []string{
			`ALTER TABLE clients ADD COLUMN IF NOT EXISTS org_id TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE passwords ADD COLUMN IF NOT EXISTS org_id TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE connectors ADD COLUMN IF NOT EXISTS org_id TEXT NOT NULL DEFAULT ''`,
			`CREATE INDEX IF NOT EXISTS idx_clients_org ON clients(org_id)`,
			`CREATE INDEX IF NOT EXISTS idx_passwords_org ON passwords(org_id)`,
			`CREATE INDEX IF NOT EXISTS idx_connectors_org ON connectors(org_id)`,
			`CREATE INDEX IF NOT EXISTS idx_org_members_dev ON org_members(developer_id)`,
		}
		for _, u := range upgrades {
			_, _ = s.db.ExecContext(ctx, u)
		}
		auditTables := []string{
			"developers", "organizations", "org_members", "org_configs",
			"clients", "passwords", "connectors", "webhooks", "signing_keys",
		}
		if !s.skipEphemeral {
			auditTables = append(auditTables,
				"auth_requests", "auth_codes", "refresh_tokens",
				"offline_sessions", "device_requests", "device_tokens",
			)
		}
		for _, tbl := range auditTables {
			_, _ = s.db.ExecContext(ctx, `ALTER TABLE `+tbl+` ADD COLUMN IF NOT EXISTS create_datetime TIMESTAMPTZ NOT NULL DEFAULT NOW()`)
			_, _ = s.db.ExecContext(ctx, `ALTER TABLE `+tbl+` ADD COLUMN IF NOT EXISTS create_by TEXT NOT NULL DEFAULT 'system'`)
			_, _ = s.db.ExecContext(ctx, `ALTER TABLE `+tbl+` ADD COLUMN IF NOT EXISTS update_datetime TIMESTAMPTZ NOT NULL DEFAULT NOW()`)
			_, _ = s.db.ExecContext(ctx, `ALTER TABLE `+tbl+` ADD COLUMN IF NOT EXISTS update_by TEXT NOT NULL DEFAULT 'system'`)
			_, _ = s.db.ExecContext(ctx, `ALTER TABLE `+tbl+` ADD COLUMN IF NOT EXISTS deleted_flag BOOLEAN NOT NULL DEFAULT FALSE`)
			_, _ = s.db.ExecContext(ctx, `ALTER TABLE `+tbl+` ADD COLUMN IF NOT EXISTS delete_datetime TIMESTAMPTZ`)
			_, _ = s.db.ExecContext(ctx, `ALTER TABLE `+tbl+` ADD COLUMN IF NOT EXISTS delete_by TEXT`)
		}
	}
	return nil
}

// --- Clients ---

func (s *Store) CreateClient(ctx context.Context, c domain.Client) error {
	ru, _ := json.Marshal(c.RedirectURIs)
	tp, _ := json.Marshal(c.TrustedPeers)
	agt, _ := json.Marshal(c.AllowedGrantTypes)
	as, _ := json.Marshal(c.AllowedScopes)
	perms, _ := json.Marshal(c.Permissions)
	_, err := s.db.ExecContext(ctx, s.rebind(
		`INSERT INTO clients (id, org_id, secret, redirect_uris, trusted_peers, public, name, logo_url, allowed_grant_types, allowed_scopes, permissions) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
	), c.ID, c.OrgID, c.Secret, string(ru), string(tp), c.Public, c.Name, c.LogoURL, string(agt), string(as), string(perms))
	return mapExecErr(err)
}

func (s *Store) GetClient(ctx context.Context, id string) (domain.Client, error) {
	var c domain.Client
	var ru, tp, agt, as, perms string
	err := s.db.QueryRowContext(ctx, s.rebind(
		`SELECT id, org_id, secret, redirect_uris, trusted_peers, public, name, logo_url, allowed_grant_types, allowed_scopes, permissions FROM clients WHERE id = ? AND deleted_flag = FALSE`,
	), id).Scan(&c.ID, &c.OrgID, &c.Secret, &ru, &tp, &c.Public, &c.Name, &c.LogoURL, &agt, &as, &perms)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Client{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Client{}, err
	}
	_ = json.Unmarshal([]byte(ru), &c.RedirectURIs)
	_ = json.Unmarshal([]byte(tp), &c.TrustedPeers)
	_ = json.Unmarshal([]byte(agt), &c.AllowedGrantTypes)
	_ = json.Unmarshal([]byte(as), &c.AllowedScopes)
	_ = json.Unmarshal([]byte(perms), &c.Permissions)
	return c, nil
}

func (s *Store) UpdateClient(ctx context.Context, id string, updater func(c domain.Client) (domain.Client, error)) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var old domain.Client
		var ru, tp, agt, as, perms string
		err := tx.QueryRowContext(ctx, s.rebind(
			`SELECT id, org_id, secret, redirect_uris, trusted_peers, public, name, logo_url, allowed_grant_types, allowed_scopes, permissions FROM clients WHERE id = ? AND deleted_flag = FALSE`,
		), id).Scan(&old.ID, &old.OrgID, &old.Secret, &ru, &tp, &old.Public, &old.Name, &old.LogoURL, &agt, &as, &perms)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		_ = json.Unmarshal([]byte(ru), &old.RedirectURIs)
		_ = json.Unmarshal([]byte(tp), &old.TrustedPeers)
		_ = json.Unmarshal([]byte(agt), &old.AllowedGrantTypes)
		_ = json.Unmarshal([]byte(as), &old.AllowedScopes)
		_ = json.Unmarshal([]byte(perms), &old.Permissions)

		updated, err := updater(old)
		if err != nil {
			return err
		}
		newRU, _ := json.Marshal(updated.RedirectURIs)
		newTP, _ := json.Marshal(updated.TrustedPeers)
		newAGT, _ := json.Marshal(updated.AllowedGrantTypes)
		newAS, _ := json.Marshal(updated.AllowedScopes)
		newPerms, _ := json.Marshal(updated.Permissions)
		_, err = tx.ExecContext(ctx, s.rebind(
			`UPDATE clients SET org_id=?, secret=?, redirect_uris=?, trusted_peers=?, public=?, name=?, logo_url=?, allowed_grant_types=?, allowed_scopes=?, permissions=?, update_datetime=CURRENT_TIMESTAMP, update_by='system' WHERE id=? AND deleted_flag = FALSE`,
		), updated.OrgID, updated.Secret, string(newRU), string(newTP), updated.Public, updated.Name, updated.LogoURL, string(newAGT), string(newAS), string(newPerms), id)
		return err
	})
}

func (s *Store) ListClients(ctx context.Context) ([]domain.Client, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, org_id, secret, redirect_uris, trusted_peers, public, name, logo_url, allowed_grant_types, allowed_scopes, permissions FROM clients WHERE deleted_flag = FALSE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Client
	for rows.Next() {
		var c domain.Client
		var ru, tp, agt, as, perms string
		if err := rows.Scan(&c.ID, &c.OrgID, &c.Secret, &ru, &tp, &c.Public, &c.Name, &c.LogoURL, &agt, &as, &perms); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(ru), &c.RedirectURIs)
		_ = json.Unmarshal([]byte(tp), &c.TrustedPeers)
		_ = json.Unmarshal([]byte(agt), &c.AllowedGrantTypes)
		_ = json.Unmarshal([]byte(as), &c.AllowedScopes)
		_ = json.Unmarshal([]byte(perms), &c.Permissions)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) DeleteClient(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(
		`UPDATE clients SET deleted_flag = TRUE, delete_datetime = CURRENT_TIMESTAMP, delete_by = 'system', update_datetime = CURRENT_TIMESTAMP, update_by = 'system' WHERE id = ? AND deleted_flag = FALSE`,
	), id)
	return checkAffected(res, err)
}

// --- AuthRequests ---

func (s *Store) CreateAuthRequest(ctx context.Context, a domain.AuthRequest) error {
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, s.rebind(
		`INSERT INTO auth_requests (id, payload, expiry) VALUES (?, ?, ?)`,
	), a.ID, string(raw), a.Expiry.Unix())
	return mapExecErr(err)
}

func (s *Store) GetAuthRequest(ctx context.Context, id string) (domain.AuthRequest, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT payload FROM auth_requests WHERE id = ?`), id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AuthRequest{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.AuthRequest{}, err
	}
	var a domain.AuthRequest
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return domain.AuthRequest{}, err
	}
	return a, nil
}

func (s *Store) UpdateAuthRequest(ctx context.Context, id string, updater func(a domain.AuthRequest) (domain.AuthRequest, error)) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var raw string
		err := tx.QueryRowContext(ctx, s.rebind(`SELECT payload FROM auth_requests WHERE id = ?`), id).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		var old domain.AuthRequest
		if err := json.Unmarshal([]byte(raw), &old); err != nil {
			return err
		}
		updated, err := updater(old)
		if err != nil {
			return err
		}
		newRaw, err := json.Marshal(updated)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, s.rebind(`UPDATE auth_requests SET payload=?, expiry=? WHERE id=?`), string(newRaw), updated.Expiry.Unix(), id)
		return err
	})
}

func (s *Store) DeleteAuthRequest(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM auth_requests WHERE id = ?`), id)
	return checkAffected(res, err)
}

// --- AuthCodes (single-use atomic consume) ---

func (s *Store) CreateAuthCode(ctx context.Context, c domain.AuthCode) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, s.rebind(
		`INSERT INTO auth_codes (id, payload, expiry) VALUES (?, ?, ?)`,
	), c.ID, string(raw), c.Expiry.Unix())
	return mapExecErr(err)
}

func (s *Store) ConsumeAuthCode(ctx context.Context, id string) (domain.AuthCode, error) {
	var out domain.AuthCode
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var raw string
		err := tx.QueryRowContext(ctx, s.rebind(`SELECT payload FROM auth_codes WHERE id = ?`), id).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM auth_codes WHERE id = ?`), id); err != nil {
			return err
		}
		return json.Unmarshal([]byte(raw), &out)
	})
	return out, err
}

// --- RefreshTokens ---

func (s *Store) CreateRefreshToken(ctx context.Context, r domain.RefreshToken) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, s.rebind(`INSERT INTO refresh_tokens (id, payload) VALUES (?, ?)`), r.ID, string(raw))
	return mapExecErr(err)
}

func (s *Store) GetRefreshToken(ctx context.Context, id string) (domain.RefreshToken, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT payload FROM refresh_tokens WHERE id = ?`), id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.RefreshToken{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.RefreshToken{}, err
	}
	var r domain.RefreshToken
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return domain.RefreshToken{}, err
	}
	return r, nil
}

func (s *Store) ListRefreshTokens(ctx context.Context) ([]domain.RefreshToken, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT payload FROM refresh_tokens`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.RefreshToken
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var r domain.RefreshToken
		if err := json.Unmarshal([]byte(raw), &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpdateRefreshToken(ctx context.Context, id string, updater func(r domain.RefreshToken) (domain.RefreshToken, error)) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var raw string
		err := tx.QueryRowContext(ctx, s.rebind(`SELECT payload FROM refresh_tokens WHERE id = ?`), id).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		var old domain.RefreshToken
		if err := json.Unmarshal([]byte(raw), &old); err != nil {
			return err
		}
		updated, err := updater(old)
		if err != nil {
			return err
		}
		newRaw, err := json.Marshal(updated)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, s.rebind(`UPDATE refresh_tokens SET payload=? WHERE id=?`), string(newRaw), id)
		return err
	})
}

func (s *Store) DeleteRefreshToken(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM refresh_tokens WHERE id = ?`), id)
	return checkAffected(res, err)
}

// --- OfflineSessions ---

func (s *Store) GetOfflineSession(ctx context.Context, userID, connID string) (domain.OfflineSession, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT payload FROM offline_sessions WHERE session_key = ?`), connID+"::"+userID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OfflineSession{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.OfflineSession{}, err
	}
	var sess domain.OfflineSession
	if err := json.Unmarshal([]byte(raw), &sess); err != nil {
		return domain.OfflineSession{}, err
	}
	return sess, nil
}

func (s *Store) UpsertOfflineSession(ctx context.Context, userID, connID string, updater func(s domain.OfflineSession) (domain.OfflineSession, error)) error {
	key := connID + "::" + userID
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var raw string
		err := tx.QueryRowContext(ctx, s.rebind(`SELECT payload FROM offline_sessions WHERE session_key = ?`), key).Scan(&raw)
		exists := true
		var cur domain.OfflineSession
		if errors.Is(err, sql.ErrNoRows) {
			exists = false
			cur = domain.OfflineSession{
				UserID:  userID,
				ConnID:  connID,
				Refresh: make(map[string]*domain.RefreshTokenRef),
			}
		} else if err != nil {
			return err
		} else if err := json.Unmarshal([]byte(raw), &cur); err != nil {
			return err
		}

		updated, err := updater(cur)
		if err != nil {
			return err
		}
		newRaw, err := json.Marshal(updated)
		if err != nil {
			return err
		}
		if exists {
			_, err = tx.ExecContext(ctx, s.rebind(`UPDATE offline_sessions SET payload=? WHERE session_key=?`), string(newRaw), key)
		} else {
			_, err = tx.ExecContext(ctx, s.rebind(`INSERT INTO offline_sessions (session_key, payload) VALUES (?, ?)`), key, string(newRaw))
		}
		return err
	})
}

// --- Device Flow ---

func (s *Store) CreateDeviceRequest(ctx context.Context, d domain.DeviceRequest) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, s.rebind(`INSERT INTO device_requests (user_code, payload, expiry) VALUES (?, ?, ?)`), d.UserCode, string(raw), d.Expiry.Unix())
	return mapExecErr(err)
}

func (s *Store) GetDeviceRequest(ctx context.Context, userCode string) (domain.DeviceRequest, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT payload FROM device_requests WHERE user_code = ?`), userCode).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DeviceRequest{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.DeviceRequest{}, err
	}
	var d domain.DeviceRequest
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return domain.DeviceRequest{}, err
	}
	return d, nil
}

func (s *Store) DeleteDeviceRequest(ctx context.Context, userCode string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM device_requests WHERE user_code = ?`), userCode)
	return checkAffected(res, err)
}

func (s *Store) CreateDeviceToken(ctx context.Context, t domain.DeviceToken) error {
	raw, err := json.Marshal(t)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, s.rebind(`INSERT INTO device_tokens (device_code, payload, expiry) VALUES (?, ?, ?)`), t.DeviceCode, string(raw), t.Expiry.Unix())
	return mapExecErr(err)
}

func (s *Store) GetDeviceToken(ctx context.Context, deviceCode string) (domain.DeviceToken, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT payload FROM device_tokens WHERE device_code = ?`), deviceCode).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DeviceToken{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.DeviceToken{}, err
	}
	var t domain.DeviceToken
	if err := json.Unmarshal([]byte(raw), &t); err != nil {
		return domain.DeviceToken{}, err
	}
	return t, nil
}

func (s *Store) UpdateDeviceToken(ctx context.Context, deviceCode string, updater func(t domain.DeviceToken) (domain.DeviceToken, error)) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var raw string
		err := tx.QueryRowContext(ctx, s.rebind(`SELECT payload FROM device_tokens WHERE device_code = ?`), deviceCode).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		var old domain.DeviceToken
		if err := json.Unmarshal([]byte(raw), &old); err != nil {
			return err
		}
		updated, err := updater(old)
		if err != nil {
			return err
		}
		newRaw, err := json.Marshal(updated)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, s.rebind(`UPDATE device_tokens SET payload=?, expiry=? WHERE device_code=?`), string(newRaw), updated.Expiry.Unix(), deviceCode)
		return err
	})
}

func (s *Store) DeleteDeviceToken(ctx context.Context, deviceCode string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM device_tokens WHERE device_code = ?`), deviceCode)
	return checkAffected(res, err)
}

// --- SigningKeys ---

type persistedVerificationKey struct {
	KeyID     string    `json:"kid"`
	PublicDER string    `json:"pub_der"`
	Expiry    time.Time `json:"expiry"`
}

type persistedKeys struct {
	KeyID            string                     `json:"kid"`
	PrivateDER       string                     `json:"priv_der"`
	VerificationKeys []persistedVerificationKey `json:"verification_keys"`
	NextRotation     time.Time                  `json:"next_rotation"`
}

func marshalSigningKeys(k domain.SigningKeys) (string, error) {
	pk := persistedKeys{
		KeyID:        k.KeyID,
		NextRotation: k.NextRotation,
	}
	if k.PrivateKey != nil {
		pk.PrivateDER = base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(k.PrivateKey))
	}
	for _, vk := range k.VerificationKeys {
		if vk.PublicKey == nil {
			continue
		}
		der, err := x509.MarshalPKIXPublicKey(vk.PublicKey)
		if err != nil {
			return "", err
		}
		pk.VerificationKeys = append(pk.VerificationKeys, persistedVerificationKey{
			KeyID:     vk.KeyID,
			PublicDER: base64.StdEncoding.EncodeToString(der),
			Expiry:    vk.Expiry,
		})
	}
	raw, err := json.Marshal(pk)
	return string(raw), err
}

func unmarshalSigningKeys(raw string) (domain.SigningKeys, error) {
	var pk persistedKeys
	if err := json.Unmarshal([]byte(raw), &pk); err != nil {
		return domain.SigningKeys{}, err
	}
	out := domain.SigningKeys{
		KeyID:        pk.KeyID,
		NextRotation: pk.NextRotation,
	}
	if pk.PrivateDER != "" {
		der, err := base64.StdEncoding.DecodeString(pk.PrivateDER)
		if err != nil {
			return domain.SigningKeys{}, err
		}
		priv, err := x509.ParsePKCS1PrivateKey(der)
		if err != nil {
			return domain.SigningKeys{}, err
		}
		out.PrivateKey = priv
		out.PublicKey = &priv.PublicKey
	}
	for _, vk := range pk.VerificationKeys {
		der, err := base64.StdEncoding.DecodeString(vk.PublicDER)
		if err != nil {
			return domain.SigningKeys{}, err
		}
		pubAny, err := x509.ParsePKIXPublicKey(der)
		if err != nil {
			return domain.SigningKeys{}, err
		}
		pub, ok := pubAny.(*rsa.PublicKey)
		if !ok {
			continue
		}
		out.VerificationKeys = append(out.VerificationKeys, domain.VerificationKey{
			KeyID:     vk.KeyID,
			PublicKey: pub,
			Expiry:    vk.Expiry,
		})
	}
	return out, nil
}

func (s *Store) GetKeys(ctx context.Context) (domain.SigningKeys, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT payload FROM signing_keys WHERE id = ?`), "keys").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.SigningKeys{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.SigningKeys{}, err
	}
	return unmarshalSigningKeys(raw)
}

func (s *Store) UpdateKeys(ctx context.Context, updater func(old domain.SigningKeys) (domain.SigningKeys, error)) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var raw string
		err := tx.QueryRowContext(ctx, s.rebind(`SELECT payload FROM signing_keys WHERE id = ?`), "keys").Scan(&raw)
		exists := true
		var old domain.SigningKeys
		if errors.Is(err, sql.ErrNoRows) {
			exists = false
		} else if err != nil {
			return err
		} else {
			old, err = unmarshalSigningKeys(raw)
			if err != nil {
				return err
			}
		}

		updated, err := updater(old)
		if err != nil {
			return err
		}
		newRaw, err := marshalSigningKeys(updated)
		if err != nil {
			return err
		}
		if exists {
			_, err = tx.ExecContext(ctx, s.rebind(`UPDATE signing_keys SET payload=? WHERE id=?`), newRaw, "keys")
		} else {
			_, err = tx.ExecContext(ctx, s.rebind(`INSERT INTO signing_keys (id, payload) VALUES (?, ?)`), "keys", newRaw)
		}
		return err
	})
}

// --- Passwords ---

func (s *Store) CreatePassword(ctx context.Context, p domain.Password) error {
	email := strings.ToLower(strings.TrimSpace(p.Email))
	_, err := s.db.ExecContext(ctx, s.rebind(
		`INSERT INTO passwords (email, org_id, hash, username, user_id) VALUES (?, ?, ?, ?, ?)`,
	), email, p.OrgID, p.Hash, p.Username, p.UserID)
	return mapExecErr(err)
}

func (s *Store) UpdatePassword(ctx context.Context, email string, updater func(p domain.Password) (domain.Password, error)) error {
	key := strings.ToLower(strings.TrimSpace(email))
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var old domain.Password
		err := tx.QueryRowContext(ctx, s.rebind(
			`SELECT email, org_id, hash, username, user_id FROM passwords WHERE email = ? AND deleted_flag = FALSE`,
		), key).Scan(&old.Email, &old.OrgID, &old.Hash, &old.Username, &old.UserID)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		updated, err := updater(old)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, s.rebind(
			`UPDATE passwords SET org_id=?, hash=?, username=?, user_id=?, update_datetime=CURRENT_TIMESTAMP, update_by='system' WHERE email=? AND deleted_flag = FALSE`,
		), updated.OrgID, updated.Hash, updated.Username, updated.UserID, key)
		return err
	})
}

func (s *Store) GetPassword(ctx context.Context, email string) (domain.Password, error) {
	key := strings.ToLower(strings.TrimSpace(email))
	var p domain.Password
	err := s.db.QueryRowContext(ctx, s.rebind(
		`SELECT email, org_id, hash, username, user_id FROM passwords WHERE email = ? AND deleted_flag = FALSE`,
	), key).Scan(&p.Email, &p.OrgID, &p.Hash, &p.Username, &p.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Password{}, domain.ErrNotFound
	}
	return p, err
}

func (s *Store) ListPasswords(ctx context.Context) ([]domain.Password, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT email, org_id, hash, username, user_id FROM passwords WHERE deleted_flag = FALSE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Password
	for rows.Next() {
		var p domain.Password
		if err := rows.Scan(&p.Email, &p.OrgID, &p.Hash, &p.Username, &p.UserID); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) DeletePassword(ctx context.Context, email string) error {
	key := strings.ToLower(strings.TrimSpace(email))
	res, err := s.db.ExecContext(ctx, s.rebind(
		`UPDATE passwords SET deleted_flag = TRUE, delete_datetime = CURRENT_TIMESTAMP, delete_by = 'system', update_datetime = CURRENT_TIMESTAMP, update_by = 'system' WHERE email = ? AND deleted_flag = FALSE`,
	), key)
	return checkAffected(res, err)
}

// --- Dynamic Connectors ---

func (s *Store) CreateConnector(ctx context.Context, c domain.ConnectorRecord) error {
	_, err := s.db.ExecContext(ctx, s.rebind(
		`INSERT INTO connectors (id, org_id, type, name, config) VALUES (?, ?, ?, ?, ?)`,
	), c.ID, c.OrgID, c.Type, c.Name, encryptConnectorConfig(c.Config))
	return mapExecErr(err)
}

func (s *Store) GetConnector(ctx context.Context, id string) (domain.ConnectorRecord, error) {
	var c domain.ConnectorRecord
	var cfg string
	err := s.db.QueryRowContext(ctx, s.rebind(
		`SELECT id, org_id, type, name, config FROM connectors WHERE id = ? AND deleted_flag = FALSE`,
	), id).Scan(&c.ID, &c.OrgID, &c.Type, &c.Name, &cfg)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ConnectorRecord{}, domain.ErrNotFound
	}
	c.Config = decryptConnectorConfig(cfg)
	return c, err
}

func (s *Store) ListConnectors(ctx context.Context) ([]domain.ConnectorRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, org_id, type, name, config FROM connectors WHERE deleted_flag = FALSE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ConnectorRecord
	for rows.Next() {
		var c domain.ConnectorRecord
		var cfg string
		if err := rows.Scan(&c.ID, &c.OrgID, &c.Type, &c.Name, &cfg); err != nil {
			return nil, err
		}
		c.Config = decryptConnectorConfig(cfg)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) DeleteConnector(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(
		`UPDATE connectors SET deleted_flag = TRUE, delete_datetime = CURRENT_TIMESTAMP, delete_by = 'system', update_datetime = CURRENT_TIMESTAMP, update_by = 'system' WHERE id = ? AND deleted_flag = FALSE`,
	), id)
	return checkAffected(res, err)
}

// --- Garbage Collection ---

func (s *Store) GarbageCollect(ctx context.Context, now time.Time) (int, error) {
	ts := now.Unix()
	tables := []string{"auth_requests", "auth_codes", "device_requests", "device_tokens"}
	total := 0
	for _, tbl := range tables {
		res, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM `+tbl+` WHERE expiry < ?`), ts)
		if err != nil {
			return total, err
		}
		if n, err := res.RowsAffected(); err == nil {
			total += int(n)
		}
	}
	return total, nil
}

// --- helpers ---

func (s *Store) withTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func mapExecErr(err error) error {
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate") {
		return domain.ErrAlreadyExists
	}
	return err
}

func checkAffected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return domain.ErrNotFound
	}
	return nil
}
