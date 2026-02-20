package services

import (
	"context"
	"testing"

	"zephyrvpn/technologist-service/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupTestDB создает тестовую БД в памяти
func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	// Миграции
	err = db.AutoMigrate(
		&models.Recipe{},
		&models.RecipeIngredient{},
		&models.RecipeVersion{},
	)
	require.NoError(t, err)

	return db
}

func TestRecipeService_CreateRecipe(t *testing.T) {
	db := setupTestDB(t)
	service := NewRecipeService(db, nil)

	t.Run("успешное создание рецепта", func(t *testing.T) {
		recipe := &models.Recipe{
			Name:           "Маргарита",
			Description:    "Классическая пицца",
			IsSemiFinished: false,
			PortionSize:    1.0,
			Unit:           "pcs",
		}

		ingredient1 := models.RecipeIngredient{
			NomenclatureID: stringPtr("nomenclature-1"),
			Quantity:       200,
			Unit:           "g",
		}
		ingredient2 := models.RecipeIngredient{
			NomenclatureID: stringPtr("nomenclature-2"),
			Quantity:       100,
			Unit:           "ml",
		}
		recipe.Ingredients = []models.RecipeIngredient{ingredient1, ingredient2}

		created, err := service.CreateRecipe(context.Background(), recipe)
		require.NoError(t, err)
		assert.NotEmpty(t, created.ID)
		assert.Equal(t, "Маргарита", created.Name)
		assert.Equal(t, 1, created.CurrentVersion)
		assert.True(t, created.IsActive)

		// Проверяем, что ингредиенты созданы
		var ingredients []models.RecipeIngredient
		db.Where("recipe_id = ?", created.ID).Find(&ingredients)
		assert.Len(t, ingredients, 2)

		// Проверяем, что версия создана
		var versions []models.RecipeVersion
		db.Where("recipe_id = ?", created.ID).Find(&versions)
		assert.Len(t, versions, 1)
		assert.Equal(t, 1, versions[0].Version)
	})

	t.Run("создание рецепта с полуфабрикатом", func(t *testing.T) {
		// Создаем полуфабрикат
		semiFinished := &models.Recipe{
			Name:           "Тесто для пиццы",
			IsSemiFinished: true,
			PortionSize:    1.0,
			Unit:           "pcs",
		}
		semiFinishedCreated, err := service.CreateRecipe(context.Background(), semiFinished)
		require.NoError(t, err)

		// Создаем рецепт с полуфабрикатом
		recipe := &models.Recipe{
			Name:           "Пицца с тестом",
			IsSemiFinished: false,
			PortionSize:    1.0,
			Unit:           "pcs",
		}
		recipe.Ingredients = []models.RecipeIngredient{
			{
				IngredientRecipeID: &semiFinishedCreated.ID,
				Quantity:           1,
				Unit:              "pcs",
			},
		}

		created, err := service.CreateRecipe(context.Background(), recipe)
		require.NoError(t, err)
		assert.NotEmpty(t, created.ID)

		// Проверяем ингредиент-полуфабрикат
		var ingredients []models.RecipeIngredient
		db.Where("recipe_id = ?", created.ID).Find(&ingredients)
		assert.Len(t, ingredients, 1)
		assert.Equal(t, semiFinishedCreated.ID, *ingredients[0].IngredientRecipeID)
	})
}

func TestRecipeService_UpdateRecipe(t *testing.T) {
	db := setupTestDB(t)
	service := NewRecipeService(db, nil)

	// Создаем рецепт
	recipe := &models.Recipe{
		Name:           "Маргарита",
		Description:    "Классическая пицца",
		IsSemiFinished: false,
		PortionSize:    1.0,
		Unit:           "pcs",
	}
	recipe.Ingredients = []models.RecipeIngredient{
		{NomenclatureID: stringPtr("nomenclature-1"), Quantity: 200, Unit: "g"},
	}
	created, err := service.CreateRecipe(context.Background(), recipe)
	require.NoError(t, err)

	t.Run("успешное обновление рецепта", func(t *testing.T) {
		updates := &models.Recipe{
			Description: "Обновленное описание",
		}
		updates.Ingredients = []models.RecipeIngredient{
			{NomenclatureID: stringPtr("nomenclature-1"), Quantity: 250, Unit: "g"},
			{NomenclatureID: stringPtr("nomenclature-2"), Quantity: 50, Unit: "ml"},
		}

		updated, err := service.UpdateRecipe(context.Background(), created.ID, updates, "Изменение количества ингредиентов")
		require.NoError(t, err)
		assert.Equal(t, "Обновленное описание", updated.Description)
		assert.Equal(t, 2, updated.CurrentVersion) // Версия увеличилась

		// Проверяем, что создана новая версия
		var versions []models.RecipeVersion
		db.Where("recipe_id = ?", created.ID).Order("version DESC").Find(&versions)
		assert.Len(t, versions, 2)
		assert.Equal(t, 2, versions[0].Version)
	})
}

func TestRecipeService_DeleteRecipe(t *testing.T) {
	db := setupTestDB(t)
	service := NewRecipeService(db, nil)

	// Создаем рецепт
	recipe := &models.Recipe{
		Name:           "Маргарита",
		IsSemiFinished: false,
		PortionSize:    1.0,
		Unit:           "pcs",
	}
	created, err := service.CreateRecipe(context.Background(), recipe)
	require.NoError(t, err)

	t.Run("успешное удаление рецепта", func(t *testing.T) {
		err := service.DeleteRecipe(context.Background(), created.ID, "Тестовое удаление")
		require.NoError(t, err)

		// Проверяем, что рецепт удален (soft delete)
		var deletedRecipe models.Recipe
		err = db.Unscoped().Where("id = ?", created.ID).First(&deletedRecipe).Error
		require.NoError(t, err)
		assert.NotNil(t, deletedRecipe.DeletedAt)
	})
}

func TestRecipeService_GetVersions(t *testing.T) {
	db := setupTestDB(t)
	service := NewRecipeService(db, nil)

	// Создаем рецепт и обновляем его несколько раз
	recipe := &models.Recipe{
		Name:           "Маргарита",
		IsSemiFinished: false,
		PortionSize:    1.0,
		Unit:           "pcs",
	}
	created, err := service.CreateRecipe(context.Background(), recipe)
	require.NoError(t, err)

	// Обновляем рецепт
	updates1 := &models.Recipe{Description: "Версия 2"}
	_, err = service.UpdateRecipe(context.Background(), created.ID, updates1, "Обновление 1")
	require.NoError(t, err)

	updates2 := &models.Recipe{Description: "Версия 3"}
	_, err = service.UpdateRecipe(context.Background(), created.ID, updates2, "Обновление 2")
	require.NoError(t, err)

	t.Run("получение всех версий", func(t *testing.T) {
		versions, err := service.GetVersions(created.ID)
		require.NoError(t, err)
		assert.Len(t, versions, 3) // Начальная + 2 обновления
		assert.Equal(t, 1, versions[0].Version)
		assert.Equal(t, 2, versions[1].Version)
		assert.Equal(t, 3, versions[2].Version)
	})
}

// Helper function
func stringPtr(s string) *string {
	return &s
}

