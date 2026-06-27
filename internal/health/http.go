package health

import (
	"fmt"
	"net/http"
	"time"

	"github.com/dns-smart-router/internal/config"
)

// HTTPProbe HTTP健康探测
type HTTPProbe struct {
	cfg    *config.HealthCheckConfig
	client *http.Client
}

// NewHTTPProbe 创建HTTP探测器
func NewHTTPProbe(cfg *config.HealthCheckConfig) *HTTPProbe {
	return &HTTPProbe{
		cfg: cfg,
		client: &http.Client{
			Timeout: cfg.Timeout,
			Transport: &http.Transport{
				DisableKeepAlives:   true,
				MaxIdleConns:        10,
				IdleConnTimeout:     30 * time.Second,
				DisableCompression:  true,
			},
		},
	}
}

// Check 执行HTTP健康检查
func (p *HTTPProbe) Check(ip string) bool {
	url := fmt.Sprintf("http://%s:%d%s", ip, p.cfg.Port, p.cfg.Path)

	resp, err := p.client.Get(url)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	// 2xx和3xx状态码认为是健康的
	return resp.StatusCode >= 200 && resp.StatusCode < 400
}
