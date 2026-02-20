package repositories

import (
	"zephyrvpn/technologist-service/internal/models"

	"gorm.io/gorm"
)

// VersionRepository - репозиторий для работы с версиями рецептов
type VersionRepository struct {
	db *gorm.DB
}

// NewVersionRepository создает новый репозиторий версий
func NewVersionRepository(db *gorm.DB) *VersionRepository {
	return &VersionRepository{db: db}
}

// Create создает новую версию рецепта
func (r *VersionRepository) Create(version *models.RecipeVersion) error {
	return r.db.Create(version).Error
}

// GetByRecipeID получает все версии рецепта (от старых к новым)
func (r *VersionRepository) GetByRecipeID(recipeID string) ([]models.RecipeVersion, error) {
	var versions []models.RecipeVersion
	if err := r.db.Where("recipe_id = ?", recipeID).Order("version ASC").Find(&versions).Error; err != nil {
		return nil, err
	}
	return versions, nil
}

// GetLatestVersion получает последнюю версию рецепта
func (r *VersionRepository) GetLatestVersion(recipeID string) (*models.RecipeVersion, error) {
	var version models.RecipeVersion
	if err := r.db.Where("recipe_id = ?", recipeID).Order("version DESC").First(&version).Error; err != nil {
		return nil, err
	}
	return &version, nil
}

// GetByVersion получает конкретную версию рецепта
func (r *VersionRepository) GetByVersion(recipeID string, version int) (*models.RecipeVersion, error) {
	var versionModel models.RecipeVersion
	if err := r.db.Where("recipe_id = ? AND version = ?", recipeID, version).First(&versionModel).Error; err != nil {
		return nil, err
	}
	return &versionModel, nil
}

