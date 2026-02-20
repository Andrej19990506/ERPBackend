package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"zephyrvpn/technologist-service/internal/events"
	"zephyrvpn/technologist-service/internal/models"
	"zephyrvpn/technologist-service/internal/repositories"

	"gorm.io/gorm"
)

// RecipeService управляет рецептами и технологическими картами
// ВАЖНО: Технолог создает ТОЛЬКО рецепты, НЕ создает номенклатуру!
type RecipeService struct {
	db              *gorm.DB
	recipeRepo      *repositories.RecipeRepository
	ingredientRepo  *repositories.IngredientRepository
	versionRepo     *repositories.VersionRepository
	eventPublisher  *events.Publisher
}

// NewRecipeService создает новый сервис рецептов
func NewRecipeService(db *gorm.DB, eventPublisher *events.Publisher) *RecipeService {
	return &RecipeService{
		db:              db,
		recipeRepo:      repositories.NewRecipeRepository(db),
		ingredientRepo:  repositories.NewIngredientRepository(db),
		versionRepo:     repositories.NewVersionRepository(db),
		eventPublisher: eventPublisher,
	}
}

// CreateRecipe создает новый рецепт (БЕЗ создания номенклатуры!)
// Публикует событие recipe.created
func (s *RecipeService) CreateRecipe(ctx context.Context, recipe *models.Recipe) (*models.Recipe, error) {
	// Начинаем транзакцию
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			log.Printf("❌ CreateRecipe: panic recovered, transaction rolled back: %v", r)
		}
	}()

	// Инициализируем StationIDs как валидный JSON массив
	if err := recipe.SetStationIDs([]string{}); err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("ошибка инициализации StationIDs: %w", err)
	}

	// Инициализируем PhotoURLs
	if err := recipe.SetPhotoURLs([]string{}); err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("ошибка инициализации PhotoURLs: %w", err)
	}

	// Устанавливаем начальную версию
	recipe.CurrentVersion = 1
	recipe.IsActive = true

	// Сохраняем ингредиенты отдельно
	ingredients := recipe.Ingredients
	recipe.Ingredients = nil

	// Создаем рецепт
	if err := tx.Create(recipe).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("ошибка создания рецепта: %w", err)
	}

	// Создаем ингредиенты
	for i := range ingredients {
		ingredient := &ingredients[i]
		ingredient.RecipeID = recipe.ID
		if err := tx.Create(ingredient).Error; err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("ошибка создания ингредиента #%d: %w", i+1, err)
		}
	}

	// Получаем user_id и branch_id из контекста
	userID := getStringFromContext(ctx, "user_id", "system")
	branchID := getStringFromContext(ctx, "branch_id", "")

	// Создаем первую версию
	version := &models.RecipeVersion{
		RecipeID:    recipe.ID,
		Version:     1,
		ChangedBy:   userID,
		ChangeReason: "Initial creation",
	}

	// Сохраняем снимок рецепта
	recipeData, _ := json.Marshal(recipe)
	version.RecipeData = string(recipeData)

	ingredientsData, _ := json.Marshal(ingredients)
	version.IngredientsJSON = string(ingredientsData)

	if err := tx.Create(version).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("ошибка создания версии: %w", err)
	}

	// Коммитим транзакцию
	if err := tx.Commit().Error; err != nil {
		return nil, fmt.Errorf("ошибка коммита транзакции: %w", err)
	}

	// Загружаем рецепт с ингредиентами
	recipe.Ingredients = ingredients

	// Публикуем событие
	if s.eventPublisher != nil {
		event := &events.RecipeCreatedEvent{
			EventType:     "recipe.created",
			EventID:       uuid.New().String(),
			AggregateID:   recipe.ID,
			AggregateVersion: 1,
			Timestamp:     time.Now(),
			Payload: events.RecipeCreatedPayload{
				RecipeID:      recipe.ID,
				Name:          recipe.Name,
				Description:   recipe.Description,
				IsSemiFinished: recipe.IsSemiFinished,
				Ingredients:   convertIngredientsToPayload(ingredients),
				CreatedBy:     userID,
				BranchID:      branchID,
			},
		}
		if err := s.eventPublisher.Publish(nil, "recipe.created", event); err != nil {
			log.Printf("⚠️ Failed to publish recipe.created event: %v", err)
		}
	}

	log.Printf("✅ CreateRecipe: создан рецепт ID=%s, Name=%s", recipe.ID, recipe.Name)
	return recipe, nil
}

// UpdateRecipe обновляет рецепт и создает новую версию
// Публикует событие recipe.updated
func (s *RecipeService) UpdateRecipe(ctx context.Context, recipeID string, updates *models.Recipe, changeReason string) (*models.Recipe, error) {
	// Начинаем транзакцию
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			log.Printf("❌ UpdateRecipe: panic recovered, transaction rolled back: %v", r)
		}
	}()

	// Загружаем существующий рецепт
	var existingRecipe models.Recipe
	if err := tx.Preload("Ingredients").First(&existingRecipe, "id = ?", recipeID).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("рецепт не найден: %w", err)
	}

	// Сохраняем снимок текущей версии перед обновлением
	recipeData, _ := json.Marshal(existingRecipe)
	ingredientsData, _ := json.Marshal(existingRecipe.Ingredients)

	// Увеличиваем версию
	newVersion := existingRecipe.CurrentVersion + 1

	// Обновляем рецепт
	updates.CurrentVersion = newVersion
	if err := tx.Model(&existingRecipe).Updates(updates).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("ошибка обновления рецепта: %w", err)
	}

	// Обновляем ингредиенты, если они переданы
	if len(updates.Ingredients) > 0 {
		// Удаляем старые ингредиенты
		if err := tx.Where("recipe_id = ?", recipeID).Delete(&models.RecipeIngredient{}).Error; err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("ошибка удаления старых ингредиентов: %w", err)
		}

		// Создаем новые ингредиенты
		for i := range updates.Ingredients {
			ingredient := &updates.Ingredients[i]
			ingredient.RecipeID = recipeID
			if err := tx.Create(ingredient).Error; err != nil {
				tx.Rollback()
				return nil, fmt.Errorf("ошибка создания ингредиента #%d: %w", i+1, err)
			}
		}
	}

	// Получаем user_id из контекста
	userID := getStringFromContext(ctx, "user_id", "system")

	// Создаем новую версию
	version := &models.RecipeVersion{
		RecipeID:      recipeID,
		Version:       newVersion,
		ChangedBy:     userID,
		ChangeReason:  changeReason,
		RecipeData:    string(recipeData),
		IngredientsJSON: string(ingredientsData),
	}

	if err := tx.Create(version).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("ошибка создания версии: %w", err)
	}

	// Коммитим транзакцию
	if err := tx.Commit().Error; err != nil {
		return nil, fmt.Errorf("ошибка коммита транзакции: %w", err)
	}

	// Загружаем обновленный рецепт
	var updatedRecipe models.Recipe
	if err := s.db.Preload("Ingredients").First(&updatedRecipe, "id = ?", recipeID).Error; err != nil {
		return nil, fmt.Errorf("ошибка загрузки обновленного рецепта: %w", err)
	}

	// Публикуем событие
	if s.eventPublisher != nil {
		changes := make(map[string]interface{})
		if updates.Description != "" {
			changes["description"] = updates.Description
		}
		if len(updates.Ingredients) > 0 {
			changes["ingredients"] = "updated"
		}

		event := &events.RecipeUpdatedEvent{
			EventType:     "recipe.updated",
			EventID:       uuid.New().String(),
			AggregateID:   recipeID,
			AggregateVersion: newVersion,
			Timestamp:     time.Now(),
			Payload: events.RecipeUpdatedPayload{
				RecipeID:     recipeID,
				Version:      newVersion,
				Changes:      changes,
				UpdatedBy:    userID,
				ChangeReason: changeReason,
			},
		}
		if err := s.eventPublisher.Publish(nil, "recipe.updated", event); err != nil {
			log.Printf("⚠️ Failed to publish recipe.updated event: %v", err)
		}
	}

	log.Printf("✅ UpdateRecipe: обновлен рецепт ID=%s, версия=%d", recipeID, newVersion)
	return &updatedRecipe, nil
}

// GetRecipe получает рецепт по ID
func (s *RecipeService) GetRecipe(recipeID string) (*models.Recipe, error) {
	return s.recipeRepo.GetByID(recipeID)
}

// GetRecipes получает все рецепты
func (s *RecipeService) GetRecipes(includeInactive bool) ([]models.Recipe, error) {
	return s.recipeRepo.GetAll(includeInactive)
}

// DeleteRecipe удаляет рецепт (soft delete)
// Публикует событие recipe.deleted
func (s *RecipeService) DeleteRecipe(ctx context.Context, recipeID string, reason string) error {
	// Начинаем транзакцию
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			log.Printf("❌ DeleteRecipe: panic recovered, transaction rolled back: %v", r)
		}
	}()

	// Проверяем существование рецепта
	var recipe models.Recipe
	if err := tx.First(&recipe, "id = ?", recipeID).Error; err != nil {
		tx.Rollback()
		return fmt.Errorf("рецепт не найден: %w", err)
	}

	// Удаляем рецепт (soft delete)
	if err := tx.Delete(&recipe).Error; err != nil {
		tx.Rollback()
		return fmt.Errorf("ошибка удаления рецепта: %w", err)
	}

	// Коммитим транзакцию
	if err := tx.Commit().Error; err != nil {
		return fmt.Errorf("ошибка коммита транзакции: %w", err)
	}

	// Публикуем событие
	if s.eventPublisher != nil {
		event := &events.RecipeDeletedEvent{
			EventType:     "recipe.deleted",
			EventID:       uuid.New().String(),
			AggregateID:   recipeID,
			AggregateVersion: recipe.CurrentVersion + 1,
			Timestamp:     time.Now(),
			Payload: events.RecipeDeletedPayload{
				RecipeID:  recipeID,
				DeletedBy: "system", // TODO: получить из контекста
				Reason:    reason,
			},
		}
		if err := s.eventPublisher.Publish(nil, "recipe.deleted", event); err != nil {
			log.Printf("⚠️ Failed to publish recipe.deleted event: %v", err)
		}
	}

	log.Printf("✅ DeleteRecipe: удален рецепт ID=%s", recipeID)
	return nil
}

// GetVersions получает все версии рецепта
func (s *RecipeService) GetVersions(recipeID string) ([]models.RecipeVersion, error) {
	return s.versionRepo.GetByRecipeID(recipeID)
}

// RestoreVersion откатывает рецепт к указанной версии
func (s *RecipeService) RestoreVersion(ctx context.Context, recipeID string, version int) (*models.Recipe, error) {
	// Загружаем версию
	versionModel, err := s.versionRepo.GetByVersion(recipeID, version)
	if err != nil {
		return nil, fmt.Errorf("версия не найдена: %w", err)
	}

	// Восстанавливаем рецепт из снимка
	var recipe models.Recipe
	if err := json.Unmarshal([]byte(versionModel.RecipeData), &recipe); err != nil {
		return nil, fmt.Errorf("ошибка восстановления рецепта: %w", err)
	}

	// Восстанавливаем ингредиенты
	var ingredients []models.RecipeIngredient
	if err := json.Unmarshal([]byte(versionModel.IngredientsJSON), &ingredients); err != nil {
		return nil, fmt.Errorf("ошибка восстановления ингредиентов: %w", err)
	}

	recipe.Ingredients = ingredients

	// Обновляем рецепт (создаст новую версию)
	return s.UpdateRecipe(ctx, recipeID, &recipe, fmt.Sprintf("Restored to version %d", version))
}

// UpdateRecipeStationIDs обновляет станции рецепта (кухонные станции, через которые проходит блюдо)
// Это техническая информация о процессе приготовления - задача технолога
func (s *RecipeService) UpdateRecipeStationIDs(recipeID string, stationIDs []string) error {
	var recipe models.Recipe
	if err := s.db.First(&recipe, "id = ?", recipeID).Error; err != nil {
		return fmt.Errorf("рецепт не найден: %w", err)
	}
	if err := recipe.SetStationIDs(stationIDs); err != nil {
		return err
	}
	if err := s.db.Model(&recipe).Update("station_ids", recipe.StationIDs).Error; err != nil {
		return fmt.Errorf("ошибка обновления station_ids: %w", err)
	}
	log.Printf("✅ UpdateRecipeStationIDs: рецепт %s — станций: %v", recipeID, stationIDs)
	return nil
}

// ValidateRecipeIngredient проверяет валидность ингредиента (проверка циклических зависимостей)
func (s *RecipeService) ValidateRecipeIngredient(recipeID string, ingredientRecipeID *string) error {
	if ingredientRecipeID == nil {
		return nil // Сырье - всегда валидно
	}

	// Проверяем, что не пытаемся добавить сам рецепт как ингредиент
	if *ingredientRecipeID == recipeID {
		return fmt.Errorf("нельзя использовать рецепт как собственный ингредиент (циклическая зависимость)")
	}

	// Рекурсивно проверяем вложенные рецепты
	visited := make(map[string]bool)
	return s.checkCyclicDependency(recipeID, *ingredientRecipeID, visited)
}

// checkCyclicDependency рекурсивно проверяет циклические зависимости
func (s *RecipeService) checkCyclicDependency(originalRecipeID string, currentRecipeID string, visited map[string]bool) error {
	if currentRecipeID == originalRecipeID {
		return fmt.Errorf("обнаружена циклическая зависимость: рецепт %s ссылается на себя", originalRecipeID)
	}

	if visited[currentRecipeID] {
		return nil // Уже проверяли этот рецепт
	}
	visited[currentRecipeID] = true

	// Загружаем рецепт и проверяем его ингредиенты
	var recipe models.Recipe
	if err := s.db.Preload("Ingredients").First(&recipe, "id = ?", currentRecipeID).Error; err != nil {
		return nil // Рецепт не найден - не критично
	}

	for _, ingredient := range recipe.Ingredients {
		if ingredient.IngredientRecipeID != nil {
			if err := s.checkCyclicDependency(originalRecipeID, *ingredient.IngredientRecipeID, visited); err != nil {
				return err
			}
		}
	}

	return nil
}

// FindOrphanedIngredients находит "осиротевшие" ингредиенты (ссылаются на несуществующие рецепты/номенклатуру)
func (s *RecipeService) FindOrphanedIngredients() ([]OrphanedIngredient, error) {
	var ingredients []models.RecipeIngredient
	if err := s.db.Find(&ingredients).Error; err != nil {
		return nil, err
	}
	
	var orphaned []OrphanedIngredient
	for _, ing := range ingredients {
		// Проверяем ссылку на рецепт-полуфабрикат
		if ing.IngredientRecipeID != nil {
			var recipe models.Recipe
			if err := s.db.First(&recipe, "id = ?", *ing.IngredientRecipeID).Error; err != nil {
				orphaned = append(orphaned, OrphanedIngredient{
					IngredientID:       ing.ID,
					RecipeID:           ing.RecipeID,
					IngredientRecipeID: ing.IngredientRecipeID,
					Issue:              "ingredient_recipe_id ссылается на несуществующий рецепт",
				})
			}
		}
		
		// Проверяем ссылку на номенклатуру (через gRPC, но пока просто отмечаем)
		// TODO: валидация через gRPC клиент nomenclature-service
	}
	
	return orphaned, nil
}

// OrphanedIngredient представляет "осиротевший" ингредиент
type OrphanedIngredient struct {
	IngredientID       string
	RecipeID           string
	IngredientRecipeID *string
	NomenclatureID     *string
	Issue              string
}

// Helper function для получения строки из контекста
func getStringFromContext(ctx context.Context, key string, defaultValue string) string {
	if ctx == nil {
		return defaultValue
	}
	if value := ctx.Value(key); value != nil {
		if str, ok := value.(string); ok && str != "" {
			return str
		}
	}
	return defaultValue
}

// Helper function для конвертации ингредиентов в payload
func convertIngredientsToPayload(ingredients []models.RecipeIngredient) []events.IngredientPayload {
	result := make([]events.IngredientPayload, len(ingredients))
	for i, ing := range ingredients {
		result[i] = events.IngredientPayload{
			NomenclatureID:     ing.NomenclatureID,
			IngredientRecipeID: ing.IngredientRecipeID,
			Quantity:           ing.NetQuantity,
			Unit:               ing.Unit,
			IsOptional:         ing.IsOptional,
		}
	}
	return result
}

