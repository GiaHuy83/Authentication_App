package observability

import (
	"fmt"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Metrics collects Prometheus-compatible HTTP, Go runtime, and resilience metrics
// with zero external dependencies.
type Metrics struct {
	startTime time.Time

	inFlight    atomic.Int64
	rateLimited atomic.Int64
	shedLoaded  atomic.Int64

	mu        sync.RWMutex
	reqCounts map[string]int64 // key: method|path|status_class
	latSum    float64
	latCount  int64
	buckets   []float64
	bCounts   []int64
}

// NewMetrics initializes a Prometheus metrics collector.
func NewMetrics() *Metrics {
	buckets := []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0}
	return &Metrics{
		startTime: time.Now(),
		reqCounts: make(map[string]int64),
		buckets:   buckets,
		bCounts:   make([]int64, len(buckets)),
	}
}

func (m *Metrics) IncInFlight()    { m.inFlight.Add(1) }
func (m *Metrics) DecInFlight()    { m.inFlight.Add(-1) }
func (m *Metrics) IncRateLimited() { m.rateLimited.Add(1) }
func (m *Metrics) IncLoadShed()    { m.shedLoaded.Add(1) }

// ObserveRequest records a completed HTTP request status and duration.
func (m *Metrics) ObserveRequest(method, path string, status int, dur time.Duration) {
	secs := dur.Seconds()
	normPath := normalizeMetricPath(path)
	statusClass := fmt.Sprintf("%dxx", status/100)
	key := method + "|" + normPath + "|" + statusClass

	m.mu.Lock()
	m.reqCounts[key]++
	m.latSum += secs
	m.latCount++
	for i, bound := range m.buckets {
		if secs <= bound {
			m.bCounts[i]++
		}
	}
	m.mu.Unlock()
}

// Handler serves Prometheus text exposition format (version 0.0.4) at GET /metrics.
func (m *Metrics) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)

		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")

		var b strings.Builder
		b.WriteString("# HELP aegis_uptime_seconds Server uptime in seconds.\n")
		b.WriteString("# TYPE aegis_uptime_seconds gauge\n")
		fmt.Fprintf(&b, "aegis_uptime_seconds %.2f\n", time.Since(m.startTime).Seconds())

		b.WriteString("# HELP aegis_http_in_flight_requests Current in-flight HTTP requests.\n")
		b.WriteString("# TYPE aegis_http_in_flight_requests gauge\n")
		fmt.Fprintf(&b, "aegis_http_in_flight_requests %d\n", m.inFlight.Load())

		b.WriteString("# HELP aegis_rate_limited_total Total requests rejected by rate limiter (429).\n")
		b.WriteString("# TYPE aegis_rate_limited_total counter\n")
		fmt.Fprintf(&b, "aegis_rate_limited_total %d\n", m.rateLimited.Load())

		b.WriteString("# HELP aegis_load_shed_total Total requests rejected by concurrency limiter (503).\n")
		b.WriteString("# TYPE aegis_load_shed_total counter\n")
		fmt.Fprintf(&b, "aegis_load_shed_total %d\n", m.shedLoaded.Load())

		b.WriteString("# HELP aegis_go_goroutines Number of active goroutines.\n")
		b.WriteString("# TYPE aegis_go_goroutines gauge\n")
		fmt.Fprintf(&b, "aegis_go_goroutines %d\n", runtime.NumGoroutine())

		b.WriteString("# HELP aegis_go_mem_alloc_bytes Current allocated heap bytes.\n")
		b.WriteString("# TYPE aegis_go_mem_alloc_bytes gauge\n")
		fmt.Fprintf(&b, "aegis_go_mem_alloc_bytes %d\n", mem.Alloc)

		m.mu.RLock()
		keys := make([]string, 0, len(m.reqCounts))
		for k := range m.reqCounts {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		b.WriteString("# HELP aegis_http_requests_total Total HTTP requests by method, path, and status class.\n")
		b.WriteString("# TYPE aegis_http_requests_total counter\n")
		for _, k := range keys {
			parts := strings.Split(k, "|")
			fmt.Fprintf(&b, "aegis_http_requests_total{method=%q,path=%q,status=%q} %d\n", parts[0], parts[1], parts[2], m.reqCounts[k])
		}

		b.WriteString("# HELP aegis_http_request_duration_seconds HTTP request latency histogram.\n")
		b.WriteString("# TYPE aegis_http_request_duration_seconds histogram\n")
		for i, bound := range m.buckets {
			fmt.Fprintf(&b, "aegis_http_request_duration_seconds_bucket{le=\"%.3g\"} %d\n", bound, m.bCounts[i])
		}
		fmt.Fprintf(&b, "aegis_http_request_duration_seconds_bucket{le=\"+Inf\"} %d\n", m.latCount)
		fmt.Fprintf(&b, "aegis_http_request_duration_seconds_sum %.6f\n", m.latSum)
		fmt.Fprintf(&b, "aegis_http_request_duration_seconds_count %d\n", m.latCount)
		m.mu.RUnlock()

		_, _ = w.Write([]byte(b.String()))
	})
}

// normalizeMetricPath collapses dynamic path IDs to keep Prometheus label cardinality low.
func normalizeMetricPath(path string) string {
	switch {
	case strings.HasPrefix(path, "/auth/"):
		return "/auth/:connector"
	case strings.HasPrefix(path, "/console/api/"):
		return "/console/api/*"
	case strings.HasPrefix(path, "/api/v2/"):
		return "/api/v2/*"
	default:
		return path
	}
}
