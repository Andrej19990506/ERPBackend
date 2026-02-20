package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"zephyrvpn/nomenclature-service/internal/models"
	"zephyrvpn/nomenclature-service/internal/services"
)

// NomenclatureController управляет HTTP запросами для номенклатуры
type NomenclatureController struct {
	crudService     *services.NomenclatureCRUDService
	categoryService *services.NomenclatureCategoryService
}

// NewNomenclatureController создает новый контроллер номенклатуры
func NewNomenclatureController(
	crudService *services.NomenclatureCRUDService,
	categoryService *services.NomenclatureCategoryService,
) *NomenclatureController {
	return &NomenclatureController{
		crudService:     crudService,
		categoryService: categoryService,
	}
}

// GetNomenclatureItems получает список всех товаров номенклатуры
// GET /api/v1/inventory/nomenclature
func (nc *NomenclatureController) GetNomenclatureItems(c *gin.Context) {
	if nc.crudService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Сервис номенклатуры недоступен",
			"items": []interface{}{},
		})
		return
	}

	items, err := nc.crudService.GetAllItems()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка получения товаров",
			"details": err.Error(),
		})
		return
	}

	// Фильтруем по query параметрам
	isSaleable := c.Query("is_saleable")
	itemType := c.Query("item_type")

	filteredItems := items
	if isSaleable == "true" {
		var filtered []models.NomenclatureItem
		for _, item := range items {
			if item.IsSaleable && item.IsReadyForSale {
				filtered = append(filtered, item)
			}
		}
		filteredItems = filtered
	}

	if itemType != "" {
		var filtered []models.NomenclatureItem
		for _, item := range filteredItems {
			if item.ItemType == itemType {
				filtered = append(filtered, item)
			}
		}
		filteredItems = filtered
	}

	c.JSON(http.StatusOK, gin.H{
		"items": filteredItems,
		"count": len(filteredItems),
	})
}

// GetNomenclatureItem получает товар по ID
// GET /api/v1/inventory/nomenclature/:id
func (nc *NomenclatureController) GetNomenclatureItem(c *gin.Context) {
	if nc.crudService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Сервис номенклатуры недоступен",
		})
		return
	}

	id := c.Param("id")
	item, err := nc.crudService.GetItemByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Товар не найден",
		})
		return
	}

	c.JSON(http.StatusOK, item)
}

// CreateNomenclatureItem создает новый товар
// POST /api/v1/inventory/nomenclature
func (nc *NomenclatureController) CreateNomenclatureItem(c *gin.Context) {
	if nc.crudService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Сервис номенклатуры недоступен",
		})
		return
	}

	var req models.NomenclatureItem
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Неверные данные",
			"details": err.Error(),
		})
		return
	}

	// Валидация обязательных полей
	if req.SKU == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "SKU обязателен",
		})
		return
	}
	if req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Название обязательно",
		})
		return
	}

	if err := nc.crudService.CreateItem(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, req)
}

// UpdateNomenclatureItem обновляет товар
// PUT /api/v1/inventory/nomenclature/:id
func (nc *NomenclatureController) UpdateNomenclatureItem(c *gin.Context) {
	if nc.crudService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Сервис номенклатуры недоступен",
		})
		return
	}

	id := c.Param("id")

	var req models.NomenclatureItem
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Неверные данные",
			"details": err.Error(),
		})
		return
	}

	if err := nc.crudService.UpdateItem(id, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	// Получаем обновленный товар
	item, err := nc.crudService.GetItemByID(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка получения обновленного товара",
		})
		return
	}

	c.JSON(http.StatusOK, item)
}

// DeleteNomenclatureItem удаляет товар
// DELETE /api/v1/inventory/nomenclature/:id
func (nc *NomenclatureController) DeleteNomenclatureItem(c *gin.Context) {
	if nc.crudService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Сервис номенклатуры недоступен",
		})
		return
	}

	id := c.Param("id")
	if err := nc.crudService.DeleteItem(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка удаления товара",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Товар удален",
	})
}

// GetNomenclatureCategories получает список всех категорий
// GET /api/v1/inventory/nomenclature/categories
func (nc *NomenclatureController) GetNomenclatureCategories(c *gin.Context) {
	if nc.categoryService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Сервис категорий недоступен",
			"categories": []interface{}{},
		})
		return
	}

	categories, err := nc.categoryService.GetAllCategories()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка получения категорий",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"categories": categories,
		"count": len(categories),
	})
}

// CreateNomenclatureCategory создает новую категорию
// POST /api/v1/inventory/nomenclature/categories
func (nc *NomenclatureController) CreateNomenclatureCategory(c *gin.Context) {
	if nc.categoryService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Сервис категорий недоступен",
		})
		return
	}

	var req models.NomenclatureCategory
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Неверные данные",
			"details": err.Error(),
		})
		return
	}

	if req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Название категории обязательно",
		})
		return
	}

	if req.ID == "" {
		req.ID = uuid.New().String()
	}

	if err := nc.categoryService.CreateCategory(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, req)
}

// UpdateNomenclatureCategory обновляет категорию
// PUT /api/v1/inventory/nomenclature/categories/:id
func (nc *NomenclatureController) UpdateNomenclatureCategory(c *gin.Context) {
	if nc.categoryService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Сервис категорий недоступен",
		})
		return
	}

	id := c.Param("id")

	var req models.NomenclatureCategory
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Неверные данные",
			"details": err.Error(),
		})
		return
	}

	if err := nc.categoryService.UpdateCategory(id, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	// Получаем обновленную категорию
	category, err := nc.categoryService.GetCategoryByID(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка получения обновленной категории",
		})
		return
	}

	c.JSON(http.StatusOK, category)
}

// DeleteNomenclatureCategory удаляет категорию
// DELETE /api/v1/inventory/nomenclature/categories/:id
func (nc *NomenclatureController) DeleteNomenclatureCategory(c *gin.Context) {
	if nc.categoryService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Сервис категорий недоступен",
		})
		return
	}

	id := c.Param("id")
	if err := nc.categoryService.DeleteCategory(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка удаления категории",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Категория удалена",
	})
}

// ============================================
// Ингредиенты (для закупщика)
// ============================================

// CreateIngredient создает новый ингредиент (IsSaleable = false)
// POST /v1/nomenclature/ingredients
func (nc *NomenclatureController) CreateIngredient(c *gin.Context) {
	if nc.crudService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Сервис номенклатуры недоступен",
		})
		return
	}

	var req models.NomenclatureItem
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Неверные данные",
			"details": err.Error(),
		})
		return
	}

	// Валидация обязательных полей
	if req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Название обязательно",
		})
		return
	}

	// Ингредиенты НЕ продаются
	req.IsSaleable = false
	req.ItemType = "RAW" // Сырье

	// Если не указана себестоимость, используем LastPrice как fallback
	if req.CostPrice == 0 && req.LastPrice > 0 {
		req.CostPrice = req.LastPrice
	}

	if err := nc.crudService.CreateItem(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, req)
}

// UpdateIngredient обновляет ингредиент (только cost_price и базовые поля)
// PATCH /v1/nomenclature/ingredients/:id
func (nc *NomenclatureController) UpdateIngredient(c *gin.Context) {
	if nc.crudService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Сервис номенклатуры недоступен",
		})
		return
	}

	id := c.Param("id")

	// Получаем существующий товар
	existing, err := nc.crudService.GetItemByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Ингредиент не найден",
		})
		return
	}

	// Проверяем, что это ингредиент (не блюдо)
	if existing.IsSaleable {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Это блюдо, используйте /v1/nomenclature/dishes/:id",
		})
		return
	}

	// Разрешаем обновлять только определенные поля
	var updateReq struct {
		Name         string  `json:"name"`
		CostPrice    float64 `json:"cost_price"`
		CategoryID   *string `json:"category_id"`
		IsActive     *bool   `json:"is_active"`
		BaseUnit     string  `json:"base_unit"`
		InboundUnit  string  `json:"inbound_unit"`
		LastPrice    float64 `json:"last_price"` // DEPRECATED: используйте cost_price
	}

	if err := c.ShouldBindJSON(&updateReq); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Неверные данные",
			"details": err.Error(),
		})
		return
	}

	// Обновляем только разрешенные поля
	if updateReq.Name != "" {
		existing.Name = updateReq.Name
	}
	if updateReq.CostPrice > 0 {
		existing.CostPrice = updateReq.CostPrice
		// Обновляем LastPrice для обратной совместимости
		if existing.LastPrice == 0 {
			existing.LastPrice = updateReq.CostPrice
		}
	}
	if updateReq.CategoryID != nil {
		existing.CategoryID = updateReq.CategoryID
	}
	if updateReq.IsActive != nil {
		existing.IsActive = *updateReq.IsActive
	}
	if updateReq.BaseUnit != "" {
		existing.BaseUnit = updateReq.BaseUnit
	}
	if updateReq.InboundUnit != "" {
		existing.InboundUnit = updateReq.InboundUnit
	}

	if err := nc.crudService.UpdateItem(id, existing); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	// Получаем обновленный товар
	item, err := nc.crudService.GetItemByID(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка получения обновленного ингредиента",
		})
		return
	}

	c.JSON(http.StatusOK, item)
}

// GetIngredient получает ингредиент по ID
// GET /v1/nomenclature/ingredients/:id
func (nc *NomenclatureController) GetIngredient(c *gin.Context) {
	nc.GetNomenclatureItem(c)
}

// GetIngredients получает список ингредиентов
// GET /v1/nomenclature/ingredients
func (nc *NomenclatureController) GetIngredients(c *gin.Context) {
	if nc.crudService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Сервис номенклатуры недоступен",
			"items": []interface{}{},
		})
		return
	}

	items, err := nc.crudService.GetAllItems()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка получения ингредиентов",
			"details": err.Error(),
		})
		return
	}

	// Фильтруем только ингредиенты (IsSaleable = false)
	var ingredients []models.NomenclatureItem
	for _, item := range items {
		if !item.IsSaleable {
			ingredients = append(ingredients, item)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"items": ingredients,
		"count": len(ingredients),
	})
}

// ============================================
// Блюда (для маркетолога)
// ============================================

// CreateDish создает новое блюдо (IsSaleable = true)
// POST /v1/nomenclature/dishes
func (nc *NomenclatureController) CreateDish(c *gin.Context) {
	if nc.crudService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Сервис номенклатуры недоступен",
		})
		return
	}

	var req models.NomenclatureItem
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Неверные данные",
			"details": err.Error(),
		})
		return
	}

	// Валидация обязательных полей
	if req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Название обязательно",
		})
		return
	}

	// Блюда продаются
	req.IsSaleable = true
	req.ItemType = "FINISHED" // Готовое изделие

	// Если не указана цена продажи, используем LastPrice как fallback
	if req.SalesPrice == 0 && req.LastPrice > 0 {
		req.SalesPrice = req.LastPrice
	}

	if err := nc.crudService.CreateItem(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, req)
}

// UpdateDish обновляет блюдо (только sales_price, image_url, description)
// PATCH /v1/nomenclature/dishes/:id
func (nc *NomenclatureController) UpdateDish(c *gin.Context) {
	if nc.crudService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Сервис номенклатуры недоступен",
		})
		return
	}

	id := c.Param("id")

	// Получаем существующий товар
	existing, err := nc.crudService.GetItemByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Блюдо не найдено",
		})
		return
	}

	// Проверяем, что это блюдо
	if !existing.IsSaleable {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Это ингредиент, используйте /v1/nomenclature/ingredients/:id",
		})
		return
	}

	// Разрешаем обновлять только определенные поля (маркетолог не может менять cost_price)
	var updateReq struct {
		Name        string  `json:"name"`
		SalesPrice  float64 `json:"sales_price"`
		ImageURL    string  `json:"image_url"`
		Description string  `json:"description"`
		Composition string  `json:"composition"`
		IsActive    *bool   `json:"is_active"`
		LastPrice   float64 `json:"last_price"` // DEPRECATED: используйте sales_price
	}

	if err := c.ShouldBindJSON(&updateReq); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Неверные данные",
			"details": err.Error(),
		})
		return
	}

	// Обновляем только разрешенные поля
	if updateReq.Name != "" {
		existing.Name = updateReq.Name
	}
	if updateReq.SalesPrice > 0 {
		existing.SalesPrice = updateReq.SalesPrice
		// Обновляем LastPrice для обратной совместимости
		if existing.LastPrice == 0 {
			existing.LastPrice = updateReq.SalesPrice
		}
	}
	if updateReq.ImageURL != "" {
		existing.ImageURL = updateReq.ImageURL
	}
	if updateReq.Description != "" {
		existing.Description = updateReq.Description
	}
	if updateReq.Composition != "" {
		existing.Composition = updateReq.Composition
	}
	if updateReq.IsActive != nil {
		existing.IsActive = *updateReq.IsActive
	}

	if err := nc.crudService.UpdateItem(id, existing); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	// Получаем обновленный товар
	item, err := nc.crudService.GetItemByID(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка получения обновленного блюда",
		})
		return
	}

	c.JSON(http.StatusOK, item)
}

// GetDish получает блюдо по ID
// GET /v1/nomenclature/dishes/:id
func (nc *NomenclatureController) GetDish(c *gin.Context) {
	nc.GetNomenclatureItem(c)
}

// GetDishes получает список блюд
// GET /v1/nomenclature/dishes
func (nc *NomenclatureController) GetDishes(c *gin.Context) {
	if nc.crudService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Сервис номенклатуры недоступен",
			"items": []interface{}{},
		})
		return
	}

	items, err := nc.crudService.GetAllItems()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка получения блюд",
			"details": err.Error(),
		})
		return
	}

	// Фильтруем только блюда (IsSaleable = true)
	var dishes []models.NomenclatureItem
	for _, item := range items {
		if item.IsSaleable {
			dishes = append(dishes, item)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"items": dishes,
		"count": len(dishes),
	})
}

