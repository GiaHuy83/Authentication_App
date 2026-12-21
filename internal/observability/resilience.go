package observability

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ResilienceConfig tunes per-instance concurrency shedding, rate limiting, and body limits.
type ResilienceConfig struct {
	MaxInFlight    int           // max concurrent requests per replica (default 200)
	MaxBodyBytes   int64         // max HTTP body size in bytes (default 1 MiB)
	RateLimitRPS   int           // requests allowed per IP per window (default 120)
	RateWindow     time.Duration // rate-limit window (default 1 minute)
	Metrics        *Metrics
}

type ipBucket struct {
	count   int
	resetAt time.Time
}

// ResilienceMiddleware protects the auth server under load balancing with:
// 1. Strict security headers (X-Content-Type-Options, X-Frame-Options, Referrer-Policy)
// 2. Max request body cap (prevents memory exhaustion)
// 3. Per-IP fixed-window rate limiter (429 Too Many Requests + X-RateLimit-* headers)
// 4. In-flight concurrency cap / load shedding (503 Service Unavailable + Retry-After)
// 5. Prometheus latency & status recording
func ResilienceMiddleware(cfg ResilienceConfig, next http.Handler) http.Handler {
	if cfg.MaxInFlight <= 0 {
		cfg.MaxInFlight = 200
	}
	if cfg.MaxBodyBytes <= 0 {
		cfg.MaxBodyBytes = 1 << 20 // 1 MiB
	}
	if cfg.RateLimitRPS <= 0 {
		cfg.RateLimitRPS = 120
	}
	if cfg.RateWindow <= 0 {
		cfg.RateWindow = time.Minute
	}

	sem := make(chan struct{}, cfg.MaxInFlight)

	var rlMu sync.Mutex
	buckets := make(map[string]*ipBucket)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// 1. Security headers (compatible with Load Balancers / Reverse Proxies).
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")

		// Bypass rate-limiting & load-shedding for health checks and Prometheus scraping.
		isProbe := r.URL.Path == "/healthz" || r.URL.Path == "/healthz/live" || r.URL.Path == "/healthz/ready" || r.URL.Path == "/metrics"

		// 2. Per-IP Rate Limiting (respects X-Forwarded-For from Render/Nginx/Cloudflare LB).
		if !isProbe {
			ip := realClientIP(r)
			now := time.Now()
			rlMu.Lock()
			b, ok := buckets[ip]
			if !ok || now.After(b.resetAt) {
				b = &ipBucket{count: 0, resetAt: now.Add(cfg.RateWindow)}
				buckets[ip] = b
			}
			b.count++
			remaining := cfg.RateLimitRPS - b.count
			resetSec := int(time.Until(b.resetAt).Seconds())
			if resetSec < 1 {
				resetSec = 1
			}
			exceeded := b.count > cfg.RateLimitRPS
			if len(buckets) > 10000 {
				for k, v := range buckets {
					if now.After(v.resetAt) {
						delete(buckets, k)
					}
				}
			}
			rlMu.Unlock()

			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(cfg.RateLimitRPS))
			if remaining < 0 {
				remaining = 0
			}
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))

			if exceeded {
				if cfg.Metrics != nil {
					cfg.Metrics.IncRateLimited()
					cfg.Metrics.ObserveRequest(r.Method, r.URL.Path, http.StatusTooManyRequests, time.Since(start))
				}
				w.Header().Set("Retry-After", strconv.Itoa(resetSec))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = fmt.Fprintf(w, `{"error":"rate_limit_exceeded","retry_after":%d}`, resetSec)
				return
			}
		}

		// 3. In-flight concurrency cap (load shedding instead of OOM under spikes).
		if !isProbe {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			default:
				if cfg.Metrics != nil {
					cfg.Metrics.IncLoadShed()
					cfg.Metrics.ObserveRequest(r.Method, r.URL.Path, http.StatusServiceUnavailable, time.Since(start))
				}
				w.Header().Set("Retry-After", "2")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":"server_overloaded","error_description":"please retry shortly"}`))
				return
			}
		}

		// 4. Cap request body size to prevent memory abuse.
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, cfg.MaxBodyBytes)
		}

		if cfg.Metrics != nil {
			cfg.Metrics.IncInFlight()
			defer cfg.Metrics.DecInFlight()
		}

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		if cfg.Metrics != nil {
			cfg.Metrics.ObserveRequest(r.Method, r.URL.Path, rec.status, time.Since(start))
		}
	})
}

// realClientIP extracts the originating client IP behind Render / Cloudflare / Nginx load balancers.
func realClientIP(r *http.Request) string {
	if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
		return cf
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if first != "" {
			return first
		}
	}
	return clientIP(r)
}
