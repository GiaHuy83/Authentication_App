package memory

import (
	"context"
	"strings"
	"time"

	"dex-auth/internal/domain"
)

func (s *Store) UpsertDeveloper(_ context.Context, d domain.Developer) (domain.Developer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	email := strings.ToLower(strings.TrimSpace(d.Email))
	d.Email = email
	now := time.Now().UTC()
	if d.CreatedAt.IsZero() {
		d.CreatedAt = now
	}
	if d.LastLoginAt.IsZero() {
		d.LastLoginAt = now
	}
	for id, existing := range s.developers {
		if existing.Email == email {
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
			s.developers[id] = existing
			return existing, nil
		}
	}
	s.developers[d.ID] = d
	return d, nil
}

func (s *Store) GetDeveloperByID(_ context.Context, id string) (domain.Developer, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.developers[id]
	if !ok {
		return domain.Developer{}, domain.ErrNotFound
	}
	return d, nil
}

func (s *Store) GetDeveloperByEmail(_ context.Context, email string) (domain.Developer, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	key := strings.ToLower(strings.TrimSpace(email))
	for _, d := range s.developers {
		if d.Email == key {
			return d, nil
		}
	}
	return domain.Developer{}, domain.ErrNotFound
}

func (s *Store) CreateOrganization(_ context.Context, org domain.Organization) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.organizations {
		if existing.ID == org.ID || existing.Slug == org.Slug {
			return domain.ErrAlreadyExists
		}
	}
	if org.CreatedAt.IsZero() {
		org.CreatedAt = time.Now().UTC()
	}
	s.organizations[org.ID] = org
	return nil
}

func (s *Store) ListOrganizationsByDeveloper(_ context.Context, developerID string) ([]domain.Organization, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []domain.Organization
	for orgID, members := range s.orgMembers {
		if _, ok := members[developerID]; ok {
			if org, exists := s.organizations[orgID]; exists {
				out = append(out, org)
			}
		}
	}
	return out, nil
}

func (s *Store) AddOrgMember(_ context.Context, m domain.OrgMember) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.orgMembers[m.OrgID] == nil {
		s.orgMembers[m.OrgID] = make(map[string]domain.OrgMember)
	}
	if _, exists := s.orgMembers[m.OrgID][m.DeveloperID]; exists {
		return domain.ErrAlreadyExists
	}
	if m.JoinedAt.IsZero() {
		m.JoinedAt = time.Now().UTC()
	}
	m.Email = strings.ToLower(strings.TrimSpace(m.Email))
	s.orgMembers[m.OrgID][m.DeveloperID] = m
	return nil
}

func (s *Store) ListOrgMembers(_ context.Context, orgID string) ([]domain.OrgMember, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	members := s.orgMembers[orgID]
	out := make([]domain.OrgMember, 0, len(members))
	for _, m := range members {
		out = append(out, m)
	}
	return out, nil
}

func (s *Store) RemoveOrgMember(_ context.Context, orgID, developerID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.orgMembers[orgID] == nil {
		return domain.ErrNotFound
	}
	if _, ok := s.orgMembers[orgID][developerID]; !ok {
		return domain.ErrNotFound
	}
	delete(s.orgMembers[orgID], developerID)
	return nil
}

func (s *Store) IsOrgMember(_ context.Context, orgID, developerID string) (bool, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.orgMembers[orgID] == nil {
		return false, "", nil
	}
	m, ok := s.orgMembers[orgID][developerID]
	if !ok {
		return false, "", nil
	}
	return true, m.Role, nil
}

func (s *Store) GetOrgConfig(_ context.Context, orgID string) (domain.OrgConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg, ok := s.orgConfigs[orgID]
	if !ok {
		return domain.OrgConfig{}, domain.ErrNotFound
	}
	return cfg, nil
}

func (s *Store) UpsertOrgConfig(_ context.Context, cfg domain.OrgConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cfg.UpdatedAt.IsZero() {
		cfg.UpdatedAt = time.Now().UTC()
	}
	s.orgConfigs[cfg.OrgID] = cfg
	return nil
}
