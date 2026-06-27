package routing

import (
	"fmt"
	"strings"
	"sync"

	"github.com/dns-smart-router/internal/config"
)

// Router DNS路由器
type Router struct {
	zones   map[string]Strategy
	mu      sync.RWMutex
	geoipDB *GeoIPDB
}

// Strategy 路由策略接口
type Strategy interface {
	SelectIP(clientIP string) (string, error)
	GetTTL() uint32
	UpdateHealth(ip string, healthy bool)
	GetRecords() []BackendRecord
	GetType() string
}

// BackendRecord 后端记录的通用表示，用于 API 暴露
type BackendRecord struct {
	IP        string `json:"ip"`
	Healthy   bool   `json:"healthy"`
	Weight    int    `json:"weight,omitempty"`
	Priority  int    `json:"priority,omitempty"`
	Region    string `json:"region,omitempty"`
	Country   string `json:"country,omitempty"`
	LatencyMs int64  `json:"latency_ms,omitempty"`
}

// NewRouter 创建路由器
func NewRouter(cfg *config.Config) (*Router, error) {
	r := &Router{
		zones: make(map[string]Strategy),
	}

	// 加载GeoIP数据库(仅在配置时尝试)
	if cfg.GeoIP.Database != "" {
		db, err := NewGeoIPDB(cfg.GeoIP.Database)
		if err != nil {
			// 不立即失败，只在实际需要geo路由时才报错
			fmt.Printf("Warning: GeoIP database not available: %v\n", err)
		} else {
			r.geoipDB = db
		}
	}

	// 为每个zone创建路由策略
	for domain, zoneCfg := range cfg.Zones {
		strategy, err := r.createStrategy(zoneCfg)
		if err != nil {
			return nil, fmt.Errorf("failed to create strategy for %s: %w", domain, err)
		}
		r.zones[normalizeDomain(domain)] = strategy
	}

	return r, nil
}

// createStrategy 根据配置创建路由策略
func (r *Router) createStrategy(cfg *config.ZoneConfig) (Strategy, error) {
	switch cfg.Type {
	case "weighted":
		return NewWeightedStrategy(cfg), nil
	case "random":
		return NewRandomStrategy(cfg), nil
	case "failover":
		return NewFailoverStrategy(cfg), nil
	case "latency":
		return NewLatencyStrategy(cfg), nil
	case "geo":
		if r.geoipDB == nil {
			return nil, fmt.Errorf("geo routing requires GeoIP database")
		}
		return NewGeoStrategy(cfg, r.geoipDB), nil
	default:
		return nil, fmt.Errorf("unknown routing type: %s", cfg.Type)
	}
}

// AddZone 动态添加zone（运行时生效）
func (r *Router) AddZone(domain string, cfg *config.ZoneConfig) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	strategy, err := r.createStrategy(cfg)
	if err != nil {
		return fmt.Errorf("failed to create strategy for %s: %w", domain, err)
	}
	r.zones[normalizeDomain(domain)] = strategy
	return nil
}

// RemoveZone 动态删除zone
func (r *Router) RemoveZone(domain string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.zones, normalizeDomain(domain))
}

// GetZoneInfo 获取zone的类型和后端记录列表
func (r *Router) GetZoneInfo(domain string) (stratType string, records []BackendRecord, ok bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	strategy, found := r.zones[normalizeDomain(domain)]
	if !found {
		return "", nil, false
	}
	return strategy.GetType(), strategy.GetRecords(), true
}

// Route 路由DNS查询
func (r *Router) Route(domain string, clientIP string) (string, uint32, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	domain = normalizeDomain(domain)

	strategy, ok := r.zones[domain]
	if !ok {
		return "", 0, fmt.Errorf("no route configured for domain: %s", domain)
	}

	ip, err := strategy.SelectIP(clientIP)
	if err != nil {
		return "", 0, err
	}

	return ip, strategy.GetTTL(), nil
}

// UpdateHealth 更新后端健康状态
func (r *Router) UpdateHealth(domain string, ip string, healthy bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	domain = normalizeDomain(domain)

	strategy, ok := r.zones[domain]
	if !ok {
		return
	}

	strategy.UpdateHealth(ip, healthy)
}

// GetZones 获取所有配置的zone
func (r *Router) GetZones() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	zones := make([]string, 0, len(r.zones))
	for domain := range r.zones {
		zones = append(zones, domain)
	}
	return zones
}

// GetStrategy 获取zone的路由策略
func (r *Router) GetStrategy(domain string) (Strategy, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	domain = normalizeDomain(domain)
	strategy, ok := r.zones[domain]
	return strategy, ok
}

// normalizeDomain 规范化域名(确保以.结尾)
func normalizeDomain(domain string) string {
	domain = strings.ToLower(domain)
	if !strings.HasSuffix(domain, ".") {
		domain += "."
	}
	return domain
}
