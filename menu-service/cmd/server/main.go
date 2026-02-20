package main

import (
	"log"
	"net"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"google.golang.org/grpc"

	"zephyrvpn/menu-service/internal/api"
	// "zephyrvpn/menu-service/internal/clients" // TODO: Раскомментировать когда понадобится nomenclatureClient
	"zephyrvpn/menu-service/internal/config"
	"zephyrvpn/menu-service/internal/database"
	menugrpc "zephyrvpn/menu-service/internal/grpc"
	"zephyrvpn/menu-service/internal/pb"
	"zephyrvpn/menu-service/internal/services"
	"zephyrvpn/menu-service/internal/utils"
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

	// Создаем обертку RedisClient для сервисов
	var redisUtil *utils.RedisClient
	if redisClient != nil {
		redisUtil = utils.NewRedisClient(redisClient)
	}

	// Инициализация MenuService
	// TODO: Передать nomenclatureClient в MenuService для замены прямого JOIN с nomenclature_items
	// nomenclatureClient := clients.NewNomenclatureClient(cfg.NomenclatureServiceURL)
	menuService := services.NewMenuService(db, redisUtil, cfg.CacheTTLMinutes)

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
	api.RegisterRoutes(r, menuService)

	// Запуск HTTP сервера
	port := cfg.ServerPort
	if port == "" {
		port = os.Getenv("PORT")
		if port == "" {
			port = "8083"
		}
	}

	// Запуск gRPC сервера (для внутренней коммуникации между микросервисами)
	go func() {
		grpcPort := cfg.GRPCPort
		if grpcPort == "" {
			grpcPort = "50054"
		}

		log.Printf("🔧 Initializing gRPC server on port %s...", grpcPort)
		lis, err := net.Listen("tcp", "0.0.0.0:"+grpcPort)
		if err != nil {
			log.Fatalf("❌ failed to listen gRPC: %v", err)
		}

		grpcServer := grpc.NewServer()
		menuGRPCServer := menugrpc.NewMenuGRPCServer(menuService)
		pb.RegisterMenuServiceServer(grpcServer, menuGRPCServer)

		log.Printf("📡 gRPC Server starting on port %s", grpcPort)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("❌ failed to serve gRPC: %v", err)
		}
	}()

	log.Printf("🚀 Menu Service starting on port %s (Cache TTL: %d minutes, gRPC: 50054)", port, cfg.CacheTTLMinutes)
	if err := r.Run("0.0.0.0:" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

