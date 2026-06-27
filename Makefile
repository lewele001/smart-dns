.PHONY: build run test clean install-deps

# 编译
build:
	go build -o bin/dns-router cmd/main.go

# 运行
run: build
	sudo ./bin/dns-router -config config.yaml

# 测试
test:
	go test -v ./...

# 清理
clean:
	rm -rf bin/
	go clean

# 安装依赖
install-deps:
	go mod download
	go mod tidy

# 交叉编译
build-linux:
	GOOS=linux GOARCH=amd64 go build -o bin/dns-router-linux-amd64 cmd/main.go

build-darwin:
	GOOS=darwin GOARCH=amd64 go build -o bin/dns-router-darwin-amd64 cmd/main.go

build-all: build-linux build-darwin

# 格式化代码
fmt:
	go fmt ./...

# 代码检查
lint:
	golangci-lint run

# 安装到系统
install: build
	sudo cp bin/dns-router /usr/local/bin/
	sudo cp config.yaml /etc/dns-router.yaml
	@echo "Installed to /usr/local/bin/dns-router"
	@echo "Config at /etc/dns-router.yaml"

# 创建systemd服务
install-service:
	@echo "[Unit]" | sudo tee /etc/systemd/system/dns-router.service
	@echo "Description=DNS Smart Router" | sudo tee -a /etc/systemd/system/dns-router.service
	@echo "After=network.target" | sudo tee -a /etc/systemd/system/dns-router.service
	@echo "" | sudo tee -a /etc/systemd/system/dns-router.service
	@echo "[Service]" | sudo tee -a /etc/systemd/system/dns-router.service
	@echo "Type=simple" | sudo tee -a /etc/systemd/system/dns-router.service
	@echo "ExecStart=/usr/local/bin/dns-router -config /etc/dns-router.yaml" | sudo tee -a /etc/systemd/system/dns-router.service
	@echo "Restart=on-failure" | sudo tee -a /etc/systemd/system/dns-router.service
	@echo "" | sudo tee -a /etc/systemd/system/dns-router.service
	@echo "[Install]" | sudo tee -a /etc/systemd/system/dns-router.service
	@echo "WantedBy=multi-user.target" | sudo tee -a /etc/systemd/system/dns-router.service
	sudo systemctl daemon-reload
	@echo "Service installed. Enable with: sudo systemctl enable dns-router"
	@echo "Start with: sudo systemctl start dns-router"
