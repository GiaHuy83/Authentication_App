package hybrid

import (
	"context"
	"encoding/json"
	"time"

	"dex-auth/internal/domain"
)

// KVStore is the minimal Redis KV interface needed for ephemeral OIDC sessions/tokens.
// Implemented by upstash.Store.
type KVStore interface {
	SetKV(ctx context.Context, key, value string, ttl time.Duration) error
	GetKV(ctx context.Context, key string) (string, bool, error)
	DelKV(ctx context.Context, key string) (bool, error)
	SAddKV(ctx context.Context, setKey, member string) error
	SRemKV(ctx context.Context, setKey, member string) error
	SMembersKV(ctx context.Context, setKey string) ([]string, error)
}

// Store is a Hybrid Storage adapter:
// - Persistent entities (developers, organizations, org_members, org_configs,
//   clients, passwords, connectors, webhooks, signing_keys) -> embedded SQL/Supabase Storage.
// - Ephemeral OIDC sessions & tokens (auth_requests, auth_codes, refresh_tokens,
//   offline_sessions, device_requests, device_tokens) -> Upstash Redis with automatic TTL.
type Store struct {
	domain.Storage
	kv         KVStore
	refreshTTL time.Duration
}

// New wraps a persistent domain.Storage (e.g. Supabase sqlstore) with an Upstash Redis KVStore
// for all ephemeral OIDC session & token state.
func New(persistent domain.Storage, kv KVStore, refreshTTL time.Duration) *Store {
	if refreshTTL <= 0 {
		refreshTTL = 30 * 24 * time.Hour
	}
	return &Store{
		Storage:    persistent,
		kv:         kv,
		refreshTTL: refreshTTL,
	}
}

func (s *Store) HasUserConsent(ctx context.Context, userID, clientID string, scopes []string) (bool, error) {
	if cs, ok := s.Storage.(domain.ConsentStore); ok {
		return cs.HasUserConsent(ctx, userID, clientID, scopes)
	}
	return false, nil
}

func (s *Store) SaveUserConsent(ctx context.Context, userID, clientID string, scopes []string) error {
	if cs, ok := s.Storage.(domain.ConsentStore); ok {
		return cs.SaveUserConsent(ctx, userID, clientID, scopes)
	}
	return nil
}

func ttlUntil(exp time.Time, fallback time.Duration) time.Duration {
	if !exp.IsZero() {
		d := time.Until(exp)
		if d > 0 {
			return d
		}
		return time.Second
	}
	return fallback
}

// --- AuthRequests (Redis) ---

func (s *Store) CreateAuthRequest(ctx context.Context, a domain.AuthRequest) error {
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return s.kv.SetKV(ctx, "auth_req:"+a.ID, string(raw), ttlUntil(a.Expiry, 24*time.Hour))
}

func (s *Store) GetAuthRequest(ctx context.Context, id string) (domain.AuthRequest, error) {
	raw, ok, err := s.kv.GetKV(ctx, "auth_req:"+id)
	if err != nil {
		return domain.AuthRequest{}, err
	}
	if !ok {
		return domain.AuthRequest{}, domain.ErrNotFound
	}
	var a domain.AuthRequest
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return domain.AuthRequest{}, err
	}
	return a, nil
}

func (s *Store) UpdateAuthRequest(ctx context.Context, id string, updater func(a domain.AuthRequest) (domain.AuthRequest, error)) error {
	old, err := s.GetAuthRequest(ctx, id)
	if err != nil {
		return err
	}
	updated, err := updater(old)
	if err != nil {
		return err
	}
	return s.CreateAuthRequest(ctx, updated)
}

func (s *Store) DeleteAuthRequest(ctx context.Context, id string) error {
	deleted, err := s.kv.DelKV(ctx, "auth_req:"+id)
	if err != nil {
		return err
	}
	if !deleted {
		return domain.ErrNotFound
	}
	return nil
}

// --- AuthCodes (Redis, single-use) ---

func (s *Store) CreateAuthCode(ctx context.Context, c domain.AuthCode) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return s.kv.SetKV(ctx, "auth_code:"+c.ID, string(raw), ttlUntil(c.Expiry, 5*time.Minute))
}

func (s *Store) ConsumeAuthCode(ctx context.Context, id string) (domain.AuthCode, error) {
	key := "auth_code:" + id
	raw, ok, err := s.kv.GetKV(ctx, key)
	if err != nil {
		return domain.AuthCode{}, err
	}
	if !ok {
		return domain.AuthCode{}, domain.ErrNotFound
	}
	_, _ = s.kv.DelKV(ctx, key)
	var c domain.AuthCode
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return domain.AuthCode{}, err
	}
	return c, nil
}

// --- RefreshTokens (Redis + index Set) ---

func (s *Store) CreateRefreshToken(ctx context.Context, r domain.RefreshToken) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := s.kv.SetKV(ctx, "rt:"+r.ID, string(raw), s.refreshTTL); err != nil {
		return err
	}
	return s.kv.SAddKV(ctx, "rt:index", r.ID)
}

func (s *Store) GetRefreshToken(ctx context.Context, id string) (domain.RefreshToken, error) {
	raw, ok, err := s.kv.GetKV(ctx, "rt:"+id)
	if err != nil {
		return domain.RefreshToken{}, err
	}
	if !ok {
		return domain.RefreshToken{}, domain.ErrNotFound
	}
	var r domain.RefreshToken
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return domain.RefreshToken{}, err
	}
	return r, nil
}

type batchKVGetter interface {
	MGetKV(ctx context.Context, keys []string) ([]string, error)
}

func (s *Store) ListRefreshTokens(ctx context.Context) ([]domain.RefreshToken, error) {
	ids, err := s.kv.SMembersKV(ctx, "rt:index")
	if err != nil {
		return nil, err
	}
	out := make([]domain.RefreshToken, 0, len(ids))

	if batcher, ok := s.kv.(batchKVGetter); ok {
		const chunkSize = 100
		for start := 0; start < len(ids); start += chunkSize {
			end := start + chunkSize
			if end > len(ids) {
				end = len(ids)
			}
			chunkIDs := ids[start:end]
			keys := make([]string, len(chunkIDs))
			for i, id := range chunkIDs {
				keys[i] = "rt:" + id
			}
			vals, err := batcher.MGetKV(ctx, keys)
			if err != nil {
				return nil, err
			}
			for i, id := range chunkIDs {
				raw := ""
				if i < len(vals) {
					raw = vals[i]
				}
				if raw == "" {
					_ = s.kv.SRemKV(ctx, "rt:index", id)
					continue
				}
				var rt domain.RefreshToken
				if err := json.Unmarshal([]byte(raw), &rt); err != nil {
					_ = s.kv.SRemKV(ctx, "rt:index", id)
					continue
				}
				out = append(out, rt)
			}
		}
		return out, nil
	}

	for _, id := range ids {
		rt, err := s.GetRefreshToken(ctx, id)
		if err != nil {
			// Clean up expired/missing IDs from index lazily.
			_ = s.kv.SRemKV(ctx, "rt:index", id)
			continue
		}
		out = append(out, rt)
	}
	return out, nil
}

func (s *Store) UpdateRefreshToken(ctx context.Context, id string, updater func(r domain.RefreshToken) (domain.RefreshToken, error)) error {
	old, err := s.GetRefreshToken(ctx, id)
	if err != nil {
		return err
	}
	updated, err := updater(old)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(updated)
	if err != nil {
		return err
	}
	return s.kv.SetKV(ctx, "rt:"+id, string(raw), s.refreshTTL)
}

func (s *Store) DeleteRefreshToken(ctx context.Context, id string) error {
	deleted, err := s.kv.DelKV(ctx, "rt:"+id)
	_ = s.kv.SRemKV(ctx, "rt:index", id)
	if err != nil {
		return err
	}
	if !deleted {
		return domain.ErrNotFound
	}
	return nil
}

// --- OfflineSessions (Redis) ---

func (s *Store) GetOfflineSession(ctx context.Context, userID, connID string) (domain.OfflineSession, error) {
	raw, ok, err := s.kv.GetKV(ctx, "offline:"+connID+"::"+userID)
	if err != nil {
		return domain.OfflineSession{}, err
	}
	if !ok {
		return domain.OfflineSession{}, domain.ErrNotFound
	}
	var sess domain.OfflineSession
	if err := json.Unmarshal([]byte(raw), &sess); err != nil {
		return domain.OfflineSession{}, err
	}
	return sess, nil
}

func (s *Store) UpsertOfflineSession(ctx context.Context, userID, connID string, updater func(s domain.OfflineSession) (domain.OfflineSession, error)) error {
	cur, err := s.GetOfflineSession(ctx, userID, connID)
	if err != nil {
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
	raw, err := json.Marshal(updated)
	if err != nil {
		return err
	}
	return s.kv.SetKV(ctx, "offline:"+connID+"::"+userID, string(raw), s.refreshTTL)
}

// --- Device Flow (Redis) ---

func (s *Store) CreateDeviceRequest(ctx context.Context, d domain.DeviceRequest) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return s.kv.SetKV(ctx, "dev_req:"+d.UserCode, string(raw), ttlUntil(d.Expiry, 5*time.Minute))
}

func (s *Store) GetDeviceRequest(ctx context.Context, userCode string) (domain.DeviceRequest, error) {
	raw, ok, err := s.kv.GetKV(ctx, "dev_req:"+userCode)
	if err != nil {
		return domain.DeviceRequest{}, err
	}
	if !ok {
		return domain.DeviceRequest{}, domain.ErrNotFound
	}
	var d domain.DeviceRequest
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return domain.DeviceRequest{}, err
	}
	return d, nil
}

func (s *Store) DeleteDeviceRequest(ctx context.Context, userCode string) error {
	deleted, err := s.kv.DelKV(ctx, "dev_req:"+userCode)
	if err != nil {
		return err
	}
	if !deleted {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) CreateDeviceToken(ctx context.Context, t domain.DeviceToken) error {
	raw, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return s.kv.SetKV(ctx, "dev_tok:"+t.DeviceCode, string(raw), ttlUntil(t.Expiry, 5*time.Minute))
}

func (s *Store) GetDeviceToken(ctx context.Context, deviceCode string) (domain.DeviceToken, error) {
	raw, ok, err := s.kv.GetKV(ctx, "dev_tok:"+deviceCode)
	if err != nil {
		return domain.DeviceToken{}, err
	}
	if !ok {
		return domain.DeviceToken{}, domain.ErrNotFound
	}
	var t domain.DeviceToken
	if err := json.Unmarshal([]byte(raw), &t); err != nil {
		return domain.DeviceToken{}, err
	}
	return t, nil
}

func (s *Store) UpdateDeviceToken(ctx context.Context, deviceCode string, updater func(t domain.DeviceToken) (domain.DeviceToken, error)) error {
	old, err := s.GetDeviceToken(ctx, deviceCode)
	if err != nil {
		return err
	}
	updated, err := updater(old)
	if err != nil {
		return err
	}
	return s.CreateDeviceToken(ctx, updated)
}

func (s *Store) DeleteDeviceToken(ctx context.Context, deviceCode string) error {
	deleted, err := s.kv.DelKV(ctx, "dev_tok:"+deviceCode)
	if err != nil {
		return err
	}
	if !deleted {
		return domain.ErrNotFound
	}
	return nil
}

// GarbageCollect is handled automatically by Redis TTLs when using Hybrid Storage.
func (s *Store) GarbageCollect(_ context.Context, _ time.Time) (int, error) {
	return 0, nil
}
