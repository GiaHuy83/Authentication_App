package console_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dex-auth/internal/adapter/connector"
	"dex-auth/internal/adapter/console"
	"dex-auth/internal/adapter/storage/memory"
	"dex-auth/internal/service"
)

func TestConsoleUIAndProtectedAPI(t *testing.T) {
	ctx := context.Background()
	store := memory.New()
	reg := connector.NewRegistry()
	authSvc, err := service.NewAuthService(ctx, service.Options{Issuer: "http://127.0.0.1:5556"}, store, reg)
	if err != nil {
		t.Fatalf("NewAuthService: %v", err)
	}
	adminSvc := service.NewAdminService(store, authSvc, "1.0.0-test")

	h := console.NewHandler(adminSvc, "Aegis Auth", "http://127.0.0.1:5556", "top-secret-admin")

	// 1. GET /console serves HTML page.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/console", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Identity Console") {
		t.Fatalf("expected Identity Console HTML, got code=%d", rec.Code)
	}

	// 2. /console/api/version rejects missing token with 401.
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/console/api/version", nil))
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without admin token, got %d", rec2.Code)
	}

	// 3. /console/api/version succeeds with valid Bearer token.
	req3 := httptest.NewRequest(http.MethodGet, "/console/api/version", nil)
	req3.Header.Set("Authorization", "Bearer top-secret-admin")
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK || !strings.Contains(rec3.Body.String(), "1.0.0-test") {
		t.Fatalf("expected 200 with version info, got code=%d body=%s", rec3.Code, rec3.Body.String())
	}

	// 4. GET /console/callback renders JS relay.
	rec4 := httptest.NewRecorder()
	h.ServeHTTP(rec4, httptest.NewRequest(http.MethodGet, "/console/callback?code=abc&state=xyz", nil))
	if rec4.Code != http.StatusOK || !strings.Contains(rec4.Body.String(), "aegis_pg_callback") {
		t.Fatalf("expected callback relay HTML, got code=%d", rec4.Code)
	}

	// 5. Dynamic Connector creation & deletion via /console/api/connectors.
	createBody := `{"type":"github","id":"gh-dyn","name":"GitHub Dynamic","config":{"client_id":"cid","client_secret":"csec","redirect_uri":"http://127.0.0.1:5556/callback"}}`
	req5 := httptest.NewRequest(http.MethodPost, "/console/api/connectors", strings.NewReader(createBody))
	req5.Header.Set("Authorization", "Bearer top-secret-admin")
	rec5 := httptest.NewRecorder()
	h.ServeHTTP(rec5, req5)
	if rec5.Code != http.StatusCreated || !strings.Contains(rec5.Body.String(), `"persistent":true`) {
		t.Fatalf("expected 201 created connector, got code=%d body=%s", rec5.Code, rec5.Body.String())
	}

	req6 := httptest.NewRequest(http.MethodDelete, "/console/api/connectors/gh-dyn", nil)
	req6.Header.Set("Authorization", "Bearer top-secret-admin")
	rec6 := httptest.NewRecorder()
	h.ServeHTTP(rec6, req6)
	if rec6.Code != http.StatusNoContent {
		t.Fatalf("expected 204 deleting connector, got %d", rec6.Code)
	}
}
