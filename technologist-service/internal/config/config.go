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

	// External Services
	AuthServiceGRPCURL string // gRPC адрес auth-service для аутентификации
	StockServiceGRPCURL string // gRPC адрес stock-service для расчета себестоимости
	NomenclatureServiceGRPCURL string // gRPC адрес nomenclature-service (будущий)

	// Database
	DatabaseURL string

	// Kafka
	KafkaBrokers []string
	KafkaTopicPrefix string

	// Environment
	Environment string
}

func Load() *Config {
	// Kafka brokers
	kafkaBrokersStr := getEnv("KAFKA_BROKERS", "localhost:9092")
	var kafkaBrokers []string
	if kafkaBrokersStr != "" {
		for _, addr := range strings.Split(kafkaBrokersStr, ",") {
			if trimmed := strings.TrimSpace(addr); trimmed != "" {
				kafkaBrokers = append(kafkaBrokers, trimmed)
			}
		}
	}

	return &Config{
		ServerPort: getEnv("PORT", "8086"),
		GRPCPort:   getEnv("GRPC_PORT", "50056"),

		AuthServiceGRPCURL: getEnv("AUTH_SERVICE_GRPC_URL", "localhost:50052"),
		StockServiceGRPCURL: getEnv("STOCK_SERVICE_GRPC_URL", "localhost:50055"),
		NomenclatureServiceGRPCURL: getEnv("NOMENCLATURE_SERVICE_GRPC_URL", "localhost:50057"),

		DatabaseURL: getEnv("DATABASE_URL", "postgres://pizza_admin:pizza_secure_pass_2024@localhost:5432/pizza_db?sslmode=disable&search_path=technologist"),

		KafkaBrokers: kafkaBrokers,
		KafkaTopicPrefix: getEnv("KAFKA_TOPIC_PREFIX", "zephyrvpn"),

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

