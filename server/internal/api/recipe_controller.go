package api

import (
	"fmt"
	"log"
	"net/http"
	"strings"

	"zephyrvpn/server/internal/models"
	"zephyrvpn/server/internal/services"

	"github.com/gin-gonic/gin"
)

// RecipeController управляет API endpoints для рецептов
type RecipeController struct {
	recipeService *services.RecipeService
}

// NewRecipeController создает новый контроллер рецептов
func NewRecipeController(recipeService *services.RecipeService) *RecipeController {
	return &RecipeController{
		recipeService: recipeService,
	}
}

// GetRecipes возвращает список всех рецептов
// GET /api/v1/recipes?include_inactive=false
func (rc *RecipeController) GetRecipes(c *gin.Context) {
	includeInactive := c.DefaultQuery("include_inactive", "false") == "true"

	recipes, err := rc.recipeService.GetRecipes(includeInactive)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка получения рецептов",
			"details": err.Error(),
		})
		return
	}

	// Конвертируем StationIDs из JSON строки в массив для каждого рецепта
	recipesWithStationIDs := make([]map[string]interface{}, len(recipes))
	for i, recipe := range recipes {
		recipeMap := make(map[string]interface{})
		// Используем рефлексию или просто создаем новый объект с station_ids как массив
		stationIDs, _ := recipe.GetStationIDs()
		recipeMap["id"] = recipe.ID
		recipeMap["name"] = recipe.Name
		recipeMap["description"] = recipe.Description
		recipeMap["menu_item_id"] = recipe.MenuItemID
		recipeMap["station_ids"] = stationIDs // Возвращаем как массив
		recipeMap["portion_size"] = recipe.PortionSize
		recipeMap["unit"] = recipe.Unit
		recipeMap["is_semi_finished"] = recipe.IsSemiFinished
		recipeMap["is_custom_builder"] = recipe.IsCustomBuilder
		recipeMap["is_active"] = recipe.IsActive
		recipeMap["instruction_text"] = recipe.InstructionText
		recipeMap["video_url"] = recipe.VideoURL
		recipeMap["photo_urls"] = recipe.PhotoURLs
		recipeMap["created_at"] = recipe.CreatedAt
		recipeMap["updated_at"] = recipe.UpdatedAt
		recipeMap["ingredients"] = recipe.Ingredients
		recipesWithStationIDs[i] = recipeMap
	}

	c.JSON(http.StatusOK, gin.H{
		"recipes": recipesWithStationIDs,
		"count":   len(recipesWithStationIDs),
	})
}

// GetRecipe возвращает рецепт по ID
// GET /api/v1/recipes/:id
func (rc *RecipeController) GetRecipe(c *gin.Context) {
	recipeID := c.Param("id")
	if recipeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "ID рецепта не указан",
		})
		return
	}

	recipe, err := rc.recipeService.GetRecipe(recipeID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "Рецепт не найден",
			"details": err.Error(),
		})
		return
	}

	// Конвертируем StationIDs из JSON строки в массив
	stationIDs, _ := recipe.GetStationIDs()
	recipeResponse := map[string]interface{}{
		"id":               recipe.ID,
		"name":             recipe.Name,
		"description":      recipe.Description,
		"menu_item_id":     recipe.MenuItemID,
		"station_ids":      stationIDs, // Возвращаем как массив
		"portion_size":     recipe.PortionSize,
		"unit":             recipe.Unit,
		"is_semi_finished": recipe.IsSemiFinished,
		"is_active":        recipe.IsActive,
		"instruction_text": recipe.InstructionText,
		"video_url":        recipe.VideoURL,
		"photo_urls":       recipe.PhotoURLs,
		"created_at":       recipe.CreatedAt,
		"updated_at":       recipe.UpdatedAt,
		"ingredients":      recipe.Ingredients,
	}

	c.JSON(http.StatusOK, recipeResponse)
}

// CreateRecipeRequest представляет запрос на создание рецепта
// Поддерживает как старый формат (station_id), так и новый (station_ids)
type CreateRecipeRequest struct {
	models.Recipe
	StationIDs []string `json:"station_ids"` // Массив ID станций (новый формат)
}

// CreateRecipe создает новый рецепт
// POST /api/v1/recipes
func (rc *RecipeController) CreateRecipe(c *gin.Context) {
	log.Printf("📝 CreateRecipe: получен запрос на создание рецепта")

	var req CreateRecipeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("❌ CreateRecipe: ошибка парсинга JSON: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	// Привязка к станциям — опциональна при создании рецепта; для блюд в продажу настраивается в «Публикация меню»
	if len(req.StationIDs) > 0 {
		if err := req.Recipe.SetStationIDs(req.StationIDs); err != nil {
			log.Printf("❌ CreateRecipe: ошибка конвертации StationIDs: %v", err)
			c.JSON(http.StatusBadRequest, gin.H{
				"error":   "Ошибка обработки station_ids",
				"details": err.Error(),
			})
			return
		}
	} else {
		_ = req.Recipe.SetStationIDs([]string{}) // пустой массив — ок для полуфабрикатов и при создании
	}

	recipe := req.Recipe
	log.Printf("📝 CreateRecipe: данные рецепта получены - Name: %s, Ingredients: %d, StationIDs: %v",
		recipe.Name, len(recipe.Ingredients), req.StationIDs)

	// Валидация ингредиентов (циклические зависимости)
	// Примечание: проверка на дубликаты nomenclature_id/ingredient_recipe_id выполняется в сервисе
	for i, ingredient := range recipe.Ingredients {
		if ingredient.IngredientRecipeID != nil {
			if err := rc.recipeService.ValidateRecipeIngredient(recipe.ID, ingredient.IngredientRecipeID); err != nil {
				log.Printf("❌ CreateRecipe: ошибка валидации ингредиента #%d: %v", i+1, err)
				c.JSON(http.StatusBadRequest, gin.H{
					"error":   fmt.Sprintf("Ошибка валидации ингредиента #%d", i+1),
					"details": err.Error(),
				})
				return
			}
		}
	}

	// Создаем рецепт (все валидации и проверки выполняются внутри сервиса)
	if err := rc.recipeService.CreateRecipe(&recipe); err != nil {
		log.Printf("❌ CreateRecipe: ошибка создания рецепта в сервисе: %v", err)

		// Определяем статус код в зависимости от типа ошибки
		statusCode := http.StatusInternalServerError
		errorMsg := "Ошибка создания рецепта"

		// Если это ошибка валидации или дубликата, возвращаем 400
		if strings.Contains(err.Error(), "дубликат") ||
			strings.Contains(err.Error(), "валидации") ||
			strings.Contains(err.Error(), "должен быть указан") {
			statusCode = http.StatusBadRequest
			errorMsg = "Ошибка валидации данных"
		}

		c.JSON(statusCode, gin.H{
			"error":   errorMsg,
			"details": err.Error(),
		})
		return
	}

	// Загружаем созданный рецепт с полными данными (включая ингредиенты с preload)
	// Это гарантирует, что возвращаем "чистый" объект из БД, а не тот, что был передан в запросе
	createdRecipe, err := rc.recipeService.GetRecipe(recipe.ID)
	if err != nil {
		log.Printf("⚠️ CreateRecipe: рецепт создан, но не удалось загрузить для ответа: %v", err)
		// Возвращаем то, что есть (хотя это не идеально)
		stationIDs, _ := recipe.GetStationIDs()
		recipeResponse := map[string]interface{}{
			"id":               recipe.ID,
			"name":             recipe.Name,
			"description":      recipe.Description,
			"menu_item_id":     recipe.MenuItemID,
			"station_ids":      stationIDs,
			"portion_size":     recipe.PortionSize,
			"unit":             recipe.Unit,
			"is_semi_finished": recipe.IsSemiFinished,
			"is_active":        recipe.IsActive,
			"instruction_text": recipe.InstructionText,
			"video_url":        recipe.VideoURL,
			"photo_urls":       recipe.PhotoURLs,
			"created_at":       recipe.CreatedAt,
			"updated_at":       recipe.UpdatedAt,
			"ingredients":      recipe.Ingredients,
		}
		c.JSON(http.StatusCreated, recipeResponse)
		return
	}

	// Конвертируем StationIDs из JSON строки в массив
	stationIDs, _ := createdRecipe.GetStationIDs()
	recipeResponse := map[string]interface{}{
		"id":               createdRecipe.ID,
		"name":             createdRecipe.Name,
		"description":      createdRecipe.Description,
		"menu_item_id":     createdRecipe.MenuItemID,
		"station_ids":      stationIDs, // Возвращаем как массив
		"portion_size":     createdRecipe.PortionSize,
		"unit":             createdRecipe.Unit,
		"is_semi_finished": createdRecipe.IsSemiFinished,
		"is_active":        createdRecipe.IsActive,
		"instruction_text": createdRecipe.InstructionText,
		"video_url":        createdRecipe.VideoURL,
		"photo_urls":       createdRecipe.PhotoURLs,
		"created_at":       createdRecipe.CreatedAt,
		"updated_at":       createdRecipe.UpdatedAt,
		"ingredients":      createdRecipe.Ingredients,
	}

	log.Printf("✅ CreateRecipe: рецепт успешно создан - ID: %s, Name: %s, Ingredients: %d, StationIDs: %v",
		createdRecipe.ID, createdRecipe.Name, len(createdRecipe.Ingredients), stationIDs)
	c.JSON(http.StatusCreated, recipeResponse)
}

// UnifiedCreateMenuItem создает Menu Item (товар для продажи) в единой транзакции
// POST /api/v1/recipes/unified-create
func (rc *RecipeController) UnifiedCreateMenuItem(c *gin.Context) {
	log.Printf("📝 UnifiedCreateMenuItem: получен запрос на создание Menu Item")

	var request struct {
		Name             string                    `json:"name" binding:"required"`
		Description      string                    `json:"description"`
		Price            int                       `json:"price" binding:"required"`
		Ingredients      []models.RecipeIngredient `json:"ingredients" binding:"required"`
		NomenclatureData *models.NomenclatureItem  `json:"nomenclature_data" binding:"required"`
	}

	if err := c.ShouldBindJSON(&request); err != nil {
		log.Printf("❌ UnifiedCreateMenuItem: ошибка парсинга JSON: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	log.Printf("📝 UnifiedCreateMenuItem: данные получены - Name: %s, Price: %d, Ingredients: %d",
		request.Name, request.Price, len(request.Ingredients))

	// Создаем Menu Item в единой транзакции
	// Для старого API всегда создаем finished товар (isSemiFinished = false)
	createdRecipe, err := rc.recipeService.UnifiedCreateMenuItem(
		request.Name,
		request.Description,
		request.Price,
		request.Ingredients,
		request.NomenclatureData,
		false, // Старый API всегда создает finished товары
	)

	if err != nil {
		log.Printf("❌ UnifiedCreateMenuItem: ошибка создания: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка создания Menu Item",
			"details": err.Error(),
		})
		return
	}

	log.Printf("✅ UnifiedCreateMenuItem: Menu Item успешно создан - Recipe ID: %s, Name: %s",
		createdRecipe.ID, createdRecipe.Name)
	c.JSON(http.StatusCreated, createdRecipe)
}

// UpdateRecipe обновляет существующий рецепт
// PUT /api/v1/recipes/:id
func (rc *RecipeController) UpdateRecipe(c *gin.Context) {
	recipeID := c.Param("id")
	if recipeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "ID рецепта не указан",
		})
		return
	}

	var req CreateRecipeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	// Привязка к станциям настраивается в «Публикация меню», при создании/редактировании рецепта не проверяем
	if len(req.StationIDs) > 0 {
		if err := req.Recipe.SetStationIDs(req.StationIDs); err != nil {
			log.Printf("❌ UpdateRecipe: ошибка конвертации StationIDs: %v", err)
			c.JSON(http.StatusBadRequest, gin.H{
				"error":   "Ошибка обработки station_ids",
				"details": err.Error(),
			})
			return
		}
	} else {
		_ = req.Recipe.SetStationIDs([]string{})
	}

	recipe := req.Recipe

	// Валидация ингредиентов
	for _, ingredient := range recipe.Ingredients {
		if err := rc.recipeService.ValidateRecipeIngredient(recipeID, ingredient.IngredientRecipeID); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"error":   "Ошибка валидации ингредиента",
				"details": err.Error(),
			})
			return
		}
	}

	if err := rc.recipeService.UpdateRecipe(recipeID, &recipe); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка обновления рецепта",
			"details": err.Error(),
		})
		return
	}

	// Загружаем обновленный рецепт
	updatedRecipe, err := rc.recipeService.GetRecipe(recipeID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка загрузки обновленного рецепта",
			"details": err.Error(),
		})
		return
	}

	// Конвертируем StationIDs из JSON строки в массив
	stationIDs, _ := updatedRecipe.GetStationIDs()
	recipeResponse := map[string]interface{}{
		"id":                updatedRecipe.ID,
		"name":              updatedRecipe.Name,
		"description":       updatedRecipe.Description,
		"menu_item_id":      updatedRecipe.MenuItemID,
		"station_ids":       stationIDs, // Возвращаем как массив
		"portion_size":      updatedRecipe.PortionSize,
		"unit":              updatedRecipe.Unit,
		"is_semi_finished":  updatedRecipe.IsSemiFinished,
		"is_custom_builder": updatedRecipe.IsCustomBuilder,
		"is_active":         updatedRecipe.IsActive,
		"instruction_text":  updatedRecipe.InstructionText,
		"video_url":         updatedRecipe.VideoURL,
		"photo_urls":        updatedRecipe.PhotoURLs,
		"created_at":        updatedRecipe.CreatedAt,
		"updated_at":        updatedRecipe.UpdatedAt,
		"ingredients":       updatedRecipe.Ingredients,
	}

	c.JSON(http.StatusOK, recipeResponse)
}

// PatchRecipeStations обновляет только привязку рецепта к станциям (используется из «Публикация меню»).
// PUT /api/v1/recipes/:id/stations  body: { "station_ids": ["uuid1", "uuid2"] }
func (rc *RecipeController) PatchRecipeStations(c *gin.Context) {
	recipeID := c.Param("id")
	if recipeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID рецепта не указан"})
		return
	}
	var req struct {
		StationIDs []string `json:"station_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный JSON", "details": err.Error()})
		return
	}
	if err := rc.recipeService.UpdateRecipeStationIDs(recipeID, req.StationIDs); err != nil {
		log.Printf("❌ PatchRecipeStations: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "station_ids": req.StationIDs})
}

// PatchRecipeMenuItemID обновляет только привязку рецепта к номенклатуре (для «Публикация меню»).
// PUT /api/v1/recipes/:id/menu-item  body: { "menu_item_id": "uuid-номенклатуры" }
func (rc *RecipeController) PatchRecipeMenuItemID(c *gin.Context) {
	recipeID := c.Param("id")
	if recipeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID рецепта не указан"})
		return
	}
	var req struct {
		MenuItemID string `json:"menu_item_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный JSON", "details": err.Error()})
		return
	}
	if err := rc.recipeService.UpdateRecipeMenuItemID(recipeID, req.MenuItemID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "menu_item_id": req.MenuItemID})
}

// DeleteRecipe удаляет рецепт
// DELETE /api/v1/recipes/:id
func (rc *RecipeController) DeleteRecipe(c *gin.Context) {
	recipeID := c.Param("id")
	if recipeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "ID рецепта не указан",
		})
		return
	}

	if err := rc.recipeService.DeleteRecipe(recipeID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка удаления рецепта",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Рецепт успешно удален",
	})
}

// GetFolderContent возвращает содержимое папки
// GET /api/v1/recipes/folder?parent_id=xxx
func (rc *RecipeController) GetFolderContent(c *gin.Context) {
	parentID := c.Query("parent_id")
	var parentIDPtr *string
	if parentID != "" {
		parentIDPtr = &parentID
	}

	nodes, err := rc.recipeService.GetFolderContent(parentIDPtr)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка получения содержимого папки",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"nodes": nodes,
		"count": len(nodes),
	})
}

// CreateNode создает новый узел (папку или рецепт)
// POST /api/v1/recipes/nodes
func (rc *RecipeController) CreateNode(c *gin.Context) {
	var request struct {
		Name     string  `json:"name" binding:"required"`
		ParentID *string `json:"parent_id"`
		IsFolder bool    `json:"is_folder"`
		RecipeID *string `json:"recipe_id"`
	}

	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	node, err := rc.recipeService.CreateNode(request.Name, request.ParentID, request.IsFolder, request.RecipeID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Ошибка создания узла",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, node)
}

// GetNodePath возвращает путь к узлу
// GET /api/v1/recipes/nodes/:id/path
func (rc *RecipeController) GetNodePath(c *gin.Context) {
	nodeID := c.Param("id")
	if nodeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "ID узла не указан",
		})
		return
	}

	path, err := rc.recipeService.GetNodePath(nodeID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "Узел не найден",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"path": path,
	})
}

// UpdateNode обновляет узел
// PUT /api/v1/recipes/nodes/:id
func (rc *RecipeController) UpdateNode(c *gin.Context) {
	nodeID := c.Param("id")
	if nodeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "ID узла не указан",
		})
		return
	}

	var request struct {
		Name     *string `json:"name"`
		ParentID *string `json:"parent_id"`
	}

	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	updates := make(map[string]interface{})
	if request.Name != nil {
		updates["name"] = *request.Name
	}
	if request.ParentID != nil {
		updates["parent_id"] = request.ParentID
	}

	node, err := rc.recipeService.UpdateNode(nodeID, updates)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Ошибка обновления узла",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, node)
}

// UpdateNodePosition обновляет позицию узла в сетке
// PUT /api/v1/recipes/nodes/:id/position
func (rc *RecipeController) UpdateNodePosition(c *gin.Context) {
	nodeID := c.Param("id")
	if nodeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "ID узла не указан",
		})
		return
	}

	var request struct {
		GridCol *int `json:"grid_col"`
		GridRow *int `json:"grid_row"`
	}

	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	if request.GridCol == nil || request.GridRow == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "grid_col и grid_row обязательны",
		})
		return
	}

	updates := make(map[string]interface{})
	updates["grid_col"] = *request.GridCol
	updates["grid_row"] = *request.GridRow

	node, err := rc.recipeService.UpdateNode(nodeID, updates)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Ошибка обновления позиции узла",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, node)
}

// DeleteNode удаляет узел
// DELETE /api/v1/recipes/nodes/:id
func (rc *RecipeController) DeleteNode(c *gin.Context) {
	nodeID := c.Param("id")
	if nodeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "ID узла не указан",
		})
		return
	}

	if err := rc.recipeService.DeleteNode(nodeID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка удаления узла",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Узел успешно удален",
	})
}

// FindOrphanedIngredients возвращает список "осиротевших" ингредиентов
// GET /api/v1/recipes/orphaned-ingredients
func (rc *RecipeController) FindOrphanedIngredients(c *gin.Context) {
	orphaned, err := rc.recipeService.FindOrphanedIngredients()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка поиска осиротевших ингредиентов",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"orphaned_ingredients": orphaned,
		"count":                len(orphaned),
		"message":              fmt.Sprintf("Найдено %d осиротевших ингредиентов", len(orphaned)),
	})
}

// ——————————————————————————————————————————————
// PRODUCT VARIANTS (размеры / тесто / цена)
// ——————————————————————————————————————————————

// GetVariants возвращает все варианты рецепта
// GET /api/v1/recipes/:id/variants
func (rc *RecipeController) GetVariants(c *gin.Context) {
	recipeID := c.Param("id")
	var variants []models.ProductVariant
	if err := rc.recipeService.DB().
		Where("recipe_id = ? AND deleted_at IS NULL", recipeID).
		Order("sort_order ASC, created_at ASC").
		Find(&variants).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"variants": variants, "count": len(variants)})
}

// CreateVariant создаёт новый вариант рецепта
// POST /api/v1/recipes/:id/variants
func (rc *RecipeController) CreateVariant(c *gin.Context) {
	recipeID := c.Param("id")
	var v models.ProductVariant
	if err := c.ShouldBindJSON(&v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	v.RecipeID = recipeID
	if err := rc.recipeService.DB().Create(&v).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, v)
}

// UpdateVariant обновляет вариант
// PUT /api/v1/recipes/:id/variants/:variantId
func (rc *RecipeController) UpdateVariant(c *gin.Context) {
	variantID := c.Param("variantId")
	var v models.ProductVariant
	if err := rc.recipeService.DB().Where("id = ?", variantID).First(&v).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Вариант не найден"})
		return
	}
	if err := c.ShouldBindJSON(&v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	v.ID = variantID
	if err := rc.recipeService.DB().Save(&v).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, v)
}

// DeleteVariant удаляет вариант (soft delete)
// DELETE /api/v1/recipes/:id/variants/:variantId
func (rc *RecipeController) DeleteVariant(c *gin.Context) {
	variantID := c.Param("variantId")
	if err := rc.recipeService.DB().Where("id = ?", variantID).Delete(&models.ProductVariant{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Вариант удалён"})
}

// BulkSaveVariants полностью заменяет список вариантов рецепта
// PUT /api/v1/recipes/:id/variants
func (rc *RecipeController) BulkSaveVariants(c *gin.Context) {
	recipeID := c.Param("id")
	var req struct {
		Variants []models.ProductVariant `json:"variants"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	db := rc.recipeService.DB()

	// Удаляем старые варианты
	if err := db.Where("recipe_id = ?", recipeID).Delete(&models.ProductVariant{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Создаём новые
	for i := range req.Variants {
		req.Variants[i].ID = ""
		req.Variants[i].RecipeID = recipeID
	}
	if len(req.Variants) > 0 {
		if err := db.Create(&req.Variants).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"variants": req.Variants, "count": len(req.Variants)})
}

// ——————————————————————————————————————————————
// VARIANT INGREDIENTS (ингредиенты варианта)
// ——————————————————————————————————————————————

// GetVariantIngredients возвращает ингредиенты конкретного варианта
// GET /api/v1/recipes/:id/variants/:variantId/ingredients
func (rc *RecipeController) GetVariantIngredients(c *gin.Context) {
	recipeID := c.Param("id")
	variantID := c.Param("variantId")

	var ingredients []models.RecipeIngredient
	if err := rc.recipeService.DB().
		Where("recipe_id = ? AND variant_id = ?", recipeID, variantID).
		Preload("Nomenclature").
		Preload("IngredientRecipe").
		Order("sort_order ASC, created_at ASC").
		Find(&ingredients).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ingredients": ingredients, "count": len(ingredients)})
}

// SaveVariantIngredients полностью заменяет список ингредиентов варианта
// PUT /api/v1/recipes/:id/variants/:variantId/ingredients
func (rc *RecipeController) SaveVariantIngredients(c *gin.Context) {
	recipeID := c.Param("id")
	variantID := c.Param("variantId")

	// Проверяем, что вариант существует и принадлежит рецепту
	var variant models.ProductVariant
	if err := rc.recipeService.DB().
		Where("id = ? AND recipe_id = ?", variantID, recipeID).
		First(&variant).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Вариант не найден"})
		return
	}

	var req struct {
		Ingredients []models.RecipeIngredient `json:"ingredients"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	db := rc.recipeService.DB()

	// Удаляем старые ингредиенты варианта
	if err := db.Where("recipe_id = ? AND variant_id = ?", recipeID, variantID).
		Delete(&models.RecipeIngredient{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Создаём новые ингредиенты варианта
	for i := range req.Ingredients {
		req.Ingredients[i].ID = ""
		req.Ingredients[i].RecipeID = recipeID
		req.Ingredients[i].VariantID = &variantID
		// Синхронизируем quantity -> gross_quantity/net_quantity
		if req.Ingredients[i].Quantity > 0 {
			if req.Ingredients[i].GrossQuantity == 0 {
				req.Ingredients[i].GrossQuantity = req.Ingredients[i].Quantity
			}
			if req.Ingredients[i].NetQuantity == 0 {
				req.Ingredients[i].NetQuantity = req.Ingredients[i].Quantity
			}
		}
	}

	if len(req.Ingredients) > 0 {
		if err := db.Create(&req.Ingredients).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"ingredients": req.Ingredients, "count": len(req.Ingredients)})
}

// ——————————————————————————————————————————————
// RECIPE EXTRAS (допы привязанные к рецепту)
// ——————————————————————————————————————————————

// GetRecipeExtras возвращает допы рецепта
// GET /api/v1/recipes/:id/extras
func (rc *RecipeController) GetRecipeExtras(c *gin.Context) {
	recipeID := c.Param("id")
	var extras []models.RecipeExtra
	if err := rc.recipeService.DB().
		Where("recipe_id = ? AND is_active = true", recipeID).
		Preload("Extra").
		Order("sort_order ASC").
		Find(&extras).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"extras": extras, "count": len(extras)})
}

// BulkSaveRecipeExtras полностью заменяет список допов рецепта
// PUT /api/v1/recipes/:id/extras
func (rc *RecipeController) BulkSaveRecipeExtras(c *gin.Context) {
	recipeID := c.Param("id")
	var req struct {
		ExtraIDs []uint `json:"extra_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	db := rc.recipeService.DB()

	// Удаляем старые привязки
	if err := db.Where("recipe_id = ?", recipeID).Delete(&models.RecipeExtra{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Создаём новые
	newExtras := make([]models.RecipeExtra, len(req.ExtraIDs))
	for i, eid := range req.ExtraIDs {
		newExtras[i] = models.RecipeExtra{
			RecipeID:  recipeID,
			ExtraID:   eid,
			SortOrder: i,
			IsActive:  true,
		}
	}
	if len(newExtras) > 0 {
		if err := db.Create(&newExtras).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "Допы обновлены", "count": len(newExtras)})
}
