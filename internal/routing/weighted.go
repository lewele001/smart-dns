package routing

import (
	"fmt"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dns-smart-router/internal/config"
)

// WeightedStrategy 加权轮询策略
type WeightedStrategy struct {
	records     []*WeightedRecord
	totalWeight int64
	ttl         uint32
	mu          sync.RWMutex
	rng         *rand.Rand // 线程安全的随机数生成器
	rngMu       sync.Mutex
}

// WeightedRecord 加权记录
type WeightedRecord struct {
	IP      string
	Weight  int
	Healthy atomic.Bool
}

// NewWeightedStrategy 创建加权路由策略
func NewWeightedStrategy(cfg *config.ZoneConfig) *WeightedStrategy {
	records := make([]*WeightedRecord, 0, len(cfg.Records))
	totalWeight := 0

	for _, r := range cfg.Records {
		record := &WeightedRecord{
			IP:     r.IP,
			Weight: r.Weight,
		}
		record.Healthy.Store(true) // 初始状态为健康
		records = append(records, record)
		totalWeight += r.Weight
	}

	return &WeightedStrategy{
		records:     records,
		totalWeight: int64(totalWeight),
		ttl:         cfg.TTL,
		rng:         rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// SelectIP 根据权重选择IP
func (s *WeightedStrategy) SelectIP(clientIP string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// 过滤出健康的记录
	healthyRecords := make([]*WeightedRecord, 0, len(s.records))
	healthyWeight := 0

	for _, r := range s.records {
		if r.Healthy.Load() {
			healthyRecords = append(healthyRecords, r)
			healthyWeight += r.Weight
		}
	}

	if len(healthyRecords) == 0 {
		return "", fmt.Errorf("no healthy backends available")
	}

	// 根据权重随机选择（线程安全）
	s.rngMu.Lock()
	randValue := s.rng.Intn(healthyWeight)
	s.rngMu.Unlock()

	cumulative := 0

	for _, r := range healthyRecords {
		cumulative += r.Weight
		if randValue < cumulative {
			return r.IP, nil
		}
	}

	// 理论上不应该到达这里，返回第一个健康的记录
	return healthyRecords[0].IP, nil
}

// GetTTL 获取TTL
func (s *WeightedStrategy) GetTTL() uint32 {
	return s.ttl
}

// GetType 返回策略类型
func (s *WeightedStrategy) GetType() string { return "weighted" }

// GetRecords 返回后端记录快照
func (s *WeightedStrategy) GetRecords() []BackendRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]BackendRecord, len(s.records))
	for i, r := range s.records {
		out[i] = BackendRecord{
			IP:      r.IP,
			Healthy: r.Healthy.Load(),
			Weight:  r.Weight,
		}
	}
	return out
}

// UpdateHealth 更新健康状态
func (s *WeightedStrategy) UpdateHealth(ip string, healthy bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, r := range s.records {
		if r.IP == ip {
			r.Healthy.Store(healthy)
			return
		}
	}
}
