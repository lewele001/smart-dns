package routing

import (
	"testing"

	"github.com/dns-smart-router/internal/config"
)

func TestWeightedStrategy(t *testing.T) {
	cfg := &config.ZoneConfig{
		Type: "weighted",
		TTL:  60,
		Records: []*config.RecordConfig{
			{IP: "1.1.1.1", Weight: 70},
			{IP: "2.2.2.2", Weight: 30},
		},
	}

	strategy := NewWeightedStrategy(cfg)

	// 测试选择IP
	ip, err := strategy.SelectIP("")
	if err != nil {
		t.Fatalf("SelectIP failed: %v", err)
	}

	if ip != "1.1.1.1" && ip != "2.2.2.2" {
		t.Errorf("Unexpected IP: %s", ip)
	}

	// 测试TTL
	if strategy.GetTTL() != 60 {
		t.Errorf("Expected TTL 60, got %d", strategy.GetTTL())
	}

	// 测试健康状态更新
	strategy.UpdateHealth("1.1.1.1", false)

	// 应该只返回健康的记录
	for i := 0; i < 10; i++ {
		ip, err := strategy.SelectIP("")
		if err != nil {
			t.Fatalf("SelectIP failed after health update: %v", err)
		}
		if ip != "2.2.2.2" {
			t.Errorf("Expected 2.2.2.2 (only healthy), got %s", ip)
		}
	}
}

func TestFailoverStrategy(t *testing.T) {
	cfg := &config.ZoneConfig{
		Type: "failover",
		TTL:  30,
		Records: []*config.RecordConfig{
			{IP: "1.1.1.1", Priority: 1},
			{IP: "2.2.2.2", Priority: 2},
			{IP: "3.3.3.3", Priority: 3},
		},
	}

	strategy := NewFailoverStrategy(cfg)

	// 应该返回优先级最高的
	ip, err := strategy.SelectIP("")
	if err != nil {
		t.Fatalf("SelectIP failed: %v", err)
	}
	if ip != "1.1.1.1" {
		t.Errorf("Expected primary 1.1.1.1, got %s", ip)
	}

	// 标记主服务器为不健康
	strategy.UpdateHealth("1.1.1.1", false)

	// 应该返回次优先级
	ip, err = strategy.SelectIP("")
	if err != nil {
		t.Fatalf("SelectIP failed after failover: %v", err)
	}
	if ip != "2.2.2.2" {
		t.Errorf("Expected secondary 2.2.2.2, got %s", ip)
	}

	// 标记所有为不健康
	strategy.UpdateHealth("2.2.2.2", false)
	strategy.UpdateHealth("3.3.3.3", false)

	// 应该返回错误
	_, err = strategy.SelectIP("")
	if err == nil {
		t.Error("Expected error when all backends unhealthy")
	}
}

func TestRandomStrategy(t *testing.T) {
	cfg := &config.ZoneConfig{
		Type: "random",
		TTL:  60,
		Records: []*config.RecordConfig{
			{IP: "1.1.1.1"},
			{IP: "2.2.2.2"},
			{IP: "3.3.3.3"},
		},
	}

	strategy := NewRandomStrategy(cfg)

	// 测试随机选择
	ips := make(map[string]bool)
	for i := 0; i < 100; i++ {
		ip, err := strategy.SelectIP("")
		if err != nil {
			t.Fatalf("SelectIP failed: %v", err)
		}
		ips[ip] = true
	}

	// 应该至少选择了多个不同的IP
	if len(ips) < 2 {
		t.Error("Random strategy not selecting different IPs")
	}
}

func TestCalculateDistance(t *testing.T) {
	// 北京到上海的距离约1000km
	beijing := struct{ lat, lon float64 }{39.9042, 116.4074}
	shanghai := struct{ lat, lon float64 }{31.2304, 121.4737}

	distance := calculateDistance(beijing.lat, beijing.lon, shanghai.lat, shanghai.lon)

	// 允许一定误差
	if distance < 1000 || distance > 1200 {
		t.Errorf("Unexpected distance: %.2f km", distance)
	}

	// 同一地点距离应该为0
	distance = calculateDistance(beijing.lat, beijing.lon, beijing.lat, beijing.lon)
	if distance != 0 {
		t.Errorf("Same location distance should be 0, got %.2f", distance)
	}
}
