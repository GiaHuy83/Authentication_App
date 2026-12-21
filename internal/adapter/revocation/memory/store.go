package memrevocation

import (
	"context"
	"sync"
	"time"
)

type revokedEntry struct {
	cutoff time.Time
	expiry time.Time
}

// Store is a concurrency-safe in-memory implementation of domain.RevocationStore
// with TTL support, ideal for local development and unit tests without Redis.
type Store struct {
	mu            sync.RWMutex
	jwtBlacklist  map[string]time.Time
	revokedBefore map[string]revokedEntry
	userRTs       map[string]map[string]struct{}
	now           func() time.Time
}

// New creates an in-memory RevocationStore.
func New(nowFn func() time.Time) *Store {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Store{
		jwtBlacklist:  make(map[string]time.Time),
		revokedBefore: make(map[string]revokedEntry),
		userRTs:       make(map[string]map[string]struct{}),
		now:           nowFn,
	}
}

func (s *Store) BlacklistJWT(_ context.Context, jti string, ttl time.Duration) error {
	if jti == "" {
		return nil
	}
	if ttl <= 0 {
		ttl = time.Second
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jwtBlacklist[jti] = s.now().Add(ttl)
	return nil
}

func (s *Store) IsJWTBlacklisted(_ context.Context, jti string) (bool, error) {
	if jti == "" {
		return false, nil
	}
	s.mu.RLock()
	exp, ok := s.jwtBlacklist[jti]
	s.mu.RUnlock()
	if !ok {
		return false, nil
	}
	if s.now().After(exp) {
		s.mu.Lock()
		delete(s.jwtBlacklist, jti)
		s.mu.Unlock()
		return false, nil
	}
	return true, nil
}

func (s *Store) RevokeUserTokensBefore(_ context.Context, userID string, before time.Time, ttl time.Duration) error {
	if userID == "" {
		return nil
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revokedBefore[userID] = revokedEntry{
		cutoff: before,
		expiry: s.now().Add(ttl),
	}
	return nil
}

func (s *Store) GetUserRevokedBefore(_ context.Context, userID string) (time.Time, error) {
	if userID == "" {
		return time.Time{}, nil
	}
	s.mu.RLock()
	entry, ok := s.revokedBefore[userID]
	s.mu.RUnlock()
	if !ok {
		return time.Time{}, nil
	}
	if s.now().After(entry.expiry) {
		s.mu.Lock()
		delete(s.revokedBefore, userID)
		s.mu.Unlock()
		return time.Time{}, nil
	}
	return entry.cutoff, nil
}

func (s *Store) TrackUserRefreshToken(_ context.Context, userID, tokenID string, _ time.Duration) error {
	if userID == "" || tokenID == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.userRTs[userID] == nil {
		s.userRTs[userID] = make(map[string]struct{})
	}
	s.userRTs[userID][tokenID] = struct{}{}
	return nil
}

func (s *Store) UntrackUserRefreshToken(_ context.Context, userID, tokenID string) error {
	if userID == "" || tokenID == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if set := s.userRTs[userID]; set != nil {
		delete(set, tokenID)
	}
	return nil
}

func (s *Store) ListUserRefreshTokenIDs(_ context.Context, userID string) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	set := s.userRTs[userID]
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	return out, nil
}

func (s *Store) ClearUserRefreshTokens(_ context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.userRTs, userID)
	return nil
}

func (s *Store) Ping(_ context.Context) error {
	return nil
}
