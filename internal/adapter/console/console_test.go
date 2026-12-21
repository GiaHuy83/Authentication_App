package console_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dex-auth/internal/adapter/connector"
	"dex-auth/internal/adapter/connector/mock"
	"dex-auth/internal/adapter/console"
	"dex-auth/internal/adapter/storage/memory"
	"dex-auth/internal/domain"
	"dex-auth/internal/observability"
	"dex-auth/internal/service"
)

func TestConsoleUIProtectedAPIAndOIDCOrgAuth(t *testing.T) {
	ctx := context.Background()
	store := memory.New()
	_ = store.CreateClient(ctx, domain.Client{
		ID:           "aegis-playground",
		Name:         "Aegis Playground",
		Public:       true,
		RedirectURIs: []string{"http://127.0.0.1:5556/console/callback"},
	})

	reg := connector.NewRegistry()
	_ = reg.Register(mock.New("github", "GitHub"))

	authSvc, err := service.NewAuthService(ctx, service.Options{Issuer: "http://127.0.0.1:5556"}, store, reg)
	if err != nil {
		t.Fatalf("NewAuthService: %v", err)
	}
	adminSvc := service.NewAdminService(store, authSvc, "1.0.0-test")
	orgSvc := service.NewOrgService(store)

	h := console.NewHandler(authSvc, adminSvc, orgSvc, "Aegis Auth", "http://127.0.0.1:5556", "top-secret-admin")
	m := observability.NewMetrics()
	m.ObserveRequest("GET", "/auth", 200, 15_000_000)
	h.ConfigureMonitoring(m, []string{"owner@company.com"}, "postgres", "upstash")

	// 1. GET /console serves HTML page & /console/providers lists GitHub.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/console", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Identity Console") {
		t.Fatalf("expected Identity Console HTML, got code=%d", rec.Code)
	}
	recP := httptest.NewRecorder()
	h.ServeHTTP(recP, httptest.NewRequest(http.MethodGet, "/console/providers", nil))
	if recP.Code != http.StatusOK || !strings.Contains(recP.Body.String(), "GitHub") {
		t.Fatalf("expected providers list with GitHub, got code=%d body=%s", recP.Code, recP.Body.String())
	}

	// 2. /console/api/me rejects missing token with 401.
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/console/api/me", nil))
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec2.Code)
	}

	// 3. Issue a real RS256 OIDC JWT via mock GitHub login and authenticate to /console/api/me!
	authReq, err := authSvc.StartAuth(ctx, service.StartAuthInput{
		ClientID:     "aegis-playground",
		RedirectURI:  "http://127.0.0.1:5556/console/callback",
		ResponseType: "code",
		Scope:        "openid email profile federated:id",
		ConnectorID:  "github",
	})
	if err != nil {
		t.Fatalf("StartAuth: %v", err)
	}
	cbReq := httptest.NewRequest(http.MethodGet, "/callback?code=mock-code&state="+authReq.ID, nil)
	if _, err := authSvc.HandleCallback(ctx, authReq.ID, cbReq); err != nil {
		t.Fatalf("HandleCallback: %v", err)
	}
	appRes, err := authSvc.ApproveAuth(ctx, authReq.ID, true)
	if err != nil {
		t.Fatalf("ApproveAuth: %v", err)
	}
	tok, err := authSvc.ExchangeAuthCode(ctx, service.ExchangeCodeInput{
		ClientID:    "aegis-playground",
		Code:        appRes.AuthCode,
		RedirectURI: "http://127.0.0.1:5556/console/callback",
	})
	if err != nil {
		t.Fatalf("ExchangeAuthCode: %v", err)
	}

	// Call /console/api/me with the OIDC Access JWT (NOT admin token!) -> auto-provisions developer + personal org.
	reqMe := httptest.NewRequest(http.MethodGet, "/console/api/me", nil)
	reqMe.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	recMe := httptest.NewRecorder()
	h.ServeHTTP(recMe, reqMe)
	if recMe.Code != http.StatusOK {
		t.Fatalf("expected 200 with OIDC JWT, got %d body=%s", recMe.Code, recMe.Body.String())
	}
	var meResp struct {
		Developer     domain.Developer      `json:"developer"`
		Organizations []domain.Organization `json:"organizations"`
	}
	if err := json.Unmarshal(recMe.Body.Bytes(), &meResp); err != nil {
		t.Fatalf("unmarshal /me: %v", err)
	}
	if meResp.Developer.Email != "jane.doe@example.com" || len(meResp.Organizations) != 1 {
		t.Fatalf("expected auto-provisioned developer & personal org, got %+v", meResp)
	}

	// 4. Invite a teammate to the organization using the OIDC JWT.
	orgID := meResp.Organizations[0].ID
	invReq := httptest.NewRequest(http.MethodPost, "/console/api/orgs/"+orgID+"/members", strings.NewReader(`{"email":"teammate@example.com","role":"admin"}`))
	invReq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	invRec := httptest.NewRecorder()
	h.ServeHTTP(invRec, invReq)
	if invRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 inviting member, got %d body=%s", invRec.Code, invRec.Body.String())
	}

	// 5. Dynamic Connector creation & deletion via /console/api/connectors with OIDC JWT.
	createBody := `{"type":"github","id":"gh-dyn","name":"GitHub Dynamic","config":{"client_id":"cid","client_secret":"csec","redirect_uri":"http://127.0.0.1:5556/callback"}}`
	req5 := httptest.NewRequest(http.MethodPost, "/console/api/connectors", strings.NewReader(createBody))
	req5.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	rec5 := httptest.NewRecorder()
	h.ServeHTTP(rec5, req5)
	if rec5.Code != http.StatusCreated || !strings.Contains(rec5.Body.String(), `"persistent":true`) {
		t.Fatalf("expected 201 created connector, got code=%d body=%s", rec5.Code, rec5.Body.String())
	}

	req6 := httptest.NewRequest(http.MethodDelete, "/console/api/connectors/gh-dyn", nil)
	req6.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	rec6 := httptest.NewRecorder()
	h.ServeHTTP(rec6, req6)
	if rec6.Code != http.StatusNoContent {
		t.Fatalf("expected 204 deleting connector, got %d", rec6.Code)
	}

	// 6. Monitoring dashboard MUST return 403 for non-super-admin developer (jane.doe@example.com),
	// and 200 OK once jane.doe@example.com is granted Super Admin.
	monReq := httptest.NewRequest(http.MethodGet, "/console/api/monitoring", nil)
	monReq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	monRec := httptest.NewRecorder()
	h.ServeHTTP(monRec, monReq)
	if monRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-super-admin on /console/api/monitoring, got %d", monRec.Code)
	}

	h.ConfigureMonitoring(m, []string{"jane.doe@example.com"}, "postgres", "upstash")
	monRec2 := httptest.NewRecorder()
	h.ServeHTTP(monRec2, monReq)
	if monRec2.Code != http.StatusOK || !strings.Contains(monRec2.Body.String(), `"storage_type":"postgres"`) {
		t.Fatalf("expected 200 for super-admin on /console/api/monitoring, got %d body=%s", monRec2.Code, monRec2.Body.String())
	}
}
