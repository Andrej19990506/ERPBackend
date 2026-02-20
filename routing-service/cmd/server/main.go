package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"

	"zephyrvpn/routing-service/internal/api"
	"zephyrvpn/routing-service/internal/config"
	"zephyrvpn/routing-service/internal/database"
	"zephyrvpn/routing-service/internal/kafka"
	"zephyrvpn/routing-service/internal/pb"
	"zephyrvpn/routing-service/internal/services"
)

func main() {
	// Загружаем конфигурацию
	cfg := config.Load()

	// Подключение к PostgreSQL
	db, err := database.ConnectPostgres(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("❌ Failed to connect to database: %v", err)
	}
	defer database.ClosePostgres(db)

	// Выполняем миграции
	if err := database.AutoMigrate(db); err != nil {
		log.Printf("⚠️ Migration warning: %v", err)
	}

	// Подключение к Redis
	var redisClient *redis.Client
	if cfg.RedisURL != "" {
		redis, err := database.ConnectRedis(cfg.RedisURL, cfg.RedisSentinelAddrs, cfg.RedisMasterName)
		if err != nil {
			log.Printf("⚠️ Redis connection failed: %v (continuing without cache)", err)
		} else {
			redisClient = redis
			defer redis.Close()
		}
	}

	// Создаем сервис маршрутизации
	routingService := services.NewRoutingService(db, redisClient, cfg.CacheTTLSeconds, cfg.DGISAPIKey)

	// Создаем HTTP handler
	routingHandler := api.NewRoutingHandler(routingService)

	// Настраиваем Gin
	if cfg.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	router := gin.Default()

	// Регистрируем роуты
	apiGroup := router.Group("/api/v1")
	{
		apiGroup.POST("/routing/find-branch", routingHandler.FindNearestBranch)
	}
	router.GET("/health", routingHandler.HealthCheck)

	// Запускаем HTTP сервер
	httpServer := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: router,
	}

	go func() {
		log.Printf("🚀 HTTP server starting on port %s", cfg.Port)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("❌ HTTP server failed: %v", err)
		}
	}()

	// Запускаем gRPC сервер
	go func() {
		grpcPort := cfg.GRPCPort
		if grpcPort == "" {
			grpcPort = "50058"
		}

		lis, err := net.Listen("tcp", ":"+grpcPort)
		if err != nil {
			log.Fatalf("❌ Failed to listen gRPC: %v", err)
		}

		grpcServer := grpc.NewServer()
		
		// Создаем gRPC сервер для маршрутизации
		routingGRPCServer := api.NewRoutingGRPCServer(routingService)
		pb.RegisterRoutingServiceServer(grpcServer, routingGRPCServer)

		log.Printf("📡 gRPC Server starting on port %s", grpcPort)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("❌ Failed to serve gRPC: %v", err)
		}
	}()

	// Запускаем Kafka consumer если настроен
	var kafkaConsumer *kafka.OrderRoutingConsumer
	if cfg.KafkaBrokers != "" {
		brokers := kafka.ParseKafkaBrokers(cfg.KafkaBrokers)
		if len(brokers) > 0 {
			consumer := kafka.NewOrderRoutingConsumer(
				brokers,
				"routing-service-group",
				"pizza-orders",
				routingService,
				cfg.OrderServiceURL,
				cfg.DGISAPIKey, // Передаем ключ 2ГИС для геокодирования
			)
			kafkaConsumer = consumer

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			go func() {
				log.Println("🚀 Starting Kafka consumer for order routing...")
				consumer.Start(ctx)
			}()
		} else {
			log.Println("⚠️ Kafka brokers not configured, skipping consumer")
		}
	} else {
		log.Println("⚠️ Kafka not configured, skipping consumer")
	}

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("🛑 Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Закрываем Kafka consumer
	if kafkaConsumer != nil {
		if err := kafkaConsumer.Close(); err != nil {
			log.Printf("⚠️ Error closing Kafka consumer: %v", err)
		}
	}

	if err := httpServer.Shutdown(ctx); err != nil {
		log.Fatalf("❌ Server forced to shutdown: %v", err)
	}

	log.Println("✅ Server exited")
}

