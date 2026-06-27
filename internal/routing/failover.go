package routing

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/dns-smart-router/internal/config"
)

// FailoverStrategy 故障转移策略
type FailoverStrategy struct {
	records []*FailoverRecord
	ttl     uint32
	mu      sync.RWMutex
}

// FailoverRecord 故障转移记录
type FailoverRecord struct {
	IP       string
	Priority int
	Healthy  atomic.Bool
}

// NewFailoverStrategy 创建故障转移策略
func NewFailoverStrategy(cfg *config.ZoneConfig) *FailoverStrategy {
	records := make([]*FailoverRecord, 0, len(cfg.Records))

	for _, r := range cfg.Records {
		record := &FailoverRecord{
			IP:       r.IP,
			Priority: r.Priority,
		}
		record.Healthy.Store(true)
		records = append(records, record)
	}

	// 按优先级排序(优先级越小越优先)
	sort.Slice(records, func(i, j int) bool {
		return records[i].Priority < records[j].Priority
	})

	return &FailoverStrategy{
		records: records,
		ttl:     cfg.TTL,
	}
}

// SelectIP 选择优先级最高且健康的IP
func (s *FailoverStrategy) SelectIP(clientIP string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// 返回第一个健康的记录(已按优先级排序)
	for _, r := range s.records {
		if r.Healthy.Load() {
			return r.IP, nil
		}
	}

	return "", fmt.Errorf("no healthy backends available")
}

// GetTTL 获取TTL
func (s *FailoverStrategy) GetTTL() uint32 {
	return s.ttl
}

// GetType 返回策略类型
func (s *FailoverStrategy) GetType() string { return "failover" }

// GetRecords 返回后端记录快照
func (s *FailoverStrategy) GetRecords() []BackendRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]BackendRecord, len(s.records))
	for i, r := range s.records {
		out[i] = BackendRecord{
			IP:       r.IP,
			Healthy:  r.Healthy.Load(),
			Priority: r.Priority,
		}
	}
	return out
}

// UpdateHealth 更新健康状态
func (s *FailoverStrategy) UpdateHealth(ip string, healthy bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, r := range s.records {
		if r.IP == ip {
			r.Healthy.Store(healthy)
			return
		}
	}
}
