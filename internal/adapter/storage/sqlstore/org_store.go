package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"dex-auth/internal/domain"
)

// --- Developers & Organizations (Supabase / PostgreSQL / SQLite) ---

func (s *Store) UpsertDeveloper(ctx context.Context, d domain.Developer) (domain.Developer, error) {
	email := strings.ToLower(strings.TrimSpace(d.Email))
	d.Email = email
	now := time.Now().UTC()
	if d.CreatedAt.IsZero() {
		d.CreatedAt = now
	}
	if d.LastLoginAt.IsZero() {
		d.LastLoginAt = now
	}

	if s.dialect == DialectPostgres {
		var out domain.Developer
		var createdUnix, lastLoginUnix int64
		err := s.db.QueryRowContext(ctx, s.rebind(
			`INSERT INTO developers (id, email, name, provider, provider_user_id, created_at, last_login_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT (email) DO UPDATE SET
			   name = CASE WHEN EXCLUDED.name <> '' THEN EXCLUDED.name ELSE developers.name END,
			   provider = CASE WHEN EXCLUDED.provider <> '' THEN EXCLUDED.provider ELSE developers.provider END,
			   provider_user_id = CASE WHEN EXCLUDED.provider_user_id <> '' THEN EXCLUDED.provider_user_id ELSE developers.provider_user_id END,
			   last_login_at = EXCLUDED.last_login_at
			 RETURNING id, email, name, provider, provider_user_id, created_at, last_login_at`,
		), d.ID, d.Email, d.Name, d.Provider, d.ProviderUserID, d.CreatedAt.Unix(), d.LastLoginAt.Unix()).
			Scan(&out.ID, &out.Email, &out.Name, &out.Provider, &out.ProviderUserID, &createdUnix, &lastLoginUnix)
		if err != nil {
			return domain.Developer{}, err
		}
		out.CreatedAt = time.Unix(createdUnix, 0).UTC()
		out.LastLoginAt = time.Unix(lastLoginUnix, 0).UTC()
		return out, nil
	}

	var existing domain.Developer
	var createdUnix, lastLoginUnix int64
	err := s.db.QueryRowContext(ctx, s.rebind(
		`SELECT id, email, name, provider, provider_user_id, created_at, last_login_at FROM developers WHERE email = ?`,
	), email).Scan(&existing.ID, &existing.Email, &existing.Name, &existing.Provider, &existing.ProviderUserID, &createdUnix, &lastLoginUnix)

	if errors.Is(err, sql.ErrNoRows) {
		_, err = s.db.ExecContext(ctx, s.rebind(
			`INSERT INTO developers (id, email, name, provider, provider_user_id, created_at, last_login_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		), d.ID, d.Email, d.Name, d.Provider, d.ProviderUserID, d.CreatedAt.Unix(), d.LastLoginAt.Unix())
		if err != nil {
			return domain.Developer{}, err
		}
		return d, nil
	}
	if err != nil {
		return domain.Developer{}, err
	}

	existing.CreatedAt = time.Unix(createdUnix, 0).UTC()
	existing.LastLoginAt = d.LastLoginAt
	if d.Name != "" {
		existing.Name = d.Name
	}
	if d.Provider != "" {
		existing.Provider = d.Provider
	}
	if d.ProviderUserID != "" {
		existing.ProviderUserID = d.ProviderUserID
	}
	_, err = s.db.ExecContext(ctx, s.rebind(
		`UPDATE developers SET name=?, provider=?, provider_user_id=?, last_login_at=? WHERE id=?`,
	), existing.Name, existing.Provider, existing.ProviderUserID, existing.LastLoginAt.Unix(), existing.ID)
	return existing, err
}

func (s *Store) GetDeveloperByID(ctx context.Context, id string) (domain.Developer, error) {
	var d domain.Developer
	var createdUnix, lastLoginUnix int64
	err := s.db.QueryRowContext(ctx, s.rebind(
		`SELECT id, email, name, provider, provider_user_id, created_at, last_login_at FROM developers WHERE id = ?`,
	), id).Scan(&d.ID, &d.Email, &d.Name, &d.Provider, &d.ProviderUserID, &createdUnix, &lastLoginUnix)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Developer{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Developer{}, err
	}
	d.CreatedAt = time.Unix(createdUnix, 0).UTC()
	d.LastLoginAt = time.Unix(lastLoginUnix, 0).UTC()
	return d, nil
}

func (s *Store) GetDeveloperByEmail(ctx context.Context, email string) (domain.Developer, error) {
	var d domain.Developer
	var createdUnix, lastLoginUnix int64
	err := s.db.QueryRowContext(ctx, s.rebind(
		`SELECT id, email, name, provider, provider_user_id, created_at, last_login_at FROM developers WHERE email = ?`,
	), strings.ToLower(strings.TrimSpace(email))).Scan(&d.ID, &d.Email, &d.Name, &d.Provider, &d.ProviderUserID, &createdUnix, &lastLoginUnix)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Developer{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Developer{}, err
	}
	d.CreatedAt = time.Unix(createdUnix, 0).UTC()
	d.LastLoginAt = time.Unix(lastLoginUnix, 0).UTC()
	return d, nil
}

func (s *Store) CreateOrganization(ctx context.Context, org domain.Organization) error {
	if org.CreatedAt.IsZero() {
		org.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, s.rebind(
		`INSERT INTO organizations (id, name, slug, owner_id, created_at) VALUES (?, ?, ?, ?, ?)`,
	), org.ID, org.Name, org.Slug, org.OwnerID, org.CreatedAt.Unix())
	return mapExecErr(err)
}

func (s *Store) ListOrganizationsByDeveloper(ctx context.Context, developerID string) ([]domain.Organization, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(
		`SELECT o.id, o.name, o.slug, o.owner_id, o.created_at
		 FROM organizations o
		 INNER JOIN org_members m ON m.org_id = o.id
		 WHERE m.developer_id = ?
		 ORDER BY o.created_at ASC`,
	), developerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Organization
	for rows.Next() {
		var o domain.Organization
		var createdUnix int64
		if err := rows.Scan(&o.ID, &o.Name, &o.Slug, &o.OwnerID, &createdUnix); err != nil {
			return nil, err
		}
		o.CreatedAt = time.Unix(createdUnix, 0).UTC()
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) AddOrgMember(ctx context.Context, m domain.OrgMember) error {
	if m.JoinedAt.IsZero() {
		m.JoinedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, s.rebind(
		`INSERT INTO org_members (org_id, developer_id, email, name, role, joined_at) VALUES (?, ?, ?, ?, ?, ?)`,
	), m.OrgID, m.DeveloperID, strings.ToLower(strings.TrimSpace(m.Email)), m.Name, m.Role, m.JoinedAt.Unix())
	return mapExecErr(err)
}

func (s *Store) ListOrgMembers(ctx context.Context, orgID string) ([]domain.OrgMember, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(
		`SELECT org_id, developer_id, email, name, role, joined_at FROM org_members WHERE org_id = ? ORDER BY joined_at ASC`,
	), orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.OrgMember
	for rows.Next() {
		var m domain.OrgMember
		var joinedUnix int64
		if err := rows.Scan(&m.OrgID, &m.DeveloperID, &m.Email, &m.Name, &m.Role, &joinedUnix); err != nil {
			return nil, err
		}
		m.JoinedAt = time.Unix(joinedUnix, 0).UTC()
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) RemoveOrgMember(ctx context.Context, orgID, developerID string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(
		`DELETE FROM org_members WHERE org_id = ? AND developer_id = ?`,
	), orgID, developerID)
	return checkAffected(res, err)
}

func (s *Store) IsOrgMember(ctx context.Context, orgID, developerID string) (bool, string, error) {
	var role string
	err := s.db.QueryRowContext(ctx, s.rebind(
		`SELECT role FROM org_members WHERE org_id = ? AND developer_id = ?`,
	), orgID, developerID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	return true, role, nil
}

func (s *Store) GetOrgConfig(ctx context.Context, orgID string) (domain.OrgConfig, error) {
	var cfg domain.OrgConfig
	var originsJSON string
	var updatedUnix int64
	err := s.db.QueryRowContext(ctx, s.rebind(
		`SELECT org_id, frontend_name, logo_url, skip_approval_screen, id_token_ttl_seconds, refresh_token_ttl_seconds, allowed_origins, updated_at FROM org_configs WHERE org_id = ?`,
	), orgID).Scan(&cfg.OrgID, &cfg.FrontendName, &cfg.LogoURL, &cfg.SkipApprovalScreen, &cfg.IDTokenTTLSeconds, &cfg.RefreshTokenTTLSeconds, &originsJSON, &updatedUnix)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OrgConfig{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.OrgConfig{}, err
	}
	_ = json.Unmarshal([]byte(originsJSON), &cfg.AllowedOrigins)
	cfg.UpdatedAt = time.Unix(updatedUnix, 0).UTC()
	return cfg, nil
}

func (s *Store) UpsertOrgConfig(ctx context.Context, cfg domain.OrgConfig) error {
	if cfg.UpdatedAt.IsZero() {
		cfg.UpdatedAt = time.Now().UTC()
	}
	origins, _ := json.Marshal(cfg.AllowedOrigins)
	if s.dialect == DialectPostgres {
		_, err := s.db.ExecContext(ctx, s.rebind(
			`INSERT INTO org_configs (org_id, frontend_name, logo_url, skip_approval_screen, id_token_ttl_seconds, refresh_token_ttl_seconds, allowed_origins, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT (org_id) DO UPDATE SET
			   frontend_name = EXCLUDED.frontend_name,
			   logo_url = EXCLUDED.logo_url,
			   skip_approval_screen = EXCLUDED.skip_approval_screen,
			   id_token_ttl_seconds = EXCLUDED.id_token_ttl_seconds,
			   refresh_token_ttl_seconds = EXCLUDED.refresh_token_ttl_seconds,
			   allowed_origins = EXCLUDED.allowed_origins,
			   updated_at = EXCLUDED.updated_at`,
		), cfg.OrgID, cfg.FrontendName, cfg.LogoURL, cfg.SkipApprovalScreen, cfg.IDTokenTTLSeconds, cfg.RefreshTokenTTLSeconds, string(origins), cfg.UpdatedAt.Unix())
		return err
	}
	_, err := s.db.ExecContext(ctx, s.rebind(
		`INSERT OR REPLACE INTO org_configs (org_id, frontend_name, logo_url, skip_approval_screen, id_token_ttl_seconds, refresh_token_ttl_seconds, allowed_origins, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
	), cfg.OrgID, cfg.FrontendName, cfg.LogoURL, cfg.SkipApprovalScreen, cfg.IDTokenTTLSeconds, cfg.RefreshTokenTTLSeconds, string(origins), cfg.UpdatedAt.Unix())
	return err
}
