package webhook_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"dex-auth/internal/adapter/webhook"
)

func TestOutboundWebhookHMACSignatureAndDelivery(t *testing.T) {
	const secret = "whsec_test_12345"
	var gotEvent, gotSig, gotTS string
	var gotBody []byte

	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotEvent = r.Header.Get("X-Auth-Event")
		gotSig = r.Header.Get("X-Auth-Signature")
		gotTS = r.Header.Get("X-Auth-Timestamp")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()

	d := webhook.NewDispatcher([]webhook.Target{
		{
			ID:     "orders-app",
			URL:    receiver.URL,
			Secret: secret,
			Events: []string{"session.global_logout", "token.revoked"},
		},
	}, receiver.Client(), nil)
	d.SetAllowPrivateURLs(true)

	if err := d.EmitSync(context.Background(), "session.global_logout", map[string]any{"user_id": "u-1"}); err != nil {
		t.Fatalf("EmitSync failed: %v", err)
	}
	if gotEvent != "session.global_logout" || gotSig == "" || gotTS == "" {
		t.Fatalf("missing webhook headers: event=%q sig=%q ts=%q", gotEvent, gotSig, gotTS)
	}
	if !webhook.VerifySignature(secret, gotTS, gotSig, gotBody) {
		t.Fatal("HMAC-SHA256 webhook signature verification failed")
	}
	if webhook.VerifySignature("wrong-secret", gotTS, gotSig, gotBody) {
		t.Fatal("expected verification to fail with wrong secret")
	}
}

func TestWebhookSSRFBlocking(t *testing.T) {
	d := webhook.NewDispatcher(nil, nil, nil)
	blocked := []string{
		"http://127.0.0.1:8080/hook",
		"http://localhost/hook",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.5/internal",
		"http://192.168.1.10/admin",
		"http://[::1]/hook",
		"ftp://example.com/hook",
	}
	for _, u := range blocked {
		if err := d.Register(webhook.Target{ID: "bad", URL: u}); err == nil {
			t.Fatalf("expected SSRF guard to block %q on Register", u)
		}
	}

	// Preloaded private target must still be blocked at delivery time unless AllowPrivateURLs is set
	d2 := webhook.NewDispatcher([]webhook.Target{
		{ID: "meta", URL: "http://169.254.169.254/latest/meta-data/"},
	}, nil, nil)
	if err := d2.EmitSync(context.Background(), "auth.login.success", map[string]any{"u": "1"}); err == nil {
		t.Fatal("expected SSRF guard to block metadata IP on delivery")
	}
}
