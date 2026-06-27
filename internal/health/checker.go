package health

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/dns-smart-router/internal/config"
	"github.com/dns-smart-router/internal/routing"
)

// Checker 健康检查管理器
type Checker struct {
	cfg         *config.Config
	router      *routing.Router
	probes      map[string]*ProbeManager
	healthState map[string]map[string]*HealthStatus
	mu          sync.RWMutex
	stateMu     sync.RWMutex
	parentCtx   context.Context
	wg          sync.WaitGroup
}

// ProbeManager 探测管理器
type ProbeManager struct {
	domain  string
	zoneCfg *config.ZoneConfig
	probe   Probe
	ctx     context.Context
	cancel  context.CancelFunc
}

// Probe 健康探测接口
type Probe interface {
	Check(ip string) bool
}

// HealthStatus 健康状态
type HealthStatus struct {
	ConsecutiveSuccesses int
	ConsecutiveFailures  int
	Healthy              bool
}

// NewChecker 创建健康检查器
func NewChecker(cfg *config.Config, router *routing.Router) *Checker {
	return &Checker{
		cfg:         cfg,
		router:      router,
		probes:      make(map[string]*ProbeManager),
		healthState: make(map[string]map[string]*HealthStatus),
	}
}

// Start 启动健康检查
func (c *Checker) Start(ctx context.Context) {
	c.mu.Lock()
	c.parentCtx = ctx
	c.mu.Unlock()

	for domain, zoneCfg := range c.cfg.Zones {
		if zoneCfg.HealthCheck == nil {
			continue
		}
		c.startDomainProbe(ctx, domain, zoneCfg)
	}

	<-ctx.Done()
	c.Stop()
}

// startDomainProbe 为指定domain启动健康检查goroutine（内部用，调用方负责持锁）
func (c *Checker) startDomainProbe(ctx context.Context, domain string, zoneCfg *config.ZoneConfig) {
	probe, err := c.createProbe(zoneCfg.HealthCheck)
	if err != nil {
		log.Printf("Failed to create probe for %s: %v", domain, err)
		return
	}

	// 初始化健康状态
	c.stateMu.Lock()
	c.healthState[domain] = make(map[string]*HealthStatus)
	for _, record := range zoneCfg.Records {
		c.healthState[domain][record.IP] = &HealthStatus{Healthy: true}
	}
	c.stateMu.Unlock()

	pmCtx, pmCancel := context.WithCancel(ctx)
	pm := &ProbeManager{
		domain:  domain,
		zoneCfg: zoneCfg,
		probe:   probe,
		ctx:     pmCtx,
		cancel:  pmCancel,
	}

	c.mu.Lock()
	c.probes[domain] = pm
	c.mu.Unlock()

	c.wg.Add(1)
	go func(pm *ProbeManager) {
		defer c.wg.Done()
		c.runProbe(pm)
	}(pm)
}

// createProbe 根据配置创建探测器
func (c *Checker) createProbe(cfg *config.HealthCheckConfig) (Probe, error) {
	switch cfg.Type {
	case "http":
		return NewHTTPProbe(cfg), nil
	case "tcp":
		return NewTCPProbe(cfg), nil
	case "icmp":
		return NewICMPProbe(cfg), nil
	default:
		return nil, nil
	}
}

// runProbe 运行探测循环
func (c *Checker) runProbe(pm *ProbeManager) {
	ticker := time.NewTicker(pm.zoneCfg.HealthCheck.Interval)
	defer ticker.Stop()

	c.checkAll(pm)

	for {
		select {
		case <-pm.ctx.Done():
			return
		case <-ticker.C:
			c.checkAll(pm)
		}
	}
}

// checkAll 检查所有后端
func (c *Checker) checkAll(pm *ProbeManager) {
	cfg := pm.zoneCfg.HealthCheck

	for _, record := range pm.zoneCfg.Records {
		ip := record.IP
		healthy := pm.probe.Check(ip)

		c.stateMu.Lock()
		domainState, ok := c.healthState[pm.domain]
		if !ok {
			c.stateMu.Unlock()
			continue
		}
		status, ok := domainState[ip]
		if !ok {
			c.stateMu.Unlock()
			continue
		}

		if healthy {
			status.ConsecutiveFailures = 0
			status.ConsecutiveSuccesses++
			if !status.Healthy && status.ConsecutiveSuccesses >= cfg.HealthyThreshold {
				status.Healthy = true
				c.stateMu.Unlock()
				c.router.UpdateHealth(pm.domain, ip, true)
				log.Printf("Backend %s (%s) is now HEALTHY", pm.domain, ip)
				continue
			}
		} else {
			status.ConsecutiveSuccesses = 0
			status.ConsecutiveFailures++
			if status.Healthy && status.ConsecutiveFailures >= cfg.UnhealthyThreshold {
				status.Healthy = false
				c.stateMu.Unlock()
				c.router.UpdateHealth(pm.domain, ip, false)
				log.Printf("Backend %s (%s) is now UNHEALTHY", pm.domain, ip)
				continue
			}
		}
		c.stateMu.Unlock()
	}
}

// Stop 停止健康检查
func (c *Checker) Stop() {
	c.mu.Lock()
	for _, pm := range c.probes {
		pm.cancel()
	}
	c.mu.Unlock()
	c.wg.Wait()
}

// GetStatus 返回所有domain的健康状态快照（深拷贝）
func (c *Checker) GetStatus() map[string]map[string]HealthStatus {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()

	result := make(map[string]map[string]HealthStatus, len(c.healthState))
	for domain, ipMap := range c.healthState {
		result[domain] = make(map[string]HealthStatus, len(ipMap))
		for ip, status := range ipMap {
			result[domain][ip] = *status
		}
	}
	return result
}

// SetHealthOverride 手动覆盖后端健康状态
func (c *Checker) SetHealthOverride(domain, ip string, healthy bool) {
	c.stateMu.Lock()
	if domainState, ok := c.healthState[domain]; ok {
		if status, ok := domainState[ip]; ok {
			status.Healthy = healthy
			status.ConsecutiveFailures = 0
			status.ConsecutiveSuccesses = 0
		}
	}
	c.stateMu.Unlock()

	c.router.UpdateHealth(domain, ip, healthy)
}

// AddDomain 为新zone启动健康检查
func (c *Checker) AddDomain(domain string, zoneCfg *config.ZoneConfig) error {
	if zoneCfg.HealthCheck == nil {
		return nil
	}

	c.mu.RLock()
	ctx := c.parentCtx
	c.mu.RUnlock()

	if ctx == nil {
		ctx = context.Background()
	}

	c.startDomainProbe(ctx, domain, zoneCfg)
	return nil
}

// RemoveDomain 停止某domain的健康检查
func (c *Checker) RemoveDomain(domain string) {
	c.mu.Lock()
	if pm, ok := c.probes[domain]; ok {
		pm.cancel()
		delete(c.probes, domain)
	}
	c.mu.Unlock()

	c.stateMu.Lock()
	delete(c.healthState, domain)
	c.stateMu.Unlock()
}
