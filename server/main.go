package main

import (
	"context"
	"log"
	"net"              // Оставляем один net
	"net/http"         // Оставляем net/http
	_ "net/http/pprof" // Для профилирования памяти
	"os"
	"runtime" // Для мониторинга памяти
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"google.golang.org/grpc"

	"go.temporal.io/sdk/worker"
	"zephyrvpn/server/internal/api"
	"zephyrvpn/server/internal/api/routes"
	"zephyrvpn/server/internal/config"
	"zephyrvpn/server/internal/database"
	"zephyrvpn/server/internal/models"
	"zephyrvpn/server/internal/pb"
	"zephyrvpn/server/internal/services"
	"zephyrvpn/server/internal/temporal"
	"zephyrvpn/server/internal/temporal/activities"
	"zephyrvpn/server/internal/utils"
)

func main() {
	// Загружаем переменные окружения из .env файла (если существует)
	// Игнорируем ошибку, если файл не найден (для production окружений)
	if err := godotenv.Load(); err != nil {
		log.Printf("ℹ️ .env файл не найден, используем переменные окружения системы")
	} else {
		log.Printf("✅ Переменные окружения загружены из .env файла")
	}

	// Загрузка конфигурации
	cfg := config.Load()

	// Логируем наличие DATABASE_URL (без пароля)
	if cfg.DatabaseURL != "" {
		safeURL := cfg.DatabaseURL
		if idx := strings.Index(safeURL, "@"); idx > 0 {
			if schemeIdx := strings.Index(safeURL, "://"); schemeIdx > 0 {
				safeURL = safeURL[:schemeIdx+3] + "***@" + safeURL[idx+1:]
			}
		}
		log.Printf("📋 DATABASE_URL установлен: %s", safeURL)
	} else {
		log.Printf("⚠️ DATABASE_URL не установлен, используется значение по умолчанию")
	}

	// Явно: к какой Kafka подключаемся (producer заказов, consumer, уведомления)
	kafkaBrokersEffective := cfg.KafkaBrokers
	if kafkaBrokersEffective == "" {
		kafkaBrokersEffective = "localhost:9092"
	}
	log.Printf("📡 Kafka: брокеры = %s (топики: pizza-orders, kitchen-notifications). Проверь KAFKA_BROKERS в .env / Railway.", kafkaBrokersEffective)

	// Подключение к PostgreSQL
	db, err := database.ConnectPostgres(cfg.DatabaseURL)
	if err != nil {
		log.Printf("❌ PostgreSQL connection failed: %v", err)
		log.Printf("⚠️ Продолжаем без БД (ограниченная функциональность)")
		log.Printf("💡 Убедитесь, что:")
		log.Printf("   1. PostgreSQL сервис добавлен в Railway")
		log.Printf("   2. Переменная DATABASE_URL установлена автоматически")
		log.Printf("   3. Сервисы связаны в Railway Dashboard")
		db = nil
	} else {
		defer database.ClosePostgres(db)

		// Выполняем миграции
		if err := models.AutoMigrate(db); err != nil {
			log.Printf("❌ Migration failed: %v", err)
			// Не продолжаем, если миграция критически важных таблиц не прошла
			log.Printf("⚠️ Continuing with limited functionality")
		} else {
			log.Println("✅ Database migrations completed")
		}
		// Рецепт-шаблон «Своя пицца» (один на систему) создаётся при старте, если ещё нет
		if err := models.EnsureCustomPizzaBuilderRecipe(db); err != nil {
			log.Printf("⚠️ EnsureCustomPizzaBuilderRecipe: %v", err)
		}
	}

	// Подключение к Redis
	// Подключение к Redis (с поддержкой Sentinel)
	redisClient, err := database.ConnectRedis(
		cfg.RedisURL,
		cfg.RedisSentinelAddrs,
		cfg.RedisMasterName,
	)
	var redisUtil *utils.RedisClient
	if err != nil {
		log.Printf("⚠️ Redis connection failed: %v (continuing without Redis)", err)
		redisClient = nil
		redisUtil = nil
	} else {
		redisUtil = utils.NewRedisClient(redisClient)
	}
	defer database.CloseRedis(redisClient)

	// Инициализация сервиса меню и загрузка из БД
	var menuService *services.MenuService
	if db != nil {
		menuService = services.NewMenuService(db, redisUtil)
		if err := menuService.LoadMenu(); err != nil {
			log.Printf("⚠️ Failed to load menu from DB: %v (using default menu)", err)
		} else {
			log.Println("✅ Menu loaded from database")
			// Запускаем автообновление меню (Redis Pub/Sub + fallback таймер)
			menuService.StartAutoReload()
		}
	} else {
		log.Println("⚠️ Menu service not started: PostgreSQL not available")
	}

	// Инициализируем филиалы по умолчанию
	// Филиалы теперь хранятся в БД через GORM, инициализация не требуется
	// Дефолтные филиалы можно создать через миграцию или API

	// Инициализация сервиса номенклатуры
	var nomenclatureService *services.NomenclatureService
	var pluService *services.PLUService
	if db != nil {
		nomenclatureService = services.NewNomenclatureService(db)

		// Инициализация сервиса PLU
		pluService = services.NewPLUService(db)
		// Загружаем стандартные PLU коды при старте
		if err := pluService.LoadStandardPLUCodes(); err != nil {
			log.Printf("⚠️ Failed to load standard PLU codes: %v", err)
		} else {
			log.Println("✅ PLU service initialized with standard codes")
		}

		// Связываем PLU сервис с Nomenclature сервисом для автоматической генерации SKU
		nomenclatureService.SetPLUService(pluService)
		log.Println("✅ Nomenclature service initialized with PLU support")
	} else {
		log.Println("⚠️ Nomenclature service not started: PostgreSQL not available")
	}

	// Инициализация сервиса юридических лиц
	var legalEntityService *services.LegalEntityService
	if db != nil {
		legalEntityService = services.NewLegalEntityService(db)
		log.Println("✅ LegalEntity service initialized")
	} else {
		log.Println("⚠️ LegalEntity service not started: PostgreSQL not available")
	}

	// Инициализация сервиса контрагентов
	var counterpartyService *services.CounterpartyService
	if db != nil {
		counterpartyService = services.NewCounterpartyService(db)
		log.Println("✅ Counterparty service initialized")
	} else {
		log.Println("⚠️ Counterparty service not started: PostgreSQL not available")
	}

	// Инициализация сервиса финансов
	var financeService *services.FinanceService
	if db != nil {
		financeService = services.NewFinanceService(db)
		log.Println("✅ Finance service initialized")
	} else {
		log.Println("⚠️ Finance service not started: PostgreSQL not available")
	}

	// Инициализация сервиса филиалов
	var branchService *services.BranchService
	if db != nil {
		branchService = services.NewBranchService(db)
		log.Println("✅ Branch service initialized")
	} else {
		log.Println("⚠️ Branch service not started: PostgreSQL not available")
	}

	// Инициализация сервиса остатков
	var stockService *services.StockService
	if db != nil {
		stockService = services.NewStockService(db)
		log.Println("✅ Stock service initialized")

		// Связываем сервис контрагентов и финансов со сервисом остатков (если доступны)
		if counterpartyService != nil {
			stockService.SetCounterpartyService(counterpartyService)
			log.Println("✅ Stock service linked with Counterparty service")
		}
		if financeService != nil {
			stockService.SetFinanceService(financeService)
			log.Println("✅ Stock service linked with Finance service")
		}

		// Запускаем периодическую проверку сроков годности (каждые 5 минут)
		go func() {
			ticker := time.NewTicker(5 * time.Minute)
			defer ticker.Stop()
			for range ticker.C {
				if err := stockService.CheckAndCreateExpiryAlerts(); err != nil {
					log.Printf("⚠️ Ошибка проверки сроков годности: %v", err)
				}
			}
		}()
		log.Println("⏰ Автоматическая проверка сроков годности запущена (каждые 5 минут)")
	} else {
		log.Println("⚠️ Stock service not started: PostgreSQL not available")
	}

	// Инициализация сервиса рецептов
	var recipeService *services.RecipeService
	if db != nil {
		recipeService = services.NewRecipeService(db)
		if stockService != nil {
			recipeService.SetStockService(stockService)
		}
		// Настраиваем Redis для инвалидации кэша меню при обновлении рецептов
		if redisUtil != nil {
			recipeService.SetRedisUtil(redisUtil)
		}
		log.Println("✅ Recipe service initialized")
	} else {
		log.Println("⚠️ Recipe service not started: PostgreSQL not available")
	}

	// Инициализация сервиса технолога
	var technologistService *services.TechnologistService
	if db != nil {
		technologistService = services.NewTechnologistService(db)
		log.Println("✅ Technologist service initialized")
	} else {
		log.Println("⚠️ Technologist service not started: PostgreSQL not available")
	}

	// Инициализация сервиса заказов на закупку
	var purchaseOrderService *services.PurchaseOrderService
	if db != nil && stockService != nil {
		purchaseOrderService = services.NewPurchaseOrderService(db, stockService)
		log.Println("✅ Purchase Order service initialized")
	} else {
		log.Println("⚠️ Purchase Order service not started: PostgreSQL or Stock service not available")
	}

	// Планирование закупок и прогноз спроса — отключены (фокус на приёме заказов)
	var procurementPlanningService *services.ProcurementPlanningService // nil, не создаём

	// Инициализация сервиса каталога поставщиков
	var procurementCatalogService *services.ProcurementCatalogService
	if db != nil {
		procurementCatalogService = services.NewProcurementCatalogService(db)
		log.Println("✅ Procurement Catalog service initialized")
	} else {
		log.Println("⚠️ Procurement Catalog service not started: PostgreSQL not available")
	}

	// Инициализация сервиса инвентаризации (WAC, UOM, Redis cache)
	var inventoryService *services.InventoryService
	if db != nil {
		inventoryService = services.NewInventoryService(db, redisUtil)
		log.Println("✅ Inventory service initialized (WAC, UOM conversions, Redis cache)")
	} else {
		log.Println("⚠️ Inventory service not started: PostgreSQL not available")
	}

	// Отключаем логи для бешеной скорости
	gin.SetMode(gin.ReleaseMode)

	// Создаем пустой движок без лишних прослоек
	r := gin.New()

	// Health и остальные роуты регистрируются в routes.RegisterRoutes (в т.ч. до CORS для Railway)

	// Логирование всех запросов
	r.Use(func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		method := c.Request.Method

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()
		log.Printf("🌐 %s %s - Status: %d - Latency: %v", method, path, status, latency)
	})

	// CORS для фронтенда
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	})

	// Auth controller (роуты регистрируются в routes.RegisterRoutes)
	var authController *api.AuthController
	if db != nil {
		authController = api.NewAuthController(db, cfg)
	}

	// Producer уведомлений для кухни (Kafka) — при нехватке ингредиентов заказ не блокируется, уведомление уходит в KDS
	var notificationProducer *api.KitchenNotificationProducer
	if cfg.KafkaBrokers != "" {
		notificationProducer = api.NewKitchenNotificationProducer(cfg.KafkaBrokers, cfg.KafkaUsername, cfg.KafkaPassword, cfg.KafkaCACert)
		if notificationProducer != nil {
			log.Println("✅ Kitchen notification producer (Kafka) инициализирован")
		}
	}

	// Контроллеры
	var orderController *api.OrderController
	if stockService != nil {
		orderController = api.NewOrderController(redisUtil, stockService, db, cfg.BusinessOpenHour, cfg.BusinessOpenMin, cfg.BusinessCloseHour, cfg.BusinessCloseMin, notificationProducer)
	} else {
		// Если StockService не доступен, создаем OrderController без проверки остатков
		orderController = api.NewOrderController(redisUtil, nil, db, cfg.BusinessOpenHour, cfg.BusinessOpenMin, cfg.BusinessCloseHour, cfg.BusinessCloseMin, notificationProducer)
		log.Println("⚠️ OrderController создан без StockService: проверка остатков отключена")
	}
	erpController := api.NewERPController(redisUtil, cfg.KafkaBrokers, db, cfg.BusinessOpenHour, cfg.BusinessOpenMin, cfg.BusinessCloseHour, cfg.BusinessCloseMin)
	stationsController := api.NewStationsController(db, redisUtil)
	staffController := api.NewStaffController(db, redisUtil)

	// Инициализация воркер-пула кухни
	kitchenWorkerPool := api.NewKitchenWorkerPool(redisUtil)
	// Запускаем 5 воркеров по умолчанию
	if redisUtil != nil {
		kitchenWorkerPool.SetWorkerCount(5)
		log.Println("👨‍🍳 Кухня: запущено 5 поваров по умолчанию")
	}

	// Запускаем WebSocket Hub для планшетов поваров
	go api.GlobalHub.Run()
	log.Println("📱 WebSocket Hub запущен для планшетов поваров")

	// Запускаем WebSocket Hub для ERP системы
	go api.ERPHub.Run()
	log.Println("🖥️ WebSocket Hub запущен для ERP системы")

	// KDS broadcast subscriber: Temporal worker публикует в Redis, API пересылает в WebSocket
	if redisUtil != nil {
		api.StartKDSBroadcastSubscriber(redisUtil)
	}

	// Temporal client and worker (order scheduling workflows)
	var temporalClient *temporal.Client
	if cfg.TemporalHost != "" && redisUtil != nil {
		tc, err := temporal.NewClient(temporal.ClientConfig{
			Host:      cfg.TemporalHost,
			Namespace: cfg.TemporalNamespace,
			TaskQueue: cfg.TemporalTaskQueue,
		})
		if err != nil {
			log.Printf("⚠️ Temporal client не инициализирован: %v (заказы со слотами идут в pending_slots)", err)
		} else {
			temporalClient = tc
			defer tc.Close()
			orderActs := &activities.OrderActivities{Redis: redisUtil}
			w := temporal.NewWorker(tc, orderActs)
			go func() {
				err := w.Run(worker.InterruptCh())
				if err != nil {
					log.Printf("⚠️ Temporal worker остановлен: %v", err)
				}
			}()
			log.Printf("✅ Temporal worker запущен (task queue: %s)", cfg.TemporalTaskQueue)
		}
	} else {
		log.Println("ℹ️ Temporal отключен (TEMPORAL_HOST не задан или Redis недоступен)")
	}

	// Инициализация OrderService для управления заказами и восстановления состояния
	var orderService *services.OrderService
	if db != nil && redisUtil != nil {
		// Конвертируем *gorm.DB в *sql.DB
		sqlDB, err := db.DB()
		if err != nil {
			log.Printf("⚠️ Ошибка получения *sql.DB из *gorm.DB: %v", err)
			orderService = nil
		} else {
			orderService = services.NewOrderService(sqlDB, redisUtil)
			log.Println("✅ OrderService инициализирован")

			// КРИТИЧНО: BootstrapState ПЕРЕД запуском Kafka consumer
			// Восстанавливаем активные заказы из PostgreSQL в Redis
			log.Println("🔄 Выполнение BootstrapState: восстановление состояния из PostgreSQL...")
			if err := orderService.BootstrapState(); err != nil {
				log.Printf("⚠️ BootstrapState завершился с ошибкой: %v (продолжаем работу)", err)
			} else {
				log.Println("✅ BootstrapState успешно завершен")
			}
		}
	} else {
		log.Println("⚠️ OrderService НЕ инициализирован: требуется PostgreSQL и Redis")
	}

	// Запускаем фоновую задачу архивирования старых заказов (раз в день)
	if orderService != nil {
		go func() {
			// Первый запуск через 1 час после старта
			time.Sleep(1 * time.Hour)

			// Затем каждые 24 часа
			ticker := time.NewTicker(24 * time.Hour)
			defer ticker.Stop()

			for {
				log.Println("🗄️ Запуск фоновой задачи архивирования старых заказов...")
				if err := orderService.ArchiveOldOrders(); err != nil {
					log.Printf("⚠️ Ошибка архивирования заказов: %v", err)
				}
				<-ticker.C
			}
		}()
		log.Println("✅ Фоновая задача архивирования заказов запущена (каждые 24 часа)")
	}

	// Запускаем Kafka Consumer для отправки заказов в WebSocket
	// ПОСЛЕ BootstrapState используем LastOffset, чтобы не обрабатывать старые заказы повторно
	if cfg.KafkaBrokers != "" && redisUtil != nil {
		log.Printf("📡 Kafka WS Consumer: используем брокеры: %s", cfg.KafkaBrokers)
		startFromLatest := orderService != nil
		var startScheduling api.StartOrderSchedulingFunc
		if temporalClient != nil {
			startScheduling = func(orderID, visibleAtRFC3339 string) error {
				_, err := temporalClient.StartOrderSchedulingWorkflow(context.Background(), temporal.OrderInput{
					OrderID:   orderID,
					VisibleAt: visibleAtRFC3339,
				})
				return err
			}
		}
		kafkaConsumer := api.NewKafkaWSConsumer(cfg.KafkaBrokers, "pizza-orders", redisUtil, cfg.KafkaUsername, cfg.KafkaPassword, cfg.KafkaCACert, startFromLatest, orderService, startScheduling)
		kafkaConsumer.Start()
		log.Printf("📡 Kafka WS Consumer запущен: GroupID=order-service-stable-group, StartOffset=%s",
			map[bool]string{true: "LastOffset (после bootstrap)", false: "FirstOffset"}[startFromLatest])
		defer kafkaConsumer.Stop()
	} else {
		if cfg.KafkaBrokers == "" {
			log.Println("⚠️ Kafka WS Consumer НЕ запущен: KAFKA_BROKERS не установлен")
		} else {
			log.Println("⚠️ Kafka WS Consumer НЕ запущен: Redis не настроен")
		}
	}

	// Kafka Consumer уведомлений для кухни: топик kitchen-notifications → БД + WebSocket (KDS не теряет уведомления при выключке)
	if cfg.KafkaBrokers != "" && db != nil {
		notificationsConsumer := api.NewKafkaNotificationsConsumer(cfg.KafkaBrokers, cfg.KafkaUsername, cfg.KafkaPassword, cfg.KafkaCACert, db)
		if notificationsConsumer != nil {
			notificationsConsumer.Start()
			defer notificationsConsumer.Stop()
		}
	}

	// Опциональные контроллеры для роутов (создаём до регистрации)
	var adminController *api.AdminController
	if menuService != nil {
		adminController = api.NewAdminController(menuService)
	}
	var branchController *api.BranchController
	if branchService != nil {
		branchController = api.NewBranchController(branchService)
	}
	var nomenclatureController *api.NomenclatureController
	if nomenclatureService != nil && pluService != nil {
		nomenclatureController = api.NewNomenclatureController(nomenclatureService, pluService)
		if menuService != nil {
			nomenclatureController.SetMenuService(menuService)
		}
	}
	var stockController *api.StockController
	if stockService != nil {
		stockController = api.NewStockController(stockService)
	}
	var productionController *api.ProductionController
	if db != nil {
		recipeExplosionService := services.NewRecipeExplosionService(db)
		productionController = api.NewProductionController(recipeExplosionService)
	}
	var inventoryController *api.InventoryController
	if inventoryService != nil {
		inventoryController = api.NewInventoryController(inventoryService)
	}
	var recipeController *api.RecipeController
	if recipeService != nil {
		recipeController = api.NewRecipeController(recipeService)
	}
	var technologistController *api.TechnologistController
	if technologistService != nil && recipeService != nil {
		technologistController = api.NewTechnologistController(technologistService, recipeService)
	}
	var legalEntityController *api.LegalEntityController
	if legalEntityService != nil {
		legalEntityController = api.NewLegalEntityController(legalEntityService)
	}
	var counterpartyController *api.CounterpartyController
	if counterpartyService != nil {
		counterpartyController = api.NewCounterpartyController(counterpartyService)
	}
	var financeController *api.FinanceController
	if financeService != nil {
		financeController = api.NewFinanceController(financeService)
	}
	var purchaseOrderController *api.PurchaseOrderController
	if purchaseOrderService != nil {
		purchaseOrderController = api.NewPurchaseOrderController(purchaseOrderService)
	}
	var procurementPlanningController *api.ProcurementPlanningController
	if procurementPlanningService != nil {
		procurementPlanningController = api.NewProcurementPlanningController(procurementPlanningService)
	}
	var procurementCatalogController *api.ProcurementCatalogController
	if db != nil && procurementCatalogService != nil {
		uomConversionService := services.NewUoMConversionService(db)
		procurementCatalogController = api.NewProcurementCatalogController(procurementCatalogService, uomConversionService)
	}

	deps := &routes.Deps{
		OrderController:               orderController,
		ERPController:                 erpController,
		StationsController:            stationsController,
		StaffController:               staffController,
		AuthController:                authController,
		AdminController:               adminController,
		BranchController:              branchController,
		NomenclatureController:        nomenclatureController,
		StockController:               stockController,
		ProductionController:          productionController,
		InventoryController:           inventoryController,
		RecipeController:              recipeController,
		TechnologistController:        technologistController,
		LegalEntityController:         legalEntityController,
		CounterpartyController:        counterpartyController,
		FinanceController:             financeController,
		PurchaseOrderController:       purchaseOrderController,
		ProcurementPlanningController: procurementPlanningController,
		ProcurementCatalogController:  procurementCatalogController,
		CustomPizzaController:         api.NewCustomPizzaController(db),
	}
	routes.RegisterRoutes(r, deps)

	go func() {
		lis, err := net.Listen("tcp", ":50051")
		if err != nil {
			log.Fatalf("failed to listen gRPC: %v", err)
		}
		var stationAssignService *services.StationAssignmentService
		if db != nil && redisUtil != nil {
			stationAssignService = services.NewStationAssignmentService(db, redisUtil)
		}
		grpcServer := grpc.NewServer()
		grpcOrderServer := api.NewOrderGRPCServer(redisUtil, cfg.KafkaBrokers, db, cfg.BusinessOpenHour, cfg.BusinessOpenMin, cfg.BusinessCloseHour, cfg.BusinessCloseMin, cfg.KafkaUsername, cfg.KafkaPassword, cfg.KafkaCACert, orderService, stockService, stationAssignService, notificationProducer)
		pb.RegisterOrderServiceServer(grpcServer, grpcOrderServer)

		log.Printf("📡 gRPC Server starting on port 50051")
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("failed to serve gRPC: %v", err)
		}
	}()
	// Запуск на порту из конфига
	port := cfg.ServerPort
	if port == "" {
		port = os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}
	}

	// Запуск HTTP сервера для pprof (профилирование памяти)
	// Доступен на http://localhost:6060/debug/pprof/
	go func() {
		pprofPort := "6060"
		log.Printf("🔍 pprof доступен на http://localhost:%s/debug/pprof/", pprofPort)
		log.Printf("   Используйте: go tool pprof http://localhost:%s/debug/pprof/heap", pprofPort)
		if err := http.ListenAndServe("localhost:"+pprofPort, nil); err != nil {
			log.Printf("⚠️ pprof server failed to start: %v", err)
		}
	}()

	// Периодическое логирование статистики памяти
	go func() {
		ticker := time.NewTicker(360 * time.Second) // Каждые 30 секунд
		defer ticker.Stop()

		for range ticker.C {
			logMemoryStats()
		}
	}()

	log.Printf("🚀 Server starting on port %s", port)
	log.Printf("📡 API доступен на http://0.0.0.0:%s/api/v1", port)
	if err := r.Run("0.0.0.0:" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

// logMemoryStats логирует текущую статистику использования памяти
func logMemoryStats() {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	// Конвертируем байты в мегабайты
	heapAllocMB := float64(m.HeapAlloc) / 1024 / 1024
	heapSysMB := float64(m.HeapSys) / 1024 / 1024
	heapInuseMB := float64(m.HeapInuse) / 1024 / 1024
	sysMB := float64(m.Sys) / 1024 / 1024
	numGC := m.NumGC
	numGoroutines := runtime.NumGoroutine()

	log.Printf("💾 Memory Stats: HeapAlloc=%.2f MB, HeapSys=%.2f MB, HeapInuse=%.2f MB, Sys=%.2f MB, GC=%d, Goroutines=%d",
		heapAllocMB, heapSysMB, heapInuseMB, sysMB, numGC, numGoroutines)

	// Предупреждение при большом количестве горутин
	if numGoroutines > 300 {
		log.Printf("⚠️ WARNING: High number of goroutines detected: %d (possible goroutine leak)", numGoroutines)
	}

	// Предупреждение при большом использовании памяти
	if heapAllocMB > 500 {
		log.Printf("⚠️ WARNING: High memory usage detected: %.2f MB (possible memory leak)", heapAllocMB)
	}
}
