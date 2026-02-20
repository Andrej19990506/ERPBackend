package repositories

import (
	"zephyrvpn/technologist-service/internal/models"

	"gorm.io/gorm"
)

// RecipeRepository - репозиторий для работы с рецептами
type RecipeRepository struct {
	db *gorm.DB
}

// NewRecipeRepository создает новый репозиторий рецептов
func NewRecipeRepository(db *gorm.DB) *RecipeRepository {
	return &RecipeRepository{db: db}
}

// GetByID получает рецепт по ID
func (r *RecipeRepository) GetByID(recipeID string) (*models.Recipe, error) {
	var recipe models.Recipe
	if err := r.db.Preload("Ingredients").First(&recipe, "id = ?", recipeID).Error; err != nil {
		return nil, err
	}
	return &recipe, nil
}

// GetAll получает все рецепты
func (r *RecipeRepository) GetAll(includeInactive bool) ([]models.Recipe, error) {
	var recipes []models.Recipe
	query := r.db.Preload("Ingredients")
	if !includeInactive {
		query = query.Where("is_active = ?", true)
	}
	if err := query.Find(&recipes).Error; err != nil {
		return nil, err
	}
	return recipes, nil
}

// Create создает новый рецепт
func (r *RecipeRepository) Create(recipe *models.Recipe) error {
	return r.db.Create(recipe).Error
}

// Update обновляет рецепт
func (r *RecipeRepository) Update(recipeID string, recipe *models.Recipe) error {
	return r.db.Model(&models.Recipe{}).Where("id = ?", recipeID).Updates(recipe).Error
}

// Delete удаляет рецепт (soft delete)
func (r *RecipeRepository) Delete(recipeID string) error {
	return r.db.Delete(&models.Recipe{}, "id = ?", recipeID).Error
}

// GetByMenuItemID получает рецепт по MenuItemID
func (r *RecipeRepository) GetByMenuItemID(menuItemID string) (*models.Recipe, error) {
	var recipe models.Recipe
	if err := r.db.Preload("Ingredients").Where("menu_item_id = ?", menuItemID).First(&recipe).Error; err != nil {
		return nil, err
	}
	return &recipe, nil
}

