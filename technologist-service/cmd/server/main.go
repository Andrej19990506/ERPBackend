package main

import (
	"log"
	"net"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"google.golang.org/grpc"

	"zephyrvpn/technologist-service/internal/api"
	"zephyrvpn/technologist-service/internal/clients"
	"zephyrvpn/technologist-service/internal/config"
	"zephyrvpn/technologist-service/internal/database"
	"zephyrvpn/technologist-service/internal/events"
	grpcserver "zephyrvpn/technologist-service/internal/grpc"
	"zephyrvpn/technologist-service/internal/middleware"
	"zephyrvpn/technologist-service/internal/services"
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

	// Инициализация AuthService (gRPC)
	authService := services.NewAuthService(cfg.AuthServiceGRPCURL)
	if authService == nil {
		log.Printf("⚠️ AuthService connection failed - API will work without authentication")
	}

	// Инициализация StockService клиента (gRPC)
	stockClient := clients.NewStockClient(cfg.StockServiceGRPCURL)
	if err := stockClient.Connect(); err != nil {
		log.Printf("⚠️ StockService connection failed (using mocks): %v", err)
	}
	defer stockClient.Close()

	// Инициализация Kafka eventPublisher
	eventPublisher := events.NewPublisher(cfg.KafkaBrokers, cfg.KafkaTopicPrefix)
	defer eventPublisher.Close()
	log.Println("✅ Kafka eventPublisher initialized")

	// Инициализация сервисов
	technologistService := services.NewTechnologistService(db, stockClient)
	recipeService := services.NewRecipeService(db, eventPublisher)
	recipeNodeService := services.NewRecipeNodeService(db)

	// Инициализация handlers
	handler := api.NewHandler(technologistService, recipeService, recipeNodeService)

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

	// Auth middleware (проверка токена через auth-service)
	if authService != nil {
		r.Use(middleware.AuthMiddleware(authService))
		log.Println("✅ Auth middleware enabled")
	} else {
		log.Println("⚠️ Auth middleware disabled (auth-service unavailable)")
	}

	// Health check (публичный endpoint)
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"status": "ok",
			"service": "technologist-service",
		})
	})

	// Регистрация API routes (с проверкой роли технолога)
	api.RegisterRoutes(r, handler)

	// Запуск HTTP сервера
	port := cfg.ServerPort
	if port == "" {
		port = os.Getenv("PORT")
		if port == "" {
			port = "8086"
		}
	}

	// Запуск gRPC сервера (для внутренней коммуникации)
	go func() {
		grpcPort := cfg.GRPCPort
		if grpcPort == "" {
			grpcPort = "50056"
		}

		lis, err := net.Listen("tcp", ":"+grpcPort)
		if err != nil {
			log.Fatalf("❌ Failed to listen on gRPC port %s: %v", grpcPort, err)
		}

		s := grpc.NewServer()
		
		// Регистрация gRPC сервисов
		recipeServer := grpcserver.NewRecipeServer(recipeService)
		// TODO: раскомментировать после генерации proto файлов
		// recipepb.RegisterRecipeServiceServer(s, recipeServer)
		_ = recipeServer // временно, чтобы не было ошибки компиляции

		log.Printf("🚀 gRPC server listening on :%s", grpcPort)
		if err := s.Serve(lis); err != nil {
			log.Fatalf("❌ Failed to serve gRPC: %v", err)
		}
	}()

	log.Printf("🚀 HTTP server listening on :%s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("❌ Failed to start HTTP server: %v", err)
	}
}

