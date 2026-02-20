//go:build integration

package integration

import (
	"context"
	"testing"

	"zephyrvpn/technologist-service/internal/models"
	"zephyrvpn/technologist-service/internal/services"
	"zephyrvpn/technologist-service/test/helpers"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRecipeIntegration_CreateAndGet проверяет создание и получение рецепта через БД
func TestRecipeIntegration_CreateAndGet(t *testing.T) {
	// Настройка тестовой БД
	db := helpers.SetupTestDB(t)
	
	// Миграции
	err := db.AutoMigrate(
		&models.Recipe{},
		&models.RecipeIngredient{},
		&models.RecipeVersion{},
	)
	require.NoError(t, err)

	// Инициализация сервиса (использует репозитории внутри)
	recipeService := services.NewRecipeService(db, nil)

	// Создаем рецепт
	recipe := &models.Recipe{
		Name:           "Маргарита",
		Description:    "Классическая пицца",
		IsSemiFinished: false,
		PortionSize:    1.0,
		Unit:           "pcs",
	}
	recipe.Ingredients = []models.RecipeIngredient{
		{
			NomenclatureID: stringPtr("nomenclature-1"),
			Quantity:       200,
			Unit:           "g",
		},
	}

	// Сохраняем через сервис (интеграция: сервис -> репозиторий -> БД)
	created, err := recipeService.CreateRecipe(context.Background(), recipe)
	require.NoError(t, err)
	assert.NotEmpty(t, created.ID)

	// Получаем рецепт через сервис
	retrieved, err := recipeService.GetRecipe(created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.Name, retrieved.Name)
	assert.Equal(t, created.Description, retrieved.Description)

	// Проверяем ингредиенты (через загруженный рецепт)
	assert.Len(t, retrieved.Ingredients, 1)
	assert.Equal(t, "nomenclature-1", *retrieved.Ingredients[0].NomenclatureID)
}

// Helper
func stringPtr(s string) *string {
	return &s
}

