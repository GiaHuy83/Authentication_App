package redisrevocation_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	redisrevocation "dex-auth/internal/adapter/revocation/redis"
)

// startFakeRedis launches a minimal in-process RESP2 TCP server for unit testing.
func startFakeRedis(t *testing.T) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	var mu sync.Mutex
	kv := make(map[string]string)
	sets := make(map[string]map[string]struct{})

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				w := bufio.NewWriter(c)
				for {
					args, err := readTestRESPCommand(r)
					if err != nil {
						return
					}
					if len(args) == 0 {
						continue
					}
					cmd := strings.ToUpper(args[0])
					mu.Lock()
					switch cmd {
					case "PING":
						_, _ = w.WriteString("+PONG\r\n")
					case "SET":
						kv[args[1]] = args[2]
						_, _ = w.WriteString("+OK\r\n")
					case "GET":
						if v, ok := kv[args[1]]; ok {
							_, _ = fmt.Fprintf(w, "$%d\r\n%s\r\n", len(v), v)
						} else {
							_, _ = w.WriteString("$-1\r\n")
						}
					case "EXISTS":
						if _, ok := kv[args[1]]; ok {
							_, _ = w.WriteString(":1\r\n")
						} else {
							_, _ = w.WriteString(":0\r\n")
						}
					case "DEL":
						delete(kv, args[1])
						delete(sets, args[1])
						_, _ = w.WriteString(":1\r\n")
					case "SADD":
						if sets[args[1]] == nil {
							sets[args[1]] = make(map[string]struct{})
						}
						sets[args[1]][args[2]] = struct{}{}
						_, _ = w.WriteString(":1\r\n")
					case "SREM":
						delete(sets[args[1]], args[2])
						_, _ = w.WriteString(":1\r\n")
					case "SMEMBERS":
						s := sets[args[1]]
						_, _ = fmt.Fprintf(w, "*%d\r\n", len(s))
						for m := range s {
							_, _ = fmt.Fprintf(w, "$%d\r\n%s\r\n", len(m), m)
						}
					case "EXPIRE":
						_, _ = w.WriteString(":1\r\n")
					default:
						_, _ = w.WriteString("-ERR unknown command\r\n")
					}
					mu.Unlock()
					_ = w.Flush()
				}
			}(conn)
		}
	}()

	return ln.Addr().String(), func() { _ = ln.Close() }
}

func readTestRESPCommand(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(line, "\r\n")
	if !strings.HasPrefix(line, "*") {
		return nil, fmt.Errorf("expected array, got %q", line)
	}
	n, err := strconv.Atoi(line[1:])
	if err != nil {
		return nil, err
	}
	args := make([]string, 0, n)
	for i := 0; i < n; i++ {
		lenLine, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		lenLine = strings.TrimSuffix(lenLine, "\r\n")
		sz, err := strconv.Atoi(lenLine[1:])
		if err != nil {
			return nil, err
		}
		buf := make([]byte, sz+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:sz]))
	}
	return args, nil
}

func TestRedisRevocationStoreOverTCP(t *testing.T) {
	addr, stop := startFakeRedis(t)
	defer stop()

	ctx := context.Background()
	store, err := redisrevocation.New(ctx, redisrevocation.Config{
		Addr:      addr,
		KeyPrefix: "test:",
	})
	if err != nil {
		t.Fatalf("redis.New failed: %v", err)
	}
	defer store.Close()

	// 1. JWT Blacklist
	if err := store.BlacklistJWT(ctx, "jti-123", 10*time.Minute); err != nil {
		t.Fatalf("BlacklistJWT: %v", err)
	}
	ok, err := store.IsJWTBlacklisted(ctx, "jti-123")
	if err != nil || !ok {
		t.Fatalf("expected jti-123 blacklisted, ok=%v err=%v", ok, err)
	}
	ok, _ = store.IsJWTBlacklisted(ctx, "jti-other")
	if ok {
		t.Fatal("expected jti-other not blacklisted")
	}

	// 2. Global user revoked_before
	cutoff := time.Unix(1790000000, 0).UTC()
	if err := store.RevokeUserTokensBefore(ctx, "u-1", cutoff, time.Hour); err != nil {
		t.Fatalf("RevokeUserTokensBefore: %v", err)
	}
	got, err := store.GetUserRevokedBefore(ctx, "u-1")
	if err != nil || !got.Equal(cutoff) {
		t.Fatalf("expected cutoff %v, got %v (err=%v)", cutoff, got, err)
	}

	// 3. User refresh token set tracking
	if err := store.TrackUserRefreshToken(ctx, "u-1", "rt-a", time.Hour); err != nil {
		t.Fatalf("TrackUserRefreshToken: %v", err)
	}
	if err := store.TrackUserRefreshToken(ctx, "u-1", "rt-b", time.Hour); err != nil {
		t.Fatalf("TrackUserRefreshToken: %v", err)
	}
	ids, err := store.ListUserRefreshTokenIDs(ctx, "u-1")
	if err != nil || len(ids) != 2 {
		t.Fatalf("expected 2 tracked refresh tokens, got %v (err=%v)", ids, err)
	}
	_ = store.UntrackUserRefreshToken(ctx, "u-1", "rt-a")
	ids, _ = store.ListUserRefreshTokenIDs(ctx, "u-1")
	if len(ids) != 1 || ids[0] != "rt-b" {
		t.Fatalf("expected only rt-b left, got %v", ids)
	}
	_ = store.ClearUserRefreshTokens(ctx, "u-1")
	ids, _ = store.ListUserRefreshTokenIDs(ctx, "u-1")
	if len(ids) != 0 {
		t.Fatalf("expected empty set after clear, got %v", ids)
	}
}
