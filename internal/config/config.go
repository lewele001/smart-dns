package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config 主配置结构
type Config struct {
	DNS       DNSConfig              `yaml:"dns"`
	Metrics   MetricsConfig          `yaml:"metrics"`
	Logging   LoggingConfig          `yaml:"logging"`
	GeoIP     GeoIPConfig            `yaml:"geoip"`
	Zones     map[string]*ZoneConfig `yaml:"zones"`
	Upstream  UpstreamConfig         `yaml:"upstream"`
	Cache     CacheConfig            `yaml:"cache"`
	RateLimit RateLimitConfig        `yaml:"rate_limit"`
	Admin     AdminConfig            `yaml:"admin"`
}

// DNSConfig DNS服务器配置
type DNSConfig struct {
	Listen     string        `yaml:"listen"`
	TCPEnabled bool          `yaml:"tcp_enabled"`
	UDPEnabled bool          `yaml:"udp_enabled"`
	Timeout    time.Duration `yaml:"timeout"`
}

// MetricsConfig 监控配置
type MetricsConfig struct {
	Enabled bool   `yaml:"enabled"`
	Listen  string `yaml:"listen"`
}

// LoggingConfig 日志配置
type LoggingConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

// GeoIPConfig GeoIP配置
type GeoIPConfig struct {
	Database string `yaml:"database"`
}

// ZoneConfig DNS区域配置
type ZoneConfig struct {
	Type          string              `yaml:"type"` // weighted, geo, latency, failover, random
	TTL           uint32              `yaml:"ttl"`
	Records       []*RecordConfig     `yaml:"records"`
	ProbeInterval time.Duration       `yaml:"probe_interval"`
	HealthCheck   *HealthCheckConfig  `yaml:"health_check"`
}

// RecordConfig DNS记录配置
type RecordConfig struct {
	IP       string `yaml:"ip"`
	Weight   int    `yaml:"weight"`
	Priority int    `yaml:"priority"`
	Region   string `yaml:"region"`
	Country  string `yaml:"country"`
}

// HealthCheckConfig 健康检查配置
type HealthCheckConfig struct {
	Type                string        `yaml:"type"` // http, tcp, icmp
	Port                int           `yaml:"port"`
	Path                string        `yaml:"path"`
	Interval            time.Duration `yaml:"interval"`
	Timeout             time.Duration `yaml:"timeout"`
	HealthyThreshold    int           `yaml:"healthy_threshold"`
	UnhealthyThreshold  int           `yaml:"unhealthy_threshold"`
	Count               int           `yaml:"count"` // for ICMP
}

// UpstreamConfig 上游DNS配置
type UpstreamConfig struct {
	Servers []string      `yaml:"servers"`
	Timeout time.Duration `yaml:"timeout"`
}

// CacheConfig 缓存配置
type CacheConfig struct {
	Enabled    bool   `yaml:"enabled"`
	MaxSize    int    `yaml:"max_size"`
	DefaultTTL uint32 `yaml:"default_ttl"`
}

// RateLimitConfig 速率限制配置
type RateLimitConfig struct {
	Enabled       bool `yaml:"enabled"`
	QueriesPerSec int  `yaml:"queries_per_sec"`
}

// AdminConfig Web管理后台配置
type AdminConfig struct {
	Enabled  bool   `yaml:"enabled"`
	Listen   string `yaml:"listen"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

// LoadConfig 从文件加载配置
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// 设置默认值
	if err := cfg.setDefaults(); err != nil {
		return nil, err
	}

	// 验证配置
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// setDefaults 设置默认值
func (c *Config) setDefaults() error {
	if c.DNS.Listen == "" {
		c.DNS.Listen = "0.0.0.0:53"
	}
	if c.DNS.Timeout == 0 {
		c.DNS.Timeout = 5 * time.Second
	}
	if c.Metrics.Listen == "" {
		c.Metrics.Listen = ":8080"
	}
	if c.Logging.Level == "" {
		c.Logging.Level = "info"
	}
	if c.Upstream.Timeout == 0 {
		c.Upstream.Timeout = 3 * time.Second
	}
	if c.Cache.DefaultTTL == 0 {
		c.Cache.DefaultTTL = 300
	}
	if c.RateLimit.QueriesPerSec == 0 {
		c.RateLimit.QueriesPerSec = 100
	}
	if c.Admin.Listen == "" {
		c.Admin.Listen = ":8081"
	}
	if c.Admin.Username == "" {
		c.Admin.Username = "admin"
	}
	if c.Admin.Password == "" {
		c.Admin.Password = "changeme"
	}

	// 为每个zone设置默认值
	for name, zone := range c.Zones {
		if zone.TTL == 0 {
			zone.TTL = 60
		}
		if zone.ProbeInterval == 0 {
			zone.ProbeInterval = 60 * time.Second
		}
		if zone.HealthCheck != nil {
			hc := zone.HealthCheck
			if hc.Interval == 0 {
				hc.Interval = 10 * time.Second
			}
			if hc.Timeout == 0 {
				hc.Timeout = 5 * time.Second
			}
			if hc.HealthyThreshold == 0 {
				hc.HealthyThreshold = 2
			}
			if hc.UnhealthyThreshold == 0 {
				hc.UnhealthyThreshold = 3
			}
			if hc.Type == "icmp" && hc.Count == 0 {
				hc.Count = 3
			}
		}

		// 为weighted路由设置默认权重
		if zone.Type == "weighted" {
			for _, record := range zone.Records {
				if record.Weight == 0 {
					record.Weight = 1
				}
			}
		}

		// 为failover路由设置默认优先级
		if zone.Type == "failover" {
			for i, record := range zone.Records {
				if record.Priority == 0 {
					record.Priority = i + 1
				}
			}
		}

		c.Zones[name] = zone
	}

	return nil
}

// SaveConfig 将当前配置序列化写回文件
func (c *Config) SaveConfig(path string) error {
	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}
	return os.WriteFile(path, data, 0644)
}
func (c *Config) validate() error {
	if len(c.Zones) == 0 {
		return fmt.Errorf("no zones configured")
	}

	for name, zone := range c.Zones {
		if len(zone.Records) == 0 {
			return fmt.Errorf("zone %s has no records", name)
		}

		switch zone.Type {
		case "weighted", "geo", "latency", "failover", "random":
			// valid types
		default:
			return fmt.Errorf("zone %s has invalid type: %s", name, zone.Type)
		}

		// 验证IP格式
		for _, record := range zone.Records {
			if record.IP == "" {
				return fmt.Errorf("zone %s has record with empty IP", name)
			}
		}

		// 验证健康检查配置
		if zone.HealthCheck != nil {
			hc := zone.HealthCheck
			switch hc.Type {
			case "http", "tcp", "icmp":
				// valid types
			default:
				return fmt.Errorf("zone %s has invalid health check type: %s", name, hc.Type)
			}

			if hc.Type == "http" && hc.Path == "" {
				return fmt.Errorf("zone %s http health check requires path", name)
			}
		}
	}

	return nil
}
