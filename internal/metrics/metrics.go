package metrics

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Collector Prometheus指标收集器
type Collector struct {
	queriesTotal      *prometheus.CounterVec
	queryDuration     *prometheus.HistogramVec
	responseSize      *prometheus.HistogramVec
	errorTotal        *prometheus.CounterVec
	healthCheckStatus *prometheus.GaugeVec
	backendLatency    *prometheus.GaugeVec
}

// NewCollector 创建监控收集器
func NewCollector() *Collector {
	return &Collector{
		queriesTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "dns_queries_total",
				Help: "Total number of DNS queries",
			},
			[]string{"domain", "type"},
		),
		queryDuration: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "dns_query_duration_seconds",
				Help:    "DNS query processing duration in seconds",
				Buckets: prometheus.DefBuckets,
			},
			[]string{"domain"},
		),
		responseSize: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "dns_response_size_bytes",
				Help:    "DNS response size in bytes",
				Buckets: []float64{50, 100, 200, 500, 1000, 2000, 5000},
			},
			[]string{"domain"},
		),
		errorTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "dns_errors_total",
				Help: "Total number of DNS errors",
			},
			[]string{"domain", "type"},
		),
		healthCheckStatus: promauto.NewGaugeVec(
			prometheus.GaugeOpts{
				Name: "dns_backend_health_status",
				Help: "Backend health check status (1=healthy, 0=unhealthy)",
			},
			[]string{"domain", "backend"},
		),
		backendLatency: promauto.NewGaugeVec(
			prometheus.GaugeOpts{
				Name: "dns_backend_latency_seconds",
				Help: "Backend latency in seconds",
			},
			[]string{"domain", "backend"},
		),
	}
}

// RecordQuery 记录DNS查询
func (c *Collector) RecordQuery(domain, qtype string) {
	c.queriesTotal.WithLabelValues(domain, qtype).Inc()
}

// RecordDuration 记录查询处理时间
func (c *Collector) RecordDuration(domain string, duration time.Duration) {
	c.queryDuration.WithLabelValues(domain).Observe(duration.Seconds())
}

// RecordResponseSize 记录响应大小
func (c *Collector) RecordResponseSize(domain string, size int) {
	c.responseSize.WithLabelValues(domain).Observe(float64(size))
}

// RecordError 记录错误
func (c *Collector) RecordError(domain, errorType string) {
	c.errorTotal.WithLabelValues(domain, errorType).Inc()
}

// SetHealthStatus 设置健康检查状态
func (c *Collector) SetHealthStatus(domain, backend string, healthy bool) {
	value := 0.0
	if healthy {
		value = 1.0
	}
	c.healthCheckStatus.WithLabelValues(domain, backend).Set(value)
}

// SetBackendLatency 设置后端延迟
func (c *Collector) SetBackendLatency(domain, backend string, latency time.Duration) {
	c.backendLatency.WithLabelValues(domain, backend).Set(latency.Seconds())
}

// Serve 启动监控HTTP服务器
func (c *Collector) Serve(ctx context.Context, addr string) error {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())

	// 健康检查端点
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	server := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	// 启动服务器
	go func() {
		log.Printf("Metrics server listening on %s", addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("Metrics server error: %v", err)
		}
	}()

	// 等待context取消
	<-ctx.Done()

	// 优雅关闭
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	return server.Shutdown(shutdownCtx)
}
