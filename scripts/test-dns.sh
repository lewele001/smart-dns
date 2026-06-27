#!/bin/bash

# DNS智能路由测试脚本

set -e

SERVER=${1:-"localhost"}
PORT=${2:-"53"}

echo "Testing DNS Smart Router at $SERVER:$PORT"
echo "==========================================="
echo ""

# 检查dig命令是否存在
if ! command -v dig &> /dev/null; then
    echo "Error: 'dig' command not found. Please install dnsutils."
    exit 1
fi

# 测试函数
test_query() {
    local domain=$1
    local description=$2

    echo "Test: $description"
    echo "Domain: $domain"
    echo "---"

    # 执行查询
    result=$(dig @$SERVER -p $PORT $domain +short 2>&1)

    if [ -z "$result" ]; then
        echo "❌ FAILED: No response"
    else
        echo "✓ SUCCESS: $result"
    fi

    echo ""
}

# 测试不同的zone
echo "1. Weighted Routing Test"
echo "------------------------"
test_query "api.example.com" "Weighted load balancing"

# 多次查询测试权重分布
echo "Multiple queries to test weight distribution:"
for i in {1..10}; do
    result=$(dig @$SERVER -p $PORT api.example.com +short 2>&1 | head -1)
    echo "Query $i: $result"
done
echo ""

echo "2. Geographic Routing Test"
echo "--------------------------"
test_query "cdn.example.com" "Geographic routing"

echo "3. Latency-based Routing Test"
echo "------------------------------"
test_query "app.example.com" "Latency-based routing"

echo "4. Failover Routing Test"
echo "------------------------"
test_query "db.example.com" "Failover routing"

echo "5. Random Routing Test"
echo "----------------------"
test_query "test.example.com" "Random routing"

echo ""
echo "Testing unknown domain (should forward to upstream):"
test_query "google.com" "Forwarding to upstream DNS"

echo ""
echo "==========================================="
echo "DNS testing completed!"
echo ""
echo "Check metrics at: http://$SERVER:8080/metrics"
