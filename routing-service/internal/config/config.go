package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	// Server
	Port         string
	GRPCPort     string
	Environment  string

	// Database
	DatabaseURL string

	// Redis
	RedisURL         string
	RedisSentinelAddrs string
	RedisMasterName  string

	// Cache
	CacheTTLSeconds int // TTL для кэша результатов маршрутизации

	// Monitoring
	EnableMetrics bool

	// Kafka
	KafkaBrokers string
	KafkaUsername string
	KafkaPassword string
	KafkaCACert   string

	// Order Service (для обновления заказов)
	OrderServiceURL string

	// 2ГИС API (для маршрутизации по дорогам)
	DGISAPIKey string
}

func Load() *Config {
	// Загружаем .env если существует
	_ = godotenv.Load()

	cfg := &Config{
		Port:         getEnv("PORT", "8089"),
		GRPCPort:     getEnv("GRPC_PORT", "50058"),
		Environment:  getEnv("ENVIRONMENT", "development"),
		DatabaseURL:  getEnv("DATABASE_URL", "postgres://pizza_admin:pizza_secure_pass_2024@localhost:5432/pizza_db?sslmode=disable"),
		RedisURL:     getEnv("REDIS_URL", "redis://localhost:6379"),
		RedisSentinelAddrs: getEnv("REDIS_SENTINEL_ADDRS", ""),
		RedisMasterName:    getEnv("REDIS_MASTER_NAME", "mymaster"),
		CacheTTLSeconds:    getEnvAsInt("CACHE_TTL_SECONDS", 300), // 5 минут по умолчанию
		EnableMetrics:      getEnvAsBool("ENABLE_METRICS", true),
		KafkaBrokers:       getEnv("KAFKA_BROKERS", ""),
		KafkaUsername:      getEnv("KAFKA_USERNAME", ""),
		KafkaPassword:      getEnv("KAFKA_PASSWORD", ""),
		KafkaCACert:        getEnv("KAFKA_CA_CERT", ""),
		OrderServiceURL:    getEnv("ORDER_SERVICE_URL", "http://order-service:8082"),
		DGISAPIKey:         getEnv("DGIS_API_KEY", ""), // Демо-ключ: 75512fc3-d420-423d-b84e-6e4bcc492f21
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

