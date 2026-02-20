package repositories

import (
	"zephyrvpn/technologist-service/internal/models"

	"gorm.io/gorm"
)

// IngredientRepository - репозиторий для работы с ингредиентами рецептов
type IngredientRepository struct {
	db *gorm.DB
}

// NewIngredientRepository создает новый репозиторий ингредиентов
func NewIngredientRepository(db *gorm.DB) *IngredientRepository {
	return &IngredientRepository{db: db}
}

// GetByRecipeID получает все ингредиенты рецепта
func (r *IngredientRepository) GetByRecipeID(recipeID string) ([]models.RecipeIngredient, error) {
	var ingredients []models.RecipeIngredient
	if err := r.db.Where("recipe_id = ?", recipeID).Find(&ingredients).Error; err != nil {
		return nil, err
	}
	return ingredients, nil
}

// Create создает новый ингредиент
func (r *IngredientRepository) Create(ingredient *models.RecipeIngredient) error {
	return r.db.Create(ingredient).Error
}

// Update обновляет ингредиент
func (r *IngredientRepository) Update(ingredientID string, ingredient *models.RecipeIngredient) error {
	return r.db.Model(&models.RecipeIngredient{}).Where("id = ?", ingredientID).Updates(ingredient).Error
}

// Delete удаляет ингредиент
func (r *IngredientRepository) Delete(ingredientID string) error {
	return r.db.Delete(&models.RecipeIngredient{}, "id = ?", ingredientID).Error
}

// DeleteByRecipeID удаляет все ингредиенты рецепта
func (r *IngredientRepository) DeleteByRecipeID(recipeID string) error {
	return r.db.Where("recipe_id = ?", recipeID).Delete(&models.RecipeIngredient{}).Error
}

