package services

import (
	"fmt"

	"zephyrvpn/procurement-service/internal/models"
	"gorm.io/gorm"
)

// CatalogPresentationService строит UI-структуры для каталога поставщиков
// Отвечает ТОЛЬКО за построение DTO/Presentation слоя
type CatalogPresentationService struct {
	db *gorm.DB
}

// NewCatalogPresentationService создает новый сервис представления каталога
func NewCatalogPresentationService(db *gorm.DB) *CatalogPresentationService {
	return &CatalogPresentationService{db: db}
}

// CatalogTemplateResponse представляет структуру каталога для UI
type CatalogTemplateResponse struct {
	Categories []CatalogCategory `json:"categories"`
}

// CatalogCategory представляет категорию с товарами
type CatalogCategory struct {
	CategoryID    string        `json:"category_id"`
	CategoryName  string        `json:"category_name"`
	CategoryColor string        `json:"category_color"`
	Items         []CatalogItem  `json:"items"`
}

// CatalogItem представляет товар в каталоге (для UI)
type CatalogItem struct {
	ID                  string   `json:"id"`
	NomenclatureID      *string  `json:"nomenclature_id"`
	Status              string   `json:"status"`
	Name                string   `json:"name"`
	InputUnit           string   `json:"input_unit"`            // DEPRECATED
	InputUOM            string   `json:"input_uom"`             // DEPRECATED
	ConversionMultiplier float64 `json:"conversion_multiplier"` // DEPRECATED
	UoMRuleID           *string  `json:"uom_rule_id"`
	Price               float64  `json:"price"`
	SupplierID          string   `json:"supplier_id"`
	SupplierName        string   `json:"supplier_name"`
	Brand               string   `json:"brand"`
	MinOrderBatch       float64  `json:"min_order_batch"`
	CurrentOrder        float64  `json:"current_order"`
	BaseUnit            string   `json:"base_unit,omitempty"`
	InboundUnit         string   `json:"inbound_unit,omitempty"`
	ProductionUnit      string   `json:"production_unit,omitempty"`
	ConversionFactor    float64  `json:"conversion_factor,omitempty"`
	SKU                 string   `json:"sku,omitempty"`
	CategoryID          *string  `json:"category_id,omitempty"`
	CategoryName        string   `json:"category_name,omitempty"`
}

// GetSetupTemplate возвращает структуру каталога, сгруппированную по категориям
func (s *CatalogPresentationService) GetSetupTemplate(branchID string) (*CatalogTemplateResponse, error) {
	// 1. Загружаем все категории номенклатуры
	var categories []models.NomenclatureCategory
	if err := s.db.Where("deleted_at IS NULL").Order("name ASC").Find(&categories).Error; err != nil {
		return nil, fmt.Errorf("ошибка загрузки категорий: %w", err)
	}

	// 2. Загружаем товары из каталога поставщиков
	var catalogItems []models.SupplierCatalogItem
	query := s.db.Model(&models.SupplierCatalogItem{}).
		Preload("Nomenclature").
		Preload("Supplier").
		Preload("UoMRule").
		Where("deleted_at IS NULL")

	if branchID != "" {
		query = query.Where("branch_id = ? OR branch_id IS NULL", branchID)
	} else {
		query = query.Where("branch_id IS NULL")
	}

	if err := query.Find(&catalogItems).Error; err != nil {
		return nil, fmt.Errorf("ошибка загрузки каталога: %w", err)
	}

	// 3. Строим структуру: категории → товары
	categoryMap := s.buildCategoryMap(categories, catalogItems)

	// 4. Преобразуем map в slice
	result := s.mapToResponse(categories, categoryMap)

	return result, nil
}

// buildCategoryMap строит map категорий с товарами
func (s *CatalogPresentationService) buildCategoryMap(
	categories []models.NomenclatureCategory,
	catalogItems []models.SupplierCatalogItem,
) map[string]*CatalogCategory {
	categoryMap := make(map[string]*CatalogCategory)

	// Создаем все категории из номенклатуры
	for _, cat := range categories {
		categoryMap[cat.ID] = &CatalogCategory{
			CategoryID:    cat.ID,
			CategoryName:  cat.Name,
			CategoryColor: cat.Color,
			Items:         []CatalogItem{},
		}
	}

	// Добавляем товары из каталога поставщиков
	for _, catalogItem := range catalogItems {
		if catalogItem.Nomenclature == nil || catalogItem.Supplier == nil {
			continue
		}

		categoryID, categoryName := s.getCategoryInfo(catalogItem.Nomenclature, categoryMap)

		item := s.mapCatalogItemToDTO(catalogItem, categoryID, categoryName)
		categoryMap[categoryID].Items = append(categoryMap[categoryID].Items, item)
	}

	return categoryMap
}

// getCategoryInfo получает информацию о категории товара
func (s *CatalogPresentationService) getCategoryInfo(
	nom *models.NomenclatureItem,
	categoryMap map[string]*CatalogCategory,
) (string, string) {
	if nom.CategoryID != nil && *nom.CategoryID != "" {
		categoryID := *nom.CategoryID
		categoryName := nom.CategoryName
		if categoryName == "" {
			// Загружаем категорию из БД
			var category models.NomenclatureCategory
			if err := s.db.First(&category, "id = ?", categoryID).Error; err == nil {
				categoryName = category.Name
			}
		}
		// Создаем категорию, если её нет
		if _, exists := categoryMap[categoryID]; !exists {
			var category models.NomenclatureCategory
			if err := s.db.First(&category, "id = ?", categoryID).Error; err == nil {
				categoryMap[categoryID] = &CatalogCategory{
					CategoryID:    category.ID,
					CategoryName:  category.Name,
					CategoryColor: category.Color,
					Items:         []CatalogItem{},
				}
			}
		}
		return categoryID, categoryName
	}

	// Без категории
	categoryID := "uncategorized"
	categoryName := "Без категории"
	if _, exists := categoryMap[categoryID]; !exists {
		categoryMap[categoryID] = &CatalogCategory{
			CategoryID:    categoryID,
			CategoryName:  categoryName,
			CategoryColor: "#9ca3af",
			Items:         []CatalogItem{},
		}
	}
	return categoryID, categoryName
}

// mapCatalogItemToDTO маппит SupplierCatalogItem в CatalogItem DTO
func (s *CatalogPresentationService) mapCatalogItemToDTO(
	catalogItem models.SupplierCatalogItem,
	categoryID, categoryName string,
) CatalogItem {
	item := CatalogItem{
		ID:                 catalogItem.ID,
		NomenclatureID:     &catalogItem.NomenclatureID,
		Status:             s.getStatus(catalogItem.IsActive),
		Name:               catalogItem.Nomenclature.Name,
		InputUnit:          catalogItem.InputUnit,
		InputUOM:           catalogItem.InputUOM,
		ConversionMultiplier: catalogItem.ConversionMultiplier,
		UoMRuleID:          catalogItem.UoMRuleID,
		BaseUnit:           catalogItem.Nomenclature.BaseUnit,
		InboundUnit:        catalogItem.Nomenclature.InboundUnit,
		ProductionUnit:     catalogItem.Nomenclature.ProductionUnit,
		ConversionFactor:   catalogItem.Nomenclature.ConversionFactor,
		Price:              catalogItem.Price,
		SupplierID:         catalogItem.SupplierID,
		SupplierName:       catalogItem.Supplier.Name,
		Brand:              catalogItem.Brand,
		MinOrderBatch:      catalogItem.MinOrderBatch,
		CurrentOrder:       0,
		SKU:                catalogItem.Nomenclature.SKU,
		CategoryID:         &categoryID,
		CategoryName:       categoryName,
	}

	if item.InputUOM == "" && catalogItem.InputUnit != "" {
		item.InputUOM = catalogItem.InputUnit
	}
	if item.ConversionMultiplier == 0 {
		item.ConversionMultiplier = 1.0
	}

	return item
}

// getStatus возвращает статус товара
func (s *CatalogPresentationService) getStatus(isActive bool) string {
	if isActive {
		return "active"
	}
	return "inactive"
}

// mapToResponse преобразует map категорий в CatalogTemplateResponse
func (s *CatalogPresentationService) mapToResponse(
	categories []models.NomenclatureCategory,
	categoryMap map[string]*CatalogCategory,
) *CatalogTemplateResponse {
	result := &CatalogTemplateResponse{
		Categories: []CatalogCategory{},
	}

	// Добавляем все категории из номенклатуры (даже пустые)
	for _, cat := range categories {
		if existingCat, exists := categoryMap[cat.ID]; exists {
			result.Categories = append(result.Categories, *existingCat)
		} else {
			result.Categories = append(result.Categories, CatalogCategory{
				CategoryID:    cat.ID,
				CategoryName:  cat.Name,
				CategoryColor: cat.Color,
				Items:         []CatalogItem{},
			})
		}
	}

	// Добавляем категории из categoryMap, которых нет в списке categories
	for categoryID, cat := range categoryMap {
		if categoryID == "uncategorized" && len(cat.Items) == 0 {
			continue
		}
		found := false
		for _, existingCat := range result.Categories {
			if existingCat.CategoryID == categoryID {
				found = true
				break
			}
		}
		if !found {
			result.Categories = append(result.Categories, *cat)
		}
	}

	return result
}

