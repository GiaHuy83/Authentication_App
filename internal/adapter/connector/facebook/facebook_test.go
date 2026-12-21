package facebook_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"dex-auth/internal/adapter/connector/facebook"
)

func TestFacebookConnectorGraphCallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "fb_token_123"})
		case "/me":
			if r.Header.Get("Authorization") != "Bearer fb_token_123" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{
				"id":    "fb-user-777",
				"name":  "Minh Nguyen",
				"email": "minh@example.com",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	conn, err := facebook.New("facebook", "Facebook", facebook.Config{
		ClientID:     "fb-app-id",
		ClientSecret: "fb-app-secret",
		RedirectURI:  "http://127.0.0.1:5556/callback",
		AuthURL:      srv.URL + "/dialog/oauth",
		TokenURL:     srv.URL + "/oauth/access_token",
		UserInfoURL:  srv.URL + "/me?fields=id,name,email",
	}, srv.Client())
	if err != nil {
		t.Fatalf("facebook.New failed: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/callback?code=fb-code-1&state=st-1", nil)
	id, err := conn.HandleCallback([]string{"openid", "email"}, req)
	if err != nil {
		t.Fatalf("HandleCallback failed: %v", err)
	}
	if id.UserID != "fb-user-777" || id.Email != "minh@example.com" || id.Username != "Minh Nguyen" {
		t.Fatalf("unexpected identity: %+v", id)
	}
}
