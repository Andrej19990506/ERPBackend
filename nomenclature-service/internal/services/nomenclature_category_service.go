package services

import (
	"fmt"

	"zephyrvpn/nomenclature-service/internal/models"
	"gorm.io/gorm"
)

// NomenclatureCategoryService отвечает ТОЛЬКО за управление категориями номенклатуры
type NomenclatureCategoryService struct {
	db *gorm.DB
}

// NewNomenclatureCategoryService создает новый сервис категорий
func NewNomenclatureCategoryService(db *gorm.DB) *NomenclatureCategoryService {
	return &NomenclatureCategoryService{db: db}
}

// GetAllCategories возвращает все категории, включая пустые (без товаров)
func (s *NomenclatureCategoryService) GetAllCategories() ([]models.NomenclatureCategory, error) {
	var categories []models.NomenclatureCategory
	if err := s.db.Where("deleted_at IS NULL").Order("name ASC").Find(&categories).Error; err != nil {
		return nil, err
	}
	return categories, nil
}

// GetCategoryByID возвращает категорию по ID
func (s *NomenclatureCategoryService) GetCategoryByID(id string) (*models.NomenclatureCategory, error) {
	var category models.NomenclatureCategory
	if err := s.db.Where("id = ? AND deleted_at IS NULL", id).First(&category).Error; err != nil {
		return nil, err
	}
	return &category, nil
}

// CreateCategory создает новую категорию
func (s *NomenclatureCategoryService) CreateCategory(category *models.NomenclatureCategory) error {
	// Проверка на дубликат имени
	var existing models.NomenclatureCategory
	if err := s.db.Where("name = ? AND deleted_at IS NULL", category.Name).First(&existing).Error; err == nil {
		return fmt.Errorf("категория с именем '%s' уже существует", category.Name)
	}
	return s.db.Create(category).Error
}

// UpdateCategory обновляет категорию
func (s *NomenclatureCategoryService) UpdateCategory(id string, category *models.NomenclatureCategory) error {
	var existing models.NomenclatureCategory
	if err := s.db.Where("id = ? AND deleted_at IS NULL", id).First(&existing).Error; err != nil {
		return fmt.Errorf("категория не найдена")
	}

	// Проверка на дубликат имени (если имя изменилось)
	if category.Name != existing.Name {
		var duplicate models.NomenclatureCategory
		if err := s.db.Where("name = ? AND id != ? AND deleted_at IS NULL", category.Name, id).First(&duplicate).Error; err == nil {
			return fmt.Errorf("категория с именем '%s' уже существует", category.Name)
		}
	}

	category.ID = id
	return s.db.Model(&existing).Updates(category).Error
}

// DeleteCategory удаляет категорию (soft delete)
func (s *NomenclatureCategoryService) DeleteCategory(id string) error {
	return s.db.Where("id = ?", id).Delete(&models.NomenclatureCategory{}).Error
}

