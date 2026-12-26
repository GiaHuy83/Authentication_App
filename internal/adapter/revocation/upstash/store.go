package upstash

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Config configures the Upstash Redis REST API revocation store.
type Config struct {
	RestURL   string `json:"rest_url"`
	RestToken string `json:"rest_token"`
	KeyPrefix string `json:"key_prefix,omitempty"` // default "aegis:"
}

// Store implements domain.RevocationStore using Upstash Redis REST API over HTTPS
// (zero external dependencies, ideal for serverless / Render free tier).
type Store struct {
	url    string
	token  string
	prefix string
	client *http.Client
}

// New creates an Upstash REST RevocationStore and verifies connectivity via PING.
func New(ctx context.Context, cfg Config, httpClient *http.Client) (*Store, error) {
	if cfg.RestURL == "" || cfg.RestToken == "" {
		return nil, errors.New("upstash requires rest_url and rest_token")
	}
	if cfg.KeyPrefix == "" {
		cfg.KeyPrefix = "aegis:"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 8 * time.Second}
	}
	s := &Store{
		url:    strings.TrimRight(cfg.RestURL, "/"),
		token:  cfg.RestToken,
		prefix: cfg.KeyPrefix,
		client: httpClient,
	}
	if err := s.Ping(ctx); err != nil {
		return nil, fmt.Errorf("upstash ping: %w", err)
	}
	return s, nil
}

func (s *Store) jwtKey(jti string) string         { return s.prefix + "jwt:bl:" + jti }
func (s *Store) userRevokedKey(uid string) string { return s.prefix + "user:revoked_before:" + uid }
func (s *Store) userRTSetKey(uid string) string   { return s.prefix + "user:rt:" + uid }

func (s *Store) BlacklistJWT(ctx context.Context, jti string, ttl time.Duration) error {
	if jti == "" {
		return nil
	}
	secs := int64(ttl.Seconds())
	if secs < 1 {
		secs = 1
	}
	_, err := s.exec(ctx, "SET", s.jwtKey(jti), "1", "EX", strconv.FormatInt(secs, 10))
	return err
}

func (s *Store) IsJWTBlacklisted(ctx context.Context, jti string) (bool, error) {
	if jti == "" {
		return false, nil
	}
	res, err := s.exec(ctx, "EXISTS", s.jwtKey(jti))
	if err != nil {
		return false, err
	}
	n, _ := res.(float64)
	return n > 0, nil
}

func (s *Store) RevokeUserTokensBefore(ctx context.Context, userID string, before time.Time, ttl time.Duration) error {
	if userID == "" {
		return nil
	}
	secs := int64(ttl.Seconds())
	if secs < 60 {
		secs = 86400
	}
	_, err := s.exec(ctx, "SET", s.userRevokedKey(userID), strconv.FormatInt(before.Unix(), 10), "EX", strconv.FormatInt(secs, 10))
	return err
}

func (s *Store) GetUserRevokedBefore(ctx context.Context, userID string) (time.Time, error) {
	if userID == "" {
		return time.Time{}, nil
	}
	res, err := s.exec(ctx, "GET", s.userRevokedKey(userID))
	if err != nil {
		return time.Time{}, err
	}
	str, ok := res.(string)
	if !ok || str == "" {
		return time.Time{}, nil
	}
	ts, err := strconv.ParseInt(str, 10, 64)
	if err != nil {
		return time.Time{}, nil
	}
	return time.Unix(ts, 0).UTC(), nil
}

func (s *Store) TrackUserRefreshToken(ctx context.Context, userID, tokenID string, ttl time.Duration) error {
	if userID == "" || tokenID == "" {
		return nil
	}
	key := s.userRTSetKey(userID)
	if _, err := s.exec(ctx, "SADD", key, tokenID); err != nil {
		return err
	}
	if ttl > 0 {
		secs := int64(ttl.Seconds())
		if secs < 60 {
			secs = 60
		}
		_, _ = s.exec(ctx, "EXPIRE", key, strconv.FormatInt(secs, 10))
	}
	return nil
}

func (s *Store) UntrackUserRefreshToken(ctx context.Context, userID, tokenID string) error {
	if userID == "" || tokenID == "" {
		return nil
	}
	_, err := s.exec(ctx, "SREM", s.userRTSetKey(userID), tokenID)
	return err
}

func (s *Store) ListUserRefreshTokenIDs(ctx context.Context, userID string) ([]string, error) {
	if userID == "" {
		return nil, nil
	}
	res, err := s.exec(ctx, "SMEMBERS", s.userRTSetKey(userID))
	if err != nil {
		return nil, err
	}
	arr, ok := res.([]any)
	if !ok {
		return nil, nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if str, ok := item.(string); ok {
			out = append(out, str)
		}
	}
	return out, nil
}

func (s *Store) ClearUserRefreshTokens(ctx context.Context, userID string) error {
	if userID == "" {
		return nil
	}
	_, err := s.exec(ctx, "DEL", s.userRTSetKey(userID))
	return err
}

func (s *Store) Ping(ctx context.Context) error {
	_, err := s.exec(ctx, "PING")
	return err
}

// --- Generic KV / Set helpers for Hybrid Ephemeral Session Storage ---

func (s *Store) SetKV(ctx context.Context, key, value string, ttl time.Duration) error {
	fullKey := s.prefix + key
	if ttl > 0 {
		secs := int64(ttl.Seconds())
		if secs < 1 {
			secs = 1
		}
		_, err := s.exec(ctx, "SET", fullKey, value, "EX", strconv.FormatInt(secs, 10))
		return err
	}
	_, err := s.exec(ctx, "SET", fullKey, value)
	return err
}

func (s *Store) GetKV(ctx context.Context, key string) (string, bool, error) {
	res, err := s.exec(ctx, "GET", s.prefix+key)
	if err != nil {
		return "", false, err
	}
	if res == nil {
		return "", false, nil
	}
	str, ok := res.(string)
	return str, ok, nil
}

// MGetKV fetches multiple keys in a single Upstash MGET REST round-trip.
// Missing keys are returned as empty strings at their corresponding index.
func (s *Store) MGetKV(ctx context.Context, keys []string) ([]string, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	args := make([]string, 0, len(keys)+1)
	args = append(args, "MGET")
	for _, k := range keys {
		args = append(args, s.prefix+k)
	}
	res, err := s.exec(ctx, args...)
	if err != nil {
		return nil, err
	}
	arr, ok := res.([]any)
	if !ok {
		return nil, fmt.Errorf("upstash MGET returned unexpected type %T", res)
	}
	out := make([]string, len(keys))
	for i := 0; i < len(arr) && i < len(out); i++ {
		if str, ok := arr[i].(string); ok {
			out[i] = str
		}
	}
	return out, nil
}

func (s *Store) DelKV(ctx context.Context, key string) (bool, error) {
	res, err := s.exec(ctx, "DEL", s.prefix+key)
	if err != nil {
		return false, err
	}
	n, _ := res.(float64)
	return n > 0, nil
}

func (s *Store) SAddKV(ctx context.Context, setKey, member string) error {
	_, err := s.exec(ctx, "SADD", s.prefix+setKey, member)
	return err
}

func (s *Store) SRemKV(ctx context.Context, setKey, member string) error {
	_, err := s.exec(ctx, "SREM", s.prefix+setKey, member)
	return err
}

func (s *Store) SMembersKV(ctx context.Context, setKey string) ([]string, error) {
	res, err := s.exec(ctx, "SMEMBERS", s.prefix+setKey)
	if err != nil {
		return nil, err
	}
	arr, ok := res.([]any)
	if !ok {
		return nil, nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if str, ok := item.(string); ok {
			out = append(out, str)
		}
	}
	return out, nil
}

// exec sends a Redis command array to the Upstash REST API:
// POST <rest_url>  Authorization: Bearer <token>  Body: ["CMD", "arg1", ...]
func (s *Store) exec(ctx context.Context, args ...string) (any, error) {
	payload, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var out struct {
		Result any    `json:"result"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("upstash decode (status %d): %w", resp.StatusCode, err)
	}
	if out.Error != "" {
		return nil, errors.New("upstash error: " + out.Error)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("upstash status %d: %s", resp.StatusCode, string(body))
	}
	return out.Result, nil
}
