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
	var client *redis.Client

	if len(sentinelAddrs) > 0 {
		// Sentinel mode
		client = redis.NewFailoverClient(&redis.FailoverOptions{
			MasterName:    masterName,
			SentinelAddrs: sentinelAddrs,
		})
	} else {
		// Standalone mode
		opts, err := redis.ParseURL(redisURL)
		if err != nil {
			// Fallback: парсим вручную
			opts = &redis.Options{
				Addr:     "localhost:6379",
				Password: "",
				DB:       0,
			}
			if redisURL != "" {
				// Простой парсинг redis://host:port/db
				if strings.HasPrefix(redisURL, "redis://") {
					parts := strings.Split(strings.TrimPrefix(redisURL, "redis://"), "/")
					if len(parts) > 0 {
						addrParts := strings.Split(parts[0], "@")
						if len(addrParts) > 1 {
							// Есть пароль
							authParts := strings.Split(addrParts[0], ":")
							if len(authParts) > 1 {
								opts.Password = authParts[1]
							}
							opts.Addr = addrParts[1]
						} else {
							opts.Addr = parts[0]
						}
						if len(parts) > 1 {
							// Есть номер БД
							if dbNum := parts[1]; dbNum != "" {
								opts.DB = 0 // Можно добавить парсинг номера БД
							}
						}
					}
				}
			}
		}
		client = redis.NewClient(opts)
	}

	// Проверяем подключение
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, err
	}

	log.Println("✅ Redis connected")
	return client, nil
}

// CloseRedis закрывает подключение к Redis
func CloseRedis(client *redis.Client) error {
	if client == nil {
		return nil
	}
	return client.Close()
}
