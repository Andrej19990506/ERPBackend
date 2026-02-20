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

	"zephyrvpn/organization-service/internal/api"
	"zephyrvpn/organization-service/internal/config"
	"zephyrvpn/organization-service/internal/database"
	"zephyrvpn/organization-service/internal/kafka"
	grpcServer "zephyrvpn/organization-service/internal/grpc"
	"zephyrvpn/organization-service/internal/pb"
	"zephyrvpn/organization-service/internal/services"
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

	// Инициализация Kafka producer
	var kafkaProducer *kafka.Producer
	if cfg.KafkaBrokers != "" {
		brokers := kafka.ParseKafkaBrokers(cfg.KafkaBrokers)
		if len(brokers) > 0 {
			dialer, err := kafka.CreateKafkaDialer(cfg.KafkaUsername, cfg.KafkaPassword, cfg.KafkaCACert)
			if err != nil {
				log.Printf("⚠️ Failed to create Kafka dialer: %v (continuing without Kafka)", err)
			} else {
				kafkaProducer = kafka.NewProducer(brokers, dialer)
				defer kafkaProducer.Close()
				log.Printf("✅ Kafka producer initialized")
			}
		}
	}

	// Создаем сервисы
	legalEntityService := services.NewLegalEntityService(db, redisClient, cfg.CacheTTLSeconds)
	branchService := services.NewBranchService(db, redisClient, cfg.CacheTTLSeconds, kafkaProducer)

	// Создаем контроллеры
	legalEntityController := api.NewLegalEntityController(legalEntityService)
	branchController := api.NewBranchController(branchService)

	// Настраиваем Gin
	if cfg.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	router := gin.Default()

	// Регистрируем роуты
	api.SetupRoutes(router, legalEntityController, branchController)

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
	grpcListener, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		log.Fatalf("❌ Failed to listen on gRPC port %s: %v", cfg.GRPCPort, err)
	}

	grpcServerInstance := grpc.NewServer()
	organizationGRPCServer := grpcServer.NewOrganizationGRPCServer(legalEntityService, branchService)
	pb.RegisterOrganizationServiceServer(grpcServerInstance, organizationGRPCServer)

	go func() {
		log.Printf("📡 gRPC Server starting on port %s", cfg.GRPCPort)
		if err := grpcServerInstance.Serve(grpcListener); err != nil {
			log.Fatalf("❌ gRPC server failed: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("🛑 Shutting down servers...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Останавливаем HTTP сервер
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("❌ HTTP server shutdown error: %v", err)
	}

	// Останавливаем gRPC сервер
	grpcServerInstance.GracefulStop()

	log.Println("✅ Servers stopped")
}

