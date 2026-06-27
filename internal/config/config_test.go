package config

import (
	"os"
	"testing"
	"time"
)

func TestLoadConfig(t *testing.T) {
	// 创建测试配置文件
	testConfig := `
dns:
  listen: "0.0.0.0:5353"
  tcp_enabled: true
  udp_enabled: true
  timeout: 5s

zones:
  test.example.com:
    type: weighted
    ttl: 60
    records:
      - ip: 1.1.1.1
        weight: 50
      - ip: 2.2.2.2
        weight: 50
    health_check:
      type: http
      port: 80
      path: /health
      interval: 10s
      timeout: 5s

upstream:
  servers:
    - 8.8.8.8:53
  timeout: 3s
`

	tmpfile, err := os.CreateTemp("", "config-test-*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpfile.Name())

	if _, err := tmpfile.Write([]byte(testConfig)); err != nil {
		t.Fatal(err)
	}
	if err := tmpfile.Close(); err != nil {
		t.Fatal(err)
	}

	// 加载配置
	cfg, err := LoadConfig(tmpfile.Name())
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	// 验证配置
	if cfg.DNS.Listen != "0.0.0.0:5353" {
		t.Errorf("Expected listen 0.0.0.0:5353, got %s", cfg.DNS.Listen)
	}

	if !cfg.DNS.TCPEnabled || !cfg.DNS.UDPEnabled {
		t.Error("TCP or UDP should be enabled")
	}

	if cfg.DNS.Timeout != 5*time.Second {
		t.Errorf("Expected timeout 5s, got %v", cfg.DNS.Timeout)
	}

	// 验证zone配置
	zone, ok := cfg.Zones["test.example.com"]
	if !ok {
		t.Fatal("Zone test.example.com not found")
	}

	if zone.Type != "weighted" {
		t.Errorf("Expected type weighted, got %s", zone.Type)
	}

	if len(zone.Records) != 2 {
		t.Errorf("Expected 2 records, got %d", len(zone.Records))
	}

	if zone.HealthCheck == nil {
		t.Fatal("Health check should be configured")
	}

	if zone.HealthCheck.Type != "http" {
		t.Errorf("Expected http health check, got %s", zone.HealthCheck.Type)
	}
}

func TestConfigValidation(t *testing.T) {
	tests := []struct {
		name        string
		config      string
		shouldError bool
	}{
		{
			name: "valid config",
			config: `
dns:
  listen: ":53"
zones:
  test.com:
    type: weighted
    records:
      - ip: 1.1.1.1
        weight: 100
`,
			shouldError: false,
		},
		{
			name: "no zones",
			config: `
dns:
  listen: ":53"
zones: {}
`,
			shouldError: true,
		},
		{
			name: "invalid zone type",
			config: `
dns:
  listen: ":53"
zones:
  test.com:
    type: invalid
    records:
      - ip: 1.1.1.1
`,
			shouldError: true,
		},
		{
			name: "no records",
			config: `
dns:
  listen: ":53"
zones:
  test.com:
    type: weighted
    records: []
`,
			shouldError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpfile, err := os.CreateTemp("", "config-test-*.yaml")
			if err != nil {
				t.Fatal(err)
			}
			defer os.Remove(tmpfile.Name())

			if _, err := tmpfile.Write([]byte(tt.config)); err != nil {
				t.Fatal(err)
			}
			tmpfile.Close()

			_, err = LoadConfig(tmpfile.Name())
			if tt.shouldError && err == nil {
				t.Error("Expected error but got none")
			}
			if !tt.shouldError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}
		})
	}
}
