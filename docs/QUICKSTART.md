# 快速开始指南

## 5分钟快速体验DNS智能路由

### 步骤1: 安装依赖

```bash
# 安装Go 1.21+
wget https://go.dev/dl/go1.21.0.linux-amd64.tar.gz
sudo tar -C /usr/local -xzf go1.21.0.linux-amd64.tar.gz
export PATH=$PATH:/usr/local/go/bin

# 验证安装
go version
```

### 步骤2: 编译项目

```bash
cd /data/yiqing.zhao/dns

# 下载依赖
go mod download

# 编译
go build -o dns-router cmd/main.go
```

### 步骤3: 启动服务

```bash
# 需要root权限绑定53端口
sudo ./dns-router -config config.yaml
```

你应该看到类似输出:
```
Starting DNS Smart Router...
Config loaded from: config.yaml
Listening on: 0.0.0.0:53
Zones configured: 5
Zone: api.example.com (Type: weighted, TTL: 60, Records: 2)
  - 192.168.1.10 (Weight: 70, Priority: 0)
  - 192.168.1.11 (Weight: 30, Priority: 0)
...
DNS Smart Router is running. Press Ctrl+C to stop.
```

### 步骤4: 测试DNS查询

打开新终端，测试DNS查询:

```bash
# 测试加权路由
dig @localhost api.example.com

# 多次查询观察权重分布
for i in {1..10}; do 
  dig @localhost api.example.com +short
done

# 测试其他域名
dig @localhost cdn.example.com
dig @localhost db.example.com
```

### 步骤5: 查看监控指标

```bash
# 访问Prometheus指标
curl http://localhost:8080/metrics

# 查看健康检查端点
curl http://localhost:8080/health
```

## 自定义配置

### 配置你自己的域名

编辑 `config.yaml`:

```yaml
zones:
  # 你的域名
  myapp.example.com:
    type: weighted
    ttl: 60
    records:
      - ip: 192.168.1.10
        weight: 100
    health_check:
      type: http
      port: 80
      path: /health
      interval: 10s
```

重启服务:
```bash
sudo systemctl restart dns-router
# 或者如果是前台运行，按Ctrl+C后重新启动
```

测试你的域名:
```bash
dig @localhost myapp.example.com
```

## 常见场景配置

### 场景1: 负载均衡

两台服务器各50%流量:
```yaml
lb.example.com:
  type: weighted
  ttl: 60
  records:
    - ip: 192.168.1.10
      weight: 50
    - ip: 192.168.1.11
      weight: 50
```

### 场景2: 蓝绿部署

新版本10%流量，旧版本90%流量:
```yaml
app.example.com:
  type: weighted
  ttl: 60
  records:
    - ip: 192.168.1.10  # 新版本
      weight: 10
    - ip: 192.168.1.11  # 旧版本
      weight: 90
```

### 场景3: 高可用主备

主服务器优先，故障时自动切换:
```yaml
ha.example.com:
  type: failover
  ttl: 30
  records:
    - ip: 192.168.1.10
      priority: 1  # 主
    - ip: 192.168.1.11
      priority: 2  # 备
  health_check:
    type: tcp
    port: 80
    interval: 5s
```

## Docker快速部署

### 使用Docker Compose

```bash
# 启动所有服务(DNS + Prometheus + Grafana)
docker-compose up -d

# 查看日志
docker-compose logs -f dns-router

# 停止服务
docker-compose down
```

访问服务:
- DNS服务: `localhost:53`
- 监控指标: `http://localhost:8080/metrics`
- Prometheus: `http://localhost:9090`
- Grafana: `http://localhost:3000` (admin/admin)

## 下一步

1. **阅读完整文档**: 查看 [README.md](../README.md) 了解所有功能
2. **部署到生产**: 查看 [DEPLOYMENT.md](docs/DEPLOYMENT.md) 了解生产部署
3. **性能优化**: 根据你的需求调整配置参数
4. **监控告警**: 配置Prometheus告警规则

## 故障排查

### 问题1: 无法绑定53端口

```bash
# 检查端口占用
sudo lsof -i :53

# 停止系统DNS服务(Ubuntu)
sudo systemctl stop systemd-resolved

# 或者使用其他端口测试
# 修改config.yaml中的listen为 "0.0.0.0:5353"
dig @localhost -p 5353 api.example.com
```

### 问题2: 查询无响应

```bash
# 检查服务是否运行
ps aux | grep dns-router

# 检查防火墙
sudo iptables -L -n | grep 53

# 启用调试日志
sudo ./dns-router -config config.yaml -log-level debug
```

### 问题3: 健康检查失败

```bash
# 手动测试后端
curl http://192.168.1.10/health

# 检查网络连接
ping 192.168.1.10

# 查看详细日志
sudo journalctl -u dns-router -f
```

## 获取帮助

- GitHub Issues: 报告bug或请求功能
- 文档: 查看 `docs/` 目录
- 示例: 查看 `config.yaml` 中的配置示例
