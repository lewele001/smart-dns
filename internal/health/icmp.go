package health

import (
	"net"
	"os/exec"
	"time"

	"github.com/dns-smart-router/internal/config"
)

// ICMPProbe ICMP健康探测
type ICMPProbe struct {
	cfg *config.HealthCheckConfig
}

// NewICMPProbe 创建ICMP探测器
func NewICMPProbe(cfg *config.HealthCheckConfig) *ICMPProbe {
	return &ICMPProbe{
		cfg: cfg,
	}
}

// Check 执行ICMP健康检查
func (p *ICMPProbe) Check(ip string) bool {
	// 验证IP格式
	if net.ParseIP(ip) == nil {
		return false
	}

	// 使用系统ping命令
	count := p.cfg.Count
	if count == 0 {
		count = 3
	}

	timeout := p.cfg.Timeout
	if timeout == 0 {
		timeout = 3 * time.Second
	}

	// 构建ping命令
	// Linux: ping -c count -W timeout_seconds ip
	cmd := exec.Command("ping", "-c", "1", "-W", "3", ip)

	// 设置超时
	done := make(chan error, 1)
	go func() {
		done <- cmd.Run()
	}()

	select {
	case err := <-done:
		return err == nil
	case <-time.After(timeout):
		cmd.Process.Kill()
		return false
	}
}
