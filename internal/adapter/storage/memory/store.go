package memory

import (
	"context"
	"strings"
	"sync"
	"time"

	"dex-auth/internal/domain"
)

// Store is a concurrency-safe in-memory implementation of domain.Storage.
type Store struct {
	mu              sync.RWMutex
	clients         map[string]domain.Client
	authRequests    map[string]domain.AuthRequest
	authCodes       map[string]domain.AuthCode
	refreshTokens   map[string]domain.RefreshToken
	offlineSessions map[string]domain.OfflineSession
	deviceRequests  map[string]domain.DeviceRequest
	deviceTokens    map[string]domain.DeviceToken
	passwords       map[string]domain.Password
	connectors      map[string]domain.ConnectorRecord
	developers      map[string]domain.Developer
	organizations   map[string]domain.Organization
	orgMembers      map[string]map[string]domain.OrgMember // orgID -> developerID -> OrgMember
	orgConfigs      map[string]domain.OrgConfig            // orgID -> OrgConfig
	consents        map[string]map[string]bool             // "userID|clientID" -> scope -> approved
	keys            domain.SigningKeys
}

// New creates an initialized in-memory Store.
func New() *Store {
	return &Store{
		clients:         make(map[string]domain.Client),
		authRequests:    make(map[string]domain.AuthRequest),
		authCodes:       make(map[string]domain.AuthCode),
		refreshTokens:   make(map[string]domain.RefreshToken),
		offlineSessions: make(map[string]domain.OfflineSession),
		deviceRequests:  make(map[string]domain.DeviceRequest),
		deviceTokens:    make(map[string]domain.DeviceToken),
		passwords:       make(map[string]domain.Password),
		connectors:      make(map[string]domain.ConnectorRecord),
		developers:      make(map[string]domain.Developer),
		organizations:   make(map[string]domain.Organization),
		orgMembers:      make(map[string]map[string]domain.OrgMember),
		orgConfigs:      make(map[string]domain.OrgConfig),
		consents:        make(map[string]map[string]bool),
	}
}

func (s *Store) CreateClient(_ context.Context, c domain.Client) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.clients[c.ID]; exists {
		return domain.ErrAlreadyExists
	}
	s.clients[c.ID] = c
	return nil
}

func (s *Store) UpdateClient(_ context.Context, id string, updater func(c domain.Client) (domain.Client, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.clients[id]
	if !ok {
		return domain.ErrNotFound
	}
	updated, err := updater(old)
	if err != nil {
		return err
	}
	s.clients[id] = updated
	return nil
}

func (s *Store) GetClient(_ context.Context, id string) (domain.Client, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.clients[id]
	if !ok {
		return domain.Client{}, domain.ErrNotFound
	}
	return c, nil
}

func (s *Store) ListClients(_ context.Context) ([]domain.Client, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Client, 0, len(s.clients))
	for _, c := range s.clients {
		out = append(out, c)
	}
	return out, nil
}

func (s *Store) DeleteClient(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.clients[id]; !ok {
		return domain.ErrNotFound
	}
	delete(s.clients, id)
	return nil
}

func (s *Store) CreateAuthRequest(_ context.Context, a domain.AuthRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.authRequests[a.ID]; exists {
		return domain.ErrAlreadyExists
	}
	s.authRequests[a.ID] = a
	return nil
}

func (s *Store) GetAuthRequest(_ context.Context, id string) (domain.AuthRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.authRequests[id]
	if !ok {
		return domain.AuthRequest{}, domain.ErrNotFound
	}
	return a, nil
}

func (s *Store) UpdateAuthRequest(_ context.Context, id string, updater func(a domain.AuthRequest) (domain.AuthRequest, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.authRequests[id]
	if !ok {
		return domain.ErrNotFound
	}
	updated, err := updater(old)
	if err != nil {
		return err
	}
	s.authRequests[id] = updated
	return nil
}

func (s *Store) DeleteAuthRequest(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.authRequests[id]; !ok {
		return domain.ErrNotFound
	}
	delete(s.authRequests, id)
	return nil
}

func (s *Store) CreateAuthCode(_ context.Context, c domain.AuthCode) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.authCodes[c.ID]; exists {
		return domain.ErrAlreadyExists
	}
	s.authCodes[c.ID] = c
	return nil
}

// ConsumeAuthCode atomically retrieves and deletes an AuthCode (single-use guarantee).
func (s *Store) ConsumeAuthCode(_ context.Context, id string) (domain.AuthCode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.authCodes[id]
	if !ok {
		return domain.AuthCode{}, domain.ErrNotFound
	}
	delete(s.authCodes, id)
	return c, nil
}

func (s *Store) CreateRefreshToken(_ context.Context, r domain.RefreshToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.refreshTokens[r.ID]; exists {
		return domain.ErrAlreadyExists
	}
	s.refreshTokens[r.ID] = r
	return nil
}

func (s *Store) GetRefreshToken(_ context.Context, id string) (domain.RefreshToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.refreshTokens[id]
	if !ok {
		return domain.RefreshToken{}, domain.ErrNotFound
	}
	return r, nil
}

func (s *Store) ListRefreshTokens(_ context.Context) ([]domain.RefreshToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.RefreshToken, 0, len(s.refreshTokens))
	for _, r := range s.refreshTokens {
		out = append(out, r)
	}
	return out, nil
}

func (s *Store) UpdateRefreshToken(_ context.Context, id string, updater func(r domain.RefreshToken) (domain.RefreshToken, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.refreshTokens[id]
	if !ok {
		return domain.ErrNotFound
	}
	updated, err := updater(old)
	if err != nil {
		return err
	}
	s.refreshTokens[id] = updated
	return nil
}

func (s *Store) DeleteRefreshToken(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.refreshTokens[id]; !ok {
		return domain.ErrNotFound
	}
	delete(s.refreshTokens, id)
	return nil
}

func offlineSessionKey(userID, connID string) string {
	return connID + "::" + userID
}

func (s *Store) GetOfflineSession(_ context.Context, userID, connID string) (domain.OfflineSession, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.offlineSessions[offlineSessionKey(userID, connID)]
	if !ok {
		return domain.OfflineSession{}, domain.ErrNotFound
	}
	return sess, nil
}

func (s *Store) UpsertOfflineSession(_ context.Context, userID, connID string, updater func(s domain.OfflineSession) (domain.OfflineSession, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := offlineSessionKey(userID, connID)
	cur, ok := s.offlineSessions[k]
	if !ok {
		cur = domain.OfflineSession{
			UserID:  userID,
			ConnID:  connID,
			Refresh: make(map[string]*domain.RefreshTokenRef),
		}
	}
	updated, err := updater(cur)
	if err != nil {
		return err
	}
	s.offlineSessions[k] = updated
	return nil
}

func (s *Store) GetKeys(_ context.Context) (domain.SigningKeys, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.keys.KeyID == "" {
		return domain.SigningKeys{}, domain.ErrNotFound
	}
	return s.keys, nil
}

func (s *Store) UpdateKeys(_ context.Context, updater func(old domain.SigningKeys) (domain.SigningKeys, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	updated, err := updater(s.keys)
	if err != nil {
		return err
	}
	s.keys = updated
	return nil
}

func (s *Store) CreatePassword(_ context.Context, p domain.Password) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(p.Email))
	if _, exists := s.passwords[key]; exists {
		return domain.ErrAlreadyExists
	}
	p.Email = key
	s.passwords[key] = p
	return nil
}

func (s *Store) UpdatePassword(_ context.Context, email string, updater func(p domain.Password) (domain.Password, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(email))
	old, ok := s.passwords[key]
	if !ok {
		return domain.ErrNotFound
	}
	updated, err := updater(old)
	if err != nil {
		return err
	}
	updated.Email = key
	s.passwords[key] = updated
	return nil
}

func (s *Store) GetPassword(_ context.Context, email string) (domain.Password, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.passwords[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return domain.Password{}, domain.ErrNotFound
	}
	return p, nil
}

func (s *Store) ListPasswords(_ context.Context) ([]domain.Password, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Password, 0, len(s.passwords))
	for _, p := range s.passwords {
		out = append(out, p)
	}
	return out, nil
}

func (s *Store) DeletePassword(_ context.Context, email string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(email))
	if _, ok := s.passwords[key]; !ok {
		return domain.ErrNotFound
	}
	delete(s.passwords, key)
	return nil
}

// --- Dynamic Connectors ---

func (s *Store) CreateConnector(_ context.Context, c domain.ConnectorRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.connectors[c.ID]; exists {
		return domain.ErrAlreadyExists
	}
	s.connectors[c.ID] = c
	return nil
}

func (s *Store) GetConnector(_ context.Context, id string) (domain.ConnectorRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.connectors[id]
	if !ok {
		return domain.ConnectorRecord{}, domain.ErrNotFound
	}
	return c, nil
}

func (s *Store) ListConnectors(_ context.Context) ([]domain.ConnectorRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.ConnectorRecord, 0, len(s.connectors))
	for _, c := range s.connectors {
		out = append(out, c)
	}
	return out, nil
}

func (s *Store) DeleteConnector(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.connectors[id]; !ok {
		return domain.ErrNotFound
	}
	delete(s.connectors, id)
	return nil
}

// --- Device Flow ---

func (s *Store) CreateDeviceRequest(_ context.Context, d domain.DeviceRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.deviceRequests[d.UserCode]; exists {
		return domain.ErrAlreadyExists
	}
	s.deviceRequests[d.UserCode] = d
	return nil
}

func (s *Store) GetDeviceRequest(_ context.Context, userCode string) (domain.DeviceRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.deviceRequests[userCode]
	if !ok {
		return domain.DeviceRequest{}, domain.ErrNotFound
	}
	return d, nil
}

func (s *Store) DeleteDeviceRequest(_ context.Context, userCode string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.deviceRequests[userCode]; !ok {
		return domain.ErrNotFound
	}
	delete(s.deviceRequests, userCode)
	return nil
}

func (s *Store) CreateDeviceToken(_ context.Context, t domain.DeviceToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.deviceTokens[t.DeviceCode]; exists {
		return domain.ErrAlreadyExists
	}
	s.deviceTokens[t.DeviceCode] = t
	return nil
}

func (s *Store) GetDeviceToken(_ context.Context, deviceCode string) (domain.DeviceToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.deviceTokens[deviceCode]
	if !ok {
		return domain.DeviceToken{}, domain.ErrNotFound
	}
	return t, nil
}

func (s *Store) UpdateDeviceToken(_ context.Context, deviceCode string, updater func(t domain.DeviceToken) (domain.DeviceToken, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.deviceTokens[deviceCode]
	if !ok {
		return domain.ErrNotFound
	}
	updated, err := updater(old)
	if err != nil {
		return err
	}
	s.deviceTokens[deviceCode] = updated
	return nil
}

func (s *Store) DeleteDeviceToken(_ context.Context, deviceCode string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.deviceTokens[deviceCode]; !ok {
		return domain.ErrNotFound
	}
	delete(s.deviceTokens, deviceCode)
	return nil
}

func (s *Store) GarbageCollect(_ context.Context, now time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := 0
	for id, req := range s.authRequests {
		if now.After(req.Expiry) {
			delete(s.authRequests, id)
			removed++
		}
	}
	for id, code := range s.authCodes {
		if now.After(code.Expiry) {
			delete(s.authCodes, id)
			removed++
		}
	}
	for uc, dr := range s.deviceRequests {
		if now.After(dr.Expiry) {
			delete(s.deviceRequests, uc)
			removed++
		}
	}
	for dc, dt := range s.deviceTokens {
		if now.After(dt.Expiry) {
			delete(s.deviceTokens, dc)
			removed++
		}
	}
	if len(s.keys.VerificationKeys) > 0 {
		kept := s.keys.VerificationKeys[:0]
		for _, vk := range s.keys.VerificationKeys {
			if vk.Expiry.After(now) {
				kept = append(kept, vk)
			} else {
				removed++
			}
		}
		s.keys.VerificationKeys = kept
	}
	return removed, nil
}
