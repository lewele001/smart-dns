package routing

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dns-smart-router/internal/config"
)

// LatencyStrategy 延迟优化路由策略
type LatencyStrategy struct {
	records       []*LatencyRecord
	ttl           uint32
	probeInterval time.Duration
	mu            sync.RWMutex
	ctx           context.Context
	cancel        context.CancelFunc
}

// LatencyRecord 延迟记录
type LatencyRecord struct {
	IP      string
	Latency atomic.Int64 // 纳秒
	Healthy atomic.Bool
}

// NewLatencyStrategy 创建延迟路由策略
func NewLatencyStrategy(cfg *config.ZoneConfig) *LatencyStrategy {
	ctx, cancel := context.WithCancel(context.Background())

	records := make([]*LatencyRecord, 0, len(cfg.Records))
	for _, r := range cfg.Records {
		record := &LatencyRecord{
			IP: r.IP,
		}
		record.Healthy.Store(true)
		record.Latency.Store(int64(time.Hour)) // 初始延迟设置为很大的值
		records = append(records, record)
	}

	s := &LatencyStrategy{
		records:       records,
		ttl:           cfg.TTL,
		probeInterval: cfg.ProbeInterval,
		ctx:           ctx,
		cancel:        cancel,
	}

	// 启动延迟探测
	go s.startProbing()

	return s
}

// SelectIP 选择延迟最低的IP
func (s *LatencyStrategy) SelectIP(clientIP string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var bestRecord *LatencyRecord
	var minLatency int64 = int64(time.Hour)

	for _, r := range s.records {
		if r.Healthy.Load() {
			latency := r.Latency.Load()
			if latency < minLatency {
				minLatency = latency
				bestRecord = r
			}
		}
	}

	if bestRecord == nil {
		return "", fmt.Errorf("no healthy backends available")
	}

	return bestRecord.IP, nil
}

// GetTTL 获取TTL
func (s *LatencyStrategy) GetTTL() uint32 {
	return s.ttl
}

// GetType 返回策略类型
func (s *LatencyStrategy) GetType() string { return "latency" }

// GetRecords 返回后端记录快照（含当前延迟）
func (s *LatencyStrategy) GetRecords() []BackendRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]BackendRecord, len(s.records))
	for i, r := range s.records {
		latencyNs := r.Latency.Load()
		latencyMs := latencyNs / int64(time.Millisecond)
		if latencyNs >= int64(time.Hour) {
			latencyMs = -1 // 表示不可达
		}
		out[i] = BackendRecord{
			IP:        r.IP,
			Healthy:   r.Healthy.Load(),
			LatencyMs: latencyMs,
		}
	}
	return out
}

// UpdateHealth 更新健康状态
func (s *LatencyStrategy) UpdateHealth(ip string, healthy bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, r := range s.records {
		if r.IP == ip {
			r.Healthy.Store(healthy)
			return
		}
	}
}

// startProbing 开始延迟探测
func (s *LatencyStrategy) startProbing() {
	ticker := time.NewTicker(s.probeInterval)
	defer ticker.Stop()

	// 立即执行一次探测
	s.probeAll()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.probeAll()
		}
	}
}

// probeAll 探测所有后端的延迟
func (s *LatencyStrategy) probeAll() {
	s.mu.RLock()
	records := make([]*LatencyRecord, len(s.records))
	copy(records, s.records)
	s.mu.RUnlock()

	var wg sync.WaitGroup
	for _, r := range records {
		wg.Add(1)
		go func(record *LatencyRecord) {
			defer wg.Done()
			latency := s.measureLatency(record.IP)
			record.Latency.Store(int64(latency))
		}(r)
	}
	wg.Wait()
}

// measureLatency 测量到指定IP的延迟(TCP连接)
func (s *LatencyStrategy) measureLatency(ip string) time.Duration {
	start := time.Now()

	// 尝试TCP连接(HTTP端口)
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(ip, "80"), 3*time.Second)
	if err != nil {
		// 如果80端口失败，尝试443
		conn, err = net.DialTimeout("tcp", net.JoinHostPort(ip, "443"), 3*time.Second)
		if err != nil {
			return time.Hour // 连接失败，返回很大的延迟
		}
	}
	defer conn.Close()

	return time.Since(start)
}

// Stop 停止延迟探测
func (s *LatencyStrategy) Stop() {
	s.cancel()
}

// LatencyStrategyWithHTTP 使用HTTP探测延迟的策略
type LatencyStrategyWithHTTP struct {
	*LatencyStrategy
	httpClient *http.Client
}

// NewLatencyStrategyWithHTTP 创建使用HTTP探测的延迟路由策略
func NewLatencyStrategyWithHTTP(cfg *config.ZoneConfig) *LatencyStrategyWithHTTP {
	base := NewLatencyStrategy(cfg)

	return &LatencyStrategyWithHTTP{
		LatencyStrategy: base,
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
			Transport: &http.Transport{
				DisableKeepAlives: true,
			},
		},
	}
}

// measureLatencyHTTP 通过HTTP请求测量延迟
func (s *LatencyStrategyWithHTTP) measureLatencyHTTP(ip string) time.Duration {
	start := time.Now()

	// 尝试HTTP请求
	resp, err := s.httpClient.Get(fmt.Sprintf("http://%s/", ip))
	if err != nil {
		return time.Hour
	}
	defer resp.Body.Close()

	return time.Since(start)
}
