package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func (s *Store) ensureConsentsTable(ctx context.Context) {
	_, _ = s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS user_consents (
		user_id TEXT NOT NULL,
		client_id TEXT NOT NULL,
		scopes TEXT NOT NULL DEFAULT '',
		approved_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (user_id, client_id)
	)`)
}

// HasUserConsent checks whether userID previously approved all requested scopes for clientID.
func (s *Store) HasUserConsent(ctx context.Context, userID, clientID string, scopes []string) (bool, error) {
	if userID == "" || clientID == "" {
		return false, nil
	}
	var storedScopes string
	err := s.db.QueryRowContext(ctx, s.rebind(
		`SELECT scopes FROM user_consents WHERE user_id = ? AND client_id = ?`,
	), userID, clientID).Scan(&storedScopes)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		// Table may not exist yet on first run
		s.ensureConsentsTable(ctx)
		return false, nil
	}
	granted := make(map[string]bool)
	for _, sc := range strings.Fields(storedScopes) {
		granted[sc] = true
	}
	for _, reqSc := range scopes {
		if !granted[reqSc] {
			return false, nil
		}
	}
	return true, nil
}

// SaveUserConsent persists one-time user approval (merging newly approved scopes).
func (s *Store) SaveUserConsent(ctx context.Context, userID, clientID string, scopes []string) error {
	if userID == "" || clientID == "" {
		return nil
	}
	s.ensureConsentsTable(ctx)

	merged := make(map[string]bool)
	var existing string
	if err := s.db.QueryRowContext(ctx, s.rebind(
		`SELECT scopes FROM user_consents WHERE user_id = ? AND client_id = ?`,
	), userID, clientID).Scan(&existing); err == nil {
		for _, sc := range strings.Fields(existing) {
			merged[sc] = true
		}
	}
	for _, sc := range scopes {
		if t := strings.TrimSpace(sc); t != "" {
			merged[t] = true
		}
	}
	list := make([]string, 0, len(merged))
	for sc := range merged {
		list = append(list, sc)
	}
	scopeStr := strings.Join(list, " ")

	_, err := s.db.ExecContext(ctx, s.rebind(
		`INSERT INTO user_consents (user_id, client_id, scopes, approved_at)
		 VALUES (?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT (user_id, client_id) DO UPDATE SET scopes = EXCLUDED.scopes, approved_at = CURRENT_TIMESTAMP`,
	), userID, clientID, scopeStr)
	return err
}
