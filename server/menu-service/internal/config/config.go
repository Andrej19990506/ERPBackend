package config

import (
	"os"
	"strconv"
)

type Config struct {
	// Server
	ServerPort string
	
	// Database
	DatabaseURL string
	
	// Redis
	RedisURL           string
	RedisSentinelAddrs []string
	RedisMasterName    string
	
	// Cache
	CacheTTLMinutes int // TTL кэша в минутах (5-60)
	
	Environment string
}

func Load() *Config {
	// Redis Sentinel
	sentinelAddrsStr := getEnv("REDIS_SENTINEL_ADDRS", "")
	var sentinelAddrs []string
	if sentinelAddrsStr != "" {
		// Парсим через запятую
		for _, addr := range split(sentinelAddrsStr, ",") {
			if trimmed := trim(addr); trimmed != "" {
				sentinelAddrs = append(sentinelAddrs, trimmed)
			}
		}
	}

	return &Config{
		ServerPort: getEnv("PORT", "8083"),
		
		DatabaseURL: getEnv("DATABASE_URL", "postgres://pizza_admin:pizza_secure_pass_2024@localhost:5432/pizza_db?sslmode=disable"),
		
		RedisURL:           getEnv("REDIS_URL", "redis://localhost:6379/0"),
		RedisSentinelAddrs: sentinelAddrs,
		RedisMasterName:     getEnv("REDIS_MASTER_NAME", "mymaster"),
		
		CacheTTLMinutes: getEnvInt("CACHE_TTL_MINUTES", 30), // По умолчанию 30 минут
		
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

func split(s, sep string) []string {
	var result []string
	start := 0
	for i := 0; i < len(s); i++ {
		if i+len(sep) <= len(s) && s[i:i+len(sep)] == sep {
			result = append(result, s[start:i])
			start = i + len(sep)
			i += len(sep) - 1
		}
	}
	result = append(result, s[start:])
	return result
}

func trim(s string) string {
	start := 0
	end := len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n' || s[start] == '\r') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}

