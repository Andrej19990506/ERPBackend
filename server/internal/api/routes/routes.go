package routes

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"gorm.io/gorm"
	"zephyrvpn/server/internal/api"
	"zephyrvpn/server/internal/middleware"
)

// Deps содержит все контроллеры и зависимости для регистрации роутов.
// Поля могут быть nil — соответствующие роуты не регистрируются.
type Deps struct {
	// Основные (создаются в main до вызова RegisterRoutes)
	OrderController    *api.OrderController
	ERPController      *api.ERPController
	StationsController *api.StationsController
	StaffController    *api.StaffController
	// Остальные (опционально)
	AuthController                *api.AuthController
	AdminController               *api.AdminController
	BranchController              *api.BranchController
	NomenclatureController        *api.NomenclatureController
	StockController               *api.StockController
	ProductionController          *api.ProductionController
	InventoryController           *api.InventoryController
	RecipeController              *api.RecipeController
	TechnologistController        *api.TechnologistController
	LegalEntityController         *api.LegalEntityController
	CounterpartyController        *api.CounterpartyController
	FinanceController             *api.FinanceController
	PurchaseOrderController       *api.PurchaseOrderController
	ProcurementPlanningController *api.ProcurementPlanningController
	ProcurementCatalogController  *api.ProcurementCatalogController
	CustomPizzaController         *api.CustomPizzaController
	// Для middleware
	JWTSecret string
	DB        *gorm.DB
}

// RegisterRoutes регистрирует middleware, health, все группы и роуты на r.
func RegisterRoutes(r *gin.Engine, deps *Deps) {
	// Health (до CORS для Railway)
	r.GET("/api/v1/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"service": "ERP Server",
			"version": "1.0.0",
		})
	})

	// ——— Static files (images, etc.) ———
	staticDir := "./static"
	if err := os.MkdirAll(filepath.Join(staticDir, "images"), 0755); err != nil {
		log.Printf("⚠️ Не удалось создать директорию static/images: %v", err)
	}
	r.Static("/static", staticDir)
	log.Println("🖼️  Static files served from ./static at /static")

	// ——— Frontend HTML pages ———
	frontendDir := "./frontend"
	r.Static("/frontend", frontendDir)

	// Админ-панель для управления ИП и филиалами
	r.GET("/admin", func(c *gin.Context) {
		htmlPath := filepath.Join(frontendDir, "admin.html")
		if _, err := os.Stat(htmlPath); os.IsNotExist(err) {
			c.String(http.StatusNotFound, "Admin page not found")
			return
		}
		c.File(htmlPath)
	})
	log.Println("🔧 Admin panel available at /admin")

	// ——— Image Upload ———
	r.POST("/api/v1/upload/image", func(c *gin.Context) {
		file, header, err := c.Request.FormFile("image")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Файл не найден: " + err.Error()})
			return
		}
		defer file.Close()

		// Валидация расширения
		ext := strings.ToLower(filepath.Ext(header.Filename))
		allowed := map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true}
		if !allowed[ext] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Допустимые форматы: jpg, jpeg, png, webp, gif"})
			return
		}

		// Сохраняем с уникальным именем
		filename := fmt.Sprintf("%s%s", uuid.New().String(), ext)
		savePath := filepath.Join(staticDir, "images", filename)
		out, err := os.Create(savePath)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка сохранения файла"})
			return
		}
		defer out.Close()

		if _, err = io.Copy(out, file); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка записи файла"})
			return
		}

		url := fmt.Sprintf("/static/images/%s", filename)
		log.Printf("📸 Загружено изображение: %s", url)
		c.JSON(http.StatusOK, gin.H{
			"url":      url,
			"full_url": fmt.Sprintf("http://localhost:8080%s", url),
			"filename": filename,
		})
	})

	// Логирование запросов
	r.Use(func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		method := c.Request.Method
		c.Next()
		log.Printf("🌐 %s %s - Status: %d - Latency: %v", method, path, c.Writer.Status(), time.Since(start))
	})

	// CORS
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, PATCH, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	})

	apiGroup := r.Group("/api/v1")

	// ——— Auth ———
	if deps.AuthController != nil {
		authGroup := apiGroup.Group("/auth")
		authGroup.POST("/login", deps.AuthController.Login)
		authGroup.POST("/super-admin/login", deps.AuthController.SuperAdminLogin)
		authGroup.POST("/refresh", deps.AuthController.RefreshToken)
		authGroup.POST("/logout", deps.AuthController.Logout)
		log.Println("🔐 Auth endpoints enabled: /api/v1/auth/login, /api/v1/auth/super-admin/login, /api/v1/auth/refresh, /api/v1/auth/logout")
	}

	// ——— Order (магазин) ———
	if deps.OrderController != nil {
		apiGroup.POST("/order", deps.OrderController.CreateOrder)
	}

	// ——— Staff (для Wails, дубль в erp) ———
	if deps.StaffController != nil {
		apiGroup.GET("/staff", deps.StaffController.GetStaff)
	}

	// ——— Menu ———
	apiGroup.GET("/menu", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"pizzas": api.GetAvailablePizzas(),
			"extras": api.GetAvailableExtras(),
			"sets":   api.GetAvailableSets(),
		})
	})
	menuGroup := apiGroup.Group("/menu")
	{
		menuGroup.GET("/pizzas", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"pizzas": api.GetAvailablePizzas()}) })
		menuGroup.GET("/extras", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"extras": api.GetAvailableExtras()}) })
		menuGroup.GET("/sets", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"sets": api.GetAvailableSets()}) })
	}

	// ——— ERP ———
	if deps.ERPController == nil || deps.StationsController == nil || deps.StaffController == nil {
		log.Println("⚠️ ERP group requires ERPController, StationsController, StaffController")
	} else {
		erpGroup := apiGroup.Group("/erp")
		// Защита ERP роутов: только admin, technologist, kitchen_staff
		if deps.JWTSecret != "" && deps.DB != nil {
			erpGroup.Use(middleware.AuthMiddleware(deps.JWTSecret, deps.DB))
			erpGroup.Use(middleware.RequireAny(
				[]string{"admin", "technologist", "kitchen_staff"},
				[]string{"Admin", "Technologist", "Cook", "Manager"},
			))
		}
		registerERPRoutes(erpGroup, deps)
	}

	// ——— Admin (меню) ———
	if deps.AdminController != nil {
		adminGroup := apiGroup.Group("/admin")
		// Защита Admin роутов: только admin, super_admin
		if deps.JWTSecret != "" && deps.DB != nil {
			adminGroup.Use(middleware.AuthMiddleware(deps.JWTSecret, deps.DB))
			adminGroup.Use(middleware.RequireAny(
				[]string{"admin"},
				[]string{"Admin", "SuperAdmin"},
			))
		}
		adminGroup.POST("/update-menu", deps.AdminController.UpdateMenu)
		adminGroup.GET("/menu-status", deps.AdminController.GetMenuStatus)
		log.Println("🔧 Admin endpoints enabled: /api/v1/admin/...")
	}

	// ——— Branches ———
	if deps.BranchController != nil {
		branchGroup := apiGroup.Group("/branches")
		branchGroup.GET("", deps.BranchController.GetBranches)
		branchGroup.GET("/:id", deps.BranchController.GetBranch)
		branchGroup.POST("", deps.BranchController.CreateBranch)
		branchGroup.PUT("/:id", deps.BranchController.UpdateBranch)
		branchGroup.DELETE("/:id", deps.BranchController.DeleteBranch)
		log.Println("🏢 Branch endpoints enabled: /api/v1/branches")
	}

	// ——— Nomenclature ———
	if deps.NomenclatureController != nil {
		nomenclatureGroup := apiGroup.Group("/inventory/nomenclature")
		registerNomenclatureRoutes(nomenclatureGroup, deps.NomenclatureController)
		log.Println("📦 Nomenclature endpoints enabled: /api/v1/inventory/nomenclature")
	}

	// ——— Stock ———
	if deps.StockController != nil {
		stockGroup := apiGroup.Group("/inventory/stock")
		registerStockRoutes(stockGroup, deps.StockController)
		log.Println("📊 Stock endpoints enabled: /api/v1/inventory/stock")
	}

	// ——— Production ———
	if deps.ProductionController != nil {
		productionGroup := apiGroup.Group("/production")
		productionGroup.POST("/explode-recipe", deps.ProductionController.ExplodeRecipe)
		productionGroup.POST("/acts", deps.ProductionController.CreateProductionAct)
		productionGroup.POST("/acts/confirm", deps.ProductionController.ConfirmProductionAct)
		productionGroup.GET("/validate-recipe", deps.ProductionController.ValidateRecipe)
		log.Println("🏭 Production endpoints enabled: /api/v1/production")
	}

	// ——— Inventory (WAC, UOM, KDS) ———
	if deps.InventoryController != nil {
		invGroup := apiGroup.Group("/inventory")
		registerInventoryRoutes(invGroup, deps.InventoryController)
		log.Println("📦 Inventory endpoints enabled: /api/v1/inventory")
	}

	// ——— Recipes ———
	if deps.RecipeController != nil {
		recipeGroup := apiGroup.Group("/recipes")
		registerRecipeRoutes(recipeGroup, deps.RecipeController)
		log.Println("📋 Recipe endpoints enabled: /api/v1/recipes")
	}

	// ——— Technologist ———
	if deps.TechnologistController != nil {
		technologistGroup := apiGroup.Group("/technologist")
		// Защита Technologist роутов: только technologist, admin
		if deps.JWTSecret != "" && deps.DB != nil {
			technologistGroup.Use(middleware.AuthMiddleware(deps.JWTSecret, deps.DB))
			technologistGroup.Use(middleware.RequireAny(
				[]string{"technologist", "admin"},
				[]string{"Technologist", "Admin", "SuperAdmin"},
			))
		}
		registerTechnologistRoutes(technologistGroup, deps.TechnologistController)
		log.Println("📋 Technologist endpoints enabled: /api/v1/technologist")
	}

	// ——— Custom Pizza (сборщик + конфликты) ———
	if deps.CustomPizzaController != nil {
		cpGroup := apiGroup.Group("/custom-pizza")
		// Пул ингредиентов
		cpGroup.GET("/pool", deps.CustomPizzaController.GetPool)
		cpGroup.POST("/pool", deps.CustomPizzaController.UpsertPoolItem)
		cpGroup.DELETE("/pool/:id", deps.CustomPizzaController.DeletePoolItem)
		// Конфликты
		cpGroup.GET("/conflicts", deps.CustomPizzaController.GetConflicts)
		cpGroup.POST("/conflicts", deps.CustomPizzaController.CreateConflict)
		cpGroup.PUT("/conflicts/:id", deps.CustomPizzaController.UpdateConflict)
		cpGroup.DELETE("/conflicts/:id", deps.CustomPizzaController.DeleteConflict)
		// Валидация
		cpGroup.POST("/validate", deps.CustomPizzaController.ValidateIngredients)
		// Конструктор (рецепт-шаблон + группы модификаторов)
		cpGroup.GET("/builder-config", deps.CustomPizzaController.GetBuilderConfig)
		cpGroup.PUT("/builder-recipe/:id", deps.CustomPizzaController.UpdateBuilderRecipe)
		cpGroup.GET("/modifier-groups/:group_id/modifiers", deps.CustomPizzaController.ListModifiers)
		cpGroup.POST("/modifier-groups/:group_id/modifiers", deps.CustomPizzaController.CreateModifier)
		cpGroup.GET("/modifier-groups", deps.CustomPizzaController.ListModifierGroups)
		cpGroup.POST("/modifier-groups", deps.CustomPizzaController.CreateModifierGroup)
		cpGroup.PUT("/modifier-groups/:id", deps.CustomPizzaController.UpdateModifierGroup)
		cpGroup.DELETE("/modifier-groups/:id", deps.CustomPizzaController.DeleteModifierGroup)
		cpGroup.PUT("/modifiers/:id", deps.CustomPizzaController.UpdateModifier)
		cpGroup.DELETE("/modifiers/:id", deps.CustomPizzaController.DeleteModifier)
		cpGroup.POST("/recipes/:recipe_id/modifier-groups", deps.CustomPizzaController.AttachModifierGroupToRecipe)
		cpGroup.DELETE("/recipes/:recipe_id/modifier-groups/:group_id", deps.CustomPizzaController.DetachModifierGroupFromRecipe)
		log.Println("🍕 CustomPizza endpoints enabled: /api/v1/custom-pizza")
	}

	// ——— Legal entities ———
	if deps.LegalEntityController != nil {
		legalEntityGroup := apiGroup.Group("/legal-entities")
		legalEntityGroup.GET("", deps.LegalEntityController.GetLegalEntities)
		legalEntityGroup.GET("/:id", deps.LegalEntityController.GetLegalEntity)
		legalEntityGroup.POST("", deps.LegalEntityController.CreateLegalEntity)
		legalEntityGroup.PUT("/:id", deps.LegalEntityController.UpdateLegalEntity)
		legalEntityGroup.DELETE("/:id", deps.LegalEntityController.DeleteLegalEntity)
		log.Println("🏢 LegalEntity endpoints enabled: /api/v1/legal-entities")
	}

	// ——— Finance (counterparties + transactions) ———
	if deps.CounterpartyController != nil || deps.FinanceController != nil {
		financeGroup := apiGroup.Group("/finance")
		// Защита Finance роутов: только admin, manager
		if deps.JWTSecret != "" && deps.DB != nil {
			financeGroup.Use(middleware.AuthMiddleware(deps.JWTSecret, deps.DB))
			financeGroup.Use(middleware.RequireAny(
				[]string{"admin"},
				[]string{"Admin", "Manager", "SuperAdmin"},
			))
		}
		if deps.CounterpartyController != nil {
			counterpartyGroup := financeGroup.Group("/counterparties")
			counterpartyGroup.GET("", deps.CounterpartyController.GetCounterparties)
			counterpartyGroup.POST("", deps.CounterpartyController.CreateCounterparty)
			counterpartyGroup.GET("/fetch-by-inn", deps.CounterpartyController.FetchCounterpartyByINN)
			counterpartyGroup.GET("/check-inn", deps.CounterpartyController.CheckINNDuplicate)
			counterpartyGroup.POST("/invoices", deps.CounterpartyController.CreateInvoice)
			counterpartyGroup.GET("/:id", deps.CounterpartyController.GetCounterparty)
			counterpartyGroup.PUT("/:id", deps.CounterpartyController.UpdateCounterparty)
			counterpartyGroup.DELETE("/:id", deps.CounterpartyController.DeleteCounterparty)
			log.Println("🤝 Counterparty endpoints enabled: /api/v1/finance/counterparties")
		}
		if deps.FinanceController != nil {
			transactionGroup := financeGroup.Group("/transactions")
			transactionGroup.GET("", deps.FinanceController.GetTransactions)
			transactionGroup.GET("/:id", deps.FinanceController.GetTransaction)
			transactionGroup.POST("", deps.FinanceController.CreateTransaction)
			financeGroup.GET("/counterparties/with-balances", deps.FinanceController.GetCounterpartiesWithBalances)
			log.Println("💰 Finance transaction endpoints enabled: /api/v1/finance/transactions")
		}
	}

	// ——— Purchase orders ———
	if deps.PurchaseOrderController != nil {
		purchaseOrderGroup := apiGroup.Group("/purchase-orders")
		purchaseOrderGroup.GET("", deps.PurchaseOrderController.GetPurchaseOrders)
		purchaseOrderGroup.GET("/:id", deps.PurchaseOrderController.GetPurchaseOrder)
		purchaseOrderGroup.POST("", deps.PurchaseOrderController.CreatePurchaseOrder)
		purchaseOrderGroup.PUT("/:id", deps.PurchaseOrderController.UpdatePurchaseOrder)
		purchaseOrderGroup.DELETE("/:id", deps.PurchaseOrderController.DeletePurchaseOrder)
		purchaseOrderGroup.POST("/:id/send", deps.PurchaseOrderController.SendPurchaseOrder)
		purchaseOrderGroup.POST("/:id/receive", deps.PurchaseOrderController.ReceivePurchaseOrder)
		purchaseOrderGroup.POST("/:id/cancel", deps.PurchaseOrderController.CancelPurchaseOrder)
		log.Println("📦 Purchase Order endpoints enabled: /api/v1/purchase-orders")
	}

	// ——— Procurement planning ———
	if deps.ProcurementPlanningController != nil {
		procurementGroup := apiGroup.Group("/procurement")
		procurementGroup.GET("/monthly-plan", deps.ProcurementPlanningController.GetMonthlyPlan)
		procurementGroup.PUT("/plan-cell", deps.ProcurementPlanningController.UpdatePlanCell)
		procurementGroup.POST("/submit-plan", deps.ProcurementPlanningController.SubmitPlan)
		log.Println("📅 Procurement Planning endpoints enabled: /api/v1/procurement")
	}

	// ——— Procurement catalog (тот же префикс /procurement) ———
	if deps.ProcurementCatalogController != nil {
		procurementCatalogGroup := apiGroup.Group("/procurement")
		procurementCatalogGroup.GET("/setup-template", deps.ProcurementCatalogController.GetSetupTemplate)
		procurementCatalogGroup.POST("/save-catalog", deps.ProcurementCatalogController.SaveCatalog)
		procurementCatalogGroup.GET("/catalog-item-price", deps.ProcurementCatalogController.GetCatalogItemPrice)
		procurementCatalogGroup.GET("/uom-rules", deps.ProcurementCatalogController.GetUoMConversionRules)
		procurementCatalogGroup.POST("/uom-rules", deps.ProcurementCatalogController.CreateUoMConversionRule)
		procurementCatalogGroup.PUT("/uom-rules/:id", deps.ProcurementCatalogController.UpdateUoMConversionRule)
		procurementCatalogGroup.DELETE("/uom-rules/:id", deps.ProcurementCatalogController.DeleteUoMConversionRule)
		procurementCatalogGroup.POST("/calculate-multiplier", deps.ProcurementCatalogController.CalculateMultiplier)
		log.Println("📋 Procurement Catalog endpoints enabled: /api/v1/procurement")
	}

	// ——— WebSockets ———
	apiGroup.GET("/ws", api.ServeWS)
}

func registerERPRoutes(erpGroup *gin.RouterGroup, deps *Deps) {
	if deps.OrderController != nil {
		erpGroup.POST("/orders", deps.OrderController.CreateOrder)
		log.Println("✅ POST /api/v1/erp/orders зарегистрирован (внешние интеграции)")
	}
	ec := deps.ERPController
	sc := deps.StationsController
	st := deps.StaffController

	erpGroup.GET("/orders", ec.GetOrders)
	erpGroup.GET("/orders/pending", ec.GetPendingOrders)
	erpGroup.GET("/orders/batch", ec.GetOrdersBatch)
	erpGroup.POST("/orders/:id/processed", ec.MarkOrderProcessed)
	erpGroup.GET("/orders/:id", ec.GetOrder)
	erpGroup.GET("/stats", ec.GetStats)
	erpGroup.GET("/revenue", ec.GetRevenue)
	erpGroup.GET("/kitchen-load", ec.GetKitchenLoad)
	erpGroup.GET("/kitchen/notifications", ec.GetKitchenNotifications)
	erpGroup.GET("/kitchen/notification-categories", ec.GetNotificationCategories)
	erpGroup.PATCH("/kitchen/notifications/:id/read", ec.MarkKitchenNotificationRead)
	erpGroup.GET("/kafka-config", ec.GetKafkaConfig)
	erpGroup.GET("/kafka-orders-count", ec.GetKafkaOrdersCount)
	erpGroup.GET("/kafka-orders-sample", ec.GetKafkaOrdersSample)

	erpGroup.GET("/slots", ec.GetSlots)
	erpGroup.GET("/slots/config", ec.GetSlotConfig)
	erpGroup.PUT("/slots/config", ec.UpdateSlotConfig)
	erpGroup.PUT("/slots/:slot_id/toggle", ec.ToggleSlot)
	erpGroup.PUT("/slots/:slot_id/disabled", ec.UpdateSlotDisabled)
	erpGroup.PUT("/slots/:slot_id/plan", ec.UpdateSlotPlan)
	erpGroup.PUT("/slots/plan/batch", ec.UpdateSlotsPlanBatch)
	erpGroup.PUT("/slots/:slot_id/capacity", ec.UpdateSlotCapacity)

	erpGroup.GET("/stations", sc.GetStations)
	erpGroup.GET("/stations/capabilities", sc.GetCapabilities)
	erpGroup.GET("/stations/:id/queue", sc.GetStationQueue)
	erpGroup.POST("/stations", sc.CreateStation)
	erpGroup.PUT("/stations/:id", sc.UpdateStation)
	erpGroup.DELETE("/stations/:id", sc.DeleteStation)
	erpGroup.PUT("/stations/:id/orders/:order_id/items/:item_index", sc.UpdateOrderItemStatus)

	erpGroup.GET("/staff", st.GetStaff)
	erpGroup.GET("/staff/roles", st.GetAvailableRoles)
	erpGroup.POST("/staff", st.CreateStaff)
	erpGroup.PUT("/staff/:id", st.UpdateStaff)
	erpGroup.PUT("/staff/:id/status", st.UpdateStaffStatus)
	erpGroup.DELETE("/staff/:id", st.DeleteStaff)
	erpGroup.POST("/staff/pin-auth", st.PinCodeAuth)
	erpGroup.POST("/staff/bind-station", st.BindStation)
	erpGroup.POST("/staff/pulse", st.SendPulse)
	erpGroup.GET("/ws", api.ServeERPWS)
}

func registerNomenclatureRoutes(g *gin.RouterGroup, c *api.NomenclatureController) {
	g.GET("", c.GetNomenclatureItems)
	g.GET("/suggest-sku", c.SuggestSKU)
	g.GET("/:id", c.GetNomenclatureItem)
	g.POST("", c.CreateNomenclatureItem)
	g.PUT("/:id", c.UpdateNomenclatureItem)
	g.DELETE("/:id", c.DeleteNomenclatureItem)
	g.POST("/upload-file", c.UploadNomenclatureFile)
	g.POST("/parse-file", c.ParseNomenclatureFile)
	g.POST("/validate-import", c.ValidateNomenclatureImport)
	g.POST("/import", c.ImportNomenclature)
	g.GET("/categories", c.GetNomenclatureCategories)
	g.POST("/categories", c.CreateNomenclatureCategory)
	g.PUT("/categories/:id", c.UpdateNomenclatureCategory)
	g.DELETE("/categories/:id", c.DeleteNomenclatureCategory)
}

func registerStockRoutes(g *gin.RouterGroup, c *api.StockController) {
	g.GET("", c.GetStockItems)
	g.GET("/at-risk", c.GetAtRiskInventory)
	g.GET("/expiry-alerts", c.GetExpiryAlerts)
	g.GET("/movements", c.GetStockMovements)
	g.GET("/batches-history", c.GetBatchesHistory)
	g.POST("/process-sale", c.ProcessSaleDepletion)
	g.POST("/commit-production", c.CommitProduction)
	g.POST("/recipes/prime-cost-preview", c.PrimeCostPreview)
	g.GET("/recipes/:id/prime-cost", c.GetRecipePrimeCost)
	g.POST("/check-expiry-alerts", c.CheckExpiryAlerts)
	g.POST("/process-inbound-invoice", c.ProcessInboundInvoice)
	g.GET("/invoices", c.GetInvoices)
	g.POST("/invoices", c.CreateInvoice)
	g.PUT("/invoices/:id", c.UpdateInvoice)
	g.DELETE("/invoices/:id", c.DeleteInvoice)
}

func registerInventoryRoutes(g *gin.RouterGroup, c *api.InventoryController) {
	g.POST("/goods-receipt", c.ProcessGoodsReceipt)
	g.POST("/kds-depletion", c.ProcessKDSDepletion)
	g.POST("/check-stock", c.CheckRecipeStock)
	g.GET("/ledger", c.GetProductInventory)
	g.GET("/log", c.GetInventoryLog)
	g.POST("/adjust", c.AdjustStock)
	g.GET("/uom-conversions", c.GetProductConversions)
	g.POST("/uom-conversions", c.CreateProductConversion)
	g.PUT("/uom-conversions/:id", c.UpdateProductConversion)
	g.DELETE("/uom-conversions/:id", c.DeleteProductConversion)
	g.GET("/cached-stock", c.GetCachedStock)
	g.POST("/rebuild", c.RebuildInventory)
	g.POST("/invalidate-cache", c.InvalidateCache)
}

func registerRecipeRoutes(g *gin.RouterGroup, c *api.RecipeController) {
	g.GET("", c.GetRecipes)
	g.GET("/:id", c.GetRecipe)
	g.POST("", c.CreateRecipe)
	g.POST("/unified-create", c.UnifiedCreateMenuItem)
	g.PUT("/:id", c.UpdateRecipe)
	g.PUT("/:id/stations", c.PatchRecipeStations)
	g.PUT("/:id/menu-item", c.PatchRecipeMenuItemID)
	g.DELETE("/:id", c.DeleteRecipe)
	g.GET("/orphaned-ingredients", c.FindOrphanedIngredients)
	g.GET("/folder", c.GetFolderContent)
	g.POST("/nodes", c.CreateNode)
	g.GET("/nodes/:id/path", c.GetNodePath)
	g.PUT("/nodes/:id", c.UpdateNode)
	g.PUT("/nodes/:id/position", c.UpdateNodePosition)
	g.DELETE("/nodes/:id", c.DeleteNode)

	// Варианты блюда (размер + тесто + цена)
	g.GET("/:id/variants", c.GetVariants)
	g.POST("/:id/variants", c.CreateVariant)
	g.PUT("/:id/variants", c.BulkSaveVariants)
	g.PUT("/:id/variants/:variantId", c.UpdateVariant)
	g.DELETE("/:id/variants/:variantId", c.DeleteVariant)

	// Ингредиенты вариантов
	g.GET("/:id/variants/:variantId/ingredients", c.GetVariantIngredients)
	g.PUT("/:id/variants/:variantId/ingredients", c.SaveVariantIngredients)

	// Допы конкретного рецепта
	g.GET("/:id/extras", c.GetRecipeExtras)
	g.PUT("/:id/extras", c.BulkSaveRecipeExtras)
}

func registerTechnologistRoutes(g *gin.RouterGroup, c *api.TechnologistController) {
	g.GET("/dashboard", c.GetProductionDashboard)
	g.GET("/recipes/:id/versions", c.GetRecipeVersions)
	g.GET("/recipes/:id/usage-tree", c.GetRecipeUsageTree)
	g.POST("/training-materials", c.CreateTrainingMaterial)
	g.GET("/recipes/:id/training-materials", c.GetTrainingMaterials)
	g.POST("/recipe-exams", c.CreateRecipeExam)
	g.GET("/recipes/:id/exams", c.GetRecipeExams)
	g.GET("/staff/:id/recipe-exams", c.GetStaffRecipeExams)
	g.POST("/unified-create", c.UnifiedCreateMenuItem)
	g.POST("/activate-for-menu", c.ActivateForMenu)
	g.GET("/extras", c.GetExtras)
	g.POST("/extras/full", c.CreateExtraFull)
	g.POST("/extras", c.CreateExtra)
	g.PUT("/extras/:id", c.UpdateExtra)
	g.DELETE("/extras/:id", c.DeleteExtra)
	g.GET("/pizzas/:pizza_name/extras", c.GetPizzaExtras)
	g.POST("/pizzas/:pizza_name/extras", c.AddPizzaExtra)
	g.PUT("/pizzas/:pizza_name/extras/:extra_id", c.UpdatePizzaExtra)
	g.DELETE("/pizzas/:pizza_name/extras/:extra_id", c.RemovePizzaExtra)
}
