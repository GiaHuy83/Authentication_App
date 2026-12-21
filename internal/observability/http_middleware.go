package observability

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"time"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

// HTTPMiddleware wraps an http.Handler with:
// 1. X-Request-ID correlation (reusing incoming header or generating a new 16-byte hex ID)
// 2. Panic recovery with structured stack-trace logging
// 3. Structured access logging (path only, never logging raw query strings that may contain OAuth codes/tokens)
func HTTPMiddleware(logger *slog.Logger, component string, next http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	base := logger.With(slog.String("component", component))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		reqID := r.Header.Get("X-Request-ID")
		if reqID == "" {
			reqID = newRequestID()
		}
		w.Header().Set("X-Request-ID", reqID)

		reqLogger := base.With(slog.String("request_id", reqID))
		ctx := WithRequestID(r.Context(), reqID)
		ctx = WithLogger(ctx, reqLogger)
		r = r.WithContext(ctx)

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		defer func() {
			if recPanic := recover(); recPanic != nil {
				reqLogger.ErrorContext(ctx, "http_panic_recovered",
					slog.Any("panic", recPanic),
					slog.String("method", r.Method),
					slog.String("path", r.URL.Path),
					slog.String("stack", string(debug.Stack())),
				)
				http.Error(rec, "internal server error", http.StatusInternalServerError)
			}

			// Skip noisy healthz/metrics logs at INFO level (log them at DEBUG).
			lvl := slog.LevelInfo
			if r.URL.Path == "/healthz" || r.URL.Path == "/healthz/live" || r.URL.Path == "/healthz/ready" || r.URL.Path == "/metrics" {
				lvl = slog.LevelDebug
			} else if rec.status >= 500 {
				lvl = slog.LevelError
			} else if rec.status >= 400 {
				lvl = slog.LevelWarn
			}

			reqLogger.Log(ctx, lvl, "http_request",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", rec.status),
				slog.Int("bytes", rec.bytes),
				slog.Float64("latency_ms", float64(time.Since(start).Microseconds())/1000.0),
				slog.String("remote_ip", clientIP(r)),
				slog.String("user_agent", r.UserAgent()),
			)
		}()

		next.ServeHTTP(rec, r)
	})
}

func newRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return xff
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
