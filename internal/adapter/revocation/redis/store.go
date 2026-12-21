package redisrevocation

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Config configures the Redis connection for JWT blacklisting and session revocation.
type Config struct {
	Addr      string `json:"addr"`                 // e.g. "127.0.0.1:6379"
	Password  string `json:"password,omitempty"`   // optional AUTH password
	DB        int    `json:"db,omitempty"`         // Redis logical DB index (0-15)
	KeyPrefix string `json:"key_prefix,omitempty"` // default "dex:"
	UseTLS    bool   `json:"use_tls,omitempty"`    // set true for managed TLS Redis (e.g., Upstash)
}

// Store implements domain.RevocationStore on top of a native Go stdlib Redis RESP2 TCP client.
type Store struct {
	cfg    Config
	prefix string

	mu     sync.Mutex
	conn   net.Conn
	reader *bufio.Reader
	writer *bufio.Writer
}

// New creates a Redis-backed RevocationStore and verifies connectivity with PING.
func New(ctx context.Context, cfg Config) (*Store, error) {
	if cfg.Addr == "" {
		cfg.Addr = "127.0.0.1:6379"
	}
	if cfg.KeyPrefix == "" {
		cfg.KeyPrefix = "dex:"
	}
	s := &Store{
		cfg:    cfg,
		prefix: cfg.KeyPrefix,
	}
	if err := s.Ping(ctx); err != nil {
		return nil, fmt.Errorf("redis connect %s: %w", cfg.Addr, err)
	}
	return s, nil
}

// Close closes the underlying TCP connection.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		err := s.conn.Close()
		s.conn = nil
		s.reader = nil
		s.writer = nil
		return err
	}
	return nil
}

func (s *Store) jwtKey(jti string) string          { return s.prefix + "jwt:bl:" + jti }
func (s *Store) userRevokedKey(uid string) string  { return s.prefix + "user:revoked_before:" + uid }
func (s *Store) userRTSetKey(uid string) string    { return s.prefix + "user:rt:" + uid }

func (s *Store) BlacklistJWT(ctx context.Context, jti string, ttl time.Duration) error {
	if jti == "" {
		return nil
	}
	secs := int64(ttl.Seconds())
	if secs < 1 {
		secs = 1
	}
	_, err := s.do(ctx, "SET", s.jwtKey(jti), "1", "EX", strconv.FormatInt(secs, 10))
	return err
}

func (s *Store) IsJWTBlacklisted(ctx context.Context, jti string) (bool, error) {
	if jti == "" {
		return false, nil
	}
	val, err := s.do(ctx, "EXISTS", s.jwtKey(jti))
	if err != nil {
		return false, err
	}
	n, _ := val.(int64)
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
	_, err := s.do(ctx, "SET", s.userRevokedKey(userID), strconv.FormatInt(before.Unix(), 10), "EX", strconv.FormatInt(secs, 10))
	return err
}

func (s *Store) GetUserRevokedBefore(ctx context.Context, userID string) (time.Time, error) {
	if userID == "" {
		return time.Time{}, nil
	}
	val, err := s.do(ctx, "GET", s.userRevokedKey(userID))
	if err != nil {
		return time.Time{}, err
	}
	if val == nil {
		return time.Time{}, nil
	}
	str, ok := val.(string)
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
	if _, err := s.do(ctx, "SADD", key, tokenID); err != nil {
		return err
	}
	if ttl > 0 {
		secs := int64(ttl.Seconds())
		if secs < 60 {
			secs = 60
		}
		_, _ = s.do(ctx, "EXPIRE", key, strconv.FormatInt(secs, 10))
	}
	return nil
}

func (s *Store) UntrackUserRefreshToken(ctx context.Context, userID, tokenID string) error {
	if userID == "" || tokenID == "" {
		return nil
	}
	_, err := s.do(ctx, "SREM", s.userRTSetKey(userID), tokenID)
	return err
}

func (s *Store) ListUserRefreshTokenIDs(ctx context.Context, userID string) ([]string, error) {
	if userID == "" {
		return nil, nil
	}
	val, err := s.do(ctx, "SMEMBERS", s.userRTSetKey(userID))
	if err != nil {
		return nil, err
	}
	arr, ok := val.([]any)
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
	_, err := s.do(ctx, "DEL", s.userRTSetKey(userID))
	return err
}

func (s *Store) Ping(ctx context.Context) error {
	_, err := s.do(ctx, "PING")
	return err
}

// --- Minimal RESP2 TCP protocol implementation ---

func (s *Store) do(ctx context.Context, args ...string) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	val, err := s.doLocked(ctx, args...)
	if err != nil && isRetryableNetErr(err) {
		s.resetLocked()
		return s.doLocked(ctx, args...)
	}
	return val, err
}

func (s *Store) doLocked(ctx context.Context, args ...string) (any, error) {
	if err := s.ensureConnLocked(ctx); err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = s.conn.SetDeadline(deadline)
	} else {
		_ = s.conn.SetDeadline(time.Now().Add(5 * time.Second))
	}
	if err := writeRESPArray(s.writer, args); err != nil {
		s.resetLocked()
		return nil, err
	}
	if err := s.writer.Flush(); err != nil {
		s.resetLocked()
		return nil, err
	}
	val, err := readRESP(s.reader)
	if err != nil {
		if isRetryableNetErr(err) {
			s.resetLocked()
		}
		return nil, err
	}
	return val, nil
}

func (s *Store) ensureConnLocked(ctx context.Context) error {
	if s.conn != nil {
		return nil
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	var (
		conn net.Conn
		err  error
	)
	if s.cfg.UseTLS {
		host, _, _ := net.SplitHostPort(s.cfg.Addr)
		tlsDialer := &tls.Dialer{
			NetDialer: &dialer,
			Config:    &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12},
		}
		conn, err = tlsDialer.DialContext(ctx, "tcp", s.cfg.Addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", s.cfg.Addr)
	}
	if err != nil {
		return err
	}
	s.conn = conn
	s.reader = bufio.NewReader(conn)
	s.writer = bufio.NewWriter(conn)

	if s.cfg.Password != "" {
		if _, err := s.doLocked(ctx, "AUTH", s.cfg.Password); err != nil {
			s.resetLocked()
			return fmt.Errorf("redis auth: %w", err)
		}
	}
	if s.cfg.DB > 0 {
		if _, err := s.doLocked(ctx, "SELECT", strconv.Itoa(s.cfg.DB)); err != nil {
			s.resetLocked()
			return fmt.Errorf("redis select db %d: %w", s.cfg.DB, err)
		}
	}
	return nil
}

func (s *Store) resetLocked() {
	if s.conn != nil {
		_ = s.conn.Close()
	}
	s.conn = nil
	s.reader = nil
	s.writer = nil
}

func writeRESPArray(w *bufio.Writer, args []string) error {
	if _, err := fmt.Fprintf(w, "*%d\r\n", len(args)); err != nil {
		return err
	}
	for _, arg := range args {
		if _, err := fmt.Fprintf(w, "$%d\r\n%s\r\n", len(arg), arg); err != nil {
			return err
		}
	}
	return nil
}

func readRESP(r *bufio.Reader) (any, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(line, "\r\n")
	if len(line) == 0 {
		return nil, errors.New("empty resp reply")
	}

	prefix := line[0]
	payload := line[1:]

	switch prefix {
	case '+': // Simple String
		return payload, nil
	case '-': // Error
		return nil, errors.New("redis error: " + payload)
	case ':': // Integer
		return strconv.ParseInt(payload, 10, 64)
	case '$': // Bulk String
		n, err := strconv.Atoi(payload)
		if err != nil {
			return nil, err
		}
		if n < 0 {
			return nil, nil // nil bulk string
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	case '*': // Array
		count, err := strconv.Atoi(payload)
		if err != nil {
			return nil, err
		}
		if count < 0 {
			return nil, nil
		}
		arr := make([]any, 0, count)
		for i := 0; i < count; i++ {
			elem, err := readRESP(r)
			if err != nil {
				return nil, err
			}
			arr = append(arr, elem)
		}
		return arr, nil
	default:
		return nil, fmt.Errorf("unexpected resp prefix: %q", prefix)
	}
}

func isRetryableNetErr(err error) bool {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr)
}
