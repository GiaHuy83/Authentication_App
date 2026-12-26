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

	mu         sync.RWMutex
	reqCounts  map[string]int64 // key: method|path|status_class
	grpcCounts map[string]int64 // key: rpc_method|grpc_code
	latSum     float64
	latCount   int64
	grpcLatSum float64
	grpcTotal  int64
	buckets    []float64
	bCounts    []int64
}

// NewMetrics initializes a Prometheus metrics collector.
func NewMetrics() *Metrics {
	buckets := []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0}
	return &Metrics{
		startTime:  time.Now(),
		reqCounts:  make(map[string]int64),
		grpcCounts: make(map[string]int64),
		buckets:    buckets,
		bCounts:    make([]int64, len(buckets)),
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

// ObserveGRPC records a completed /api.Aegis/* gRPC call count, status code, and latency.
func (m *Metrics) ObserveGRPC(method, grpcCode string, dur time.Duration) {
	if grpcCode == "" {
		grpcCode = "0"
	}
	key := method + "|" + grpcCode
	m.mu.Lock()
	m.grpcCounts[key]++
	m.grpcTotal++
	m.grpcLatSum += dur.Seconds()
	m.mu.Unlock()
}

// GRPCMetric summarizes call volume for a single gRPC RPC method and status code.
type GRPCMetric struct {
	Method string `json:"method"`
	Code   string `json:"code"`
	Count  int64  `json:"count"`
}

// RouteMetric summarizes request volume for a single (method, path, status_class) tuple.
type RouteMetric struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Status string `json:"status"`
	Count  int64  `json:"count"`
}

// LatencyBucket represents a Prometheus-style cumulative latency bucket.
type LatencyBucket struct {
	Label string `json:"label"`
	Count int64  `json:"count"`
}

// MetricsSnapshot is the JSON payload served to the built-in Super-Admin Monitoring Dashboard.
type MetricsSnapshot struct {
	TimestampUnix  int64           `json:"timestamp_unix"`
	UptimeSeconds  float64         `json:"uptime_seconds"`
	TotalRequests  int64           `json:"total_requests"`
	InFlight       int64           `json:"in_flight"`
	RateLimited429 int64           `json:"rate_limited_429"`
	LoadShed503    int64           `json:"load_shed_503"`
	AvgLatencyMs   float64         `json:"avg_latency_ms"`
	P95LatencyMs   float64         `json:"p95_latency_ms"`
	Goroutines     int             `json:"goroutines"`
	HeapAllocMB    float64         `json:"heap_alloc_mb"`
	SysMemMB       float64         `json:"sys_mem_mb"`
	NumGC            uint32          `json:"num_gc"`
	Routes           []RouteMetric   `json:"routes"`
	LatencyBuckets   []LatencyBucket `json:"latency_buckets"`
	GRPCTotal        int64           `json:"grpc_total"`
	GRPCAvgLatencyMs float64         `json:"grpc_avg_latency_ms"`
	GRPCRPCs         []GRPCMetric    `json:"grpc_rpcs"`
}

// Snapshot returns a real-time JSON snapshot of all Prometheus metrics for the owner dashboard.
func (m *Metrics) Snapshot() MetricsSnapshot {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	m.mu.RLock()
	routes := make([]RouteMetric, 0, len(m.reqCounts))
	for k, cnt := range m.reqCounts {
		parts := strings.Split(k, "|")
		if len(parts) == 3 {
			routes = append(routes, RouteMetric{
				Method: parts[0],
				Path:   parts[1],
				Status: parts[2],
				Count:  cnt,
			})
		}
	}
	sort.Slice(routes, func(i, j int) bool { return routes[i].Count > routes[j].Count })

	total := m.latCount
	avgMs := 0.0
	if total > 0 {
		avgMs = (m.latSum / float64(total)) * 1000.0
	}

	buckets := make([]LatencyBucket, 0, len(m.buckets)+1)
	p95Ms := 0.0
	p95Target := int64(float64(total) * 0.95)
	if total > 0 && p95Target == 0 {
		p95Target = 1
	}
	for i, bound := range m.buckets {
		cnt := m.bCounts[i]
		buckets = append(buckets, LatencyBucket{
			Label: fmt.Sprintf("<=%dms", int(bound*1000)),
			Count: cnt,
		})
		if p95Ms == 0 && total > 0 && cnt >= p95Target {
			p95Ms = bound * 1000.0
		}
	}
	buckets = append(buckets, LatencyBucket{Label: "+Inf", Count: total})
	if p95Ms == 0 && total > 0 {
		p95Ms = m.buckets[len(m.buckets)-1] * 1000.0
	}

	grpcRPCs := make([]GRPCMetric, 0, len(m.grpcCounts))
	for k, cnt := range m.grpcCounts {
		parts := strings.Split(k, "|")
		if len(parts) == 2 {
			grpcRPCs = append(grpcRPCs, GRPCMetric{
				Method: parts[0],
				Code:   parts[1],
				Count:  cnt,
			})
		}
	}
	sort.Slice(grpcRPCs, func(i, j int) bool { return grpcRPCs[i].Count > grpcRPCs[j].Count })
	grpcAvgMs := 0.0
	if m.grpcTotal > 0 {
		grpcAvgMs = (m.grpcLatSum / float64(m.grpcTotal)) * 1000.0
	}
	grpcTotal := m.grpcTotal
	m.mu.RUnlock()

	return MetricsSnapshot{
		TimestampUnix:    time.Now().Unix(),
		UptimeSeconds:    time.Since(m.startTime).Seconds(),
		TotalRequests:    total,
		InFlight:         m.inFlight.Load(),
		RateLimited429:   m.rateLimited.Load(),
		LoadShed503:      m.shedLoaded.Load(),
		AvgLatencyMs:     avgMs,
		P95LatencyMs:     p95Ms,
		Goroutines:       runtime.NumGoroutine(),
		HeapAllocMB:      float64(mem.Alloc) / (1024 * 1024),
		SysMemMB:         float64(mem.Sys) / (1024 * 1024),
		NumGC:            mem.NumGC,
		Routes:           routes,
		LatencyBuckets:   buckets,
		GRPCTotal:        grpcTotal,
		GRPCAvgLatencyMs: grpcAvgMs,
		GRPCRPCs:         grpcRPCs,
	}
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

		gKeys := make([]string, 0, len(m.grpcCounts))
		for k := range m.grpcCounts {
			gKeys = append(gKeys, k)
		}
		sort.Strings(gKeys)
		b.WriteString("# HELP aegis_grpc_requests_total Total gRPC requests by method and grpc status code.\n")
		b.WriteString("# TYPE aegis_grpc_requests_total counter\n")
		for _, k := range gKeys {
			parts := strings.Split(k, "|")
			fmt.Fprintf(&b, "aegis_grpc_requests_total{method=%q,code=%q} %d\n", parts[0], parts[1], m.grpcCounts[k])
		}
		b.WriteString("# HELP aegis_grpc_request_duration_seconds_sum Total gRPC request duration in seconds.\n")
		b.WriteString("# TYPE aegis_grpc_request_duration_seconds_sum counter\n")
		fmt.Fprintf(&b, "aegis_grpc_request_duration_seconds_sum %.6f\n", m.grpcLatSum)
		b.WriteString("# HELP aegis_grpc_request_duration_seconds_count Total gRPC requests observed.\n")
		b.WriteString("# TYPE aegis_grpc_request_duration_seconds_count counter\n")
		fmt.Fprintf(&b, "aegis_grpc_request_duration_seconds_count %d\n", m.grpcTotal)
		m.mu.RUnlock()

		_, _ = w.Write([]byte(b.String()))
	})
}

// normalizeMetricPath whitelists known routes and maps all unknown paths to "/other"
// so 404 scanners cannot cause unbounded Prometheus label cardinality / OOM.
func normalizeMetricPath(path string) string {
	switch path {
	case "/", "/.well-known/openid-configuration", "/keys", "/auth", "/callback",
		"/approval", "/token", "/userinfo", "/revoke", "/introspect",
		"/device/code", "/device", "/device/auth/verify",
		"/console", "/docs", "/mcp", "/metrics",
		"/healthz", "/healthz/live", "/healthz/ready":
		return path
	}
	switch {
	case strings.HasPrefix(path, "/auth/"):
		return "/auth/:connector"
	case strings.HasPrefix(path, "/console/api/"):
		return "/console/api/*"
	case strings.HasPrefix(path, "/console/"):
		return "/console/*"
	case strings.HasPrefix(path, "/api/v2/"):
		return "/api/v2/*"
	default:
		return "/other"
	}
}
