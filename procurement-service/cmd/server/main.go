package main

import (
	"log"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"zephyrvpn/procurement-service/internal/api"
	"zephyrvpn/procurement-service/internal/config"
	"zephyrvpn/procurement-service/internal/database"
	"zephyrvpn/procurement-service/internal/services"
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

	// Инициализация утилит и сервисов (dependency injection)
	uomNormalizer := services.NewUoMNormalizer()
	skuGenerator := services.NewSKUGenerator()
	pricingNormalizer := services.NewPricingNormalizer(db)
	
	// Инициализация адаптера для nomenclature-service (gRPC клиент вместо прямого доступа к БД)
	nomenclatureAdapter := services.NewNomenclatureAdapter(cfg.NomenclatureServiceURL, cfg.NomenclatureServiceGRPC, db)
	log.Printf("✅ Nomenclature service client initialized (gRPC: %s, HTTP fallback: %s)", cfg.NomenclatureServiceGRPC, cfg.NomenclatureServiceURL)
	
	// DEPRECATED: Старый NomenclatureService с прямым доступом к БД (оставлен для обратной совместимости)
	// nomenclatureService := services.NewNomenclatureService(db, uomNormalizer, skuGenerator)
	
	presentationService := services.NewCatalogPresentationService(db)
	
	// Kafka producer для асинхронной синхронизации с nomenclature-service
	syncProducer := services.NewNomenclatureSyncProducer(cfg.KafkaBrokers)
	defer syncProducer.Close()
	
	catalogService := services.NewProcurementCatalogService(
		db,
		nomenclatureAdapter, // Используем адаптер вместо прямого доступа к БД
		pricingNormalizer,
		presentationService,
		syncProducer, // Kafka producer для graceful degradation
	)
	uomService := services.NewUoMConversionService(db)

	// Инициализация контроллеров
	catalogController := api.NewProcurementCatalogController(catalogService, uomService)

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
	api.RegisterRoutes(r, catalogController)

	// Запуск HTTP сервера
	port := cfg.ServerPort
	if port == "" {
		port = os.Getenv("PORT")
		if port == "" {
			port = "8084"
		}
	}

	log.Printf("🚀 Procurement Service starting on port %s", port)
	if err := r.Run("0.0.0.0:" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

