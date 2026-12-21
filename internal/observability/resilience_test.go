package observability_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"dex-auth/internal/observability"
)

func TestResilienceRateLimitAndPrometheusMetrics(t *testing.T) {
	metrics := observability.NewMetrics()
	handler := observability.ResilienceMiddleware(observability.ResilienceConfig{
		MaxInFlight:  10,
		MaxBodyBytes: 1024,
		RateLimitRPS: 2,
		RateWindow:   time.Minute,
		Metrics:      metrics,
	}, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// 1st and 2nd requests succeed with security & rate-limit headers.
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/auth", nil)
		req.Header.Set("X-Forwarded-For", "203.0.113.10")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("req %d expected 200, got %d", i+1, rec.Code)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal("missing security header")
		}
	}

	// 3rd request from same IP hits 429 Too Many Requests.
	req3 := httptest.NewRequest(http.MethodGet, "/auth", nil)
	req3.Header.Set("X-Forwarded-For", "203.0.113.10")
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 3rd request, got %d", rec3.Code)
	}

	// /healthz probe bypasses rate limiter.
	reqProbe := httptest.NewRequest(http.MethodGet, "/healthz/ready", nil)
	reqProbe.Header.Set("X-Forwarded-For", "203.0.113.10")
	recProbe := httptest.NewRecorder()
	handler.ServeHTTP(recProbe, reqProbe)
	if recProbe.Code != http.StatusOK {
		t.Fatalf("expected /healthz/ready to bypass rate limiter, got %d", recProbe.Code)
	}

	// Record gRPC RPC calls and verify Prometheus /metrics + Snapshot output.
	metrics.ObserveGRPC("/api.Aegis/VerifyToken", "0", 4*time.Millisecond)
	metrics.ObserveGRPC("/api.Aegis/IntrospectToken", "0", 6*time.Millisecond)

	mRec := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(mRec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := mRec.Body.String()
	for _, want := range []string{
		"aegis_http_requests_total",
		"aegis_http_request_duration_seconds_bucket",
		"aegis_rate_limited_total 1",
		"aegis_go_goroutines",
		`aegis_grpc_requests_total{method="/api.Aegis/VerifyToken",code="0"} 1`,
		`aegis_grpc_requests_total{method="/api.Aegis/IntrospectToken",code="0"} 1`,
		"aegis_grpc_request_duration_seconds_count 2",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected metric %q in /metrics output:\n%s", want, body)
		}
	}
	snap := metrics.Snapshot()
	if snap.GRPCTotal != 2 || len(snap.GRPCRPCs) != 2 {
		t.Fatalf("expected 2 gRPC calls in Snapshot, got %+v", snap)
	}
}
