package config

import (
	"os"
	"strings"
)

type Config struct {
	DatabaseURL        string
	RedisURL           string
	RedisSentinelAddrs []string
	RedisMasterName    string
	JWTSecret          string
	ServerPort         string
	GRPCPort           string
	Environment        string
}

func Load() *Config {
	// Database URL
	databaseURL := getEnv("DATABASE_URL", "")
	if databaseURL == "" {
		databaseURL = getEnv("POSTGRES_URL", "")
	}
	if databaseURL == "" {
		databaseURL = "postgres://user:password@localhost:5432/zephyrvpn?sslmode=disable"
	}

	// Redis URL
	redisURL := getEnv("REDIS_URL", "")
	if redisURL == "" {
		redisURL = getEnv("REDISCLOUD_URL", "")
	}
	if redisURL == "" {
		redisURL = "redis://localhost:6379/0"
	}

	// Redis Sentinel
	sentinelAddrsStr := getEnv("REDIS_SENTINEL_ADDRS", "")
	var sentinelAddrs []string
	if sentinelAddrsStr != "" {
		sentinelAddrs = strings.Split(sentinelAddrsStr, ",")
		for i := range sentinelAddrs {
			sentinelAddrs[i] = strings.TrimSpace(sentinelAddrs[i])
		}
	}

	masterName := getEnv("REDIS_MASTER_NAME", "mymaster")

	return &Config{
		DatabaseURL:        databaseURL,
		RedisURL:           redisURL,
		RedisSentinelAddrs: sentinelAddrs,
		RedisMasterName:    masterName,
		JWTSecret:          getEnv("JWT_SECRET", "your-secret-key-change-in-production"),
		ServerPort:         getEnv("PORT", "8081"),
		GRPCPort:           getEnv("GRPC_PORT", "50052"),
		Environment:        getEnv("ENV", "development"),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
