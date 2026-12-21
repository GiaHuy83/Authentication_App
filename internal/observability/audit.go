package observability

import (
	"context"
	"log/slog"
)

// AuditLogger emits structured security & authentication audit events
// (tagged with event_type="audit") for SIEM / compliance pipelines.
type AuditLogger struct {
	base *slog.Logger
}

// NewAuditLogger wraps a slog.Logger for structured security audit logging.
func NewAuditLogger(base *slog.Logger) *AuditLogger {
	if base == nil {
		base = slog.Default()
	}
	return &AuditLogger{
		base: base.With(slog.String("event_type", "audit")),
	}
}

// Event logs an informational security audit event with request_id correlation.
func (a *AuditLogger) Event(ctx context.Context, action string, attrs ...any) {
	if a == nil {
		return
	}
	all := make([]any, 0, len(attrs)+4)
	all = append(all, slog.String("audit_action", action))
	if reqID := RequestIDFrom(ctx); reqID != "" {
		all = append(all, slog.String("request_id", reqID))
	}
	all = append(all, attrs...)
	a.base.InfoContext(ctx, "audit_event", all...)
}

// Warn logs a security warning event (e.g., failed login, suspicious refresh token reuse).
func (a *AuditLogger) Warn(ctx context.Context, action string, attrs ...any) {
	if a == nil {
		return
	}
	all := make([]any, 0, len(attrs)+4)
	all = append(all, slog.String("audit_action", action))
	if reqID := RequestIDFrom(ctx); reqID != "" {
		all = append(all, slog.String("request_id", reqID))
	}
	all = append(all, attrs...)
	a.base.WarnContext(ctx, "audit_warning", all...)
}
