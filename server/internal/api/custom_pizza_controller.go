package api

import (
	"log"
	"net/http"

	"zephyrvpn/server/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// CustomPizzaController управляет:
//   - Пулом ингредиентов для сборщика пицц
//   - Правилами конфликтов ингредиентов (технолог)
//   - Валидацией набора ингредиентов на конфликты
type CustomPizzaController struct {
	db *gorm.DB
}

func NewCustomPizzaController(db *gorm.DB) *CustomPizzaController {
	return &CustomPizzaController{db: db}
}

// ──────────────────────────────────────────────
// POOL — ингредиенты доступные для сборщика
// ──────────────────────────────────────────────

// GetPool возвращает все доступные ингредиенты для кастомной пиццы
// GET /api/v1/custom-pizza/pool
func (cc *CustomPizzaController) GetPool(c *gin.Context) {
	var items []models.CustomPizzaIngredient
	if err := cc.db.
		Where("is_active = true AND deleted_at IS NULL").
		Preload("Nomenclature").
		Order("ui_category ASC, sort_order ASC").
		Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"pool": items, "count": len(items)})
}

// UpsertPoolItem добавляет или обновляет ингредиент в пуле
// POST /api/v1/custom-pizza/pool
func (cc *CustomPizzaController) UpsertPoolItem(c *gin.Context) {
	var item models.CustomPizzaIngredient
	if err := c.ShouldBindJSON(&item); err != nil {
		log.Printf("❌ UpsertPoolItem: bind JSON: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if item.NomenclatureID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nomenclature_id обязателен"})
		return
	}
	// Не перезаписываем ассоциацию при сохранении
	item.Nomenclature = nil
	if !item.IsActive {
		item.IsActive = true
	}
	// Upsert по (nomenclature_id, ui_category): одна номенклатура может быть в пуле дважды
	// с разными категориями (напр. crust_thin и crust_classic из одного теста).
	var existing models.CustomPizzaIngredient
	err := cc.db.Unscoped().Where("nomenclature_id = ? AND ui_category = ?", item.NomenclatureID, item.UICategory).First(&existing).Error
	if err == gorm.ErrRecordNotFound {
		if err2 := cc.db.Omit("Nomenclature").Create(&item).Error; err2 != nil {
			log.Printf("❌ UpsertPoolItem: Create: %v", err2)
			c.JSON(http.StatusInternalServerError, gin.H{"error": err2.Error()})
			return
		}
		c.JSON(http.StatusCreated, item)
	} else if err == nil {
		item.ID = existing.ID
		item.CreatedAt = existing.CreatedAt
		updates := map[string]interface{}{
			"price":          item.Price,
			"portion_grams":  item.PortionGrams,
			"ui_category":    item.UICategory,
			"sort_order":     item.SortOrder,
			"is_active":      item.IsActive,
			"margin_percent": item.MarginPercent,
			"image_url":      item.ImageURL,
			"station_ids":    item.StationIDs,
			"deleted_at":     nil, // всегда сбрасываем — при повторном добавлении восстанавливаем запись
		}
		// Unscoped нужен, иначе GORM не обновит строку с заполненным deleted_at
		if err2 := cc.db.Unscoped().Model(&existing).Updates(updates).Error; err2 != nil {
			log.Printf("❌ UpsertPoolItem: Save: %v", err2)
			c.JSON(http.StatusInternalServerError, gin.H{"error": err2.Error()})
			return
		}
		var updated models.CustomPizzaIngredient
		if cc.db.Where("id = ?", existing.ID).First(&updated).Error == nil {
			c.JSON(http.StatusOK, updated)
		} else {
			c.JSON(http.StatusOK, item)
		}
	} else {
		log.Printf("❌ UpsertPoolItem: First: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// DeletePoolItem убирает ингредиент из пула (soft delete)
// DELETE /api/v1/custom-pizza/pool/:id
func (cc *CustomPizzaController) DeletePoolItem(c *gin.Context) {
	id := c.Param("id")
	if err := cc.db.Where("id = ?", id).Delete(&models.CustomPizzaIngredient{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Ингредиент удалён из пула"})
}

// ──────────────────────────────────────────────
// CONFLICTS — правила конфликтующих ингредиентов
// ──────────────────────────────────────────────

// GetConflicts возвращает все правила конфликтов
// GET /api/v1/custom-pizza/conflicts
func (cc *CustomPizzaController) GetConflicts(c *gin.Context) {
	var conflicts []models.IngredientConflict
	if err := cc.db.
		Where("is_active = true AND deleted_at IS NULL").
		Preload("NomenclatureA").
		Preload("NomenclatureB").
		Find(&conflicts).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"conflicts": conflicts, "count": len(conflicts)})
}

// CreateConflict создаёт правило конфликта
// POST /api/v1/custom-pizza/conflicts
func (cc *CustomPizzaController) CreateConflict(c *gin.Context) {
	var conflict models.IngredientConflict
	if err := c.ShouldBindJSON(&conflict); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// Проверяем что такой пары ещё нет
	var existing models.IngredientConflict
	err := cc.db.Where(
		"(nomenclature_a_id = ? AND nomenclature_b_id = ?) OR (nomenclature_a_id = ? AND nomenclature_b_id = ?)",
		conflict.NomenclatureAID, conflict.NomenclatureBID,
		conflict.NomenclatureBID, conflict.NomenclatureAID,
	).First(&existing).Error
	if err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "Конфликт для этой пары ингредиентов уже существует", "id": existing.ID})
		return
	}
	if err2 := cc.db.Create(&conflict).Error; err2 != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err2.Error()})
		return
	}
	c.JSON(http.StatusCreated, conflict)
}

// UpdateConflict обновляет правило
// PUT /api/v1/custom-pizza/conflicts/:id
func (cc *CustomPizzaController) UpdateConflict(c *gin.Context) {
	id := c.Param("id")
	var conflict models.IngredientConflict
	if err := cc.db.Where("id = ?", id).First(&conflict).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Конфликт не найден"})
		return
	}
	if err := c.ShouldBindJSON(&conflict); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	conflict.ID = id
	if err := cc.db.Save(&conflict).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, conflict)
}

// DeleteConflict удаляет правило
// DELETE /api/v1/custom-pizza/conflicts/:id
func (cc *CustomPizzaController) DeleteConflict(c *gin.Context) {
	id := c.Param("id")
	if err := cc.db.Where("id = ?", id).Delete(&models.IngredientConflict{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Правило конфликта удалено"})
}

// ──────────────────────────────────────────────
// VALIDATE — проверка набора ингредиентов
// ──────────────────────────────────────────────

type ValidateRequest struct {
	NomenclatureIDs []string `json:"nomenclature_ids"`
}

type ConflictViolation struct {
	IngredientA string `json:"ingredient_a"`
	IngredientB string `json:"ingredient_b"`
	Severity    string `json:"severity"` // "block" | "warning"
	Reason      string `json:"reason"`
}

// ValidateIngredients проверяет набор ингредиентов на конфликты
// POST /api/v1/custom-pizza/validate
// Body: { "nomenclature_ids": ["uuid1", "uuid2", ...] }
func (cc *CustomPizzaController) ValidateIngredients(c *gin.Context) {
	var req ValidateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(req.NomenclatureIDs) < 2 {
		c.JSON(http.StatusOK, gin.H{"valid": true, "violations": []ConflictViolation{}})
		return
	}

	// Загружаем все конфликты между переданными ингредиентами
	var conflicts []models.IngredientConflict
	if err := cc.db.
		Where(
			"is_active = true AND deleted_at IS NULL AND (nomenclature_a_id IN ? OR nomenclature_b_id IN ?)",
			req.NomenclatureIDs, req.NomenclatureIDs,
		).
		Preload("NomenclatureA").
		Preload("NomenclatureB").
		Find(&conflicts).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	idSet := make(map[string]struct{}, len(req.NomenclatureIDs))
	for _, id := range req.NomenclatureIDs {
		idSet[id] = struct{}{}
	}

	var violations []ConflictViolation
	hasBlock := false

	for _, cf := range conflicts {
		_, hasA := idSet[cf.NomenclatureAID]
		_, hasB := idSet[cf.NomenclatureBID]
		if hasA && hasB {
			nameA := cf.NomenclatureAID
			nameB := cf.NomenclatureBID
			if cf.NomenclatureA != nil {
				nameA = cf.NomenclatureA.Name
			}
			if cf.NomenclatureB != nil {
				nameB = cf.NomenclatureB.Name
			}
			violations = append(violations, ConflictViolation{
				IngredientA: nameA,
				IngredientB: nameB,
				Severity:    cf.Severity,
				Reason:      cf.Reason,
			})
			if cf.Severity == "block" {
				hasBlock = true
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"valid":      !hasBlock,
		"violations": violations,
		"has_block":  hasBlock,
	})
}

// ──────────────────────────────────────────────
// BUILDER CONFIG — рецепт-шаблон + группы модификаторов (best practice)
// ──────────────────────────────────────────────

// GetBuilderConfig возвращает конфиг конструктора «Своя пицца»: рецепт с is_custom_builder=true и привязанные группы с модификаторами.
// GET /api/v1/custom-pizza/builder-config
func (cc *CustomPizzaController) GetBuilderConfig(c *gin.Context) {
	var recipe models.Recipe
	if err := cc.db.Where("is_custom_builder = true AND is_active = true AND deleted_at IS NULL").First(&recipe).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "рецепт конструктора «Своя пицца» не найден"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	config, _ := models.ParseBuilderConfig(recipe.BuilderConfig)
	var links []models.RecipeModifierGroup
	if err := cc.db.Where("recipe_id = ?", recipe.ID).Order("sort_order ASC").Preload("ModifierGroup").Find(&links).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	groups := make([]gin.H, 0, len(links))
	for _, link := range links {
		if link.ModifierGroup == nil {
			continue
		}
		gr := link.ModifierGroup
		var modifiers []models.Modifier
		if err := cc.db.Where("modifier_group_id = ? AND is_active = true AND deleted_at IS NULL", gr.ID).
			Preload("Nomenclature").Order("sort_order ASC").Find(&modifiers).Error; err != nil {
			continue
		}
		groups = append(groups, gin.H{
			"id":               gr.ID,
			"name":             gr.Name,
			"min_select":       gr.MinSelect,
			"max_select":       gr.MaxSelect,
			"sort_order":       gr.SortOrder,
			"multiple_allowed": gr.MultipleAllowed,
			"modifiers":        modifiers,
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"recipe": recipe,
		"config": config,
		"groups": groups,
	})
}

// ListModifierGroups возвращает все группы модификаторов (для админки).
// GET /api/v1/custom-pizza/modifier-groups
func (cc *CustomPizzaController) ListModifierGroups(c *gin.Context) {
	var list []models.ModifierGroup
	if err := cc.db.Where("deleted_at IS NULL").Order("sort_order ASC").Find(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"modifier_groups": list})
}

// CreateModifierGroup создаёт группу модификаторов.
// POST /api/v1/custom-pizza/modifier-groups
func (cc *CustomPizzaController) CreateModifierGroup(c *gin.Context) {
	var g models.ModifierGroup
	if err := c.ShouldBindJSON(&g); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if g.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name обязателен"})
		return
	}
	if err := cc.db.Create(&g).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, g)
}

// UpdateModifierGroup обновляет группу.
// PUT /api/v1/custom-pizza/modifier-groups/:id
func (cc *CustomPizzaController) UpdateModifierGroup(c *gin.Context) {
	id := c.Param("id")
	var g models.ModifierGroup
	if err := cc.db.Where("id = ?", id).First(&g).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "группа не найдена"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	var body models.ModifierGroup
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	g.Name = body.Name
	g.MinSelect = body.MinSelect
	g.MaxSelect = body.MaxSelect
	g.SortOrder = body.SortOrder
	g.MultipleAllowed = body.MultipleAllowed
	g.IsActive = body.IsActive
	if err := cc.db.Save(&g).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, g)
}

// DeleteModifierGroup удаляет группу (каскадно удалятся модификаторы и связи).
// DELETE /api/v1/custom-pizza/modifier-groups/:id
func (cc *CustomPizzaController) DeleteModifierGroup(c *gin.Context) {
	id := c.Param("id")
	if err := cc.db.Where("id = ?", id).Delete(&models.ModifierGroup{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Группа удалена"})
}

// ListModifiers возвращает модификаторы группы.
// GET /api/v1/custom-pizza/modifier-groups/:group_id/modifiers
func (cc *CustomPizzaController) ListModifiers(c *gin.Context) {
	groupID := c.Param("group_id")
	var list []models.Modifier
	if err := cc.db.Where("modifier_group_id = ? AND deleted_at IS NULL", groupID).
		Preload("Nomenclature").Order("sort_order ASC").Find(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"modifiers": list})
}

// CreateModifier создаёт модификатор в группе.
// POST /api/v1/custom-pizza/modifier-groups/:group_id/modifiers
func (cc *CustomPizzaController) CreateModifier(c *gin.Context) {
	groupID := c.Param("group_id")
	var m models.Modifier
	if err := c.ShouldBindJSON(&m); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	m.ModifierGroupID = groupID
	if m.NomenclatureID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nomenclature_id обязателен"})
		return
	}
	m.ModifierGroup = nil
	m.Nomenclature = nil
	if err := cc.db.Create(&m).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	cc.db.Preload("Nomenclature").First(&m, "id = ?", m.ID)
	c.JSON(http.StatusCreated, m)
}

// UpdateModifier обновляет модификатор.
// PUT /api/v1/custom-pizza/modifiers/:id
func (cc *CustomPizzaController) UpdateModifier(c *gin.Context) {
	id := c.Param("id")
	var m models.Modifier
	if err := cc.db.Where("id = ?", id).First(&m).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "модификатор не найден"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	var body struct {
		DisplayName     *string  `json:"display_name"`
		DefaultQuantity *int     `json:"default_quantity"`
		PriceDelta      *int     `json:"price_delta"`
		WeightGrams     *float64 `json:"weight_grams"`
		ImageURL        *string  `json:"image_url"`
		SortOrder       *int     `json:"sort_order"`
		IsActive        *bool    `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if body.DisplayName != nil {
		m.DisplayName = *body.DisplayName
	}
	if body.DefaultQuantity != nil {
		m.DefaultQuantity = *body.DefaultQuantity
	}
	if body.PriceDelta != nil {
		m.PriceDelta = *body.PriceDelta
	}
	if body.WeightGrams != nil {
		m.WeightGrams = *body.WeightGrams
	}
	if body.ImageURL != nil {
		m.ImageURL = *body.ImageURL
	}
	if body.SortOrder != nil {
		m.SortOrder = *body.SortOrder
	}
	if body.IsActive != nil {
		m.IsActive = *body.IsActive
	}
	if err := cc.db.Save(&m).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	cc.db.Preload("Nomenclature").First(&m, "id = ?", m.ID)
	c.JSON(http.StatusOK, m)
}

// DeleteModifier удаляет модификатор.
// DELETE /api/v1/custom-pizza/modifiers/:id
func (cc *CustomPizzaController) DeleteModifier(c *gin.Context) {
	id := c.Param("id")
	if err := cc.db.Where("id = ?", id).Delete(&models.Modifier{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Модификатор удалён"})
}

// AttachModifierGroupToRecipe привязывает группу к рецепту-конструктору.
// POST /api/v1/custom-pizza/recipes/:recipe_id/modifier-groups body: { "modifier_group_id": "uuid", "sort_order": 0 }
func (cc *CustomPizzaController) AttachModifierGroupToRecipe(c *gin.Context) {
	recipeID := c.Param("recipe_id")
	var body struct {
		ModifierGroupID string `json:"modifier_group_id" binding:"required"`
		SortOrder       int    `json:"sort_order"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var recipe models.Recipe
	if err := cc.db.Where("id = ? AND is_custom_builder = true", recipeID).First(&recipe).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "рецепт-конструктор не найден"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	link := models.RecipeModifierGroup{
		RecipeID:        recipeID,
		ModifierGroupID: body.ModifierGroupID,
		SortOrder:       body.SortOrder,
	}
	if err := cc.db.Create(&link).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, link)
}

// DetachModifierGroupFromRecipe отвязывает группу от рецепта.
// DELETE /api/v1/custom-pizza/recipes/:recipe_id/modifier-groups/:group_id
func (cc *CustomPizzaController) DetachModifierGroupFromRecipe(c *gin.Context) {
	recipeID := c.Param("recipe_id")
	groupID := c.Param("group_id")
	if err := cc.db.Where("recipe_id = ? AND modifier_group_id = ?", recipeID, groupID).Delete(&models.RecipeModifierGroup{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Группа отвязана"})
}

// UpdateBuilderRecipe обновляет рецепт-конструктор (base_price, builder_config).
// PUT /api/v1/custom-pizza/builder-recipe/:id
func (cc *CustomPizzaController) UpdateBuilderRecipe(c *gin.Context) {
	id := c.Param("id")
	var recipe models.Recipe
	if err := cc.db.Where("id = ? AND is_custom_builder = true", id).First(&recipe).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "рецепт-конструктор не найден"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	var body struct {
		Name          *string `json:"name"`
		BasePrice     *int    `json:"base_price"`
		BuilderConfig *string `json:"builder_config"`
		MenuItemID    *string `json:"menu_item_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if body.Name != nil {
		recipe.Name = *body.Name
	}
	if body.BasePrice != nil {
		recipe.BasePrice = *body.BasePrice
	}
	if body.BuilderConfig != nil {
		recipe.BuilderConfig = *body.BuilderConfig
	}
	if body.MenuItemID != nil {
		recipe.MenuItemID = body.MenuItemID
	}
	if err := cc.db.Save(&recipe).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, recipe)
}
