package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/dns-smart-router/internal/config"
	"github.com/dns-smart-router/internal/dns"
)

var (
	configFile = flag.String("config", "config.yaml", "Configuration file path")
	logLevel   = flag.String("log-level", "", "Log level (debug, info, warn, error)")
)

func main() {
	flag.Parse()

	// 加载配置
	cfg, err := config.LoadConfig(*configFile)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// 覆盖日志级别
	if *logLevel != "" {
		cfg.Logging.Level = *logLevel
	}

	log.Printf("Starting DNS Smart Router...")
	log.Printf("Config loaded from: %s", *configFile)
	log.Printf("Listening on: %s", cfg.DNS.Listen)
	log.Printf("Zones configured: %d", len(cfg.Zones))

	// 创建DNS服务器
	server, err := dns.NewServer(cfg, *configFile)
	if err != nil {
		log.Fatalf("Failed to create DNS server: %v", err)
	}

	// 启动服务器
	if err := server.Start(); err != nil {
		log.Fatalf("Failed to start DNS server: %v", err)
	}

	// 打印zone信息
	for domain, zone := range cfg.Zones {
		log.Printf("Zone: %s (Type: %s, TTL: %d, Records: %d)",
			domain, zone.Type, zone.TTL, len(zone.Records))
		for _, record := range zone.Records {
			log.Printf("  - %s (Weight: %d, Priority: %d)",
				record.IP, record.Weight, record.Priority)
		}
	}

	// 等待信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM, syscall.SIGINT)

	log.Printf("DNS Smart Router is running. Press Ctrl+C to stop.")

	// 等待退出信号
	sig := <-sigCh
	log.Printf("Received signal: %v, shutting down...", sig)

	// 停止服务器
	if err := server.Stop(); err != nil {
		log.Printf("Error stopping server: %v", err)
	}

	log.Printf("DNS Smart Router stopped")
}
