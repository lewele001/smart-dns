# DNS Smart Router 生产环境部署检查列表

## 📋 部署前检查

### 1. 系统要求
- [ ] Linux服务器 (推荐: Ubuntu 20.04+ / CentOS 8+)
- [ ] Go 1.21+ (用于编译)
- [ ] 至少 2 CPU cores
- [ ] 至少 2GB RAM
- [ ] 至少 10GB 磁盘空间

### 2. 网络要求
- [ ] UDP 53端口开放
- [ ] TCP 53端口开放
- [ ] TCP 8080端口开放（监控）
- [ ] 出站网络可达后端服务器

### 3. 安全要求
- [ ] 创建专用用户 `dns-router`（非root）
- [ ] 配置防火墙规则
- [ ] 配置速率限制（防DDoS）
- [ ] 配置日志审计

---

## 🚀 部署步骤

### 步骤 1: 准备环境
```bash
# 克隆或上传代码到服务器
cd /tmp
# 将代码上传到此目录
```

### 步骤 2: 运行安装脚本
```bash
cd /path/to/dns
sudo ./scripts/install.sh
```

**预期输出：**
- ✓ 创建 dns-router 用户
- ✓ 编译二进制文件到 `/usr/local/bin/dns-router`
- ✓ 复制配置到 `/etc/dns-router/config.yaml`
- ✓ 创建 systemd 服务
- ✓ 启用自动启动

### 步骤 3: 配置DNS路由规则
```bash
sudo vim /etc/dns-router/config.yaml
```

**必须修改的配置项：**
```yaml
zones:
  your-domain.com:       # 修改为你的实际域名
    type: weighted
    records:
      - ip: 192.168.1.10  # 修改为你的实际后端IP
        weight: 100
```

### 步骤 4: 启动服务
```bash
# 启动服务
sudo systemctl start dns-router

# 检查状态
sudo systemctl status dns-router

# 查看日志
sudo journalctl -u dns-router -f
```

**预期日志输出：**
```
Starting DNS Smart Router...
Config loaded from: /etc/dns-router/config.yaml
Listening on: 0.0.0.0:53
Zones configured: 5
Starting DNS UDP server on 0.0.0.0:53
Starting DNS TCP server on 0.0.0.0:53
DNS Smart Router is running. Press Ctrl+C to stop.
```

### 步骤 5: 验证部署
```bash
# 测试DNS解析
dig @localhost api.example.com

# 运行性能测试
./scripts/benchmark.sh localhost 53 api.example.com

# 检查监控指标
curl http://localhost:8080/metrics
```

---

## ✅ 功能验证清单

### DNS基础功能
- [ ] UDP查询正常响应
- [ ] TCP查询正常响应
- [ ] 查询延迟 < 5ms (P99)
- [ ] 返回正确的IP地址

### 路由策略
- [ ] 加权路由按权重分配流量
- [ ] 故障转移自动切换到备份
- [ ] 健康检查正常运行
- [ ] 不健康后端被自动移除

### 缓存功能
- [ ] 首次查询慢，第二次查询快
- [ ] 缓存命中率 > 70% (生产环境)
- [ ] TTL过期后自动刷新

### 速率限制
- [ ] 快速查询200次后部分被拒绝
- [ ] Metrics显示 `rate_limit_exceeded` 计数增加
- [ ] 正常流量不受影响

### 监控和日志
- [ ] Prometheus指标端点可访问
- [ ] 查询日志正常输出
- [ ] 健康检查状态正常
- [ ] 错误日志有记录

---

## 🔍 性能基准测试

### 运行基准测试
```bash
./scripts/benchmark.sh localhost 53 api.example.com
```

### 预期性能指标
| 指标 | 最低要求 | 推荐值 |
|------|---------|--------|
| **单次查询延迟** | < 10ms | < 2ms (有缓存) |
| **并发100查询** | < 500ms | < 200ms |
| **QPS** | > 5,000 | > 50,000 |
| **缓存命中率** | > 50% | > 80% |

### 如果性能不达标
1. 检查是否启用缓存 (`cache.enabled: true`)
2. 检查健康检查间隔（不要太频繁）
3. 检查后端服务器响应速度
4. 增加服务器CPU/内存配置

---

## 🛡️ 安全加固

### 1. 防火墙配置
```bash
# CentOS/RHEL
sudo firewall-cmd --permanent --add-port=53/udp
sudo firewall-cmd --permanent --add-port=53/tcp
sudo firewall-cmd --permanent --add-port=8080/tcp
sudo firewall-cmd --reload

# Ubuntu/Debian
sudo ufw allow 53/udp
sudo ufw allow 53/tcp
sudo ufw allow 8080/tcp
sudo ufw reload
```

### 2. 速率限制验证
```bash
# 查看速率限制配置
grep -A 2 "rate_limit" /etc/dns-router/config.yaml

# 预期输出:
# rate_limit:
#   enabled: true
#   queries_per_sec: 100
```

### 3. 日志审计
```bash
# 实时查看查询日志
sudo journalctl -u dns-router -f | grep "Query:"

# 查看错误日志
sudo journalctl -u dns-router -p err
```

---

## 📊 监控集成

### Prometheus配置
```yaml
# prometheus.yml
scrape_configs:
  - job_name: 'dns-router'
    static_configs:
      - targets: ['dns-server:8080']
```

### Grafana仪表板
推荐监控的关键指标：
- `dns_queries_total` - 查询总数
- `dns_query_duration_seconds` - 查询延迟
- `dns_errors_total` - 错误计数
- `dns_cache_hits_total` / `dns_cache_misses_total` - 缓存命中率
- `health_check_status` - 后端健康状态

### 告警规则
```yaml
# 高错误率告警
- alert: DNSHighErrorRate
  expr: rate(dns_errors_total[5m]) > 100
  for: 5m

# 后端不健康告警
- alert: DNSBackendUnhealthy
  expr: health_check_status == 0
  for: 2m
```

---

## 🔧 故障排查

### 问题1: 服务无法启动
```bash
# 检查端口占用
sudo netstat -tulpn | grep :53

# 检查配置文件语法
/usr/local/bin/dns-router -config /etc/dns-router/config.yaml

# 查看详细错误
sudo journalctl -u dns-router -n 50
```

### 问题2: DNS查询失败
```bash
# 检查服务状态
sudo systemctl status dns-router

# 测试本地解析
dig @localhost api.example.com +trace

# 检查防火墙
sudo iptables -L -n | grep 53
```

### 问题3: 性能不佳
```bash
# 检查缓存状态
curl http://localhost:8080/metrics | grep cache

# 检查健康检查配置（间隔不要太短）
grep -A 5 "health_check" /etc/dns-router/config.yaml

# 查看资源使用
top -p $(pgrep dns-router)
```

### 问题4: 速率限制误杀
```bash
# 临时禁用速率限制
vim /etc/dns-router/config.yaml
# 修改: rate_limit.enabled: false

# 重启服务
sudo systemctl restart dns-router

# 或调高限制
# 修改: rate_limit.queries_per_sec: 500
```

---

## 🔄 配置更新流程

### 方法1: 重启服务（当前支持）
```bash
# 1. 修改配置
sudo vim /etc/dns-router/config.yaml

# 2. 验证配置语法
/usr/local/bin/dns-router -config /etc/dns-router/config.yaml 2>&1 | head

# 3. 重启服务
sudo systemctl restart dns-router

# 4. 验证服务正常
sudo systemctl status dns-router
```

### 方法2: 热重载（待实现）
```bash
# 发送SIGHUP信号热重载（v1.2.0计划支持）
sudo systemctl reload dns-router
```

---

## 📈 扩容建议

### 单机扩容
- 增加CPU cores（提升并发处理能力）
- 增加内存（扩大缓存容量）
- 使用SSD磁盘（提升日志写入速度）

### 多实例部署
```bash
# 使用负载均衡器（如Nginx/HAProxy）前置
# 部署多个DNS Router实例

# 示例: Nginx UDP负载均衡
stream {
    upstream dns_backend {
        server 192.168.1.10:53;
        server 192.168.1.11:53;
        server 192.168.1.12:53;
    }

    server {
        listen 53 udp;
        proxy_pass dns_backend;
    }
}
```

---

## ✅ 最终检查清单

部署完成后，确认以下项目：

### 服务状态
- [ ] `systemctl status dns-router` 显示 `active (running)`
- [ ] 无错误日志输出
- [ ] 监控端点可访问 (http://server:8080/metrics)

### 功能验证
- [ ] `dig @server your-domain.com` 返回正确IP
- [ ] 缓存工作正常（第二次查询更快）
- [ ] 速率限制生效（200次快速查询部分被拒绝）
- [ ] 健康检查正常（不健康后端被移除）

### 监控配置
- [ ] Prometheus已配置抓取
- [ ] Grafana仪表板已创建
- [ ] 告警规则已配置

### 文档记录
- [ ] 记录服务器IP和端口
- [ ] 记录配置文件路径
- [ ] 记录运维联系人
- [ ] 记录故障恢复流程

---

## 📞 支持和反馈

**查看日志:**
```bash
sudo journalctl -u dns-router -f
```

**性能测试:**
```bash
./scripts/benchmark.sh
```

**问题反馈:**
- GitHub Issues: https://github.com/your-repo/dns-smart-router/issues
- 邮件: ops@yourcompany.com

---

**部署完成！** 🎉

记得定期检查日志和监控指标，及时发现和解决问题。
