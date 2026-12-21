package github_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"dex-auth/internal/adapter/connector/github"
)

func TestGitHubConnectorPrivateEmailAndOrgs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "gho_test_token"})
		case "/user":
			// Simulate private email (email is empty on /user).
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":    98765,
				"login": "octocat",
				"name":  "The Octocat",
				"email": "",
			})
		case "/user/emails":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"email": "secondary@example.com", "primary": false, "verified": true},
				{"email": "octocat@github.com", "primary": true, "verified": true},
			})
		case "/user/orgs":
			_ = json.NewEncoder(w).Encode([]map[string]string{
				{"login": "acme-corp"},
				{"login": "platform-team"},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	conn, err := github.New("github", "GitHub", github.Config{
		ClientID:     "gh-client",
		ClientSecret: "gh-secret",
		RedirectURI:  "http://127.0.0.1:5556/callback",
		LoadOrgs:     true,
		AuthURL:      srv.URL + "/login/oauth/authorize",
		TokenURL:     srv.URL + "/login/oauth/access_token",
		APIBaseURL:   srv.URL,
	}, srv.Client())
	if err != nil {
		t.Fatalf("github.New failed: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/callback?code=gh-code-1&state=st-1", nil)
	id, err := conn.HandleCallback([]string{"openid", "email", "groups"}, req)
	if err != nil {
		t.Fatalf("HandleCallback failed: %v", err)
	}
	if id.UserID != "98765" || id.Email != "octocat@github.com" || !id.EmailVerified {
		t.Fatalf("unexpected identity: %+v", id)
	}
	if len(id.Groups) != 2 || id.Groups[0] != "acme-corp" {
		t.Fatalf("expected orgs mapped to groups, got %v", id.Groups)
	}
}
