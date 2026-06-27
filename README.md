# DNS 智能路由系统

一个基于Go的高性能DNS智能路由解决方案，支持多种路由策略和健康检查。

## 功能特性

- **高性能DNS服务器**: 支持UDP/TCP，基于Go协程并发处理
- **智能路由策略**:
  - 地理位置路由(GeoDNS)
  - 延迟优化路由(Latency-based)
  - 加权轮询(Weighted Round Robin)
  - 故障转移(Failover)
  - 随机路由(Random)
- **健康检查**: HTTP/TCP/ICMP探测，自动故障转移
- **动态配置**: 支持热重载
- **监控统计**: Prometheus指标、查询日志

## 系统架构

```
┌─────────────┐
│ DNS Client  │
└──────┬──────┘
       │ DNS Query
       ▼
┌──────────────────────────────────┐
│   DNS Server (Port 53)           │
│  ┌────────────────────────────┐  │
│  │  Query Handler             │  │
│  │  (UDP/TCP)                 │  │
│  └────────┬───────────────────┘  │
│           ▼                      │
│  ┌────────────────────────────┐  │
│  │  Route Policy Engine       │  │
│  │  ├─ GeoIP Routing          │  │
│  │  ├─ Latency Routing        │  │
│  │  ├─ Weighted Routing       │  │
│  │  └─ Failover Routing       │  │
│  └────────┬───────────────────┘  │
│           ▼                      │
│  ┌────────────────────────────┐  │
│  │  Health Check Manager      │  │
│  │  ├─ HTTP Checker           │  │
│  │  ├─ TCP Checker            │  │
│  │  └─ ICMP Checker           │  │
│  └────────────────────────────┘  │
└──────────────────────────────────┘
       │ DNS Response
       ▼
┌─────────────┐
│ Backend IPs │
└─────────────┘
```

## 快速开始

### 编译

```bash
go build -o dns-router cmd/main.go
```

### 配置

编辑 `config.yaml`:

```yaml
dns:
  listen: "0.0.0.0:53"
  tcp_enabled: true
  udp_enabled: true

zones:
  api.example.com:
    type: weighted
    ttl: 60
    records:
      - ip: 192.168.1.10
        weight: 70
      - ip: 192.168.1.11
        weight: 30
    health_check:
      type: http
      port: 80
      path: /health
      interval: 10s
```

### 运行

```bash
# 需要root权限绑定53端口
sudo ./dns-router -config config.yaml

# 测试查询
dig @localhost api.example.com
```

## 路由策略详解

### 1. 地理位置路由 (geo)
根据客户端IP地理位置返回最近的服务器:

```yaml
api.example.com:
  type: geo
  ttl: 300
  records:
    - ip: 1.1.1.1
      region: us-east
      country: US
    - ip: 2.2.2.2
      region: eu-west
      country: GB
    - ip: 3.3.3.3
      region: ap-southeast
      country: SG
```

### 2. 延迟优化路由 (latency)
实时测量延迟，返回最快的服务器:

```yaml
app.example.com:
  type: latency
  ttl: 60
  records:
    - ip: 10.0.1.10
    - ip: 10.0.2.10
    - ip: 10.0.3.10
  probe_interval: 60s
```

### 3. 加权轮询 (weighted)
按权重比例分配流量:

```yaml
lb.example.com:
  type: weighted
  ttl: 60
  records:
    - ip: 192.168.1.10
      weight: 70  # 70%流量
    - ip: 192.168.1.11
      weight: 30  # 30%流量
```

### 4. 故障转移 (failover)
主备模式，自动切换到健康的服务器:

```yaml
db.example.com:
  type: failover
  ttl: 30
  records:
    - ip: 192.168.10.1
      priority: 1  # 优先级最高
    - ip: 192.168.10.2
      priority: 2
  health_check:
    type: tcp
    port: 3306
    interval: 5s
```

## 健康检查配置

### HTTP健康检查
```yaml
health_check:
  type: http
  port: 80
  path: /health
  interval: 10s
  timeout: 5s
  healthy_threshold: 2
  unhealthy_threshold: 3
```

### TCP健康检查
```yaml
health_check:
  type: tcp
  port: 443
  interval: 10s
  timeout: 3s
```

### ICMP健康检查
```yaml
health_check:
  type: icmp
  interval: 10s
  timeout: 3s
  count: 3
```

## 监控指标

访问Prometheus指标:
```bash
curl http://localhost:8080/metrics
```

可用指标:
- `dns_queries_total`: DNS查询总数
- `dns_query_duration_seconds`: 查询处理时间
- `dns_response_size_bytes`: 响应大小
- `health_check_status`: 健康检查状态
- `backend_latency_seconds`: 后端延迟

## 项目结构

```
.
├── cmd/
│   └── main.go              # 主程序入口
├── internal/
│   ├── config/
│   │   └── config.go        # 配置管理
│   ├── dns/
│   │   ├── server.go        # DNS服务器
│   │   └── handler.go       # 查询处理器
│   ├── routing/
│   │   ├── router.go        # 路由接口
│   │   ├── geo.go           # 地理位置路由
│   │   ├── latency.go       # 延迟路由
│   │   ├── weighted.go      # 加权路由
│   │   └── failover.go      # 故障转移
│   ├── health/
│   │   ├── checker.go       # 健康检查管理
│   │   ├── http.go          # HTTP探测
│   │   ├── tcp.go           # TCP探测
│   │   └── icmp.go          # ICMP探测
│   └── metrics/
│       └── metrics.go       # Prometheus指标
├── config.yaml              # 配置文件示例
├── go.mod
└── README.md
```

## 性能优化

- **协程池**: 使用协程处理并发DNS查询
- **连接复用**: TCP连接复用减少开销
- **缓存**: DNS响应缓存
- **无锁设计**: 使用原子操作和channel通信

## 使用示例

### 启动服务
```bash
sudo ./dns-router -config config.yaml -log-level info
```

### 测试不同策略

加权轮询测试:
```bash
for i in {1..10}; do dig @localhost api.example.com +short; done
```

故障转移测试:
```bash
# 停止主服务器，观察自动切换
dig @localhost db.example.com +short
```

地理位置测试:
```bash
# 从不同地区测试
dig @localhost cdn.example.com +short
```

## License

MIT
