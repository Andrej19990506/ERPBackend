package main

import (
	"log"
	"net"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"google.golang.org/grpc"

	"zephyrvpn/order-service/internal/api"
	"zephyrvpn/order-service/internal/clients"
	"zephyrvpn/order-service/internal/config"
	"zephyrvpn/order-service/internal/database"
	"zephyrvpn/order-service/internal/pb"
	"zephyrvpn/order-service/internal/repositories"
	"zephyrvpn/order-service/internal/services"
	"zephyrvpn/order-service/internal/utils"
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

	// Подключение к Redis
	redisClient, err := database.ConnectRedis(cfg.RedisURL, cfg.RedisSentinelAddrs, cfg.RedisMasterName)
	if err != nil {
		log.Printf("⚠️ Redis connection failed: %v (continuing without Redis)", err)
		redisClient = nil
	} else {
		log.Println("✅ Redis connected")
	}
	defer database.CloseRedis(redisClient)

	// Создаем обертку RedisClient для сервисов (если Redis доступен)
	var redisUtil *utils.RedisClient
	if redisClient != nil {
		redisUtil = utils.NewRedisClient(redisClient)
	}

	// Инициализация репозиториев (best practice: dependency injection)
	orderRepo := repositories.NewOrderRepository(db) // db уже *gorm.DB
	redisRepo := repositories.NewRedisRepository(redisUtil)

	// Инициализация OrderService (единственный сервис в order-service)
	// Order-service отвечает ТОЛЬКО за создание, хранение и минимальную валидацию заказов
	// Меню получаем через menu-service (отдельный микросервис) по gRPC
	orderService := services.NewOrderService(orderRepo, redisRepo)

	// Инициализация gRPC клиента для menu-service (для валидации меню)
	var menuClient *clients.MenuClient
	if cfg.MenuServiceGRPC != "" {
		var err error
		menuClient, err = clients.NewMenuClient(cfg.MenuServiceGRPC)
		if err != nil {
			log.Printf("⚠️ Failed to connect to menu-service gRPC: %v (continuing without menu validation)", err)
			menuClient = nil
		} else {
			log.Println("✅ Menu-service gRPC client connected")
			defer menuClient.Close()
		}
	}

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
	api.RegisterRoutes(r, orderService, menuClient)

	// Запуск HTTP сервера
	port := cfg.ServerPort
	if port == "" {
		port = os.Getenv("PORT")
		if port == "" {
			port = "8082"
		}
	}

	// Запуск gRPC сервера
	go func() {
		grpcPort := cfg.GRPCPort
		if grpcPort == "" {
			grpcPort = "50053"
		}

		lis, err := net.Listen("tcp", ":"+grpcPort)
		if err != nil {
			log.Fatalf("failed to listen gRPC: %v", err)
		}

		grpcServer := grpc.NewServer()
		
		// Создаем gRPC сервер для заказов
		orderGRPCServer := api.NewOrderGRPCServer(
			cfg.KafkaBrokers,
			"", "", "", // Kafka auth (если нужно)
			orderService,
			menuClient, // gRPC клиент для menu-service
		)
		pb.RegisterOrderServiceServer(grpcServer, orderGRPCServer)

		log.Printf("📡 gRPC Server starting on port %s", grpcPort)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("failed to serve gRPC: %v", err)
		}
	}()

	log.Printf("🚀 Order Service starting on port %s", port)
	if err := r.Run("0.0.0.0:" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

