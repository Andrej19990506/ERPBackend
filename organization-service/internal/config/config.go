package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	// Server
	Port        string
	GRPCPort    string
	Environment string

	// Database
	DatabaseURL string

	// Redis
	RedisURL          string
	RedisSentinelAddrs string
	RedisMasterName   string

	// Cache
	CacheTTLSeconds int // TTL для кэша филиалов и ИП (1 час = 3600)

	// Monitoring
	EnableMetrics bool

	// Kafka
	KafkaBrokers string
	KafkaUsername string
	KafkaPassword string
	KafkaCACert   string
}

func Load() *Config {
	// Загружаем .env если существует
	_ = godotenv.Load()

	cfg := &Config{
		Port:              getEnv("PORT", "8090"),
		GRPCPort:          getEnv("GRPC_PORT", "50059"),
		Environment:       getEnv("ENVIRONMENT", "development"),
		DatabaseURL:       getEnv("DATABASE_URL", "postgres://pizza_admin:pizza_secure_pass_2024@localhost:5432/pizza_db?sslmode=disable"),
		RedisURL:          getEnv("REDIS_URL", "redis://localhost:6379"),
		RedisSentinelAddrs: getEnv("REDIS_SENTINEL_ADDRS", ""),
		RedisMasterName:    getEnv("REDIS_MASTER_NAME", "mymaster"),
		CacheTTLSeconds:    getEnvAsInt("CACHE_TTL_SECONDS", 3600), // 1 час по умолчанию
		EnableMetrics:      getEnvAsBool("ENABLE_METRICS", true),
		KafkaBrokers:       getEnv("KAFKA_BROKERS", ""),
		KafkaUsername:      getEnv("KAFKA_USERNAME", ""),
		KafkaPassword:      getEnv("KAFKA_PASSWORD", ""),
		KafkaCACert:        getEnv("KAFKA_CA_CERT", ""),
	}

	return cfg
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvAsInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		var result int
		if _, err := fmt.Sscanf(value, "%d", &result); err == nil {
			return result
		}
	}
	return defaultValue
}

func getEnvAsBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		return value == "true" || value == "1"
	}
	return defaultValue
}

