package health

import (
	"fmt"
	"net"

	"github.com/dns-smart-router/internal/config"
)

// TCPProbe TCP健康探测
type TCPProbe struct {
	cfg *config.HealthCheckConfig
}

// NewTCPProbe 创建TCP探测器
func NewTCPProbe(cfg *config.HealthCheckConfig) *TCPProbe {
	return &TCPProbe{
		cfg: cfg,
	}
}

// Check 执行TCP健康检查
func (p *TCPProbe) Check(ip string) bool {
	addr := fmt.Sprintf("%s:%d", ip, p.cfg.Port)

	conn, err := net.DialTimeout("tcp", addr, p.cfg.Timeout)
	if err != nil {
		return false
	}
	defer conn.Close()

	return true
}
