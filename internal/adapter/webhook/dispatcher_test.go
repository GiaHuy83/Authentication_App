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
