package services

import (
	"fmt"
	"log"
	"strings"

	"zephyrvpn/nomenclature-service/internal/models"
	"gorm.io/gorm"
)

// NomenclatureCRUDService отвечает ТОЛЬКО за CRUD операции с номенклатурой
// Вся остальная логика (валидация единиц, импорт файлов) вынесена в отдельные сервисы
type NomenclatureCRUDService struct {
	db            *gorm.DB
	uomNormalizer *UoMNormalizer
	skuGenerator  *SKUGenerator
	uomService    *UoMConversionService
}

// NewNomenclatureCRUDService создает новый сервис CRUD номенклатуры
func NewNomenclatureCRUDService(
	db *gorm.DB,
	uomNormalizer *UoMNormalizer,
	skuGenerator *SKUGenerator,
	uomService *UoMConversionService,
) *NomenclatureCRUDService {
	return &NomenclatureCRUDService{
		db:            db,
		uomNormalizer: uomNormalizer,
		skuGenerator:  skuGenerator,
		uomService:    uomService,
	}
}

// GetAllItems возвращает все товары номенклатуры
func (s *NomenclatureCRUDService) GetAllItems() ([]models.NomenclatureItem, error) {
	var items []models.NomenclatureItem
	if err := s.db.Where("deleted_at IS NULL").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// GetItemByID возвращает товар по ID
func (s *NomenclatureCRUDService) GetItemByID(id string) (*models.NomenclatureItem, error) {
	var item models.NomenclatureItem
	if err := s.db.Where("id = ? AND deleted_at IS NULL", id).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// GetItemBySKU возвращает товар по SKU
func (s *NomenclatureCRUDService) GetItemBySKU(sku string) (*models.NomenclatureItem, error) {
	var item models.NomenclatureItem
	if err := s.db.Where("sku = ? AND deleted_at IS NULL", sku).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// CreateItem создает новый товар
func (s *NomenclatureCRUDService) CreateItem(item *models.NomenclatureItem) error {
	// Проверка на дубликат SKU
	var existing models.NomenclatureItem
	if err := s.db.Where("sku = ? AND deleted_at IS NULL", item.SKU).First(&existing).Error; err == nil {
		return fmt.Errorf("товар с SKU '%s' уже существует", item.SKU)
	}

	// Если SKU не указан, генерируем его автоматически
	if item.SKU == "" {
		item.SKU = s.skuGenerator.GenerateSKUFromName(item.Name)
	}

	// Обработка категории
	if err := s.processCategory(item); err != nil {
		return err
	}

	// Валидация и исправление единиц измерения
	s.uomNormalizer.ValidateAndFixUnitSettings(item)

	// Автоматическое определение conversion_factor
	if err := s.setConversionFactor(item); err != nil {
		log.Printf("⚠️ Ошибка установки conversion_factor: %v", err)
	}

	return s.db.Create(item).Error
}

// UpdateItem обновляет товар
func (s *NomenclatureCRUDService) UpdateItem(id string, item *models.NomenclatureItem) error {
	// Проверка существования
	var existing models.NomenclatureItem
	if err := s.db.Where("id = ? AND deleted_at IS NULL", id).First(&existing).Error; err != nil {
		return fmt.Errorf("товар не найден")
	}

	// Проверка на дубликат SKU (если SKU изменился)
	if item.SKU != existing.SKU {
		var duplicate models.NomenclatureItem
		if err := s.db.Where("sku = ? AND id != ? AND deleted_at IS NULL", item.SKU, id).First(&duplicate).Error; err == nil {
			return fmt.Errorf("товар с SKU '%s' уже существует", item.SKU)
		}
	}

	// Обработка категории
	if err := s.processCategory(item); err != nil {
		return err
	}

	// Валидация и исправление единиц измерения
	s.uomNormalizer.ValidateAndFixUnitSettings(item)

	// Автоматическое определение conversion_factor (если изменились единицы)
	if item.InboundUnit != existing.InboundUnit || item.BaseUnit != existing.BaseUnit {
		if err := s.setConversionFactor(item); err != nil {
			log.Printf("⚠️ Ошибка установки conversion_factor: %v", err)
		}
	}

	// Гарантия: при публикации (is_saleable=true) всегда выставляем is_ready_for_sale=true
	if item.IsSaleable {
		item.IsReadyForSale = true
	}

	item.ID = id
	if err := s.db.Model(&existing).Updates(item).Error; err != nil {
		return err
	}

	// GORM Updates(struct) пропускает нулевые значения (false для bool), поэтому явно обновляем флаги
	if err := s.db.Model(&existing).Select("is_saleable", "is_ready_for_sale").Updates(map[string]interface{}{
		"is_saleable":       item.IsSaleable,
		"is_ready_for_sale": item.IsReadyForSale,
	}).Error; err != nil {
		return err
	}

	log.Printf("📋 Nomenclature UpdateItem: %s (name=%q) is_saleable=%v is_ready_for_sale=%v", id, item.Name, item.IsSaleable, item.IsReadyForSale)
	return nil
}

// DeleteItem удаляет товар (soft delete)
func (s *NomenclatureCRUDService) DeleteItem(id string) error {
	return s.db.Where("id = ?", id).Delete(&models.NomenclatureItem{}).Error
}

// processCategory обрабатывает категорию товара
func (s *NomenclatureCRUDService) processCategory(item *models.NomenclatureItem) error {
	// Если указана категория по имени, находим её ID
	if item.CategoryName != "" && item.CategoryID == nil {
		var category models.NomenclatureCategory
		if err := s.db.Where("name = ? AND deleted_at IS NULL", item.CategoryName).First(&category).Error; err == nil {
			item.CategoryID = &category.ID
			item.CategoryColor = category.Color
		}
	}

	// Если указан только category_id, подставляем name и color из справочника
	if item.CategoryID != nil && *item.CategoryID != "" && item.CategoryName == "" {
		var category models.NomenclatureCategory
		if err := s.db.Where("id = ? AND deleted_at IS NULL", *item.CategoryID).First(&category).Error; err == nil {
			item.CategoryName = category.Name
			item.CategoryColor = category.Color
		}
	}

	return nil
}

// setConversionFactor устанавливает conversion_factor автоматически
func (s *NomenclatureCRUDService) setConversionFactor(item *models.NomenclatureItem) error {
	// Если conversion_factor не указан (0) или равен 1, пытаемся найти правило
	if item.ConversionFactor == 0 || item.ConversionFactor == 1 {
		if s.uomService != nil {
			conversionFactor := s.findConversionFactorFromRules(item.InboundUnit, item.BaseUnit)
			if conversionFactor > 0 {
				item.ConversionFactor = conversionFactor
				log.Printf("✅ Автоматически установлен conversion_factor = %.2f для товара '%s' (InboundUnit: %s, BaseUnit: %s) из правил конвертации",
					conversionFactor, item.Name, item.InboundUnit, item.BaseUnit)
			} else {
				// Если правило не найдено, вычисляем conversion_factor на основе единиц
				calculatedFactor := s.uomNormalizer.CalculateConversionFactor(item.InboundUnit, item.BaseUnit)
				if calculatedFactor > 0 {
					item.ConversionFactor = calculatedFactor
					log.Printf("✅ Автоматически вычислен conversion_factor = %.2f для товара '%s' (InboundUnit: %s, BaseUnit: %s)",
						calculatedFactor, item.Name, item.InboundUnit, item.BaseUnit)
				}
			}
		}
	} else {
		// Проверяем, что установленный вручную conversion_factor соответствует единицам
		expectedFactor := s.uomNormalizer.CalculateConversionFactor(item.InboundUnit, item.BaseUnit)
		if expectedFactor > 0 && item.ConversionFactor != expectedFactor {
			log.Printf("⚠️ ВНИМАНИЕ: conversion_factor = %.2f не соответствует единицам для товара '%s' (InboundUnit: %s, BaseUnit: %s). Ожидается: %.2f",
				item.ConversionFactor, item.Name, item.InboundUnit, item.BaseUnit, expectedFactor)
		}
	}

	return nil
}

// findConversionFactorFromRules находит коэффициент конвертации из правил конвертации
func (s *NomenclatureCRUDService) findConversionFactorFromRules(inboundUnit, baseUnit string) float64 {
	if s.uomService == nil {
		return 0
	}

	// Загружаем правила
	rules, err := s.uomService.GetAllRules()
	if err != nil {
		log.Printf("⚠️ Ошибка загрузки правил конвертации: %v", err)
		return 0
	}

	if len(rules) == 0 {
		return 0
	}

	// Нормализуем единицы для сравнения
	inboundUnitLower := strings.ToLower(strings.TrimSpace(inboundUnit))
	baseUnitLower := strings.ToLower(strings.TrimSpace(baseUnit))

	// Ищем правило, где InputUOM = InboundUnit и BaseUnit = BaseUnit
	for _, rule := range rules {
		ruleInputUOM := strings.ToLower(strings.TrimSpace(rule.InputUOM))
		ruleBaseUnit := strings.ToLower(strings.TrimSpace(rule.BaseUnit))

		// Проверяем соответствие (с учетом вариантов написания)
		if (ruleInputUOM == inboundUnitLower ||
			(ruleInputUOM == "кг" && inboundUnitLower == "kg") ||
			(ruleInputUOM == "kg" && inboundUnitLower == "кг") ||
			(ruleInputUOM == "л" && inboundUnitLower == "l") ||
			(ruleInputUOM == "l" && inboundUnitLower == "л")) &&
			ruleBaseUnit == baseUnitLower {
			log.Printf("✅ Найдено правило: '%s' (%s -> %s, multiplier: %.2f)",
				rule.Name, rule.InputUOM, rule.BaseUnit, rule.Multiplier)
			return rule.Multiplier
		}
	}

	// Стандартные конвертации, если правило не найдено
	if (inboundUnitLower == "kg" || inboundUnitLower == "кг") && baseUnitLower == "g" {
		return 1000.0
	}
	if (inboundUnitLower == "l" || inboundUnitLower == "л") && baseUnitLower == "ml" {
		return 1000.0
	}

	return 0
}

