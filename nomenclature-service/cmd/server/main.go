package main

import (
	"context"
	"log"
	"net"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"google.golang.org/grpc"

	"zephyrvpn/nomenclature-service/internal/api"
	"zephyrvpn/nomenclature-service/internal/config"
	"zephyrvpn/nomenclature-service/internal/database"
	nomenclaturegrpc "zephyrvpn/nomenclature-service/internal/grpc"
	"zephyrvpn/nomenclature-service/internal/pb"
	"zephyrvpn/nomenclature-service/internal/services"
)

func main() {
	// Загружаем переменные окружения
	if err := godotenv.Load(); err != nil {
		log.Printf("ℹ️ .env файл не найден, используем переменные окружения системы")
	}

	// Загрузка конфигурации
	cfg := config.Load()

	// Подключение к PostgreSQL
	db, err := database.ConnectPostgres(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("❌ PostgreSQL connection failed: %v", err)
	}
	defer database.ClosePostgres(db)
	log.Println("✅ PostgreSQL connected")

	// Подключение к Redis (опционально)
	redisClient, err := database.ConnectRedis(cfg.RedisURL, cfg.RedisSentinelAddrs, cfg.RedisMasterName)
	if err != nil {
		log.Printf("⚠️ Redis connection failed: %v (continuing without Redis)", err)
		redisClient = nil
	} else {
		log.Println("✅ Redis connected")
	}
	defer database.CloseRedis(redisClient)

	// Инициализация утилит (dependency injection)
	uomNormalizer := services.NewUoMNormalizer()
	skuGenerator := services.NewSKUGenerator()
	uomService := services.NewUoMConversionService(db)

	// Инициализация сервисов
	crudService := services.NewNomenclatureCRUDService(db, uomNormalizer, skuGenerator, uomService)
	categoryService := services.NewNomenclatureCategoryService(db)
	
	// Инициализация auth-service (для проверки прав доступа)
	authService := services.NewAuthService(cfg.AuthServiceGRPC)
	if authService == nil {
		log.Printf("⚠️ Auth service недоступен, работаем без проверки прав")
	}

	// Инициализация Kafka consumer для асинхронной синхронизации с procurement-service
	syncConsumer := services.NewNomenclatureSyncConsumer(cfg.KafkaBrokers, crudService, db)
	defer syncConsumer.Close()
	
	// Запускаем consumer в фоне
	ctx := context.Background()
	syncConsumer.Start(ctx)

	// Инициализация контроллера
	controller := api.NewNomenclatureController(crudService, categoryService)

	// HTTP сервер (Gin)
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()

	// Middleware
	r.Use(gin.Logger())
	r.Use(gin.Recovery())

	// CORS
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	})

	// Регистрация роутов
	api.RegisterRoutes(r, controller, authService)

	// Запуск gRPC сервера
	go func() {
		grpcPort := cfg.GRPCPort
		if grpcPort == "" {
			grpcPort = "50055"
		}

		lis, err := net.Listen("tcp", ":"+grpcPort)
		if err != nil {
			log.Fatalf("failed to listen gRPC: %v", err)
		}

		grpcServer := grpc.NewServer()
		nomenclatureGRPCServer := nomenclaturegrpc.NewNomenclatureServer(crudService)
		pb.RegisterNomenclatureServiceServer(grpcServer, nomenclatureGRPCServer)

		log.Printf("📡 gRPC Server starting on port %s", grpcPort)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("failed to serve gRPC: %v", err)
		}
	}()

	// Запуск HTTP сервера
	port := cfg.ServerPort
	if port == "" {
		port = os.Getenv("PORT")
		if port == "" {
			port = "8085"
		}
	}

	log.Printf("🚀 Nomenclature Service starting on port %s", port)
	if err := r.Run("0.0.0.0:" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

