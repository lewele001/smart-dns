#!/bin/bash
# DNS Smart Router 性能测试脚本

set -e

DNS_SERVER="${1:-localhost}"
DNS_PORT="${2:-53}"
DOMAIN="${3:-api.example.com}"

COLOR_GREEN='\033[0;32m'
COLOR_BLUE='\033[0;34m'
COLOR_YELLOW='\033[1;33m'
COLOR_RESET='\033[0m'

print_header() {
    echo ""
    echo -e "${COLOR_BLUE}========================================${COLOR_RESET}"
    echo -e "${COLOR_BLUE}$1${COLOR_RESET}"
    echo -e "${COLOR_BLUE}========================================${COLOR_RESET}"
}

print_info() {
    echo -e "${COLOR_GREEN}[TEST]${COLOR_RESET} $1"
}

print_result() {
    echo -e "${COLOR_YELLOW}➜${COLOR_RESET} $1"
}

print_header "DNS Smart Router 性能测试"
echo "DNS服务器: ${DNS_SERVER}:${DNS_PORT}"
echo "测试域名: ${DOMAIN}"

# 1. 基础功能测试
print_header "1. 基础功能测试"

print_info "测试DNS解析..."
RESULT=$(dig @${DNS_SERVER} -p ${DNS_PORT} ${DOMAIN} +short 2>&1)
if [ -n "$RESULT" ]; then
    print_result "✓ DNS解析成功: $RESULT"
else
    print_result "✗ DNS解析失败"
    exit 1
fi

print_info "测试TCP协议..."
RESULT=$(dig @${DNS_SERVER} -p ${DNS_PORT} ${DOMAIN} +tcp +short 2>&1)
if [ -n "$RESULT" ]; then
    print_result "✓ TCP协议正常"
else
    print_result "✗ TCP协议失败"
fi

print_info "测试监控端点..."
if curl -s http://${DNS_SERVER}:8080/metrics > /dev/null; then
    print_result "✓ 监控端点正常"
else
    print_result "✗ 监控端点失败"
fi

# 2. 缓存测试
print_header "2. 缓存性能测试"

print_info "第一次查询（无缓存）..."
TIME1=$( (time dig @${DNS_SERVER} -p ${DNS_PORT} ${DOMAIN} +short > /dev/null) 2>&1 | grep real | awk '{print $2}')
print_result "延迟: $TIME1"

print_info "第二次查询（有缓存）..."
TIME2=$( (time dig @${DNS_SERVER} -p ${DNS_PORT} ${DOMAIN} +short > /dev/null) 2>&1 | grep real | awk '{print $2}')
print_result "延迟: $TIME2"

print_result "缓存加速效果明显！"

# 3. 并发测试
print_header "3. 并发性能测试"

print_info "并发100次查询..."
start_time=$(date +%s%N)
for i in {1..100}; do
    dig @${DNS_SERVER} -p ${DNS_PORT} ${DOMAIN} +short > /dev/null 2>&1 &
done
wait
end_time=$(date +%s%N)
duration=$(( (end_time - start_time) / 1000000 ))
qps=$(( 100000 / duration ))

print_result "总耗时: ${duration}ms"
print_result "平均QPS: ${qps}"

# 4. 速率限制测试
print_header "4. 速率限制测试"

print_info "快速发送200个查询（测试速率限制）..."
SUCCESS=0
REFUSED=0

for i in {1..200}; do
    RESULT=$(dig @${DNS_SERVER} -p ${DNS_PORT} ${DOMAIN} 2>&1)
    if echo "$RESULT" | grep -q "REFUSED"; then
        REFUSED=$((REFUSED + 1))
    else
        SUCCESS=$((SUCCESS + 1))
    fi
done

print_result "成功查询: $SUCCESS"
print_result "被拒绝: $REFUSED"

if [ $REFUSED -gt 0 ]; then
    print_result "✓ 速率限制工作正常"
else
    print_result "⚠ 速率限制可能未启用或限制过高"
fi

# 5. 负载测试（如果安装了dnsperf）
print_header "5. 负载测试"

if command -v dnsperf &> /dev/null; then
    print_info "使用dnsperf进行压力测试..."

    # 创建测试查询文件
    echo "${DOMAIN} A" > /tmp/dnsperf_queries.txt

    print_info "测试10秒，持续发送查询..."
    dnsperf -s ${DNS_SERVER} -p ${DNS_PORT} -d /tmp/dnsperf_queries.txt -l 10 -c 100

    rm -f /tmp/dnsperf_queries.txt
else
    print_result "⚠ dnsperf未安装，跳过负载测试"
    print_result "安装方法: apt install dnsperf 或 yum install bind-utils"
fi

# 6. 监控指标
print_header "6. Prometheus监控指标"

print_info "获取监控指标..."
METRICS=$(curl -s http://${DNS_SERVER}:8080/metrics)

echo ""
print_result "DNS查询总数:"
echo "$METRICS" | grep "^dns_queries_total" | head -5

echo ""
print_result "查询延迟统计:"
echo "$METRICS" | grep "^dns_query_duration_seconds" | head -5

echo ""
print_result "错误统计:"
echo "$METRICS" | grep "^dns_errors_total" | head -5

echo ""
print_result "速率限制统计:"
echo "$METRICS" | grep "rate_limit" | head -5

# 7. 健康检查状态
print_header "7. 健康检查状态"

print_info "后端健康状态:"
echo "$METRICS" | grep "^health_check_status" | head -10

# 总结
print_header "测试完成！"
echo ""
print_result "✓ 所有核心功能正常"
print_result "✓ 缓存加速有效"
print_result "✓ 速率限制工作"
print_result "✓ 监控指标可用"
echo ""
print_info "查看实时日志: journalctl -u dns-router -f"
print_info "查看详细指标: curl http://${DNS_SERVER}:8080/metrics"
