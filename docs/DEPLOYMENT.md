# DNS智能路由部署指南

## 环境要求

- Go 1.21+
- Linux系统(Ubuntu/CentOS/Debian)
- Root权限(绑定53端口)
- 可选: GeoIP2数据库

## 安装步骤

### 1. 下载和编译

```bash
# 克隆仓库
git clone <repository-url>
cd dns

# 安装依赖
make install-deps

# 编译
make build
```

### 2. 配置

编辑 `config.yaml` 配置文件:

```bash
cp config.yaml config.local.yaml
vim config.local.yaml
```

关键配置项:
- `dns.listen`: DNS监听地址(默认 `0.0.0.0:53`)
- `zones`: DNS区域和路由策略
- `upstream.servers`: 上游DNS服务器

### 3. 测试运行

```bash
# 以前台方式运行
sudo ./bin/dns-router -config config.local.yaml

# 另开终端测试
dig @localhost api.example.com
```

### 4. 生产部署

#### 方式1: systemd服务

```bash
# 安装到系统
sudo make install

# 创建systemd服务
sudo make install-service

# 启动服务
sudo systemctl start dns-router
sudo systemctl enable dns-router

# 查看状态
sudo systemctl status dns-router

# 查看日志
sudo journalctl -u dns-router -f
```

#### 方式2: Docker部署

```bash
# 构建镜像
docker build -t dns-router .

# 运行容器
docker run -d \
  --name dns-router \
  -p 53:53/udp \
  -p 53:53/tcp \
  -p 8080:8080 \
  -v $(pwd)/config.yaml:/etc/dns-router.yaml \
  dns-router
```

## GeoIP数据库配置

DNS智能路由支持基于地理位置的路由，需要GeoIP2数据库:

### 下载GeoLite2数据库

```bash
# 注册MaxMind账号获取license key
# https://dev.maxmind.com/geoip/geolite2-free-geolocation-data

# 下载数据库
wget https://download.maxmind.com/app/geoip_download?edition_id=GeoLite2-City&license_key=YOUR_LICENSE_KEY&suffix=tar.gz -O GeoLite2-City.tar.gz

# 解压
tar -xzf GeoLite2-City.tar.gz

# 移动到标准位置
sudo mkdir -p /usr/share/GeoIP
sudo mv GeoLite2-City_*/GeoLite2-City.mmdb /usr/share/GeoIP/

# 更新配置
# config.yaml中设置:
# geoip:
#   database: /usr/share/GeoIP/GeoLite2-City.mmdb
```

## 配置示例

### 场景1: 全球CDN负载均衡

```yaml
zones:
  cdn.example.com:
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
    health_check:
      type: http
      port: 443
      path: /health
      interval: 30s
```

### 场景2: API服务加权负载

```yaml
zones:
  api.example.com:
    type: weighted
    ttl: 60
    records:
      - ip: 192.168.1.10
        weight: 70  # 新服务器,70%流量
      - ip: 192.168.1.11
        weight: 30  # 旧服务器,30%流量
    health_check:
      type: http
      port: 8080
      path: /health
      interval: 10s
```

### 场景3: 数据库主备切换

```yaml
zones:
  db.example.com:
    type: failover
    ttl: 30
    records:
      - ip: 192.168.10.1
        priority: 1  # 主库
      - ip: 192.168.10.2
        priority: 2  # 备库
    health_check:
      type: tcp
      port: 3306
      interval: 5s
      timeout: 3s
      unhealthy_threshold: 2
```

### 场景4: 延迟优化

```yaml
zones:
  app.example.com:
    type: latency
    ttl: 60
    records:
      - ip: 10.0.1.10  # 机房A
      - ip: 10.0.2.10  # 机房B
      - ip: 10.0.3.10  # 机房C
    probe_interval: 60s
    health_check:
      type: http
      port: 80
      path: /ping
      interval: 15s
```

## 监控

### Prometheus指标

访问 `http://localhost:8080/metrics` 查看指标:

```bash
curl http://localhost:8080/metrics
```

主要指标:
- `dns_queries_total`: 查询总数
- `dns_query_duration_seconds`: 查询处理时间
- `dns_backend_health_status`: 后端健康状态
- `dns_errors_total`: 错误总数

### Grafana仪表板

导入Prometheus数据源后，可创建仪表板监控:
- DNS查询QPS
- 查询延迟分布
- 后端健康状态
- 错误率

## 性能调优

### 系统参数优化

```bash
# 增加文件描述符限制
ulimit -n 65535

# 内核参数优化
sudo sysctl -w net.core.rmem_max=26214400
sudo sysctl -w net.core.wmem_max=26214400
sudo sysctl -w net.ipv4.tcp_rmem="4096 87380 26214400"
sudo sysctl -w net.ipv4.tcp_wmem="4096 65536 26214400"
```

### Go程序优化

```bash
# 设置GOMAXPROCS
export GOMAXPROCS=4

# 启用性能分析
./dns-router -config config.yaml -cpuprofile=cpu.prof -memprofile=mem.prof
```

## 故障排查

### 查看日志

```bash
# systemd服务
sudo journalctl -u dns-router -f

# 直接运行
sudo ./dns-router -config config.yaml -log-level debug
```

### 常见问题

1. **无法绑定53端口**
   - 需要root权限
   - 检查是否有其他DNS服务占用

2. **健康检查失败**
   - 检查网络连接
   - 验证health check配置
   - 查看后端服务日志

3. **查询无响应**
   - 检查防火墙规则
   - 验证DNS配置
   - 查看上游DNS连接

### 测试工具

```bash
# 使用dig测试
dig @localhost api.example.com

# 使用nslookup
nslookup api.example.com localhost

# 压力测试
./scripts/test-dns.sh localhost 53
```

## 安全建议

1. **限制查询来源**: 使用防火墙限制允许查询的IP
2. **启用DNSSEC**: 配置DNSSEC验证
3. **限流**: 实施查询速率限制
4. **日志审计**: 定期审查DNS查询日志
5. **更新**: 保持GeoIP数据库和依赖库更新

## 备份和恢复

### 备份配置

```bash
# 备份配置文件
cp /etc/dns-router.yaml /backup/dns-router.yaml.$(date +%Y%m%d)

# 备份GeoIP数据库
cp /usr/share/GeoIP/GeoLite2-City.mmdb /backup/
```

### 恢复

```bash
# 恢复配置
sudo cp /backup/dns-router.yaml.20260623 /etc/dns-router.yaml
sudo systemctl restart dns-router
```
