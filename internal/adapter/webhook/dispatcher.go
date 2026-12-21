package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

// Target configures an outbound webhook subscriber (another app/service listening for auth events).
type Target struct {
	ID     string   `json:"id"`
	URL    string   `json:"url"`
	Secret string   `json:"secret,omitempty"` // HMAC-SHA256 signing secret (X-Auth-Signature: sha256=...)
	Events []string `json:"events,omitempty"` // e.g. ["auth.login.success", "token.revoked", "session.global_logout"]; empty or "*" = all
}

// Event is the JSON payload delivered to outbound webhook subscribers.
type Event struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Timestamp int64          `json:"timestamp"`
	Data      map[string]any `json:"data"`
}

// Dispatcher asynchronously delivers signed HMAC-SHA256 webhook events with retries.
type Dispatcher struct {
	mu         sync.RWMutex
	targets    map[string]Target
	httpClient *http.Client
	logger     *slog.Logger
}

// NewDispatcher creates a webhook Dispatcher preloaded with initial targets.
func NewDispatcher(initial []Target, httpClient *http.Client, logger *slog.Logger) *Dispatcher {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 5 * time.Second}
	}
	if logger == nil {
		logger = slog.Default()
	}
	d := &Dispatcher{
		targets:    make(map[string]Target, len(initial)),
		httpClient: httpClient,
		logger:     logger,
	}
	for _, t := range initial {
		if t.ID != "" && t.URL != "" {
			d.targets[t.ID] = t
		}
	}
	return d
}

// Register adds or updates a webhook subscriber at runtime.
func (d *Dispatcher) Register(t Target) error {
	if t.URL == "" {
		return fmt.Errorf("webhook url is required")
	}
	if t.ID == "" {
		t.ID = randomHex(8)
	}
	d.mu.Lock()
	d.targets[t.ID] = t
	d.mu.Unlock()
	return nil
}

// Delete removes a webhook subscriber by ID.
func (d *Dispatcher) Delete(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.targets[id]; !ok {
		return false
	}
	delete(d.targets, id)
	return true
}

// List returns all registered webhook targets (with secrets masked).
func (d *Dispatcher) List() []Target {
	d.mu.RLock()
	defer d.mu.RUnlock()
	out := make([]Target, 0, len(d.targets))
	for _, t := range d.targets {
		if t.Secret != "" {
			t.Secret = "[REDACTED]"
		}
		out = append(out, t)
	}
	return out
}

// Emit dispatches an event asynchronously to all matching webhook targets.
func (d *Dispatcher) Emit(eventType string, data map[string]any) {
	if d == nil {
		return
	}
	d.mu.RLock()
	matched := make([]Target, 0, len(d.targets))
	for _, t := range d.targets {
		if matchesEvent(t.Events, eventType) {
			matched = append(matched, t)
		}
	}
	d.mu.RUnlock()

	if len(matched) == 0 {
		return
	}

	ev := Event{
		ID:        randomHex(12),
		Type:      eventType,
		Timestamp: time.Now().UTC().Unix(),
		Data:      data,
	}
	body, err := json.Marshal(ev)
	if err != nil {
		return
	}

	for _, target := range matched {
		go d.deliverWithRetry(target, ev, body)
	}
}

// EmitSync delivers an event synchronously (useful for deterministic unit tests).
func (d *Dispatcher) EmitSync(ctx context.Context, eventType string, data map[string]any) error {
	if d == nil {
		return nil
	}
	d.mu.RLock()
	matched := make([]Target, 0, len(d.targets))
	for _, t := range d.targets {
		if matchesEvent(t.Events, eventType) {
			matched = append(matched, t)
		}
	}
	d.mu.RUnlock()

	ev := Event{
		ID:        randomHex(12),
		Type:      eventType,
		Timestamp: time.Now().UTC().Unix(),
		Data:      data,
	}
	body, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	for _, target := range matched {
		if err := d.deliverOnce(ctx, target, ev, body); err != nil {
			return err
		}
	}
	return nil
}

func (d *Dispatcher) deliverWithRetry(target Target, ev Event, body []byte) {
	backoffs := []time.Duration{0, 500 * time.Millisecond, 2 * time.Second}
	var lastErr error
	for attempt, wait := range backoffs {
		if wait > 0 {
			time.Sleep(wait)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := d.deliverOnce(ctx, target, ev, body)
		cancel()
		if err == nil {
			return
		}
		lastErr = err
		d.logger.Warn("webhook delivery failed",
			slog.String("target_id", target.ID),
			slog.String("event", ev.Type),
			slog.Int("attempt", attempt+1),
			slog.Any("error", err),
		)
	}
	d.logger.Error("webhook delivery exhausted retries",
		slog.String("target_id", target.ID),
		slog.String("event", ev.Type),
		slog.Any("error", lastErr),
	)
}

func (d *Dispatcher) deliverOnce(ctx context.Context, target Target, ev Event, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	ts := strconv.FormatInt(ev.Timestamp, 10)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Auth-Event", ev.Type)
	req.Header.Set("X-Auth-Delivery", ev.ID)
	req.Header.Set("X-Auth-Timestamp", ts)
	if target.Secret != "" {
		req.Header.Set("X-Auth-Signature", SignPayload(target.Secret, ts, body))
	}

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook target %s returned HTTP %d", target.ID, resp.StatusCode)
	}
	return nil
}

// SignPayload computes the HMAC-SHA256 signature header ("sha256=<hex>") over "<timestamp>.<body>".
func SignPayload(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// VerifySignature validates an incoming X-Auth-Signature header in constant time.
func VerifySignature(secret, timestamp, signature string, body []byte) bool {
	expected := SignPayload(secret, timestamp, body)
	return hmac.Equal([]byte(expected), []byte(signature))
}

func matchesEvent(subscribed []string, eventType string) bool {
	if len(subscribed) == 0 || slices.Contains(subscribed, "*") {
		return true
	}
	return slices.Contains(subscribed, eventType)
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
