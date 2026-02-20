package services

import (
	"fmt"
	"log"
	"strings"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"zephyrvpn/procurement-service/internal/models"
)

// NomenclatureService управляет номенклатурой товаров
// Отвечает ТОЛЬКО за CRUD номенклатуры
type NomenclatureService struct {
	db            *gorm.DB
	uomNormalizer *UoMNormalizer
	skuGenerator  *SKUGenerator
}

// NewNomenclatureService создает новый сервис номенклатуры
func NewNomenclatureService(db *gorm.DB, uomNormalizer *UoMNormalizer, skuGenerator *SKUGenerator) *NomenclatureService {
	return &NomenclatureService{
		db:            db,
		uomNormalizer: uomNormalizer,
		skuGenerator:  skuGenerator,
	}
}

// CreateOrUpdateItem создает или обновляет товар в номенклатуре
func (s *NomenclatureService) CreateOrUpdateItem(
	nomenclatureID *string,
	name string,
	categoryID *string,
	baseUnit, inboundUnit, productionUnit string,
	conversionFactor float64,
	inboundUnitDisplay string,
	lastPrice float64,
	isActive bool,
	uomRuleID *string,
) (string, error) {
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			log.Printf("❌ Транзакция откачена из-за panic: %v", r)
		}
	}()

	var item models.NomenclatureItem
	var isNew bool

	if nomenclatureID == nil || *nomenclatureID == "" {
		// Создаем новый товар
		isNew = true
		sku := s.skuGenerator.GenerateSKUFromName(name)

		// Определяем единицы измерения
		if baseUnit == "" {
			baseUnit = s.uomNormalizer.ConvertToBaseUnit(inboundUnit)
		}
		if inboundUnit == "" {
			inboundUnit = s.uomNormalizer.NormalizeUnit(inboundUnit)
		}
		if productionUnit == "" {
			productionUnit = s.uomNormalizer.NormalizeProductionUnit(inboundUnit)
		}

		// Если правило указано, загружаем его для получения правильных единиц
		if uomRuleID != nil && *uomRuleID != "" {
			var uomRule models.UoMConversionRule
			if err := tx.Where("id = ? AND deleted_at IS NULL", *uomRuleID).First(&uomRule).Error; err == nil {
				if inboundUnitDisplay == "" {
					inboundUnitDisplay = uomRule.InputUOM
				}
				ruleInputUOM := strings.ToLower(strings.TrimSpace(uomRule.InputUOM))
				// Для правил "за штуку/упаковку" устанавливаем inboundUnit = pcs
				if !strings.Contains(ruleInputUOM, "кг") && !strings.Contains(ruleInputUOM, "kg") &&
					!strings.Contains(ruleInputUOM, "л") && !strings.Contains(ruleInputUOM, "l") {
					inboundUnit = "pcs"
				}
				if conversionFactor <= 0 {
					conversionFactor = uomRule.Multiplier
				}
			}
		}

		// Если conversionFactor не установлен, вычисляем
		if conversionFactor <= 0 {
			conversionFactor = s.uomNormalizer.CalculateConversionFactor(inboundUnit, baseUnit)
			if conversionFactor <= 0 {
				conversionFactor = 1000 // По умолчанию
			}
		}

		item = models.NomenclatureItem{
			Name:              name,
			SKU:               sku,
			CategoryID:        categoryID,
			InboundUnit:       inboundUnit,
			InboundUnitDisplay: inboundUnitDisplay,
			BaseUnit:          baseUnit,
			ProductionUnit:    productionUnit,
			ConversionFactor:  conversionFactor,
			LastPrice:         lastPrice,
			IsActive:          isActive,
			IsSaleable:        false, // ВАЖНО: Все товары в каталоге поставщиков - это ингредиенты
		}

		// Валидация и исправление единиц
		s.uomNormalizer.ValidateAndFixUnitSettings(&item)

		// Загружаем категорию для получения имени
		if categoryID != nil && *categoryID != "" {
			var category models.NomenclatureCategory
			if err := tx.First(&category, "id = ?", categoryID).Error; err == nil {
				item.CategoryName = category.Name
				item.CategoryColor = category.Color
			}
		}

		if err := tx.Create(&item).Error; err != nil {
			tx.Rollback()
			return "", fmt.Errorf("ошибка создания товара %s: %w", name, err)
		}

		log.Printf("✅ Создан новый товар: %s (ID: %s)", name, item.ID)

		// Создаем ProductUoMConversion если нужно
		if inboundUnitDisplay != "" && conversionFactor > 0 {
			productUoMConv := models.ProductUoMConversion{
				NomenclatureID: item.ID,
				PurchaseUnit:   inboundUnitDisplay,
				BaseUnit:       item.BaseUnit,
				Multiplier:     decimal.NewFromFloat(conversionFactor),
				IsDefault:      true,
			}
			if err := tx.Create(&productUoMConv).Error; err != nil {
				log.Printf("⚠️ Не удалось создать ProductUoMConversion для '%s': %v", name, err)
			} else {
				log.Printf("✅ Создано правило конвертации: '%s' = %.0f %s",
					inboundUnitDisplay, conversionFactor, item.BaseUnit)
			}
		}

		if err := tx.Commit().Error; err != nil {
			return "", fmt.Errorf("ошибка коммита транзакции: %w", err)
		}

		return item.ID, nil
	} else {
		// Обновляем существующий товар
		isNew = false
		if err := tx.First(&item, "id = ?", *nomenclatureID).Error; err != nil {
			tx.Rollback()
			return "", fmt.Errorf("товар не найден: %s", *nomenclatureID)
		}

		// ВАЖНО: Проверяем, что товар не является готовым продуктом
		if item.IsSaleable {
			tx.Rollback()
			return "", fmt.Errorf("нельзя добавить готовый продукт '%s' в каталог поставщиков", item.Name)
		}

		// Обновляем поля
		item.Name = name
		if baseUnit != "" {
			item.BaseUnit = baseUnit
		}
		if inboundUnit != "" {
			item.InboundUnit = inboundUnit
		}
		if productionUnit != "" {
			item.ProductionUnit = productionUnit
		}
		if conversionFactor > 0 {
			item.ConversionFactor = conversionFactor
		}
		if inboundUnitDisplay != "" {
			item.InboundUnitDisplay = inboundUnitDisplay
		}
		item.LastPrice = lastPrice
		item.IsActive = isActive
		item.IsSaleable = false

		if categoryID != nil && *categoryID != "" {
			item.CategoryID = categoryID
			var category models.NomenclatureCategory
			if err := tx.First(&category, "id = ?", categoryID).Error; err == nil {
				item.CategoryName = category.Name
				item.CategoryColor = category.Color
			}
		}

		// Валидация и исправление единиц
		s.uomNormalizer.ValidateAndFixUnitSettings(&item)

		if err := tx.Save(&item).Error; err != nil {
			tx.Rollback()
			return "", fmt.Errorf("ошибка обновления товара: %w", err)
		}

		if err := tx.Commit().Error; err != nil {
			return "", fmt.Errorf("ошибка коммита транзакции: %w", err)
		}

		return item.ID, nil
	}
}

