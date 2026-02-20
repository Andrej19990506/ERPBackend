package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	// Server
	ServerPort string
	
	// Nomenclature Service
	NomenclatureServiceURL  string // HTTP адрес nomenclature-service (для внешних интеграций)
	NomenclatureServiceGRPC string // gRPC адрес nomenclature-service (для внутренней коммуникации)
	
	// Database
	DatabaseURL string
	
	// Redis
	RedisURL           string
	RedisSentinelAddrs []string
	RedisMasterName    string
	
	// Kafka (для асинхронной синхронизации с nomenclature-service)
	KafkaBrokers string
	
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
		ServerPort: getEnv("PORT", "8084"),
		
		NomenclatureServiceURL:  getEnv("NOMENCLATURE_SERVICE_URL", "http://nomenclature-service:8085"),
		NomenclatureServiceGRPC: getEnv("NOMENCLATURE_SERVICE_GRPC", "nomenclature-service:50055"),
		
		DatabaseURL: getEnv("DATABASE_URL", "postgres://pizza_admin:pizza_secure_pass_2024@localhost:5432/pizza_db?sslmode=disable"),
		
		RedisURL:           getEnv("REDIS_URL", "redis://localhost:6379/0"),
		RedisSentinelAddrs: sentinelAddrs,
		RedisMasterName:    getEnv("REDIS_MASTER_NAME", "mymaster"),
		
		KafkaBrokers: getEnv("KAFKA_BROKERS", "localhost:9092"),
		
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

