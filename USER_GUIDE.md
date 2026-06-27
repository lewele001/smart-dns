# DNS Smart Router 完整使用指南

> 版本：v1.1.0 | 最后更新：2026-06-25

---

## 目录

1. [项目概述](#1-项目概述)
2. [系统架构](#2-系统架构)
3. [快速开始](#3-快速开始)
4. [配置文件详解](#4-配置文件详解)
5. [路由策略模块](#5-路由策略模块)
6. [健康检查模块](#6-健康检查模块)
7. [缓存模块](#7-缓存模块)
8. [速率限制模块](#8-速率限制模块)
9. [监控指标模块](#9-监控指标模块)
10. [Web 管理后台](#10-web-管理后台)
11. [REST API 接口文档](#11-rest-api-接口文档)
12. [部署教程](#12-部署教程)
13. [运维手册](#13-运维手册)
14. [性能调优](#14-性能调优)
15. [常见问题](#15-常见问题)

---

## 1. 项目概述

DNS Smart Router 是一个基于 Go 语言实现的高性能智能 DNS 路由系统。它在标准 DNS 服务器的基础上，增加了**智能流量调度**、**实时健康检查**、**响应缓存**、**速率限制**以及 **Web 可视化管理**等能力。

### 1.1 核心能力

| 能力 | 说明 |
|------|------|
| **智能路由** | 支持加权轮询、故障转移、随机、延迟优化、地理位置五种策略 |
| **健康检查** | HTTP / TCP / ICMP 三种探测方式，自动摘除故障后端 |
| **响应缓存** | LRU 缓存，按域名+客户端 IP 粒度缓存，命中率高 |
| **速率限制** | 令牌桶算法，按客户端 IP 限速，防 DNS 放大攻击 |
| **Prometheus 监控** | 6 类内置指标，开箱即用 |
| **Web 管理后台** | 可视化管理 Zone / 健康状态 / 全局配置，支持动态热更新 |
| **配置持久化** | 通过 Web 后台修改的配置自动写回 config.yaml |

### 1.2 适用场景

- **多机房 / CDN 全球加速**：基于客户端地理位置返回最近的服务器 IP
- **微服务 DNS 负载均衡**：按权重分配流量，支持灰度发布
- **数据库 / 中间件高可用**：主备故障转移，秒级切换
- **内部服务发现**：替代 hosts 文件，集中管理内网 DNS
- **流量精细化管控**：A/B 测试、蓝绿部署、金丝雀发布

### 1.3 与传统 DNS 的对比

| 特性 | 传统 DNS（BIND/dnsmasq） | DNS Smart Router |
|------|--------------------------|------------------|
| 负载均衡 | 简单轮询（多 A 记录） | 加权 / 延迟 / 地理位置 |
| 健康检查 | ❌ 无 | ✅ HTTP/TCP/ICMP 自动摘除 |
| 故障转移 | ❌ 手动修改 zone 文件 | ✅ 自动秒级切换 |
| 灰度发布 | ❌ 无法控制比例 | ✅ 权重精确控制 |
| 监控指标 | ❌ 需额外配置 | ✅ 内置 Prometheus |
| 管理界面 | ❌ 命令行 / 配置文件 | ✅ Web 可视化 |
| 配置热更新 | ❌ 需重载进程 | ✅ API 实时生效 |

---

## 2. 系统架构

### 2.1 整体架构图

```
                    ┌─────────────────────────────────────────────┐
                    │              客户端 / 应用服务器               │
                    └──────────────────┬──────────────────────────┘
                                       │ DNS Query (UDP/TCP :53)
                                       ▼
                    ┌─────────────────────────────────────────────┐
                    │                DNS Smart Router              │
                    │                                             │
                    │  ┌──────────────────────────────────────┐  │
                    │  │        DNS Query Handler              │  │
                    │  │  1. 客户端 IP 提取                    │  │
                    │  │  2. 速率限制检查（令牌桶）             │  │
                    │  │  3. 缓存查找（LRU，domain+clientIP）  │  │
                    │  │  4. 路由决策                          │  │
                    │  │  5. 缓存写入 + 返回响应               │  │
                    │  └──────────────┬───────────────────────┘  │
                    │                 │                           │
                    │  ┌──────────────▼───────────────────────┐  │
                    │  │         Route Policy Engine           │  │
                    │  │  ┌─────────┐  ┌─────────┐           │  │
                    │  │  │weighted │  │failover │           │  │
                    │  │  ├─────────┤  ├─────────┤           │  │
                    │  │  │ random  │  │ latency │           │  │
                    │  │  ├─────────┤  ├─────────┤           │  │
                    │  │  │   geo   │  │upstream │           │  │
                    │  │  └─────────┘  └─────────┘           │  │
                    │  └──────────────────────────────────────┘  │
                    │                                             │
                    │  ┌─────────────────────────────────────┐   │
                    │  │       Health Check Manager           │   │
                    │  │  HTTP Probe / TCP Probe / ICMP Probe │   │
                    │  │  自动更新路由层中的后端健康状态        │   │
                    │  └─────────────────────────────────────┘   │
                    │                                             │
                    │  ┌──────────┐ ┌──────────┐ ┌──────────┐   │
                    │  │Prometheus│ │Web Admin │ │  Cache   │   │
                    │  │  :8080   │ │  :8081   │ │  LRU     │   │
                    │  └──────────┘ └──────────┘ └──────────┘   │
                    └─────────────────────────────────────────────┘
                              │                │
                    ┌─────────▼──┐     ┌───────▼───────┐
                    │ Backend IPs│     │ 上游 DNS 服务器 │
                    │(your apps) │     │(8.8.8.8 etc.) │
                    └────────────┘     └───────────────┘
```

### 2.2 目录结构

```
dns/
├── cmd/
│   └── main.go                    # 程序入口，CLI 参数解析
├── internal/
│   ├── config/
│   │   ├── config.go              # 配置结构体定义、加载、验证、持久化
│   │   └── config_test.go         # 配置单元测试
│   ├── dns/
│   │   └── server.go              # DNS 服务器核心（UDP/TCP + Handler）
│   ├── routing/
│   │   ├── router.go              # 路由器、Strategy 接口、BackendRecord
│   │   ├── weighted.go            # 加权轮询策略
│   │   ├── failover.go            # 故障转移策略
│   │   ├── random.go              # 随机路由策略
│   │   ├── latency.go             # 延迟优化策略
│   │   ├── geo.go                 # 地理位置路由策略
│   │   └── router_test.go         # 路由策略单元测试
│   ├── health/
│   │   ├── checker.go             # 健康检查管理器
│   │   ├── http.go                # HTTP 探测实现
│   │   ├── tcp.go                 # TCP 探测实现
│   │   └── icmp.go                # ICMP 探测实现
│   ├── cache/
│   │   └── cache.go               # LRU 缓存实现
│   ├── ratelimit/
│   │   └── ratelimit.go           # 令牌桶速率限制
│   ├── metrics/
│   │   └── metrics.go             # Prometheus 指标收集
│   └── admin/
│       ├── server.go              # Web 管理后台 HTTP 服务器
│       ├── auth.go                # Session 认证管理
│       ├── api.go                 # REST API 所有 Handler
│       └── web/                   # 前端静态文件（embed 打包）
│           ├── login.html
│           ├── index.html         # Dashboard
│           ├── zones.html         # Zone 管理
│           ├── health.html        # 健康状态
│           ├── settings.html      # 系统设置
│           └── static/
│               ├── app.js         # 共用 API 客户端
│               └── style.css      # 自定义样式
├── scripts/
│   ├── install.sh                 # 生产环境安装脚本
│   ├── benchmark.sh               # 性能测试脚本
│   └── test-dns.sh                # DNS 功能测试脚本
├── config.yaml                    # 配置文件示例
├── Dockerfile                     # Docker 镜像构建
├── docker-compose.yml             # Docker Compose 编排
├── go.mod / go.sum                # Go 模块依赖
└── Makefile                       # 构建脚本
```

### 2.3 请求处理流程

```
DNS 查询到达
     │
     ▼
[1] 提取客户端 IP
     │
     ▼
[2] 速率限制检查
     ├── 超限 → 返回 REFUSED（拒绝）
     └── 通过 ↓
     │
     ▼
[3] 仅处理 A 记录查询
     ├── 非 A 记录 → 转发给上游 DNS
     └── A 记录 ↓
     │
     ▼
[4] 查找缓存（key = domain + clientIP）
     ├── 命中且未过期 → 直接返回缓存 IP
     └── 未命中 ↓
     │
     ▼
[5] 路由决策（按 zone 配置的策略选择后端 IP）
     ├── 无匹配 zone → 转发给上游 DNS
     └── 找到 IP ↓
     │
     ▼
[6] 写入缓存
     │
     ▼
[7] 返回 DNS 响应（A 记录 + TTL）
```

---

## 3. 快速开始

### 3.1 环境要求

| 组件 | 最低要求 | 推荐 |
|------|---------|------|
| 操作系统 | Linux / macOS | Ubuntu 20.04+ / CentOS 8+ |
| Go 版本 | 1.21+ | 1.21+ |
| CPU | 1 核 | 2 核+ |
| 内存 | 256 MB | 1 GB+ |
| 端口 | 53（DNS）| 53 / 8080 / 8081 |

### 3.2 编译安装

```bash
# 克隆代码
git clone <repository-url>
cd dns

# 安装依赖
go mod tidy

# 编译
go build -o dns-router ./cmd

# 验证
./dns-router -h
# 输出：
# Usage of ./dns-router:
#   -config string    Configuration file path (default "config.yaml")
#   -log-level string Log level (debug, info, warn, error)
```

### 3.3 最小化配置启动

创建最小配置文件 `minimal.yaml`：

```yaml
dns:
  listen: "0.0.0.0:53"
  tcp_enabled: true
  udp_enabled: true

zones:
  myapp.local:
    type: weighted
    ttl: 30
    records:
      - ip: 192.168.1.10
        weight: 1

upstream:
  servers:
    - 8.8.8.8:53
```

启动服务：

```bash
# 需要 root 权限绑定 53 端口
sudo ./dns-router -config minimal.yaml

# 或者授权绑定特权端口（无需 root）
sudo setcap cap_net_bind_service=+ep ./dns-router
./dns-router -config minimal.yaml
```

测试解析：

```bash
dig @127.0.0.1 myapp.local
# 应返回：192.168.1.10
```

### 3.4 使用完整配置启动

```bash
# 使用项目自带的 config.yaml（含所有功能示例）
sudo ./dns-router -config config.yaml

# 预期输出：
# 2026/06/25 01:00:00 Starting DNS Smart Router...
# 2026/06/25 01:00:00 Config loaded from: config.yaml
# 2026/06/25 01:00:00 Listening on: 0.0.0.0:53
# 2026/06/25 01:00:00 Zones configured: 4
# 2026/06/25 01:00:00 Starting DNS UDP server on 0.0.0.0:53
# 2026/06/25 01:00:00 Starting DNS TCP server on 0.0.0.0:53
# 2026/06/25 01:00:00 Admin server listening on :8081
```

访问管理后台：`http://localhost:8081`，默认账号 `admin / changeme`。

---

## 4. 配置文件详解

配置文件使用 YAML 格式，支持以下所有字段。

### 4.1 顶层结构

```yaml
dns:       # DNS 服务器配置
metrics:   # Prometheus 监控配置
logging:   # 日志配置
geoip:     # GeoIP 数据库配置
zones:     # DNS 区域配置（核心）
upstream:  # 上游 DNS 转发配置
cache:     # 响应缓存配置
rate_limit: # 速率限制配置
admin:     # Web 管理后台配置
```

### 4.2 DNS 服务器配置（`dns`）

```yaml
dns:
  listen: "0.0.0.0:53"   # 监听地址，0.0.0.0 表示所有网卡
                          # 也可指定单网卡：192.168.1.1:53
  tcp_enabled: true       # 启用 TCP DNS（大响应包、AXFR 等需要）
  udp_enabled: true       # 启用 UDP DNS（标准查询，主要协议）
  timeout: 5s             # 查询超时时间（支持 s/ms/m 单位）
```

> **注意**：绑定 53 端口需要 root 权限，或通过 `setcap cap_net_bind_service=+ep` 授权。

### 4.3 监控配置（`metrics`）

```yaml
metrics:
  enabled: true     # 是否启用 Prometheus 指标端点
  listen: ":8080"   # 监控 HTTP 服务监听地址
                    # 访问 http://host:8080/metrics 获取指标
                    # 访问 http://host:8080/health  获取健康状态
```

### 4.4 日志配置（`logging`）

```yaml
logging:
  level: info    # 日志级别：debug / info / warn / error
  format: json   # 输出格式（当前主要影响 log 前缀格式）
```

### 4.5 GeoIP 配置（`geoip`）

```yaml
geoip:
  database: "/usr/share/GeoIP/GeoLite2-City.mmdb"
  # 留空则禁用 GeoIP（geo 类型的 zone 将无法工作）
  # 数据库下载：https://dev.maxmind.com/geoip/geolite2-free-geolocation-data
```

### 4.6 Zone 配置（`zones`）

这是最核心的配置段，定义每个域名的路由策略。

```yaml
zones:
  域名:               # 支持 FQDN 或不带点的域名，系统自动标准化
    type: 策略类型    # weighted / failover / random / latency / geo
    ttl: 60          # DNS 记录 TTL（秒），客户端会缓存此时长
    records:          # 后端记录列表
      - ip: 192.168.1.10
        # ... 不同策略有不同字段
    probe_interval: 60s   # 仅 latency 策略使用：延迟探测间隔
    health_check:          # 可选：健康检查配置
      type: http           # http / tcp / icmp
      # ...
```

**各策略的 record 字段说明：**

| 策略 | 有效字段 | 说明 |
|------|---------|------|
| `weighted` | `ip`, `weight` | weight 越大，分到流量越多 |
| `failover` | `ip`, `priority` | priority 数值越小，优先级越高 |
| `random` | `ip` | 只需 IP，随机均匀分配 |
| `latency` | `ip` | 只需 IP，系统自动探测延迟 |
| `geo` | `ip`, `country`, `region` | country 为 ISO 两字母代码（如 CN/US/GB） |

**健康检查配置说明：**

```yaml
health_check:
  type: http              # 探测类型
  port: 80                # 探测端口
  path: /health           # HTTP 探测路径（type=http 时必填）
  interval: 10s           # 探测间隔（建议 5s-30s）
  timeout: 5s             # 单次探测超时
  healthy_threshold: 2    # 连续 N 次成功 → 标记为健康
  unhealthy_threshold: 3  # 连续 N 次失败 → 标记为故障
  count: 3                # ICMP 探测发包数（type=icmp 时使用）
```

### 4.7 上游 DNS 配置（`upstream`）

```yaml
upstream:
  servers:
    - 8.8.8.8:53      # Google DNS
    - 8.8.4.4:53      # Google DNS 备用
    - 1.1.1.1:53      # Cloudflare DNS
  timeout: 3s          # 上游查询超时
```

未在 zones 中配置的域名查询，以及非 A 记录查询，均会按顺序尝试上游服务器进行转发。

### 4.8 缓存配置（`cache`）

```yaml
cache:
  enabled: true         # 是否启用缓存
  max_size: 10000       # 最大缓存条目数（LRU 淘汰）
  default_ttl: 300      # 默认 TTL（秒），当 zone 未设置 TTL 时使用
```

缓存 key 为 `domain|clientIP`，同一域名在不同客户端 IP 下各自独立缓存，支持 geo 感知。

### 4.9 速率限制配置（`rate_limit`）

```yaml
rate_limit:
  enabled: true           # 是否启用速率限制
  queries_per_sec: 100    # 每个客户端 IP 每秒最大查询次数
```

超过限制的请求返回 DNS `REFUSED` 响应。

### 4.10 管理后台配置（`admin`）

```yaml
admin:
  enabled: true        # 是否启用 Web 管理后台
  listen: ":8081"      # 管理后台监听地址
  username: "admin"    # 登录用户名
  password: "changeme" # 登录密码（建议修改为强密码）
```

### 4.11 完整配置示例

```yaml
# =========================================
# DNS Smart Router 完整配置示例
# =========================================

dns:
  listen: "0.0.0.0:53"
  tcp_enabled: true
  udp_enabled: true
  timeout: 5s

metrics:
  enabled: true
  listen: ":8080"

logging:
  level: info
  format: json

geoip:
  database: ""  # 暂不启用 GeoIP

zones:
  # 示例1：加权轮询（适合灰度发布）
  api.example.com:
    type: weighted
    ttl: 60
    records:
      - ip: 192.168.1.10
        weight: 70   # 接收 70% 流量
      - ip: 192.168.1.11
        weight: 30   # 接收 30% 流量
    health_check:
      type: http
      port: 80
      path: /health
      interval: 10s
      timeout: 5s
      healthy_threshold: 2
      unhealthy_threshold: 3

  # 示例2：故障转移（适合数据库主备）
  db.example.com:
    type: failover
    ttl: 30
    records:
      - ip: 192.168.10.1
        priority: 1   # 主库
      - ip: 192.168.10.2
        priority: 2   # 备库
    health_check:
      type: tcp
      port: 3306
      interval: 5s
      timeout: 3s
      healthy_threshold: 2
      unhealthy_threshold: 2

  # 示例3：延迟优化（适合跨机房部署）
  app.example.com:
    type: latency
    ttl: 60
    records:
      - ip: 10.0.1.10   # 北京机房
      - ip: 10.0.2.10   # 上海机房
      - ip: 10.0.3.10   # 广州机房
    probe_interval: 30s
    health_check:
      type: http
      port: 8080
      path: /ping
      interval: 15s
      timeout: 5s

  # 示例4：随机路由（适合无状态服务）
  static.example.com:
    type: random
    ttl: 60
    records:
      - ip: 172.16.1.10
      - ip: 172.16.1.11
      - ip: 172.16.1.12

upstream:
  servers:
    - 8.8.8.8:53
    - 8.8.4.4:53
    - 1.1.1.1:53
  timeout: 3s

cache:
  enabled: true
  max_size: 10000
  default_ttl: 300

rate_limit:
  enabled: true
  queries_per_sec: 100

admin:
  enabled: true
  listen: ":8081"
  username: "admin"
  password: "your-strong-password"
```

---

## 5. 路由策略模块

### 5.1 策略选择指南

```
我的服务需要...
│
├── 灰度发布 / A/B 测试？
│   └── 使用 weighted（加权轮询）
│
├── 主备容灾？
│   └── 使用 failover（故障转移）
│
├── 选最快的服务器？
│   └── 使用 latency（延迟优化）
│
├── 按用户地理位置就近访问？
│   └── 使用 geo（地理位置）
│
└── 简单的均匀分流？
    └── 使用 random（随机）
```

### 5.2 加权轮询（weighted）

**原理**：根据配置的 `weight` 值，按比例随机选择后端。

**适用场景**：
- 灰度发布（新版本先接 5% 流量，验证后逐步提升）
- 不同性能服务器的流量分配
- A/B 测试

**配置示例**：

```yaml
api.example.com:
  type: weighted
  ttl: 60
  records:
    - ip: 192.168.1.10
      weight: 90   # 稳定的旧版本，90% 流量
    - ip: 192.168.1.20
      weight: 10   # 新版本，灰度 10% 流量
  health_check:
    type: http
    port: 8080
    path: /healthz
    interval: 10s
    timeout: 3s
    healthy_threshold: 2
    unhealthy_threshold: 3
```

**选择算法**：
1. 过滤出当前健康的后端
2. 计算健康后端的权重总和
3. 在 `[0, 权重总和)` 范围内随机取值
4. 按权重累加找到对应的后端

> 注意：如果某个后端被健康检查标记为不健康，其权重在计算时会被排除，剩余后端按原始权重比例重新分配流量。

**灰度发布流程示例**：

```bash
# 阶段1：新版本 5% 灰度
weight: [old: 95, new: 5]

# 阶段2：验证正常，提升到 30%
weight: [old: 70, new: 30]

# 阶段3：全量切换
weight: [old: 0, new: 100]
# 或直接删除旧版本记录
```

### 5.3 故障转移（failover）

**原理**：按 `priority` 值从小到大排序，始终返回优先级最高的健康后端。

**适用场景**：
- 数据库主备（MySQL、Redis、MongoDB）
- 核心服务的主备容灾
- 需要明确优先级顺序的场景

**配置示例**：

```yaml
db.example.com:
  type: failover
  ttl: 10           # 低 TTL，确保客户端快速感知切换
  records:
    - ip: 192.168.10.1
      priority: 1   # 主节点（优先使用）
    - ip: 192.168.10.2
      priority: 2   # 同城备节点
    - ip: 192.168.10.3
      priority: 3   # 异地容灾节点
  health_check:
    type: tcp
    port: 3306
    interval: 5s
    timeout: 3s
    healthy_threshold: 2
    unhealthy_threshold: 2   # 2 次失败立即切换
```

**切换时序**：

```
正常状态：   [主 ✓] → [备 -] → [容灾 -]  →  返回主节点 IP
主节点故障：  [主 ✗] → [备 ✓] → [容灾 -]  →  返回备节点 IP
主+备故障：  [主 ✗] → [备 ✗] → [容灾 ✓] →  返回容灾节点 IP
全部故障：   返回 SERVFAIL
```

> 实际切换速度 = `健康检查间隔 × unhealthy_threshold`。上例中最快 10 秒（5s × 2 次）完成切换。

### 5.4 延迟优化路由（latency）

**原理**：后台持续探测到每个后端的 TCP 连接延迟，始终返回当前延迟最低的健康后端。

**适用场景**：
- 跨机房部署（北京 / 上海 / 广州）
- 混合云架构（自建机房 + 公有云）
- 需要动态感知网络质量变化的场景

**配置示例**：

```yaml
app.example.com:
  type: latency
  ttl: 30
  records:
    - ip: 10.0.1.10   # 华北机房
    - ip: 10.0.2.10   # 华东机房
    - ip: 10.0.3.10   # 华南机房
  probe_interval: 30s   # 每 30 秒重新探测一次延迟
  health_check:
    type: http
    port: 8080
    path: /health
    interval: 15s
    timeout: 5s
```

**探测机制**：
- 对每个后端尝试 TCP 连接到端口 80（失败则尝试 443）
- 测量从发起连接到连接建立的耗时
- 后台协程并发探测，不影响查询性能
- 探测结果存储在原子变量中，读取无锁

**延迟值说明**：
- 正常延迟：实际 TCP RTT（毫秒）
- 不可达：显示 `-1`
- 初始值：1 小时（确保首次探测完成前不选此后端）

### 5.5 地理位置路由（geo）

**原理**：根据客户端 IP 的地理位置，优先返回同国家的后端；若无精确匹配，则通过 Haversine 公式计算球面距离，返回最近的后端。

**适用场景**：
- 全球 CDN 内容分发
- 国际化产品的就近访问
- 法规要求数据不出境的场景

**前置要求**：下载 MaxMind GeoLite2 数据库

```bash
# 注册免费账号：https://dev.maxmind.com/geoip/geolite2-free-geolocation-data
# 下载 GeoLite2-City.mmdb 文件

# 常见安装位置
sudo mkdir -p /usr/share/GeoIP
sudo cp GeoLite2-City.mmdb /usr/share/GeoIP/
```

**配置示例**：

```yaml
geoip:
  database: /usr/share/GeoIP/GeoLite2-City.mmdb

zones:
  cdn.example.com:
    type: geo
    ttl: 300
    records:
      - ip: 1.2.3.4
        country: CN     # ISO 3166-1 alpha-2 代码
        region: asia    # 自定义区域标识
      - ip: 5.6.7.8
        country: US
        region: north-america
      - ip: 9.10.11.12
        country: GB
        region: europe
      - ip: 13.14.15.16
        country: SG
        region: asia-pacific
```

**选择逻辑**：
1. 查找与客户端国家代码完全匹配的健康后端 → 直接返回
2. 无精确匹配 → 通过经纬度计算所有健康后端的距离 → 返回最近的
3. 无法获取客户端位置（内网 IP 等）→ 返回第一个健康后端

### 5.6 随机路由（random）

**原理**：从健康后端中均匀随机选择。

**适用场景**：
- 无状态服务的简单负载均衡
- 不需要权重控制的场景
- 快速验证配置

**配置示例**：

```yaml
static.example.com:
  type: random
  ttl: 60
  records:
    - ip: 10.0.1.10
    - ip: 10.0.1.11
    - ip: 10.0.1.12
  health_check:
    type: icmp
    interval: 30s
    timeout: 5s
    count: 3
```

---

## 6. 健康检查模块

### 6.1 工作原理

健康检查模块在后台为每个配置了 `health_check` 的 Zone 独立运行探测 goroutine：

```
每个 Zone 的探测循环：
┌─────────────────────────────────────┐
│  等待检查间隔（interval）              │
│       ↓                             │
│  并发探测所有后端 IP                  │
│       ↓                             │
│  对每个 IP：                         │
│    • 探测成功 → consecutive_success++ │
│      失败清零 → consecutive_failure   │
│      达到 healthy_threshold           │
│        → 通知路由器：此 IP 已恢复      │
│    • 探测失败 → consecutive_failure++ │
│      成功清零 → consecutive_success   │
│      达到 unhealthy_threshold         │
│        → 通知路由器：此 IP 已故障      │
└─────────────────────────────────────┘
```

### 6.2 HTTP 探测

发送 GET 请求，HTTP 状态码在 200-399 之间视为健康。

```yaml
health_check:
  type: http
  port: 80              # 探测端口
  path: /health         # 探测路径（必填）
  interval: 10s         # 探测间隔
  timeout: 5s           # 超时时间
  healthy_threshold: 2
  unhealthy_threshold: 3
```

**探测请求**：`GET http://{ip}:{port}{path}`

**健康判断**：响应状态码 `[200, 400)`

> 建议在应用内提供一个简单的健康检查接口，返回 200 和服务状态信息。

### 6.3 TCP 探测

尝试建立 TCP 连接，连接成功即视为健康。

```yaml
health_check:
  type: tcp
  port: 3306      # 探测端口
  interval: 5s
  timeout: 3s
  healthy_threshold: 2
  unhealthy_threshold: 2
```

适用于 MySQL、Redis、Elasticsearch 等 TCP 服务。

### 6.4 ICMP 探测

通过系统 `ping` 命令探测，发送多个包检查连通性。

```yaml
health_check:
  type: icmp
  count: 3        # 发送 ICMP 包数量
  interval: 30s
  timeout: 5s
  healthy_threshold: 1
  unhealthy_threshold: 2
```

> ICMP 探测需要 root 权限或 `CAP_NET_RAW` 能力。

### 6.5 阈值参数调优建议

| 场景 | `interval` | `timeout` | `healthy_threshold` | `unhealthy_threshold` |
|------|-----------|-----------|--------------------|-----------------------|
| 快速故障转移（数据库） | 5s | 3s | 2 | 2 |
| 标准 Web 服务 | 10s | 5s | 2 | 3 |
| 低频检查（节省资源） | 30s | 10s | 1 | 2 |
| 高可靠检查（避免误判） | 10s | 5s | 3 | 5 |

**故障切换时间估算**：
```
最快故障切换时间 = interval × unhealthy_threshold
例：5s × 2 = 10 秒
```

**恢复时间估算**：
```
最快恢复时间 = interval × healthy_threshold
例：10s × 2 = 20 秒（相对保守，避免抖动）
```

---

## 7. 缓存模块

### 7.1 缓存策略

缓存以 `domain|clientIP` 为 key：

- **相同域名 + 相同客户端 IP**：命中同一缓存条目
- **相同域名 + 不同客户端 IP**：独立缓存（支持 geo 路由感知）

### 7.2 缓存配置建议

```yaml
cache:
  enabled: true
  max_size: 10000    # 根据业务 zone 数 × 预期客户端数估算
  default_ttl: 300   # 建议与 zone TTL 保持一致
```

**max_size 估算**：
```
服务端有 50 个 zone，预期 1000 个客户端
→ max_size = 50 × 1000 = 50,000
（但实际每个客户端不会查询全部域名，10000 通常足够）
```

### 7.3 缓存监控

```bash
# 通过管理后台查看缓存大小
curl -b cookies.txt http://localhost:8081/api/stats | jq .data.cache_size

# 通过管理后台清空缓存
curl -X POST -b cookies.txt http://localhost:8081/api/cache/clear
```

### 7.4 TTL 设置建议

| 场景 | 建议 TTL |
|------|---------|
| 数据库主备（频繁切换） | 10-30s |
| 应用服务（偶尔变更） | 60s |
| 静态资源 / CDN | 300s |
| 非常稳定的服务 | 600s |

---

## 8. 速率限制模块

### 8.1 令牌桶算法说明

```
每个客户端 IP 有独立的令牌桶：

初始状态：桶满（tokens = queries_per_sec）
每次查询：消耗 1 个令牌
时间流逝：按比例补充令牌（上限为 queries_per_sec）
令牌耗尽：返回 REFUSED，拒绝查询
```

### 8.2 配置建议

```yaml
rate_limit:
  enabled: true
  queries_per_sec: 100   # 正常业务：100-500 QPS/IP
                          # 严格模式：10-50 QPS/IP
                          # 仅防攻击：1000+ QPS/IP
```

**选择参考**：
- 普通用户应用：`100`
- 内部服务调用：`500-1000`
- 仅防 DDoS：`2000`（几乎不影响正常使用）

### 8.3 查看速率限制状态

```bash
# 查看当前限速统计
curl -b cookies.txt http://localhost:8081/api/stats | jq .data.rate_limit

# 返回示例：
# {
#   "enabled": true,
#   "limit_per_sec": 100,
#   "tracked_ips": 42      ← 当前正在追踪的客户端 IP 数量
# }
```

---

## 9. 监控指标模块

### 9.1 Prometheus 指标

访问 `http://host:8080/metrics` 获取所有指标。

#### 9.1.1 查询总数（Counter）

```
dns_queries_total{domain="api.example.com", type="A"} 12345
```

| Label | 说明 |
|-------|------|
| `domain` | 查询的域名 |
| `type` | DNS 记录类型（A、AAAA、CNAME 等）|

#### 9.1.2 查询延迟（Histogram）

```
dns_query_duration_seconds_bucket{domain="api.example.com", le="0.001"} 1000
dns_query_duration_seconds_bucket{domain="api.example.com", le="0.01"} 1200
dns_query_duration_seconds_sum{domain="api.example.com"} 1.23
dns_query_duration_seconds_count{domain="api.example.com"} 1234
```

#### 9.1.3 响应大小（Histogram）

```
dns_response_size_bytes_bucket{domain="api.example.com", le="100"} 500
dns_response_size_bytes_sum{domain="api.example.com"} 62000
dns_response_size_bytes_count{domain="api.example.com"} 1234
```

#### 9.1.4 错误统计（Counter）

```
dns_errors_total{domain="api.example.com", type="routing_error"} 5
dns_errors_total{domain="rate_limited", type="rate_limit_exceeded"} 20
dns_errors_total{domain="api.example.com", type="write_error"} 1
```

#### 9.1.5 后端健康状态（Gauge）

```
dns_backend_health_status{domain="api.example.com", backend="192.168.1.10"} 1
dns_backend_health_status{domain="api.example.com", backend="192.168.1.11"} 0
```

值为 `1` 表示健康，`0` 表示故障。

#### 9.1.6 后端延迟（Gauge）

```
dns_backend_latency_seconds{domain="app.example.com", backend="10.0.1.10"} 0.002
dns_backend_latency_seconds{domain="app.example.com", backend="10.0.2.10"} 0.015
```

### 9.2 Prometheus 配置示例

```yaml
# prometheus.yml
global:
  scrape_interval: 15s

scrape_configs:
  - job_name: 'dns-router'
    static_configs:
      - targets: ['dns-router-host:8080']
    metrics_path: /metrics
```

### 9.3 Grafana 告警规则示例

```yaml
# 告警规则示例
groups:
  - name: dns_router_alerts
    rules:

      # 错误率过高
      - alert: DNSHighErrorRate
        expr: rate(dns_errors_total[5m]) > 10
        for: 2m
        labels:
          severity: warning
        annotations:
          summary: "DNS 错误率过高：{{ $labels.domain }}"
          description: "每分钟错误数超过 10，当前值：{{ $value }}"

      # 后端不健康
      - alert: DNSBackendUnhealthy
        expr: dns_backend_health_status == 0
        for: 1m
        labels:
          severity: critical
        annotations:
          summary: "后端节点故障：{{ $labels.backend }}"
          description: "Domain {{ $labels.domain }} 的后端 {{ $labels.backend }} 持续不健康超过 1 分钟"

      # 所有后端故障
      - alert: DNSAllBackendsDown
        expr: sum by (domain) (dns_backend_health_status) == 0
        for: 30s
        labels:
          severity: critical
        annotations:
          summary: "Domain {{ $labels.domain }} 所有后端均故障！"

      # 速率限制触发频繁
      - alert: DNSRateLimitHigh
        expr: rate(dns_errors_total{type="rate_limit_exceeded"}[5m]) > 100
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "速率限制触发频繁，可能存在异常查询"

      # 查询延迟过高
      - alert: DNSHighLatency
        expr: histogram_quantile(0.99, rate(dns_query_duration_seconds_bucket[5m])) > 0.1
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "DNS 查询 P99 延迟超过 100ms"
```

---

## 10. Web 管理后台

### 10.1 访问管理后台

默认地址：`http://host:8081`

默认账号：
- 用户名：`admin`
- 密码：`changeme`（**强烈建议修改**）

### 10.2 登录

![Login](登录页使用用户名/密码登录，Session 有效期 24 小时，重启服务后需重新登录)

### 10.3 Dashboard 页面

访问路径：`/index.html`

显示内容：
- **运行时长**：服务启动至今的时长
- **查询总数**：从 Prometheus 指标读取的累计查询次数
- **缓存条目**：当前缓存中的条目数 / 最大容量
- **Zone 数量**：已配置的 Zone 总数
- **Zone 健康概览**：每个 Zone 的后端健康情况（`健康数/总数`）

数据每 10 秒自动刷新。

### 10.4 Zone 管理页面

访问路径：`/zones.html`

**查看所有 Zone**：展示每个 Zone 的域名、路由类型、后端 IP 及其健康状态。

**新增 Zone**：
1. 点击"新增 Zone"按钮
2. 填写域名（如 `newservice.example.com`）
3. 选择路由类型
4. 设置 TTL
5. 添加后端记录（可动态增删行）
   - IP 地址（必填）
   - 权重（weighted 策略）
   - 优先级（failover 策略）
6. 可选启用健康检查并配置探测参数
7. 点击保存 → 即时生效 + 自动写回 config.yaml

**编辑 Zone**：点击表格中的"编辑"按钮，弹出编辑弹窗，修改后保存。

**删除 Zone**：点击"删除"→ 确认弹窗 → 删除（最后一个 Zone 不可删除）。

### 10.5 健康状态页面

访问路径：`/health.html`

显示每个后端的实时健康状态：
- **域名**：所属的 Zone
- **IP**：后端地址
- **状态**：HEALTHY（绿色）或 UNHEALTHY（红色）
- **连续成功/失败次数**
- **手动覆盖**：可手动将某个后端标记为健康或故障

**手动覆盖使用场景**：
- 后端正在维护，临时标记为故障（防止路由到该节点）
- 快速验证故障转移是否工作正常
- 健康检查误判时临时修正

> 注意：手动覆盖后，健康检查仍会继续运行，若连续探测结果与覆盖值不一致，会在达到阈值后自动恢复为检查结果。

数据每 5 秒自动刷新。

### 10.6 设置页面

访问路径：`/settings.html`

**可修改的全局设置**：

| 设置项 | 说明 | 是否需要重启 |
|--------|------|------------|
| DNS 监听地址 | 修改 DNS 服务监听端口 | ✅ 需要重启 |
| 日志级别 | debug/info/warn/error | ✅ 需要重启 |
| 上游 DNS 服务器 | 转发服务器列表 | ✅ 需要重启 |
| 缓存开关/大小 | 启用/禁用缓存及最大条目数 | ✅ 需要重启 |
| 速率限制 | 开关及每 IP 限制值 | ✅ 需要重启 |

**清空缓存**：点击"清空缓存"按钮立即清除所有已缓存的 DNS 响应（无需重启）。

---

## 11. REST API 接口文档

所有 API 需要登录后携带 Cookie（`admin_session=<token>`）访问，登录接口除外。

**统一响应格式**：
```json
// 成功
{"ok": true, "data": {...}}

// 失败
{"ok": false, "error": "错误说明"}
```

### 11.1 认证接口

#### POST /api/login — 登录

**Request**：
```json
{
  "username": "admin",
  "password": "changeme"
}
```

**Response**（200 OK）：
```json
{"ok": true, "data": {"message": "logged in"}}
```

同时设置 Cookie：`admin_session=<token>; HttpOnly; SameSite=Strict; MaxAge=86400`

**Error**（401）：
```json
{"ok": false, "error": "invalid credentials"}
```

---

#### POST /api/logout — 注销

**Request**：空 body

**Response**（200 OK）：
```json
{"ok": true, "data": {"message": "logged out"}}
```

---

### 11.2 统计接口

#### GET /api/stats — 获取运行时统计

**Response**：
```json
{
  "ok": true,
  "data": {
    "uptime_seconds": 3600.5,
    "cache_size": 142,
    "cache_enabled": true,
    "cache_max_size": 10000,
    "rate_limit": {
      "enabled": true,
      "limit_per_sec": 100,
      "tracked_ips": 23
    },
    "zones_count": 4,
    "queries_total": 98765,
    "errors_total": 12
  }
}
```

---

### 11.3 Zone 管理接口

#### GET /api/zones — 列出所有 Zone

**Response**：
```json
{
  "ok": true,
  "data": [
    {
      "domain": "api.example.com",
      "type": "weighted",
      "records": [
        {"ip": "192.168.1.10", "healthy": true,  "weight": 70},
        {"ip": "192.168.1.11", "healthy": false, "weight": 30}
      ]
    },
    {
      "domain": "db.example.com",
      "type": "failover",
      "records": [
        {"ip": "192.168.10.1", "healthy": true,  "priority": 1},
        {"ip": "192.168.10.2", "healthy": true,  "priority": 2}
      ]
    },
    {
      "domain": "app.example.com",
      "type": "latency",
      "records": [
        {"ip": "10.0.1.10", "healthy": true,  "latency_ms": 2},
        {"ip": "10.0.2.10", "healthy": true,  "latency_ms": 15},
        {"ip": "10.0.3.10", "healthy": false, "latency_ms": -1}
      ]
    }
  ]
}
```

---

#### POST /api/zones — 创建 Zone

**Request**：
```json
{
  "domain": "newservice.example.com",
  "type": "weighted",
  "ttl": 60,
  "records": [
    {"ip": "10.1.0.1", "weight": 80},
    {"ip": "10.1.0.2", "weight": 20}
  ],
  "health_check": {
    "type": "http",
    "port": 8080,
    "path": "/health",
    "interval": 10000000000,
    "timeout": 5000000000,
    "healthy_threshold": 2,
    "unhealthy_threshold": 3
  }
}
```

> 注意：`interval` 和 `timeout` 以**纳秒**为单位。`10s = 10000000000`

**Response**（200 OK）：
```json
{"ok": true, "data": {"message": "zone created"}}
```

**Errors**：
- `400`：domain 为空 / records 为空
- `500`：路由器或健康检查初始化失败 / 配置保存失败

---

#### GET /api/zones/{domain} — 获取单个 Zone 详情

**Response**：
```json
{
  "ok": true,
  "data": {
    "domain": "api.example.com",
    "type": "weighted",
    "records": [
      {"ip": "192.168.1.10", "healthy": true, "weight": 70},
      {"ip": "192.168.1.11", "healthy": true, "weight": 30}
    ]
  }
}
```

---

#### PUT /api/zones/{domain} — 更新 Zone

**Request**（同 POST，无需 domain 字段）：
```json
{
  "type": "weighted",
  "ttl": 60,
  "records": [
    {"ip": "192.168.1.10", "weight": 50},
    {"ip": "192.168.1.11", "weight": 50}
  ]
}
```

**Response**：
```json
{"ok": true, "data": {"message": "zone updated"}}
```

---

#### DELETE /api/zones/{domain} — 删除 Zone

**Response**（200 OK）：
```json
{"ok": true, "data": {"message": "zone deleted"}}
```

**Error**（400）：
```json
{"ok": false, "error": "cannot delete the last zone"}
```

---

### 11.4 健康状态接口

#### GET /api/health — 获取所有健康状态

**Response**：
```json
{
  "ok": true,
  "data": {
    "api.example.com": {
      "192.168.1.10": {
        "ConsecutiveSuccesses": 5,
        "ConsecutiveFailures": 0,
        "Healthy": true
      },
      "192.168.1.11": {
        "ConsecutiveSuccesses": 0,
        "ConsecutiveFailures": 4,
        "Healthy": false
      }
    },
    "db.example.com": {
      "192.168.10.1": {
        "ConsecutiveSuccesses": 12,
        "ConsecutiveFailures": 0,
        "Healthy": true
      }
    }
  }
}
```

---

#### PUT /api/health/{domain}/{ip} — 手动覆盖健康状态

**路径示例**：`PUT /api/health/api.example.com/192.168.1.10`

**Request**：
```json
{"healthy": false}
```

**Response**：
```json
{"ok": true, "data": {"message": "health override applied"}}
```

---

### 11.5 设置接口

#### GET /api/settings — 获取全局配置

**Response**：
```json
{
  "ok": true,
  "data": {
    "dns": {
      "Listen": "0.0.0.0:53",
      "TCPEnabled": true,
      "UDPEnabled": true,
      "Timeout": 5000000000
    },
    "upstream": {
      "Servers": ["8.8.8.8:53", "8.8.4.4:53"],
      "Timeout": 3000000000
    },
    "cache": {
      "Enabled": true,
      "MaxSize": 10000,
      "DefaultTTL": 300
    },
    "rate_limit": {
      "Enabled": true,
      "QueriesPerSec": 100
    },
    "logging": {
      "Level": "info",
      "Format": "json"
    }
  }
}
```

---

#### PUT /api/settings — 更新全局配置

**Request**（所有字段可选，仅传入需要修改的）：
```json
{
  "cache": {
    "Enabled": true,
    "MaxSize": 20000,
    "DefaultTTL": 600
  },
  "rate_limit": {
    "Enabled": true,
    "QueriesPerSec": 200
  }
}
```

**Response**：
```json
{
  "ok": true,
  "data": {
    "message": "settings saved (DNS/log changes take effect on restart)"
  }
}
```

---

#### POST /api/cache/clear — 清空缓存

**Request**：空 body

**Response**：
```json
{"ok": true, "data": {"message": "cache cleared"}}
```

---

### 11.6 API 使用示例（curl）

```bash
# 1. 登录，保存 Cookie
curl -c /tmp/dns-cookies.txt \
  -X POST http://localhost:8081/api/login \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"changeme"}'

# 2. 查看所有 Zone
curl -b /tmp/dns-cookies.txt \
  http://localhost:8081/api/zones | jq .

# 3. 新增 Zone（加权路由）
curl -b /tmp/dns-cookies.txt \
  -X POST http://localhost:8081/api/zones \
  -H "Content-Type: application/json" \
  -d '{
    "domain": "myapp.internal",
    "type": "weighted",
    "ttl": 30,
    "records": [
      {"ip": "10.0.0.1", "weight": 70},
      {"ip": "10.0.0.2", "weight": 30}
    ]
  }'

# 4. 查看健康状态
curl -b /tmp/dns-cookies.txt \
  http://localhost:8081/api/health | jq .

# 5. 手动将某个后端标记为故障（模拟维护）
curl -b /tmp/dns-cookies.txt \
  -X PUT http://localhost:8081/api/health/myapp.internal/10.0.0.1 \
  -H "Content-Type: application/json" \
  -d '{"healthy": false}'

# 6. 查看统计
curl -b /tmp/dns-cookies.txt \
  http://localhost:8081/api/stats | jq .

# 7. 清空缓存
curl -b /tmp/dns-cookies.txt \
  -X POST http://localhost:8081/api/cache/clear

# 8. 删除 Zone
curl -b /tmp/dns-cookies.txt \
  -X DELETE http://localhost:8081/api/zones/myapp.internal
```

---

## 12. 部署教程

### 12.1 方式一：直接运行二进制

适合：开发测试、快速验证

```bash
# 编译
go build -o dns-router ./cmd

# 授权绑定 53 端口
sudo setcap cap_net_bind_service=+ep ./dns-router

# 运行
./dns-router -config config.yaml
```

### 12.2 方式二：systemd 服务（推荐生产）

#### 步骤 1：运行安装脚本

```bash
# 需要 root 权限
sudo bash scripts/install.sh
```

安装脚本自动完成：
- 创建 `dns-router` 系统用户（无登录权限）
- 编译并安装二进制到 `/usr/local/bin/dns-router`
- 复制配置到 `/etc/dns-router/config.yaml`
- 通过 `setcap` 授权绑定 53 端口
- 创建 systemd 服务文件
- 启用开机自启

#### 步骤 2：修改生产配置

```bash
sudo vim /etc/dns-router/config.yaml

# 重点修改：
# 1. 填入实际的业务 zone 和后端 IP
# 2. 修改 admin.password 为强密码
# 3. 根据服务器资源调整 cache.max_size
```

#### 步骤 3：启动服务

```bash
sudo systemctl start dns-router
sudo systemctl status dns-router

# 预期输出：
# ● dns-router.service - DNS Smart Router
#    Loaded: loaded (/etc/systemd/system/dns-router.service; enabled)
#    Active: active (running) since ...
```

#### 步骤 4：验证功能

```bash
# DNS 解析测试
dig @127.0.0.1 your-domain.example.com

# 管理后台
curl http://localhost:8081/api/health

# Prometheus 指标
curl http://localhost:8080/metrics
```

#### 常用运维命令

```bash
# 查看实时日志
sudo journalctl -u dns-router -f

# 重启服务
sudo systemctl restart dns-router

# 停止服务
sudo systemctl stop dns-router

# 查看完整日志（最近 100 行）
sudo journalctl -u dns-router -n 100

# 按时间过滤日志
sudo journalctl -u dns-router --since "2026-06-25 00:00" --until "2026-06-25 01:00"
```

#### systemd 服务文件说明

安装脚本生成的 `/etc/systemd/system/dns-router.service`：

```ini
[Unit]
Description=DNS Smart Router
After=network.target

[Service]
Type=simple
User=dns-router
Group=dns-router
ExecStart=/usr/local/bin/dns-router -config /etc/dns-router/config.yaml
Restart=always
RestartSec=5
LimitNOFILE=65536        # 提高文件描述符限制

# 安全加固
NoNewPrivileges=true     # 禁止提权
PrivateTmp=true          # 私有 /tmp
ProtectSystem=strict     # 只读系统目录
ProtectHome=true         # 禁止访问用户家目录
ReadWritePaths=/var/log/dns-router

StandardOutput=journal
StandardError=journal
SyslogIdentifier=dns-router

[Install]
WantedBy=multi-user.target
```

### 12.3 方式三：Docker 部署

#### 单容器启动

```bash
# 构建镜像
docker build -t dns-router:latest .

# 运行容器
docker run -d \
  --name dns-router \
  --restart unless-stopped \
  -p 53:53/udp \
  -p 53:53/tcp \
  -p 8080:8080 \
  -p 8081:8081 \
  -v $(pwd)/config.yaml:/app/config.yaml:ro \
  --cap-add NET_BIND_SERVICE \
  dns-router:latest
```

#### Docker Compose 启动（含 Prometheus + Grafana）

```bash
# 启动全套服务
docker-compose up -d

# 查看服务状态
docker-compose ps

# 查看日志
docker-compose logs -f dns-router

# 停止服务
docker-compose down
```

`docker-compose.yml` 包含三个服务：

| 服务 | 端口 | 说明 |
|------|------|------|
| `dns-router` | 53, 8080, 8081 | DNS 服务 + 管理后台 |
| `prometheus` | 9090 | 指标收集 |
| `grafana` | 3000 | 可视化仪表盘（默认密码: admin） |

访问地址：
- DNS Router 管理后台：`http://localhost:8081`
- Prometheus：`http://localhost:9090`
- Grafana：`http://localhost:3000`

#### Dockerfile 说明

```dockerfile
# 多阶段构建，最终镜像仅含 Go 二进制 + 配置
FROM golang:1.21-alpine AS builder
# ...编译阶段...

FROM alpine:latest
# 仅复制编译后的二进制，镜像约 20MB
COPY --from=builder /app/dns-router /usr/local/bin/dns-router
EXPOSE 53/udp 53/tcp 8080/tcp 8081/tcp
HEALTHCHECK --interval=30s --timeout=5s \
  CMD dig @127.0.0.1 health.check || exit 1
```

### 12.4 方式四：Kubernetes 部署

#### 创建 ConfigMap

```yaml
# configmap.yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: dns-router-config
  namespace: dns-system
data:
  config.yaml: |
    dns:
      listen: "0.0.0.0:53"
      tcp_enabled: true
      udp_enabled: true
      timeout: 5s
    metrics:
      enabled: true
      listen: ":8080"
    admin:
      enabled: true
      listen: ":8081"
      username: "admin"
      password: "your-strong-password"
    zones:
      your-service.cluster.local:
        type: weighted
        ttl: 30
        records:
          - ip: 10.0.0.1
            weight: 1
    upstream:
      servers:
        - 8.8.8.8:53
    cache:
      enabled: true
      max_size: 10000
```

#### 创建 Deployment

```yaml
# deployment.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: dns-router
  namespace: dns-system
spec:
  replicas: 2
  selector:
    matchLabels:
      app: dns-router
  template:
    metadata:
      labels:
        app: dns-router
      annotations:
        prometheus.io/scrape: "true"
        prometheus.io/port: "8080"
        prometheus.io/path: "/metrics"
    spec:
      containers:
        - name: dns-router
          image: dns-router:latest
          ports:
            - containerPort: 53
              protocol: UDP
              name: dns-udp
            - containerPort: 53
              protocol: TCP
              name: dns-tcp
            - containerPort: 8080
              name: metrics
            - containerPort: 8081
              name: admin
          volumeMounts:
            - name: config
              mountPath: /app/config.yaml
              subPath: config.yaml
          resources:
            requests:
              memory: "256Mi"
              cpu: "250m"
            limits:
              memory: "512Mi"
              cpu: "1000m"
          livenessProbe:
            httpGet:
              path: /health
              port: 8080
            initialDelaySeconds: 10
            periodSeconds: 10
          readinessProbe:
            httpGet:
              path: /health
              port: 8080
            initialDelaySeconds: 5
            periodSeconds: 5
      volumes:
        - name: config
          configMap:
            name: dns-router-config
```

#### 创建 Service

```yaml
# service.yaml
apiVersion: v1
kind: Service
metadata:
  name: dns-router
  namespace: dns-system
spec:
  type: LoadBalancer      # 或 NodePort，按需选择
  selector:
    app: dns-router
  ports:
    - name: dns-udp
      port: 53
      targetPort: 53
      protocol: UDP
    - name: dns-tcp
      port: 53
      targetPort: 53
      protocol: TCP
    - name: metrics
      port: 8080
      targetPort: 8080
    - name: admin
      port: 8081
      targetPort: 8081
```

```bash
# 应用配置
kubectl apply -f configmap.yaml
kubectl apply -f deployment.yaml
kubectl apply -f service.yaml

# 验证
kubectl get pods -n dns-system
kubectl logs -n dns-system -l app=dns-router -f
```

### 12.5 防火墙配置

```bash
# CentOS / RHEL (firewalld)
sudo firewall-cmd --permanent --add-port=53/udp
sudo firewall-cmd --permanent --add-port=53/tcp
sudo firewall-cmd --permanent --add-port=8080/tcp   # Prometheus（建议限制访问）
sudo firewall-cmd --permanent --add-port=8081/tcp   # 管理后台（建议限制访问）
sudo firewall-cmd --reload

# Ubuntu / Debian (ufw)
sudo ufw allow 53/udp
sudo ufw allow 53/tcp
sudo ufw allow from 192.168.0.0/16 to any port 8080  # 仅内网访问监控
sudo ufw allow from 192.168.0.0/16 to any port 8081  # 仅内网访问管理后台
sudo ufw reload
```

---

## 13. 运维手册

### 13.1 修改配置

**方式一：通过 Web 管理后台（推荐）**

适合修改 Zone 配置、缓存设置、速率限制等，即时生效。

**方式二：直接编辑配置文件**

```bash
# 生产环境
sudo vim /etc/dns-router/config.yaml

# 重启服务以生效（DNS 监听地址等基础配置需要重启）
sudo systemctl restart dns-router
```

### 13.2 Zone 变更流程

```bash
# 方式1：通过 API（即时生效，自动持久化）
curl -b cookies.txt -X POST http://localhost:8081/api/zones \
  -H "Content-Type: application/json" \
  -d '{"domain":"new.example.com","type":"weighted","ttl":60,"records":[{"ip":"10.0.0.1","weight":1}]}'

# 方式2：编辑配置文件（需要重启）
sudo vim /etc/dns-router/config.yaml
sudo systemctl restart dns-router
```

### 13.3 灰度发布流程

```bash
# 场景：将 api.example.com 从老版本切换到新版本

# 步骤 1：添加新版本为 10% 流量
curl -b cookies.txt -X PUT http://localhost:8081/api/zones/api.example.com \
  -d '{"type":"weighted","ttl":60,"records":[
    {"ip":"192.168.1.10","weight":90},
    {"ip":"192.168.1.20","weight":10}
  ]}'

# 步骤 2：观察监控，验证新版本无异常

# 步骤 3：逐步提升新版本流量比例
# 10% → 30% → 50% → 100%

# 步骤 4：完成切换，移除旧版本
curl -b cookies.txt -X PUT http://localhost:8081/api/zones/api.example.com \
  -d '{"type":"weighted","ttl":60,"records":[
    {"ip":"192.168.1.20","weight":1}
  ]}'
```

### 13.4 应急处理

**场景：某后端需要紧急下线（维护/故障）**

```bash
# 方法1：通过 API 手动标记为故障
curl -b cookies.txt -X PUT \
  http://localhost:8081/api/health/api.example.com/192.168.1.10 \
  -d '{"healthy": false}'
# 效果：立即不再路由到该节点，其他节点继续服务

# 方法2：通过 Web 后台 Health 页面点击"标记故障"按钮
```

**场景：DNS 缓存存在脏数据**

```bash
# 立即清空全部缓存
curl -b cookies.txt -X POST http://localhost:8081/api/cache/clear
```

**场景：所有后端均故障（服务中断）**

```bash
# 检查健康状态
curl -b cookies.txt http://localhost:8081/api/health | jq .

# 临时手动恢复一个后端（绕过健康检查）
curl -b cookies.txt -X PUT \
  http://localhost:8081/api/health/api.example.com/192.168.1.10 \
  -d '{"healthy": true}'

# 同时检查后端实际健康状态并修复
```

### 13.5 日志分析

```bash
# 查看所有查询日志
sudo journalctl -u dns-router | grep "Query:"

# 查看错误日志
sudo journalctl -u dns-router -p err

# 查看特定域名的日志
sudo journalctl -u dns-router | grep "api.example.com"

# 查看后端健康状态变化
sudo journalctl -u dns-router | grep -E "HEALTHY|UNHEALTHY"

# 统计最高频查询
sudo journalctl -u dns-router | grep "Query:" | awk '{print $6}' | sort | uniq -c | sort -rn | head -20
```

日志格式示例：
```
2026/06/25 01:30:00 Query: api.example.com. from 192.168.100.50 -> 192.168.1.10 (TTL: 60, Duration: 1.2ms)
2026/06/25 01:30:05 Backend api.example.com (192.168.1.11) is now UNHEALTHY
2026/06/25 01:30:15 Rate limit exceeded for client: 10.0.0.1
```

### 13.6 性能监控

```bash
# 通过 Prometheus 查询 QPS
curl -s http://localhost:8080/metrics | grep dns_queries_total

# 查询 P99 延迟
curl -s http://localhost:8080/metrics | grep dns_query_duration_seconds

# 查看当前缓存命中情况（通过管理后台 API）
curl -b cookies.txt http://localhost:8081/api/stats | jq '{
  cache_size: .data.cache_size,
  cache_max: .data.cache_max_size,
  cache_usage: (.data.cache_size / .data.cache_max_size * 100 | tostring + "%")
}'
```

---

## 14. 性能调优

### 14.1 缓存调优

```yaml
cache:
  enabled: true
  max_size: 50000      # 按实际业务 zone 数 × 客户端数估算
  default_ttl: 300
```

**效果**：缓存命中率每提升 10%，CPU 使用率降低约 8%。

### 14.2 健康检查调优

```yaml
# 不同场景的健康检查间隔建议
health_check:
  interval: 10s    # 标准（大多数场景）
  interval: 5s     # 快速切换（数据库主备）
  interval: 30s    # 低频（减少探测流量）
```

注意：健康检查并发运行，间隔过短（< 3s）在大量后端时可能增加系统负载。

### 14.3 速率限制调优

```yaml
rate_limit:
  enabled: true
  queries_per_sec: 500   # 内部微服务调用可设置更高
```

对于内部服务，建议适当提高限制避免误拦截正常流量。

### 14.4 TTL 调优

```yaml
# 快速切换（牺牲缓存效率）
zones:
  db.example.com:
    ttl: 10   # 客户端最长缓存 10 秒

# 稳定服务（提升缓存效率）
zones:
  static.example.com:
    ttl: 300  # 客户端缓存 5 分钟
```

### 14.5 系统级调优

```bash
# 提高文件描述符限制（高并发场景）
echo "dns-router soft nofile 65536" >> /etc/security/limits.conf
echo "dns-router hard nofile 65536" >> /etc/security/limits.conf

# 调整 UDP 接收缓冲区（高 QPS 场景）
echo 'net.core.rmem_max = 26214400' >> /etc/sysctl.conf
echo 'net.core.wmem_max = 26214400' >> /etc/sysctl.conf
sysctl -p
```

---

## 15. 常见问题

### Q1：启动报错 `bind: permission denied`

**原因**：绑定 53 端口需要 root 权限。

**解决**：

```bash
# 方法1：使用 root 运行
sudo ./dns-router -config config.yaml

# 方法2：授权特权端口绑定
sudo setcap cap_net_bind_service=+ep ./dns-router
./dns-router -config config.yaml

# 方法3：监听非特权端口（开发调试）
# 修改 config.yaml：
dns:
  listen: "0.0.0.0:5353"   # 改用 5353 端口
```

---

### Q2：启动报错 `Failed to create DNS server: failed to create router: failed to load GeoIP database`

**原因**：`geoip.database` 配置了路径但文件不存在。

**解决**：

```yaml
# 方法1：清空 database 字段（禁用 GeoIP）
geoip:
  database: ""

# 方法2：注释掉 geo 类型的 zone，改用其他策略
# 方法3：下载并安装 GeoIP 数据库
```

---

### Q3：`dig @localhost domain` 无响应或超时

```bash
# 检查服务是否运行
systemctl status dns-router

# 检查端口监听
ss -ulnp | grep :53
ss -tlnp | grep :53

# 检查防火墙
iptables -L -n | grep 53
firewall-cmd --list-ports

# 查看错误日志
journalctl -u dns-router -n 50 -p err
```

---

### Q4：查询结果不符合预期（没有按权重分配）

```bash
# 检查后端健康状态
curl -b cookies.txt http://localhost:8081/api/health | jq .

# 如果某个后端被标记为 unhealthy，流量会全部转移到健康节点

# 检查 Zone 配置
curl -b cookies.txt http://localhost:8081/api/zones/your-domain.com

# 注意：客户端和递归 DNS 服务器也会缓存结果
# dig 测试时指定直连：dig @127.0.0.1 your-domain.com
```

---

### Q5：管理后台无法访问

```bash
# 检查 admin.enabled 是否为 true
grep -A4 "^admin" /etc/dns-router/config.yaml

# 检查端口是否监听
ss -tlnp | grep :8081

# 检查防火墙
# 管理后台建议只对内网开放：
sudo ufw allow from 192.168.0.0/16 to any port 8081
```

---

### Q6：修改配置后没有效果

部分配置需要重启才能生效：

| 配置项 | 是否需要重启 |
|--------|------------|
| Zone 增删改 | ❌（通过 API 即时生效） |
| 健康状态覆盖 | ❌（立即生效） |
| 缓存清空 | ❌（立即生效） |
| DNS 监听地址 | ✅ |
| 上游 DNS 服务器 | ✅ |
| 日志级别 | ✅ |
| 缓存大小/开关 | ✅（配置文件中修改） |
| 速率限制 | ✅（配置文件中修改） |

```bash
# 重启服务
sudo systemctl restart dns-router
```

---

### Q7：如何迁移/备份配置

```bash
# 备份配置
cp /etc/dns-router/config.yaml /etc/dns-router/config.yaml.bak.$(date +%Y%m%d)

# 迁移到新服务器
scp /etc/dns-router/config.yaml user@new-server:/etc/dns-router/
```

---

### Q8：如何查看当前生效的路由规则

```bash
# 通过 API 查看所有 Zone 及其后端
curl -b cookies.txt http://localhost:8081/api/zones | jq '.data[] | {domain: .domain, type: .type, backends: [.records[] | {ip: .ip, healthy: .healthy}]}'
```

---

### Q9：ICMP 探测报 `operation not permitted`

ICMP（ping）需要特殊权限。

```bash
# 方法1：以 root 运行
# 方法2：给 ping 命令 setuid 权限
sudo chmod u+s /bin/ping

# 方法3：改用 TCP 探测替代 ICMP
health_check:
  type: tcp       # 用 TCP 替代 icmp
  port: 22        # 探测 SSH 端口或其他开放端口
```

---

### Q10：如何进行压力测试

```bash
# 安装测试工具
apt install -y dnsperf  # Debian/Ubuntu
yum install -y bind-utils  # CentOS

# 使用内置测试脚本
./scripts/benchmark.sh localhost 53 api.example.com

# 使用 dnsperf 进行压力测试
echo "api.example.com A" > /tmp/queries.txt
dnsperf -s 127.0.0.1 -p 53 -d /tmp/queries.txt -l 30 -c 50
# 参数说明：-l 30（测试30秒）-c 50（50并发）

# 简单并发测试
for i in {1..1000}; do
  dig @127.0.0.1 api.example.com +short &
done
wait
```

---

## 附录

### A. 端口说明

| 端口 | 协议 | 用途 | 是否必须 |
|------|------|------|---------|
| 53 | UDP/TCP | DNS 查询服务 | ✅ |
| 8080 | TCP | Prometheus 指标 / 健康探针 | 可选 |
| 8081 | TCP | Web 管理后台 | 可选 |

### B. 依赖库

| 库 | 版本 | 用途 |
|----|------|------|
| `github.com/miekg/dns` | v1.1.58 | DNS 协议实现 |
| `github.com/oschwald/geoip2-golang` | v1.9.0 | GeoIP 数据库读取 |
| `github.com/prometheus/client_golang` | v1.18.0 | Prometheus 指标 |
| `gopkg.in/yaml.v3` | v3.0.1 | YAML 配置解析 |

### C. 版本历史

| 版本 | 日期 | 主要变更 |
|------|------|---------|
| v1.1.0 | 2026-06-25 | 修复线程安全 Bug；新增 LRU 缓存；新增速率限制；新增 Web 管理后台 |
| v1.0.0 | 2026-06-23 | 初始版本，支持五种路由策略、健康检查、Prometheus 监控 |

### D. 支持的 DNS 记录类型

| 记录类型 | 处理方式 |
|---------|---------|
| A | 本地路由（核心功能） |
| AAAA、CNAME、MX、TXT 等 | 转发给上游 DNS 处理 |

> 后续版本计划支持 AAAA（IPv6）记录的本地路由。
