package routing

import (
	"fmt"
	"math/rand"
	"sync"
	"sync/atomic"

	"github.com/dns-smart-router/internal/config"
)

// RandomStrategy 随机路由策略
type RandomStrategy struct {
	records []*RandomRecord
	ttl     uint32
	mu      sync.RWMutex
}

// RandomRecord 随机记录
type RandomRecord struct {
	IP      string
	Healthy atomic.Bool
}

// NewRandomStrategy 创建随机路由策略
func NewRandomStrategy(cfg *config.ZoneConfig) *RandomStrategy {
	records := make([]*RandomRecord, 0, len(cfg.Records))

	for _, r := range cfg.Records {
		record := &RandomRecord{
			IP: r.IP,
		}
		record.Healthy.Store(true)
		records = append(records, record)
	}

	return &RandomStrategy{
		records: records,
		ttl:     cfg.TTL,
	}
}

// SelectIP 随机选择一个健康的IP
func (s *RandomStrategy) SelectIP(clientIP string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// 过滤出健康的记录
	healthyRecords := make([]*RandomRecord, 0, len(s.records))
	for _, r := range s.records {
		if r.Healthy.Load() {
			healthyRecords = append(healthyRecords, r)
		}
	}

	if len(healthyRecords) == 0 {
		return "", fmt.Errorf("no healthy backends available")
	}

	// 随机选择
	idx := rand.Intn(len(healthyRecords))
	return healthyRecords[idx].IP, nil
}

// GetTTL 获取TTL
func (s *RandomStrategy) GetTTL() uint32 {
	return s.ttl
}

// GetType 返回策略类型
func (s *RandomStrategy) GetType() string { return "random" }

// GetRecords 返回后端记录快照
func (s *RandomStrategy) GetRecords() []BackendRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]BackendRecord, len(s.records))
	for i, r := range s.records {
		out[i] = BackendRecord{
			IP:      r.IP,
			Healthy: r.Healthy.Load(),
		}
	}
	return out
}

// UpdateHealth 更新健康状态
func (s *RandomStrategy) UpdateHealth(ip string, healthy bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, r := range s.records {
		if r.IP == ip {
			r.Healthy.Store(healthy)
			return
		}
	}
}
