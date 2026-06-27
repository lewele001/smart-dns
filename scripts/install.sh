#!/bin/bash
# DNS Smart Router 生产环境安装脚本

set -e

COLOR_GREEN='\033[0;32m'
COLOR_RED='\033[0;31m'
COLOR_YELLOW='\033[1;33m'
COLOR_RESET='\033[0m'

print_info() {
    echo -e "${COLOR_GREEN}[INFO]${COLOR_RESET} $1"
}

print_error() {
    echo -e "${COLOR_RED}[ERROR]${COLOR_RESET} $1"
}

print_warning() {
    echo -e "${COLOR_YELLOW}[WARNING]${COLOR_RESET} $1"
}

# 检查是否为root
if [ "$EUID" -ne 0 ]; then
    print_error "请使用root权限运行此脚本"
    exit 1
fi

print_info "开始安装 DNS Smart Router..."

# 1. 创建用户
print_info "创建dns-router用户..."
if ! id "dns-router" &>/dev/null; then
    useradd -r -s /bin/false dns-router
    print_info "用户创建成功"
else
    print_warning "用户dns-router已存在"
fi

# 2. 创建目录
print_info "创建必要的目录..."
mkdir -p /etc/dns-router
mkdir -p /var/log/dns-router
mkdir -p /usr/local/bin

# 3. 编译二进制文件
print_info "编译DNS Router..."
go build -o /usr/local/bin/dns-router ./cmd
chmod +x /usr/local/bin/dns-router

# 4. 复制配置文件
print_info "安装配置文件..."
if [ ! -f /etc/dns-router/config.yaml ]; then
    cp config.yaml /etc/dns-router/config.yaml
    print_info "配置文件已复制到 /etc/dns-router/config.yaml"
else
    print_warning "配置文件已存在，跳过复制"
fi

# 5. 设置权限
print_info "设置文件权限..."
chown -R dns-router:dns-router /etc/dns-router
chown -R dns-router:dns-router /var/log/dns-router
chown root:root /usr/local/bin/dns-router

# 给二进制文件绑定53端口的权限（无需root运行）
setcap 'cap_net_bind_service=+ep' /usr/local/bin/dns-router

# 6. 创建systemd服务
print_info "创建systemd服务..."
cat > /etc/systemd/system/dns-router.service <<EOF
[Unit]
Description=DNS Smart Router
Documentation=https://github.com/dns-smart-router
After=network.target

[Service]
Type=simple
User=dns-router
Group=dns-router
ExecStart=/usr/local/bin/dns-router -config /etc/dns-router/config.yaml
ExecReload=/bin/kill -HUP \$MAINPID
Restart=always
RestartSec=5
LimitNOFILE=65536

# 安全加固
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/log/dns-router

# 标准输出到journald
StandardOutput=journal
StandardError=journal
SyslogIdentifier=dns-router

[Install]
WantedBy=multi-user.target
EOF

# 7. 重载systemd
print_info "重载systemd配置..."
systemctl daemon-reload

# 8. 启用服务
print_info "启用dns-router服务..."
systemctl enable dns-router

print_info "=========================================="
print_info "安装完成！"
print_info "=========================================="
echo ""
print_info "后续步骤："
echo "  1. 编辑配置文件: vim /etc/dns-router/config.yaml"
echo "  2. 启动服务: systemctl start dns-router"
echo "  3. 查看状态: systemctl status dns-router"
echo "  4. 查看日志: journalctl -u dns-router -f"
echo "  5. 测试查询: dig @localhost api.example.com"
echo "  6. 查看监控: curl http://localhost:8080/metrics"
echo ""
print_warning "注意: 请确保防火墙允许UDP/TCP 53端口和TCP 8080端口"
echo "  firewall-cmd --permanent --add-port=53/udp"
echo "  firewall-cmd --permanent --add-port=53/tcp"
echo "  firewall-cmd --permanent --add-port=8080/tcp"
echo "  firewall-cmd --reload"
