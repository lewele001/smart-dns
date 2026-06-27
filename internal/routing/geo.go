package routing

import (
	"fmt"
	"math"
	"net"
	"sync"
	"sync/atomic"

	"github.com/dns-smart-router/internal/config"
	"github.com/oschwald/geoip2-golang"
)

// GeoIPDB GeoIP数据库包装
type GeoIPDB struct {
	reader *geoip2.Reader
}

// NewGeoIPDB 创建GeoIP数据库
func NewGeoIPDB(path string) (*GeoIPDB, error) {
	reader, err := geoip2.Open(path)
	if err != nil {
		return nil, err
	}
	return &GeoIPDB{reader: reader}, nil
}

// Lookup 查询IP的地理位置
func (db *GeoIPDB) Lookup(ip string) (*GeoLocation, error) {
	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return nil, fmt.Errorf("invalid IP: %s", ip)
	}

	city, err := db.reader.City(parsedIP)
	if err != nil {
		return nil, err
	}

	return &GeoLocation{
		Country:   city.Country.IsoCode,
		Latitude:  city.Location.Latitude,
		Longitude: city.Location.Longitude,
	}, nil
}

// Close 关闭数据库
func (db *GeoIPDB) Close() error {
	return db.reader.Close()
}

// GeoLocation 地理位置
type GeoLocation struct {
	Country   string
	Latitude  float64
	Longitude float64
}

// GeoStrategy 地理位置路由策略
type GeoStrategy struct {
	records []*GeoRecord
	ttl     uint32
	geoipDB *GeoIPDB
	mu      sync.RWMutex
}

// GeoRecord 地理位置记录
type GeoRecord struct {
	IP        string
	Country   string
	Region    string
	Latitude  float64
	Longitude float64
	Healthy   atomic.Bool
}

// NewGeoStrategy 创建地理位置路由策略
func NewGeoStrategy(cfg *config.ZoneConfig, geoipDB *GeoIPDB) *GeoStrategy {
	records := make([]*GeoRecord, 0, len(cfg.Records))

	for _, r := range cfg.Records {
		record := &GeoRecord{
			IP:      r.IP,
			Country: r.Country,
			Region:  r.Region,
		}
		record.Healthy.Store(true)

		// 如果提供了IP，尝试获取其地理位置
		if geoipDB != nil {
			if loc, err := geoipDB.Lookup(r.IP); err == nil {
				record.Latitude = loc.Latitude
				record.Longitude = loc.Longitude
				if record.Country == "" {
					record.Country = loc.Country
				}
			}
		}

		records = append(records, record)
	}

	return &GeoStrategy{
		records: records,
		ttl:     cfg.TTL,
		geoipDB: geoipDB,
	}
}

// SelectIP 根据客户端地理位置选择最近的IP
func (s *GeoStrategy) SelectIP(clientIP string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// 获取客户端地理位置
	clientLoc, err := s.geoipDB.Lookup(clientIP)
	if err != nil {
		// 如果无法获取客户端位置，返回第一个健康的记录
		return s.selectFirstHealthy()
	}

	// 找到距离最近且健康的记录
	var bestRecord *GeoRecord
	var minDistance float64 = math.MaxFloat64

	for _, r := range s.records {
		if !r.Healthy.Load() {
			continue
		}

		// 优先匹配国家
		if r.Country != "" && r.Country == clientLoc.Country {
			return r.IP, nil
		}

		// 计算地理距离
		if r.Latitude != 0 && r.Longitude != 0 {
			distance := calculateDistance(
				clientLoc.Latitude, clientLoc.Longitude,
				r.Latitude, r.Longitude,
			)
			if distance < minDistance {
				minDistance = distance
				bestRecord = r
			}
		}
	}

	if bestRecord != nil {
		return bestRecord.IP, nil
	}

	// 如果没有找到匹配的，返回第一个健康的
	return s.selectFirstHealthy()
}

// selectFirstHealthy 选择第一个健康的记录
func (s *GeoStrategy) selectFirstHealthy() (string, error) {
	for _, r := range s.records {
		if r.Healthy.Load() {
			return r.IP, nil
		}
	}
	return "", fmt.Errorf("no healthy backends available")
}

// GetTTL 获取TTL
func (s *GeoStrategy) GetTTL() uint32 {
	return s.ttl
}

// GetType 返回策略类型
func (s *GeoStrategy) GetType() string { return "geo" }

// GetRecords 返回后端记录快照
func (s *GeoStrategy) GetRecords() []BackendRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]BackendRecord, len(s.records))
	for i, r := range s.records {
		out[i] = BackendRecord{
			IP:      r.IP,
			Healthy: r.Healthy.Load(),
			Region:  r.Region,
			Country: r.Country,
		}
	}
	return out
}

// UpdateHealth 更新健康状态
func (s *GeoStrategy) UpdateHealth(ip string, healthy bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, r := range s.records {
		if r.IP == ip {
			r.Healthy.Store(healthy)
			return
		}
	}
}

// calculateDistance 计算两点之间的地理距离(Haversine公式，单位：公里)
func calculateDistance(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadius = 6371.0 // 地球半径(公里)

	// 转换为弧度
	lat1Rad := lat1 * math.Pi / 180
	lat2Rad := lat2 * math.Pi / 180
	deltaLat := (lat2 - lat1) * math.Pi / 180
	deltaLon := (lon2 - lon1) * math.Pi / 180

	// Haversine公式
	a := math.Sin(deltaLat/2)*math.Sin(deltaLat/2) +
		math.Cos(lat1Rad)*math.Cos(lat2Rad)*
			math.Sin(deltaLon/2)*math.Sin(deltaLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return earthRadius * c
}
