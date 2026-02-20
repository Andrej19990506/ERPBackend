package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	// Server
	ServerPort string
	GRPCPort   string
	
	// Database
	DatabaseURL string
	
	// Redis
	RedisURL           string
	RedisSentinelAddrs []string
	RedisMasterName    string
	
	// Kafka
	KafkaBrokers string
	
	// Temporal
	TemporalHost      string
	TemporalNamespace string
	TemporalTaskQueue string
	
	// Menu Service (gRPC для внутренней коммуникации)
	MenuServiceGRPC string
	
	Environment string
}

func Load() *Config {
	// Redis Sentinel
	sentinelAddrsStr := getEnv("REDIS_SENTINEL_ADDRS", "")
	var sentinelAddrs []string
	if sentinelAddrsStr != "" {
		sentinelAddrs = strings.Split(sentinelAddrsStr, ",")
		for i := range sentinelAddrs {
			sentinelAddrs[i] = strings.TrimSpace(sentinelAddrs[i])
		}
	}

	return &Config{
		ServerPort: getEnv("PORT", "8082"),
		GRPCPort:   getEnv("GRPC_PORT", "50053"),
		
		DatabaseURL: getEnv("DATABASE_URL", "postgres://pizza_admin:pizza_secure_pass_2024@localhost:5432/pizza_db?sslmode=disable"),
		
		RedisURL:           getEnv("REDIS_URL", "redis://localhost:6379/0"),
		RedisSentinelAddrs: sentinelAddrs,
		RedisMasterName:     getEnv("REDIS_MASTER_NAME", "mymaster"),
		
		KafkaBrokers: getEnv("KAFKA_BROKERS", "localhost:9092"),
		
		TemporalHost:      getEnv("TEMPORAL_HOST", "localhost:7233"),
		TemporalNamespace: getEnv("TEMPORAL_NAMESPACE", "default"),
		TemporalTaskQueue: getEnv("TEMPORAL_TASK_QUEUE", "pizza-orders"),
		
		MenuServiceGRPC: getEnv("MENU_SERVICE_GRPC", "menu-service:50054"),
		
		Environment: getEnv("ENV", "development"),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if result, err := strconv.Atoi(value); err == nil {
			return result
		}
	}
	return defaultValue
}

