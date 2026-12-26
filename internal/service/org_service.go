package service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"dex-auth/internal/crypto"
	"dex-auth/internal/domain"
)

var nonAlnumRe = regexp.MustCompile(`[^a-z0-9-]+`)

// OrgService manages Developer accounts (provisioned via Google/GitHub OIDC tokens)
// and multi-tenant Organization memberships stored in Supabase / PostgreSQL.
type OrgService struct {
	store domain.OrgStore
}

// NewOrgService constructs an OrgService backed by an OrgStore.
func NewOrgService(store domain.OrgStore) *OrgService {
	return &OrgService{store: store}
}

// GetDeveloperByEmail performs a read-only developer lookup by email.
func (s *OrgService) GetDeveloperByEmail(ctx context.Context, email string) (domain.Developer, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return domain.Developer{}, domain.ErrNotFound
	}
	return s.store.GetDeveloperByEmail(ctx, email)
}

// SyncDeveloperFromJWT upserts the developer account from verified OIDC JWT claims
// and auto-provisions a default Personal Organization on first login.
func (s *OrgService) SyncDeveloperFromJWT(ctx context.Context, claims map[string]any) (domain.Developer, []domain.Organization, error) {
	email, _ := claims["email"].(string)
	name, _ := claims["name"].(string)
	pref, _ := claims["preferred_username"].(string)
	sub, _ := claims["sub"].(string)
	uid, _ := claims["uid"].(string)

	provider := "oidc"
	providerUID := uid
	if fc, ok := claims["federated_claims"].(map[string]any); ok {
		if cid, ok := fc["connector_id"].(string); ok && cid != "" {
			provider = cid
		}
		if fuid, ok := fc["user_id"].(string); ok && fuid != "" {
			providerUID = fuid
		}
	}
	if providerUID == "" {
		providerUID = sub
	}
	if name == "" {
		name = pref
	}
	if email == "" {
		email = providerUID + "@" + provider + ".local"
	}
	if name == "" {
		name = strings.Split(email, "@")[0]
	}

	devID, err := crypto.RandomToken(12)
	if err != nil {
		return domain.Developer{}, nil, err
	}

	now := time.Now().UTC()
	dev, err := s.store.UpsertDeveloper(ctx, domain.Developer{
		ID:             "dev_" + devID,
		Email:          email,
		Name:           name,
		Provider:       provider,
		ProviderUserID: providerUID,
		CreatedAt:      now,
		LastLoginAt:    now,
	})
	if err != nil {
		return domain.Developer{}, nil, err
	}

	orgs, err := s.store.ListOrganizationsByDeveloper(ctx, dev.ID)
	if err != nil {
		return dev, nil, err
	}
	if len(orgs) == 0 {
		orgName := dev.Name + "'s Organization"
		org, err := s.CreateOrganization(ctx, dev, orgName, "")
		if err == nil {
			orgs = []domain.Organization{org}
		}
	}
	return dev, orgs, nil
}

// CreateOrganization creates a new Organization and adds owner as its "owner" member.
func (s *OrgService) CreateOrganization(ctx context.Context, owner domain.Developer, name, slug string) (domain.Organization, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return domain.Organization{}, errors.New("organization name is required")
	}
	orgID, err := crypto.RandomToken(12)
	if err != nil {
		return domain.Organization{}, err
	}
	if slug == "" {
		slug = slugify(name) + "-" + strings.ToLower(orgID[:6])
	} else {
		slug = slugify(slug)
	}

	now := time.Now().UTC()
	org := domain.Organization{
		ID:        "org_" + orgID,
		Name:      name,
		Slug:      slug,
		OwnerID:   owner.ID,
		CreatedAt: now,
	}
	if err := s.store.CreateOrganization(ctx, org); err != nil {
		return domain.Organization{}, err
	}
	if err := s.store.AddOrgMember(ctx, domain.OrgMember{
		OrgID:       org.ID,
		DeveloperID: owner.ID,
		Email:       owner.Email,
		Name:        owner.Name,
		Role:        "owner",
		JoinedAt:    now,
	}); err != nil {
		return domain.Organization{}, err
	}
	return org, nil
}

func (s *OrgService) ListOrganizations(ctx context.Context, developerID string) ([]domain.Organization, error) {
	return s.store.ListOrganizationsByDeveloper(ctx, developerID)
}

// AddMember adds a developer (by email) to an Organization with the specified role (admin | member).
func (s *OrgService) AddMember(ctx context.Context, orgID, email, role string) (domain.OrgMember, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if orgID == "" || email == "" {
		return domain.OrgMember{}, errors.New("org_id and email are required")
	}
	if role != "owner" && role != "admin" && role != "member" {
		role = "member"
	}

	dev, err := s.store.GetDeveloperByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			// Pre-provision developer record so when they sign in with Google/GitHub,
			// UpsertDeveloper matches by email and keeps the same ID & org membership!
			id, err := crypto.RandomToken(12)
			if err != nil {
				return domain.OrgMember{}, err
			}
			now := time.Now().UTC()
			dev, err = s.store.UpsertDeveloper(ctx, domain.Developer{
				ID:             "dev_" + id,
				Email:          email,
				Name:           strings.Split(email, "@")[0],
				Provider:       "invited",
				ProviderUserID: email,
				CreatedAt:      now,
				LastLoginAt:    now,
			})
			if err != nil {
				return domain.OrgMember{}, err
			}
		} else {
			return domain.OrgMember{}, err
		}
	}

	member := domain.OrgMember{
		OrgID:       orgID,
		DeveloperID: dev.ID,
		Email:       dev.Email,
		Name:        dev.Name,
		Role:        role,
		JoinedAt:    time.Now().UTC(),
	}
	if err := s.store.AddOrgMember(ctx, member); err != nil {
		return domain.OrgMember{}, err
	}
	return member, nil
}

func (s *OrgService) ListMembers(ctx context.Context, orgID string) ([]domain.OrgMember, error) {
	return s.store.ListOrgMembers(ctx, orgID)
}

func (s *OrgService) RemoveMember(ctx context.Context, orgID, developerID string) error {
	return s.store.RemoveOrgMember(ctx, orgID, developerID)
}

// VerifyMembership checks whether developerID belongs to orgID and returns their role.
func (s *OrgService) VerifyMembership(ctx context.Context, orgID, developerID string) (bool, string, error) {
	if orgID == "" || developerID == "" {
		return false, "", nil
	}
	return s.store.IsOrgMember(ctx, orgID, developerID)
}

// GetOrgConfig returns the isolated config for orgID (with sensible defaults if not customized yet).
func (s *OrgService) GetOrgConfig(ctx context.Context, orgID string) (domain.OrgConfig, error) {
	cfg, err := s.store.GetOrgConfig(ctx, orgID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.OrgConfig{
				OrgID:                  orgID,
				FrontendName:           "Aegis Auth",
				IDTokenTTLSeconds:      86400,
				RefreshTokenTTLSeconds: 2592000,
			}, nil
		}
		return domain.OrgConfig{}, err
	}
	return cfg, nil
}

// SaveOrgConfig validates and persists per-organization branding and token TTL settings.
func (s *OrgService) SaveOrgConfig(ctx context.Context, cfg domain.OrgConfig) (domain.OrgConfig, error) {
	if cfg.OrgID == "" {
		return domain.OrgConfig{}, errors.New("org_id is required")
	}
	if cfg.FrontendName == "" {
		cfg.FrontendName = "Aegis Auth"
	}
	if cfg.IDTokenTTLSeconds < 60 {
		cfg.IDTokenTTLSeconds = 3600
	}
	if cfg.RefreshTokenTTLSeconds < 300 {
		cfg.RefreshTokenTTLSeconds = 86400
	}
	cfg.UpdatedAt = time.Now().UTC()
	if err := s.store.UpsertOrgConfig(ctx, cfg); err != nil {
		return domain.OrgConfig{}, err
	}
	return cfg, nil
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "-")
	s = nonAlnumRe.ReplaceAllString(s, "")
	s = strings.Trim(s, "-")
	if s == "" {
		return "org"
	}
	return s
}
