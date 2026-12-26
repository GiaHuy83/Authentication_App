package upstash_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"dex-auth/internal/adapter/revocation/upstash"
)

func TestUpstashRESTRevocationStore(t *testing.T) {
	var mu sync.Mutex
	kv := make(map[string]string)
	sets := make(map[string]map[string]struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-upstash-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
			return
		}
		var args []string
		if err := json.NewDecoder(r.Body).Decode(&args); err != nil || len(args) == 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch strings.ToUpper(args[0]) {
		case "PING":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": "PONG"})
		case "SET":
			kv[args[1]] = args[2]
			_ = json.NewEncoder(w).Encode(map[string]any{"result": "OK"})
		case "GET":
			if v, ok := kv[args[1]]; ok {
				_ = json.NewEncoder(w).Encode(map[string]any{"result": v})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"result": nil})
			}
		case "MGET":
			res := make([]any, len(args)-1)
			for i, k := range args[1:] {
				if v, ok := kv[k]; ok {
					res[i] = v
				} else {
					res[i] = nil
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"result": res})
		case "EXISTS":
			if _, ok := kv[args[1]]; ok {
				_ = json.NewEncoder(w).Encode(map[string]any{"result": 1})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"result": 0})
			}
		case "SADD":
			if sets[args[1]] == nil {
				sets[args[1]] = make(map[string]struct{})
			}
			sets[args[1]][args[2]] = struct{}{}
			_ = json.NewEncoder(w).Encode(map[string]any{"result": 1})
		case "SMEMBERS":
			var list []string
			for m := range sets[args[1]] {
				list = append(list, m)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"result": list})
		case "SREM":
			delete(sets[args[1]], args[2])
			_ = json.NewEncoder(w).Encode(map[string]any{"result": 1})
		case "DEL":
			delete(kv, args[1])
			delete(sets, args[1])
			_ = json.NewEncoder(w).Encode(map[string]any{"result": 1})
		case "EXPIRE":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": 1})
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	st, err := upstash.New(ctx, upstash.Config{
		RestURL:   srv.URL,
		RestToken: "test-upstash-token",
		KeyPrefix: "aegis:",
	}, srv.Client())
	if err != nil {
		t.Fatalf("upstash.New: %v", err)
	}

	if err := st.BlacklistJWT(ctx, "jti-99", 5*time.Minute); err != nil {
		t.Fatalf("BlacklistJWT: %v", err)
	}
	ok, err := st.IsJWTBlacklisted(ctx, "jti-99")
	if err != nil || !ok {
		t.Fatalf("expected jti-99 blacklisted, ok=%v err=%v", ok, err)
	}

	cutoff := time.Unix(1790000100, 0).UTC()
	if err := st.RevokeUserTokensBefore(ctx, "dev-1", cutoff, time.Hour); err != nil {
		t.Fatalf("RevokeUserTokensBefore: %v", err)
	}
	got, _ := st.GetUserRevokedBefore(ctx, "dev-1")
	if !got.Equal(cutoff) {
		t.Fatalf("expected cutoff %v, got %v", cutoff, got)
	}

	_ = st.TrackUserRefreshToken(ctx, "dev-1", "rt-1", time.Hour)
	ids, _ := st.ListUserRefreshTokenIDs(ctx, "dev-1")
	if len(ids) != 1 || ids[0] != "rt-1" {
		t.Fatalf("expected [rt-1], got %v", ids)
	}

	_ = st.SetKV(ctx, "rt:a", `{"id":"a"}`, time.Minute)
	_ = st.SetKV(ctx, "rt:b", `{"id":"b"}`, time.Minute)
	vals, err := st.MGetKV(ctx, []string{"rt:a", "rt:missing", "rt:b"})
	if err != nil {
		t.Fatalf("MGetKV: %v", err)
	}
	if len(vals) != 3 || vals[0] != `{"id":"a"}` || vals[1] != "" || vals[2] != `{"id":"b"}` {
		t.Fatalf("unexpected MGetKV values: %#v", vals)
	}
}
