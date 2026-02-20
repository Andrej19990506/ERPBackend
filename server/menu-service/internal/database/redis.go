package database

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// ConnectRedis подключается к Redis (с поддержкой Sentinel)
func ConnectRedis(redisURL string, sentinelAddrs []string, masterName string) (*redis.Client, error) {
	var rdb *redis.Client

	if len(sentinelAddrs) > 0 {
		// Используем Sentinel для HA
		rdb = redis.NewFailoverClient(&redis.FailoverOptions{
			MasterName:    masterName,
			SentinelAddrs: sentinelAddrs,
		})
		log.Printf("✅ Redis Sentinel connected (master: %s, sentinels: %v)", masterName, sentinelAddrs)
	} else if redisURL != "" {
		// Обычное подключение
		opt, err := redis.ParseURL(redisURL)
		if err != nil {
			return nil, err
		}
		rdb = redis.NewClient(opt)
		log.Println("✅ Redis connected")
	} else {
		return nil, nil
	}

	// Проверяем соединение
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, err
	}

	return rdb, nil
}

// CloseRedis закрывает соединение с Redis
func CloseRedis(rdb *redis.Client) {
	if rdb != nil {
		if err := rdb.Close(); err != nil {
			log.Printf("⚠️ Error closing Redis: %v", err)
		}
	}
}

