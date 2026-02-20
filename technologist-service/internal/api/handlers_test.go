package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"zephyrvpn/technologist-service/internal/models"
	"zephyrvpn/technologist-service/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupTestHandler создает handler с тестовой БД
func setupTestHandler(t *testing.T) (*Handler, *gorm.DB) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	err = db.AutoMigrate(
		&models.Recipe{},
		&models.RecipeIngredient{},
		&models.RecipeVersion{},
		&models.RecipeNode{},
	)
	require.NoError(t, err)

	technologistService := services.NewTechnologistService(db, nil)
	recipeService := services.NewRecipeService(db, nil)
	recipeNodeService := services.NewRecipeNodeService(db)

	handler := NewHandler(technologistService, recipeService, recipeNodeService)
	return handler, db
}

func TestHandler_CreateRecipe(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler, _ := setupTestHandler(t)

	t.Run("успешное создание рецепта", func(t *testing.T) {
		reqBody := CreateRecipeRequest{
			Name:           "Маргарита",
			Description:    "Классическая пицца",
			IsSemiFinished: false,
			PortionSize:    1.0,
			Unit:           "pcs",
			Ingredients: []CreateIngredientRequest{
				{
					NomenclatureID: stringPtr("nomenclature-1"),
					Quantity:       200,
					Unit:           "g",
				},
			},
		}

		body, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/recipes", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		handler.CreateRecipe(c)

		assert.Equal(t, http.StatusCreated, w.Code)

		var response models.Recipe
		err := json.Unmarshal(w.Body.Bytes(), &response)
		require.NoError(t, err)
		assert.Equal(t, "Маргарита", response.Name)
		assert.NotEmpty(t, response.ID)
	})

	t.Run("ошибка валидации - отсутствует name", func(t *testing.T) {
		reqBody := CreateRecipeRequest{
			Description: "Без названия",
		}

		body, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/recipes", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		handler.CreateRecipe(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("ошибка валидации - ингредиент без nomenclature_id и ingredient_recipe_id", func(t *testing.T) {
		reqBody := CreateRecipeRequest{
			Name: "Маргарита",
			Ingredients: []CreateIngredientRequest{
				{
					Quantity: 200,
					Unit:    "g",
				},
			},
		}

		body, _ := json.Marshal(reqBody)
		req := httptest.NewRequest("POST", "/api/v1/recipes", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		handler.CreateRecipe(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

func TestHandler_GetRecipe(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler, db := setupTestHandler(t)

	// Создаем рецепт через сервис
	recipe := &models.Recipe{
		Name:           "Маргарита",
		Description:    "Классическая пицца",
		IsSemiFinished: false,
		PortionSize:    1.0,
		Unit:           "pcs",
	}
	recipeService := services.NewRecipeService(db, nil)
	created, err := recipeService.CreateRecipe(context.Background(), recipe)
	require.NoError(t, err)

	t.Run("успешное получение рецепта", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/recipes/"+created.ID, nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: created.ID}}
		c.Request = req
		handler.GetRecipe(c)

		assert.Equal(t, http.StatusOK, w.Code)

		var response models.Recipe
		err := json.Unmarshal(w.Body.Bytes(), &response)
		require.NoError(t, err)
		assert.Equal(t, "Маргарита", response.Name)
		assert.Equal(t, created.ID, response.ID)
	})

	t.Run("рецепт не найден", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/recipes/nonexistent-id", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: "nonexistent-id"}}
		c.Request = req
		handler.GetRecipe(c)

		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}

// Helper function
func stringPtr(s string) *string {
	return &s
}

