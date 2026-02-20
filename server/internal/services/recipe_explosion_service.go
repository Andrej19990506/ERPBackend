package services

import (
	"encoding/json"
	"fmt"
	"log"

	"zephyrvpn/server/internal/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// RecipeExplosionService обрабатывает рекурсивный расчет ингредиентов для рецептов
type RecipeExplosionService struct {
	db *gorm.DB
}

// NewRecipeExplosionService создает новый сервис
func NewRecipeExplosionService(db *gorm.DB) *RecipeExplosionService {
	return &RecipeExplosionService{db: db}
}

// ExplodedIngredient представляет ингредиент после "взрыва" рецепта
type ExplodedIngredient struct {
	IngredientID    string   `json:"ingredient_id"`
	IngredientName  string   `json:"ingredient_name"`
	ItemType        string   `json:"item_type"` // RAW, SEMI_FINISHED, FINISHED
	BaseUnit        string   `json:"base_unit"`
	GrossQuantity   float64  `json:"gross_quantity"` // Брутто
	NetQuantity     float64  `json:"net_quantity"`   // Нетто
	WastePercentage float64  `json:"waste_percentage"`
	NestingLevel    int      `json:"nesting_level"`
	ProcessingNotes string   `json:"processing_notes"`
	HasRecipe       bool     `json:"has_recipe"`
	ParentID        *string  `json:"parent_id,omitempty"` // ID родительского ингредиента (для древовидной структуры)
	LineCost        *float64 `json:"line_cost,omitempty"` // Рассчитанная стоимость строки (нетто × цена/коэф. перевода), только для RAW
}

// ExplosionResult содержит результат рекурсивного расчета
type ExplosionResult struct {
	RawMaterials      []ExplodedIngredient `json:"raw_materials"`   // Только сырье
	AllIngredients    []ExplodedIngredient `json:"all_ingredients"` // Все ингредиенты (включая полуфабрикаты)
	MaxNestingLevel   int                  `json:"max_nesting_level"`
	TotalIngredients  int                  `json:"total_ingredients"`
	TotalRawMaterials int                  `json:"total_raw_materials"`
}

// ExplodeRecipe выполняет рекурсивный расчет ингредиентов для заданного количества порций
// Использует CTE (Common Table Expressions) для эффективного обхода дерева рецептов
func (s *RecipeExplosionService) ExplodeRecipe(recipeID string, productionQuantity float64) (*ExplosionResult, error) {
	log.Printf("🔍 RecipeExplosion: начинаем расчет для recipe_id=%s, quantity=%.2f", recipeID, productionQuantity)

	// SQL запрос с рекурсивным CTE для "взрыва" рецепта
	query := `
		WITH RECURSIVE recipe_explosion AS (
			-- Базовый случай: прямые ингредиенты рецепта
			SELECT 
				ri.id,
				ri.recipe_id AS parent_recipe_id,
				ri.nomenclature_id AS ingredient_id,
				n.name AS ingredient_name,
				n.item_type,
				n.base_unit,
				n.has_recipe,
				ri.gross_quantity,
				ri.net_quantity,
				ri.waste_percentage,
				ri.processing_notes,
				ri.unit,
				$2::DECIMAL AS production_quantity, -- Количество порций для производства
				ri.net_quantity * $2::DECIMAL AS total_net_required, -- Нетто на заданное количество
				ri.gross_quantity * $2::DECIMAL AS total_gross_required, -- Брутто на заданное количество
				1 AS nesting_level,
				ARRAY[ri.recipe_id] AS path, -- Путь для предотвращения циклов
				NULL::UUID AS parent_ingredient_id -- Для level 1 нет родителя
			FROM recipe_ingredients ri
			JOIN nomenclature_items n ON ri.nomenclature_id = n.id
			WHERE ri.recipe_id = $1
			  AND ri.nomenclature_id IS NOT NULL -- Только номенклатура (не вложенные рецепты)
			  AND n.deleted_at IS NULL
			
			UNION ALL
			
		-- Рекурсивный случай: разворачиваем вложенные рецепты
		SELECT 
			ri.id,
			ri.recipe_id,
			ri.nomenclature_id,
			n.name,
			n.item_type,
			n.base_unit,
			n.has_recipe,
			ri.gross_quantity,
			ri.net_quantity,
			ri.waste_percentage,
			ri.processing_notes,
			ri.unit,
			re.total_net_required AS production_quantity, -- Количество полуфабриката становится кол-вом для производства
			-- КРИТИЧНО: Масштабируем по размеру порции рецепта!
			-- Например: если рецепт соуса на 200 мл, а нужно 80 мл, коэффициент = 80/200 = 0.4
			-- Тогда майонез: 100 мл * 0.4 = 40 мл (а не 100 * 80 = 8000!)
			ri.net_quantity * (re.total_net_required / NULLIF(r.portion_size, 0)) AS total_net_required,
			ri.gross_quantity * (re.total_net_required / NULLIF(r.portion_size, 0)) AS total_gross_required,
			re.nesting_level + 1,
			re.path || ri.recipe_id,
			re.ingredient_id AS parent_ingredient_id -- ID родителя из предыдущего уровня
		FROM recipe_explosion re
		-- Соединяем с рецептом ингредиента из предыдущего уровня
		JOIN recipes r ON r.menu_item_id = re.ingredient_id AND r.deleted_at IS NULL
		-- Берем ингредиенты этого рецепта
		JOIN recipe_ingredients ri ON ri.recipe_id = r.id
		JOIN nomenclature_items n ON ri.nomenclature_id = n.id
		WHERE re.has_recipe = TRUE -- Проверяем флаг из ПРЕДЫДУЩЕГО уровня
		  AND ri.nomenclature_id IS NOT NULL
		  AND NOT (ri.recipe_id = ANY(re.path)) -- Предотвращение циклов
		  AND re.nesting_level < 10 -- Ограничение глубины рекурсии
		  AND n.deleted_at IS NULL
		)
		-- Агрегация: суммируем требования по каждому ингредиенту
		SELECT 
			ingredient_id,
			ingredient_name,
			item_type,
			base_unit,
			has_recipe,
			SUM(total_gross_required) AS total_gross_quantity,
			SUM(total_net_required) AS total_net_quantity,
			AVG(waste_percentage) AS avg_waste_percentage, -- Средний процент потерь
			MAX(nesting_level) AS max_nesting_level,
			STRING_AGG(DISTINCT processing_notes, '; ') AS processing_notes,
			parent_ingredient_id -- Добавляем в GROUP BY (для каждого ингредиента parent_id одинаковый)
		FROM recipe_explosion
		GROUP BY ingredient_id, ingredient_name, item_type, base_unit, has_recipe, parent_ingredient_id
		ORDER BY max_nesting_level, ingredient_name;
	`

	// Выполняем запрос
	var results []struct {
		IngredientID       string
		IngredientName     string
		ItemType           string
		BaseUnit           string
		HasRecipe          bool
		TotalGrossQuantity float64
		TotalNetQuantity   float64
		AvgWastePercentage float64
		MaxNestingLevel    int
		ProcessingNotes    *string
		ParentIngredientID *string
	}

	if err := s.db.Raw(query, recipeID, productionQuantity).Scan(&results).Error; err != nil {
		log.Printf("❌ Ошибка выполнения recipe explosion: %v", err)
		return nil, fmt.Errorf("failed to explode recipe: %w", err)
	}

	withParent := 0
	for _, r := range results {
		if r.ParentIngredientID != nil && *r.ParentIngredientID != "" {
			withParent++
		}
	}
	log.Printf("✅ Recipe explosion завершен: найдено %d уникальных ингредиентов (%d с parent_id)", len(results), withParent)

	// Преобразуем результаты
	allIngredients := make([]ExplodedIngredient, 0, len(results))
	rawMaterials := make([]ExplodedIngredient, 0)
	maxLevel := 0

	for _, r := range results {
		notes := ""
		if r.ProcessingNotes != nil {
			notes = *r.ProcessingNotes
		}

		ingredient := ExplodedIngredient{
			IngredientID:    r.IngredientID,
			IngredientName:  r.IngredientName,
			ItemType:        r.ItemType,
			BaseUnit:        r.BaseUnit,
			GrossQuantity:   r.TotalGrossQuantity,
			NetQuantity:     r.TotalNetQuantity,
			WastePercentage: r.AvgWastePercentage,
			NestingLevel:    r.MaxNestingLevel,
			ProcessingNotes: notes,
			HasRecipe:       r.HasRecipe,
			ParentID:        r.ParentIngredientID,
		}

		allIngredients = append(allIngredients, ingredient)

		// Собираем только сырье (RAW) для списания со склада
		if r.ItemType == "RAW" {
			rawMaterials = append(rawMaterials, ingredient)
		}

		if r.MaxNestingLevel > maxLevel {
			maxLevel = r.MaxNestingLevel
		}
	}

	result := &ExplosionResult{
		RawMaterials:      rawMaterials,
		AllIngredients:    allIngredients,
		MaxNestingLevel:   maxLevel,
		TotalIngredients:  len(allIngredients),
		TotalRawMaterials: len(rawMaterials),
	}

	log.Printf("📊 Результат explosion: %d всего ингредиентов, %d сырья, макс. уровень вложенности: %d",
		result.TotalIngredients, result.TotalRawMaterials, result.MaxNestingLevel)

	return result, nil
}

// CalculateTotalCost вычисляет общую себестоимость производства
func (s *RecipeExplosionService) CalculateTotalCost(rawMaterials []ExplodedIngredient) (decimal.Decimal, error) {
	totalCost := decimal.NewFromInt(0)

	for _, ingredient := range rawMaterials {
		// Получаем последнюю цену закупки из номенклатуры
		var item models.NomenclatureItem
		if err := s.db.Select("last_price, conversion_factor, base_unit, inbound_unit").
			Where("id = ?", ingredient.IngredientID).
			First(&item).Error; err != nil {
			log.Printf("⚠️ Не удалось получить цену для %s: %v", ingredient.IngredientName, err)
			continue
		}

		// Цена указана за inbound_unit (например, за 1кг), а у нас количество в base_unit (г)
		// Формула: Cost = (NetQuantity * LastPrice) / ConversionFactor
		netQty := decimal.NewFromFloat(ingredient.NetQuantity)
		price := decimal.NewFromFloat(item.LastPrice)
		conversionFactor := decimal.NewFromFloat(item.ConversionFactor)

		if conversionFactor.IsZero() {
			conversionFactor = decimal.NewFromInt(1) // Защита от деления на ноль
		}

		ingredientCost := netQty.Mul(price).Div(conversionFactor)
		totalCost = totalCost.Add(ingredientCost)

		log.Printf("  💰 %s: %.2f %s × %.2f₽/%s ÷ %.0f = %.2f₽",
			ingredient.IngredientName,
			ingredient.NetQuantity,
			ingredient.BaseUnit,
			item.LastPrice,
			item.InboundUnit,
			item.ConversionFactor,
			ingredientCost.InexactFloat64())
	}

	log.Printf("💵 Общая себестоимость: %.2f₽", totalCost.InexactFloat64())
	return totalCost, nil
}

// EnrichWithLineCosts заполняет LineCost для каждой строки all_ingredients:
// - для RAW: (NetQuantity * LastPrice) / ConversionFactor;
// - для полуфабрикатов: сумма line_cost всего сырья в поддереве (сколько стоит этот П/Ф в составе блюда).
func (s *RecipeExplosionService) EnrichWithLineCosts(result *ExplosionResult) {
	// Карта id ингредиента -> указатель на запись в AllIngredients
	idToIngredient := make(map[string]*ExplodedIngredient)
	for i := range result.AllIngredients {
		idToIngredient[result.AllIngredients[i].IngredientID] = &result.AllIngredients[i]
	}

	// Проход 1: LineCost для сырья (RAW)
	for i := range result.AllIngredients {
		ing := &result.AllIngredients[i]
		if ing.ItemType != "RAW" {
			continue
		}
		var item models.NomenclatureItem
		if err := s.db.Select("last_price, conversion_factor, inbound_unit").
			Where("id = ?", ing.IngredientID).
			First(&item).Error; err != nil {
			log.Printf("⚠️ Не удалось получить цену для %s: %v", ing.IngredientName, err)
			continue
		}
		cf := item.ConversionFactor
		if cf == 0 {
			cf = 1
		}
		cost := (ing.NetQuantity * item.LastPrice) / cf
		ing.LineCost = &cost
	}

	// Для каждого ингредиента — список id предков (родитель, родитель родителя, …)
	ancestorsOf := make(map[string]map[string]struct{})
	for i := range result.AllIngredients {
		ing := &result.AllIngredients[i]
		ancestors := make(map[string]struct{})
		for pid := ing.ParentID; pid != nil && *pid != ""; {
			ancestors[*pid] = struct{}{}
			parent, ok := idToIngredient[*pid]
			if !ok {
				break
			}
			pid = parent.ParentID
		}
		ancestorsOf[ing.IngredientID] = ancestors
	}

	// Проход 2: для полуфабрикатов (и FINISHED при наличии) — сумма line_cost всего RAW в поддереве
	for i := range result.AllIngredients {
		ing := &result.AllIngredients[i]
		if ing.ItemType == "RAW" {
			continue
		}
		var sum float64
		for j := range result.AllIngredients {
			r := &result.AllIngredients[j]
			if r.ItemType != "RAW" || r.LineCost == nil {
				continue
			}
			if _, under := ancestorsOf[r.IngredientID][ing.IngredientID]; under {
				sum += *r.LineCost
			}
		}
		if sum > 0 {
			ing.LineCost = &sum
		}
	}
}

// CreateProductionAct создает акт производства с автоматическим списанием ингредиентов
func (s *RecipeExplosionService) CreateProductionAct(
	recipeID string,
	outputItemID string,
	outputQuantity float64,
	branchID string,
	performedBy string,
) (*models.ProductionAct, error) {
	log.Printf("🏭 Создание акта производства: recipe=%s, qty=%.2f", recipeID, outputQuantity)

	// 1. Выполняем "взрыв" рецепта
	explosion, err := s.ExplodeRecipe(recipeID, outputQuantity)
	if err != nil {
		return nil, fmt.Errorf("failed to explode recipe: %w", err)
	}

	// 2. Вычисляем себестоимость
	totalCost, err := s.CalculateTotalCost(explosion.RawMaterials)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate cost: %w", err)
	}

	// 3. Сериализуем снимок ингредиентов
	snapshotJSON, err := json.Marshal(explosion.AllIngredients)
	if err != nil {
		return nil, fmt.Errorf("failed to serialize ingredient snapshot: %w", err)
	}

	// 4. Получаем единицу измерения выходного товара
	var outputItem models.NomenclatureItem
	if err := s.db.First(&outputItem, "id = ?", outputItemID).Error; err != nil {
		return nil, fmt.Errorf("output item not found: %w", err)
	}

	// 5. Создаем акт производства
	costPerUnit := totalCost.Div(decimal.NewFromFloat(outputQuantity))
	productionAct := &models.ProductionAct{
		BranchID:           branchID,
		OutputItemID:       outputItemID,
		OutputRecipeID:     &recipeID,
		OutputQuantity:     outputQuantity,
		OutputUnit:         outputItem.BaseUnit,
		Status:             "DRAFT", // Черновик, требует подтверждения
		IngredientSnapshot: string(snapshotJSON),
		TotalCost:          totalCost.InexactFloat64(),
		CostPerUnit:        costPerUnit.InexactFloat64(),
		PerformedBy:        performedBy,
	}

	if err := s.db.Create(productionAct).Error; err != nil {
		return nil, fmt.Errorf("failed to create production act: %w", err)
	}

	log.Printf("✅ Акт производства создан: ID=%s, статус=DRAFT", productionAct.ID)
	return productionAct, nil
}

// ConfirmProductionAct подтверждает акт производства и выполняет списание ингредиентов
func (s *RecipeExplosionService) ConfirmProductionAct(actID string) error {
	log.Printf("✅ Подтверждение акта производства: %s", actID)

	// Начинаем транзакцию
	return s.db.Transaction(func(tx *gorm.DB) error {
		// 1. Получаем акт производства
		var act models.ProductionAct
		if err := tx.First(&act, "id = ? AND status = 'DRAFT'", actID).Error; err != nil {
			return fmt.Errorf("production act not found or already confirmed: %w", err)
		}

		// 2. Десериализуем снимок ингредиентов
		var ingredients []ExplodedIngredient
		if err := json.Unmarshal([]byte(act.IngredientSnapshot), &ingredients); err != nil {
			return fmt.Errorf("failed to parse ingredient snapshot: %w", err)
		}

		// 3. Списываем сырье со склада (только RAW материалы)
		for _, ingredient := range ingredients {
			if ingredient.ItemType != "RAW" {
				continue // Пропускаем полуфабрикаты
			}

			// Создаем движение склада (списание)
			movement := models.StockMovement{
				NomenclatureID:    ingredient.IngredientID,
				BranchID:          act.BranchID,
				Quantity:          -ingredient.NetQuantity, // Отрицательное = расход
				Unit:              ingredient.BaseUnit,
				MovementType:      "PRODUCTION",
				SourceReferenceID: &act.ID,
				PerformedBy:       act.PerformedBy,
				Notes:             fmt.Sprintf("Производство: %s (акт #%s)", act.OutputItemID, act.ID[:8]),
			}

			if err := tx.Create(&movement).Error; err != nil {
				return fmt.Errorf("failed to create stock movement for %s: %w", ingredient.IngredientName, err)
			}

			log.Printf("  📉 Списано: %s - %.2f %s", ingredient.IngredientName, ingredient.NetQuantity, ingredient.BaseUnit)
		}

		// 4. Оприходуем готовую продукцию на склад
		outputMovement := models.StockMovement{
			NomenclatureID:    act.OutputItemID,
			BranchID:          act.BranchID,
			Quantity:          act.OutputQuantity, // Положительное = приход
			Unit:              act.OutputUnit,
			MovementType:      "PRODUCTION",
			SourceReferenceID: &act.ID,
			PerformedBy:       act.PerformedBy,
			Notes:             fmt.Sprintf("Произведено по акту #%s", act.ID[:8]),
		}

		if err := tx.Create(&outputMovement).Error; err != nil {
			return fmt.Errorf("failed to create output movement: %w", err)
		}

		// 5. Обновляем статус акта
		if err := tx.Model(&act).Update("status", "CONFIRMED").Error; err != nil {
			return fmt.Errorf("failed to update production act status: %w", err)
		}

		log.Printf("✅ Акт производства #%s подтвержден, ингредиенты списаны", act.ID[:8])
		return nil
	})
}

// ValidateRecipeCircularDependency проверяет наличие циклических зависимостей в рецепте
func (s *RecipeExplosionService) ValidateRecipeCircularDependency(recipeID string) error {
	query := `
		WITH RECURSIVE recipe_path AS (
			SELECT 
				ri.recipe_id,
				ri.ingredient_recipe_id,
				ARRAY[ri.recipe_id] AS path,
				1 AS depth
			FROM recipe_ingredients ri
			WHERE ri.recipe_id = $1 AND ri.ingredient_recipe_id IS NOT NULL
			
			UNION ALL
			
			SELECT 
				ri.recipe_id,
				ri.ingredient_recipe_id,
				rp.path || ri.recipe_id,
				rp.depth + 1
			FROM recipe_path rp
			JOIN recipe_ingredients ri ON ri.recipe_id = rp.ingredient_recipe_id
			WHERE NOT (ri.recipe_id = ANY(rp.path))
			  AND rp.depth < 10
		)
		SELECT COUNT(*) 
		FROM recipe_path 
		WHERE ingredient_recipe_id = $1; -- Проверяем, есть ли цикл к исходному рецепту
	`

	var cycleCount int64
	if err := s.db.Raw(query, recipeID).Scan(&cycleCount).Error; err != nil {
		return fmt.Errorf("failed to check circular dependency: %w", err)
	}

	if cycleCount > 0 {
		return fmt.Errorf("circular dependency detected in recipe %s", recipeID)
	}

	return nil
}
