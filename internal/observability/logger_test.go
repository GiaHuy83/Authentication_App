package observability_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dex-auth/internal/observability"
)

func TestLoggerSecretRedactionAndAudit(t *testing.T) {
	var buf bytes.Buffer
	logger := observability.NewLogger(observability.LogConfig{
		Level:  "debug",
		Format: "json",
	}, &buf)

	ctx := observability.WithRequestID(context.Background(), "req-abc-123")
	audit := observability.NewAuditLogger(logger)

	audit.Event(ctx, "auth.login.success",
		slog.String("user_id", "u-42"),
		slog.String("password", "super-secret-pw"),
		slog.String("client_secret", "top-secret-client"),
	)

	line := buf.String()
	if strings.Contains(line, "super-secret-pw") || strings.Contains(line, "top-secret-client") {
		t.Fatalf("sensitive values leaked into logs: %s", line)
	}

	var parsed map[string]any
	if err := json.Unmarshal([]byte(line), &parsed); err != nil {
		t.Fatalf("expected valid JSON log line, got %q: %v", line, err)
	}
	if parsed["event_type"] != "audit" || parsed["audit_action"] != "auth.login.success" {
		t.Fatalf("unexpected audit fields: %+v", parsed)
	}
	if parsed["request_id"] != "req-abc-123" {
		t.Fatalf("expected request_id propagation, got %+v", parsed)
	}
	if parsed["password"] != "[REDACTED]" || parsed["client_secret"] != "[REDACTED]" {
		t.Fatalf("expected [REDACTED] for sensitive fields, got %+v", parsed)
	}
}

func TestHTTPMiddlewareRequestIDAndPanicRecovery(t *testing.T) {
	var buf bytes.Buffer
	logger := observability.NewLogger(observability.LogConfig{
		Level:  "info",
		Format: "json",
	}, &buf)

	handler := observability.HTTPMiddleware(logger, "test-http", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/boom" {
			panic("unexpected crash")
		}
		if observability.RequestIDFrom(r.Context()) == "" {
			t.Error("expected request_id in context")
		}
		w.WriteHeader(http.StatusOK)
	}))

	// 1. Normal request with query string (query must NOT appear in logs).
	req := httptest.NewRequest(http.MethodGet, "/callback?code=secret-auth-code", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Request-ID") == "" {
		t.Fatalf("unexpected response: code=%d reqID=%q", rec.Code, rec.Header().Get("X-Request-ID"))
	}
	if strings.Contains(buf.String(), "secret-auth-code") {
		t.Fatalf("query string secret leaked into access log: %s", buf.String())
	}

	// 2. Panic recovery returns 500 without crashing process.
	req2 := httptest.NewRequest(http.MethodGet, "/boom", nil)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 after panic recovery, got %d", rec2.Code)
	}
	if !strings.Contains(buf.String(), "http_panic_recovered") {
		t.Fatalf("expected panic recovery log entry, got: %s", buf.String())
	}
}
