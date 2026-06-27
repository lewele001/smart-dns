# Dockerfile for DNS Smart Router
FROM golang:1.21-alpine AS builder

# 安装构建依赖
RUN apk add --no-cache git make

# 设置工作目录
WORKDIR /build

# 复制go mod文件
COPY go.mod go.sum ./
RUN go mod download

# 复制源代码
COPY . .

# 编译
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o dns-router cmd/main.go

# 最终镜像
FROM alpine:latest

# 安装运行时依赖
RUN apk --no-cache add ca-certificates tzdata iputils bind-tools

# 创建非root用户(注意: DNS需要53端口，可能需要root)
RUN addgroup -g 1000 dns && \
    adduser -D -u 1000 -G dns dns

WORKDIR /app

# 从builder复制二进制文件
COPY --from=builder /build/dns-router .

# 复制配置文件
COPY config.yaml .

# 暴露端口
EXPOSE 53/udp 53/tcp 8080/tcp

# 健康检查
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD dig @127.0.0.1 health.check || exit 1

# 运行(需要root权限绑定53端口)
USER root
ENTRYPOINT ["./dns-router"]
CMD ["-config", "config.yaml"]
