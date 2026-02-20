package api

import (
	"context"
	"fmt"
	"log"
	"net/http"

	"zephyrvpn/technologist-service/internal/models"
	"zephyrvpn/technologist-service/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Handler содержит все handlers для API
type Handler struct {
	technologistService *services.TechnologistService
	recipeService       *services.RecipeService
	recipeNodeService   *services.RecipeNodeService
}

// NewHandler создает новый handler
func NewHandler(
	technologistService *services.TechnologistService,
	recipeService *services.RecipeService,
	recipeNodeService *services.RecipeNodeService,
) *Handler {
	return &Handler{
		technologistService: technologistService,
		recipeService:       recipeService,
		recipeNodeService:   recipeNodeService,
	}
}

// GetProductionDashboard возвращает данные для Production Dashboard
// GET /api/v1/technologist/dashboard?branch_id=xxx
func (h *Handler) GetProductionDashboard(c *gin.Context) {
	branchID := c.DefaultQuery("branch_id", "")
	if branchID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "branch_id обязателен",
		})
		return
	}

	dashboard, err := h.technologistService.GetProductionDashboard(branchID)
	if err != nil {
		log.Printf("❌ GetProductionDashboard: ошибка: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка загрузки dashboard",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, dashboard)
}

// GetRecipe возвращает рецепт по ID
// GET /api/v1/recipes/:id
func (h *Handler) GetRecipe(c *gin.Context) {
	recipeID := c.Param("id")
	if recipeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "ID рецепта не указан",
		})
		return
	}

	recipe, err := h.recipeService.GetRecipe(recipeID)
	if err != nil {
		log.Printf("❌ GetRecipe: ошибка: %v", err)
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "Рецепт не найден",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, recipe)
}

// CreateRecipeRequest представляет запрос на создание рецепта
type CreateRecipeRequest struct {
	Name            string                      `json:"name" binding:"required"`
	Description     string                      `json:"description"`
	IsSemiFinished  bool                        `json:"is_semi_finished"`
	PortionSize     float64                     `json:"portion_size"`
	Unit            string                      `json:"unit"`
	StationIDs      []string                    `json:"station_ids"`
	Ingredients     []CreateIngredientRequest    `json:"ingredients"`
	InstructionText string                      `json:"instruction_text"`
	VideoURL        string                      `json:"video_url"`
	PhotoURLs       []string                    `json:"photo_urls"`
}

// CreateIngredientRequest представляет ингредиент в запросе
type CreateIngredientRequest struct {
	NomenclatureID    *string `json:"nomenclature_id"`
	IngredientRecipeID *string `json:"ingredient_recipe_id"`
	Quantity          float64 `json:"quantity" binding:"required"`
	Unit              string  `json:"unit" binding:"required"`
}

// CreateRecipe создает новый рецепт
// POST /api/v1/recipes
func (h *Handler) CreateRecipe(c *gin.Context) {
	var req CreateRecipeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	// Валидация: должен быть либо nomenclature_id, либо ingredient_recipe_id
	for i, ing := range req.Ingredients {
		if ing.NomenclatureID == nil && ing.IngredientRecipeID == nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"error":   "Неверные параметры запроса",
				"details": fmt.Sprintf("Ингредиент #%d: должен быть указан либо nomenclature_id, либо ingredient_recipe_id", i+1),
			})
			return
		}
		if ing.NomenclatureID != nil && ing.IngredientRecipeID != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"error":   "Неверные параметры запроса",
				"details": fmt.Sprintf("Ингредиент #%d: нельзя указывать одновременно nomenclature_id и ingredient_recipe_id", i+1),
			})
			return
		}
	}

	// Конвертируем в models.Recipe
	recipe := &models.Recipe{
		ID:              uuid.New().String(),
		Name:            req.Name,
		Description:     req.Description,
		IsSemiFinished:  req.IsSemiFinished,
		PortionSize:     req.PortionSize,
		Unit:            req.Unit,
		InstructionText: req.InstructionText,
		VideoURL:        req.VideoURL,
	}

	// Устанавливаем StationIDs
	if err := recipe.SetStationIDs(req.StationIDs); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Ошибка обработки station_ids",
			"details": err.Error(),
		})
		return
	}

	// Устанавливаем PhotoURLs
	if err := recipe.SetPhotoURLs(req.PhotoURLs); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Ошибка обработки photo_urls",
			"details": err.Error(),
		})
		return
	}

	// Конвертируем ингредиенты
	ingredients := make([]models.RecipeIngredient, len(req.Ingredients))
	for i, ingReq := range req.Ingredients {
		ingredients[i] = models.RecipeIngredient{
			ID:                uuid.New().String(),
			NomenclatureID:    ingReq.NomenclatureID,
			IngredientRecipeID: ingReq.IngredientRecipeID,
			Quantity:          ingReq.Quantity, // Quantity будет скопирован в GrossQuantity/NetQuantity в BeforeCreate
			GrossQuantity:     ingReq.Quantity,
			NetQuantity:       ingReq.Quantity,
			Unit:             ingReq.Unit,
		}
	}
	recipe.Ingredients = ingredients

	// Получаем user_id и branch_id из контекста Gin
	ctx := c.Request.Context()
	if userID := c.GetString("user_id"); userID != "" {
		ctx = context.WithValue(ctx, "user_id", userID)
	}
	if branchID := c.Query("branch_id"); branchID != "" {
		ctx = context.WithValue(ctx, "branch_id", branchID)
	}

	// Создаем рецепт через сервис
	createdRecipe, err := h.recipeService.CreateRecipe(ctx, recipe)
	if err != nil {
		log.Printf("❌ CreateRecipe: ошибка: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка создания рецепта",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, createdRecipe)
}

// UpdateRecipeRequest представляет запрос на обновление рецепта
type UpdateRecipeRequest struct {
	Name            *string                   `json:"name"`
	Description     *string                   `json:"description"`
	IsSemiFinished  *bool                     `json:"is_semi_finished"`
	PortionSize     *float64                  `json:"portion_size"`
	Unit            *string                   `json:"unit"`
	StationIDs      []string                  `json:"station_ids"`
	Ingredients     []CreateIngredientRequest `json:"ingredients"`
	InstructionText *string                   `json:"instruction_text"`
	VideoURL        *string                   `json:"video_url"`
	PhotoURLs       []string                  `json:"photo_urls"`
	ChangeReason    string                    `json:"change_reason" binding:"required"`
}

// UpdateRecipe обновляет рецепт
// PUT /api/v1/recipes/:id
func (h *Handler) UpdateRecipe(c *gin.Context) {
	recipeID := c.Param("id")
	if recipeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "ID рецепта не указан",
		})
		return
	}

	var req UpdateRecipeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	// Проверяем существование рецепта
	existingRecipe, err := h.recipeService.GetRecipe(recipeID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "Рецепт не найден",
			"details": err.Error(),
		})
		return
	}

	// Создаем объект с обновлениями
	updates := &models.Recipe{
		ID: existingRecipe.ID,
	}

	// Обновляем поля, если они указаны
	if req.Name != nil {
		updates.Name = *req.Name
	} else {
		updates.Name = existingRecipe.Name
	}

	if req.Description != nil {
		updates.Description = *req.Description
	} else {
		updates.Description = existingRecipe.Description
	}

	if req.IsSemiFinished != nil {
		updates.IsSemiFinished = *req.IsSemiFinished
	} else {
		updates.IsSemiFinished = existingRecipe.IsSemiFinished
	}

	if req.PortionSize != nil {
		updates.PortionSize = *req.PortionSize
	} else {
		updates.PortionSize = existingRecipe.PortionSize
	}

	if req.Unit != nil {
		updates.Unit = *req.Unit
	} else {
		updates.Unit = existingRecipe.Unit
	}

	if req.InstructionText != nil {
		updates.InstructionText = *req.InstructionText
	} else {
		updates.InstructionText = existingRecipe.InstructionText
	}

	if req.VideoURL != nil {
		updates.VideoURL = *req.VideoURL
	} else {
		updates.VideoURL = existingRecipe.VideoURL
	}

	// Обновляем StationIDs
	if req.StationIDs != nil {
		if err := updates.SetStationIDs(req.StationIDs); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"error":   "Ошибка обработки station_ids",
				"details": err.Error(),
			})
			return
		}
	} else {
		updates.StationIDs = existingRecipe.StationIDs
	}

	// Обновляем PhotoURLs
	if req.PhotoURLs != nil {
		if err := updates.SetPhotoURLs(req.PhotoURLs); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"error":   "Ошибка обработки photo_urls",
				"details": err.Error(),
			})
			return
		}
	} else {
		updates.PhotoURLs = existingRecipe.PhotoURLs
	}

	// Обновляем ингредиенты, если они указаны
	if req.Ingredients != nil {
		ingredients := make([]models.RecipeIngredient, len(req.Ingredients))
		for i, ingReq := range req.Ingredients {
			// Валидация
			if ingReq.NomenclatureID == nil && ingReq.IngredientRecipeID == nil {
				c.JSON(http.StatusBadRequest, gin.H{
					"error":   "Неверные параметры запроса",
					"details": fmt.Sprintf("Ингредиент #%d: должен быть указан либо nomenclature_id, либо ingredient_recipe_id", i+1),
				})
				return
			}
			if ingReq.NomenclatureID != nil && ingReq.IngredientRecipeID != nil {
				c.JSON(http.StatusBadRequest, gin.H{
					"error":   "Неверные параметры запроса",
					"details": fmt.Sprintf("Ингредиент #%d: нельзя указывать одновременно nomenclature_id и ingredient_recipe_id", i+1),
				})
				return
			}

			ingredients[i] = models.RecipeIngredient{
				ID:                uuid.New().String(),
				RecipeID:          recipeID,
				NomenclatureID:    ingReq.NomenclatureID,
				IngredientRecipeID: ingReq.IngredientRecipeID,
				Quantity:          ingReq.Quantity, // Quantity будет скопирован в GrossQuantity/NetQuantity в BeforeCreate
				GrossQuantity:     ingReq.Quantity,
				NetQuantity:       ingReq.Quantity,
				Unit:             ingReq.Unit,
			}
		}
		updates.Ingredients = ingredients
	}

	// Получаем user_id из контекста Gin
	ctx := c.Request.Context()
	if userID := c.GetString("user_id"); userID != "" {
		ctx = context.WithValue(ctx, "user_id", userID)
	}

	// Обновляем рецепт через сервис
	updatedRecipe, err := h.recipeService.UpdateRecipe(ctx, recipeID, updates, req.ChangeReason)
	if err != nil {
		log.Printf("❌ UpdateRecipe: ошибка: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка обновления рецепта",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, updatedRecipe)
}

// DeleteRecipeRequest представляет запрос на удаление рецепта
type DeleteRecipeRequest struct {
	Reason string `json:"reason" binding:"required"`
}

// DeleteRecipe удаляет рецепт
// DELETE /api/v1/recipes/:id
func (h *Handler) DeleteRecipe(c *gin.Context) {
	recipeID := c.Param("id")
	if recipeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "ID рецепта не указан",
		})
		return
	}

	var req DeleteRecipeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// Если reason не указан, используем дефолтный
		req.Reason = "Удален через API"
	}

	// Проверяем существование рецепта
	_, err := h.recipeService.GetRecipe(recipeID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "Рецепт не найден",
			"details": err.Error(),
		})
		return
	}

	// Получаем user_id из контекста Gin
	ctx := c.Request.Context()
	if userID := c.GetString("user_id"); userID != "" {
		ctx = context.WithValue(ctx, "user_id", userID)
	}

	// Удаляем рецепт через сервис
	if err := h.recipeService.DeleteRecipe(ctx, recipeID, req.Reason); err != nil {
		log.Printf("❌ DeleteRecipe: ошибка: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка удаления рецепта",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Рецепт успешно удален",
		"recipe_id": recipeID,
	})
}

// GetRecipeVersions возвращает версии рецепта
// GET /api/v1/recipes/:id/versions
func (h *Handler) GetRecipeVersions(c *gin.Context) {
	recipeID := c.Param("id")
	if recipeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "ID рецепта не указан",
		})
		return
	}

	versions, err := h.recipeService.GetVersions(recipeID)
	if err != nil {
		log.Printf("❌ GetRecipeVersions: ошибка: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка загрузки версий",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"recipe_id": recipeID,
		"versions":   versions,
		"count":      len(versions),
	})
}

// GetRecipeUsageTree возвращает дерево использования рецепта
// GET /api/v1/recipes/:id/usage-tree
func (h *Handler) GetRecipeUsageTree(c *gin.Context) {
	recipeID := c.Param("id")
	if recipeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "ID рецепта не указан",
		})
		return
	}

	// TODO: Реализовать GetRecipeUsageTree в RecipeService
	c.JSON(http.StatusNotImplemented, gin.H{
		"error": "GetRecipeUsageTree handler в разработке",
	})
}

// GetRecipes возвращает список всех рецептов
// GET /api/v1/recipes?include_inactive=false
func (h *Handler) GetRecipes(c *gin.Context) {
	includeInactive := c.DefaultQuery("include_inactive", "false") == "true"

	recipes, err := h.recipeService.GetRecipes(includeInactive)
	if err != nil {
		log.Printf("❌ GetRecipes: ошибка: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка загрузки рецептов",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"recipes": recipes,
		"count":   len(recipes),
	})
}

// RestoreRecipeVersion откатывает рецепт к указанной версии
// POST /api/v1/recipes/:id/versions/:version/restore
func (h *Handler) RestoreRecipeVersion(c *gin.Context) {
	recipeID := c.Param("id")
	versionStr := c.Param("version")
	if recipeID == "" || versionStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "ID рецепта и версия обязательны",
		})
		return
	}

	var version int
	if _, err := fmt.Sscanf(versionStr, "%d", &version); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверный формат версии",
			"details": err.Error(),
		})
		return
	}

	// Получаем user_id из контекста Gin
	ctx := c.Request.Context()
	if userID := c.GetString("user_id"); userID != "" {
		ctx = context.WithValue(ctx, "user_id", userID)
	}

	restoredRecipe, err := h.recipeService.RestoreVersion(ctx, recipeID, version)
	if err != nil {
		log.Printf("❌ RestoreRecipeVersion: ошибка: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка восстановления версии",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, restoredRecipe)
}

// GetFolderContent возвращает содержимое папки
// GET /api/v1/recipe-nodes?parent_id=xxx
func (h *Handler) GetFolderContent(c *gin.Context) {
	parentID := c.Query("parent_id")
	var parentIDPtr *string
	if parentID != "" {
		parentIDPtr = &parentID
	}

	nodes, err := h.recipeNodeService.GetFolderContent(parentIDPtr)
	if err != nil {
		log.Printf("❌ GetFolderContent: ошибка: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка загрузки содержимого папки",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"nodes": nodes,
		"count": len(nodes),
	})
}

// CreateRecipeNode создает новый узел (папку или рецепт)
// POST /api/v1/recipe-nodes
func (h *Handler) CreateRecipeNode(c *gin.Context) {
	var req struct {
		Name     string  `json:"name" binding:"required"`
		ParentID *string `json:"parent_id"`
		IsFolder bool    `json:"is_folder"`
		RecipeID *string `json:"recipe_id"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	node, err := h.recipeNodeService.CreateNode(req.Name, req.ParentID, req.IsFolder, req.RecipeID)
	if err != nil {
		log.Printf("❌ CreateRecipeNode: ошибка: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка создания узла",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, node)
}

// UpdateRecipeNode обновляет узел
// PUT /api/v1/recipe-nodes/:id
func (h *Handler) UpdateRecipeNode(c *gin.Context) {
	nodeID := c.Param("id")
	if nodeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "ID узла не указан",
		})
		return
	}

	var req map[string]interface{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	node, err := h.recipeNodeService.UpdateNode(nodeID, req)
	if err != nil {
		log.Printf("❌ UpdateRecipeNode: ошибка: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка обновления узла",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, node)
}

// DeleteRecipeNode удаляет узел
// DELETE /api/v1/recipe-nodes/:id
func (h *Handler) DeleteRecipeNode(c *gin.Context) {
	nodeID := c.Param("id")
	if nodeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "ID узла не указан",
		})
		return
	}

	if err := h.recipeNodeService.DeleteNode(nodeID); err != nil {
		log.Printf("❌ DeleteRecipeNode: ошибка: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка удаления узла",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Узел успешно удален",
		"node_id": nodeID,
	})
}

