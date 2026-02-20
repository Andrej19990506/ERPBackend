package services

import (
	"fmt"
	"log"

	"zephyrvpn/procurement-service/internal/models"
	"gorm.io/gorm"
)

// ProcurementCatalogService управляет каталогом поставщиков
// Отвечает ТОЛЬКО за CRUD каталога поставщиков (SupplierCatalogItem)
// Вся остальная логика вынесена в отдельные сервисы
type ProcurementCatalogService struct {
	db                      *gorm.DB
	nomenclatureService     *NomenclatureService
	pricingNormalizer       *PricingNormalizer
	presentationService     *CatalogPresentationService
}

// NewProcurementCatalogService создает новый экземпляр ProcurementCatalogService
func NewProcurementCatalogService(
	db *gorm.DB,
	nomenclatureService *NomenclatureService,
	pricingNormalizer *PricingNormalizer,
	presentationService *CatalogPresentationService,
) *ProcurementCatalogService {
	return &ProcurementCatalogService{
		db:                  db,
		nomenclatureService: nomenclatureService,
		pricingNormalizer:   pricingNormalizer,
		presentationService: presentationService,
	}
}

// GetCatalogItemPrice возвращает цену товара из каталога поставщиков
func (s *ProcurementCatalogService) GetCatalogItemPrice(nomenclatureID string, counterpartyID string, branchID string) (float64, bool, error) {
	var catalogItem models.SupplierCatalogItem
	query := s.db.Model(&models.SupplierCatalogItem{}).
		Where("nomenclature_id = ? AND supplier_id = ? AND deleted_at IS NULL", nomenclatureID, counterpartyID)

	if branchID != "" {
		query = query.Where("branch_id = ? OR branch_id IS NULL", branchID)
	} else {
		query = query.Where("branch_id IS NULL")
	}

	if err := query.First(&catalogItem).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return 0, false, nil
		}
		return 0, false, fmt.Errorf("ошибка поиска товара в каталоге: %w", err)
	}

	return catalogItem.Price, true, nil
}

// GetSetupTemplate возвращает структуру каталога для UI
// Делегирует построение UI-структуры в CatalogPresentationService
func (s *ProcurementCatalogService) GetSetupTemplate(branchID string) (*CatalogTemplateResponse, error) {
	return s.presentationService.GetSetupTemplate(branchID)
}

// SaveCatalogRequest представляет запрос на сохранение каталога
type SaveCatalogRequest struct {
	BranchID string        `json:"branch_id"`
	Items    []CatalogItem `json:"items"`
}

// SaveCatalog сохраняет каталог поставщиков
// Разбит на маленькие методы для читаемости и тестируемости
func (s *ProcurementCatalogService) SaveCatalog(req *SaveCatalogRequest) error {
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			log.Printf("❌ Транзакция откачена из-за panic: %v", r)
		}
	}()

	for _, item := range req.Items {
		// 1. Создаем или обновляем товар в номенклатуре
		nomenclatureID, err := s.processNomenclatureItem(tx, &item, req.BranchID)
		if err != nil {
			tx.Rollback()
			return err
		}

		// 2. Создаем или обновляем запись в каталоге поставщиков
		if err := s.saveCatalogItem(tx, &item, nomenclatureID, req.BranchID); err != nil {
			tx.Rollback()
			return err
		}
	}

	if err := tx.Commit().Error; err != nil {
		return fmt.Errorf("ошибка коммита транзакции: %w", err)
	}

	log.Printf("✅ Каталог поставщиков успешно сохранен (%d товаров)", len(req.Items))
	return nil
}

// processNomenclatureItem обрабатывает товар в номенклатуре (создание/обновление)
func (s *ProcurementCatalogService) processNomenclatureItem(
	tx *gorm.DB,
	item *CatalogItem,
	branchID string,
) (string, error) {
	// Определяем категорию
	categoryID, err := s.ensureCategory(tx, item.CategoryID)
	if err != nil {
		return "", err
	}

	// Нормализуем единицы измерения и цену
	baseUnit, inboundUnit, productionUnit, conversionFactor, inboundUnitDisplay, err :=
		s.prepareUnitsAndConversion(tx, item)
	if err != nil {
		return "", err
	}

	// Нормализуем цену
	normalizedPrice, _, _ := s.pricingNormalizer.NormalizePrice(
		item.Price,
		item.UoMRuleID,
		inboundUnit,
	)

	// Создаем или обновляем товар через NomenclatureService
	nomenclatureID, err := s.nomenclatureService.CreateOrUpdateItem(
		item.NomenclatureID,
		item.Name,
		categoryID,
		baseUnit,
		inboundUnit,
		productionUnit,
		conversionFactor,
		inboundUnitDisplay,
		normalizedPrice,
		item.Status == "active",
		item.UoMRuleID,
	)

	return nomenclatureID, err
}

// ensureCategory обеспечивает наличие категории (создает "Без категории" если нужно)
func (s *ProcurementCatalogService) ensureCategory(
	tx *gorm.DB,
	categoryID *string,
) (*string, error) {
	if categoryID == nil || *categoryID == "" || *categoryID == "uncategorized" {
		var uncategorizedCategory models.NomenclatureCategory
		if err := tx.Where("name = ?", "Без категории").First(&uncategorizedCategory).Error; err != nil {
			uncategorizedCategory = models.NomenclatureCategory{
				Name:  "Без категории",
				Color: "#9ca3af",
			}
			if err := tx.Create(&uncategorizedCategory).Error; err != nil {
				return nil, fmt.Errorf("ошибка создания категории: %w", err)
			}
		}
		return &uncategorizedCategory.ID, nil
	}

	// Проверяем, что категория существует
	var existingCategory models.NomenclatureCategory
	if err := tx.Where("id = ?", *categoryID).First(&existingCategory).Error; err != nil {
		return nil, fmt.Errorf("категория с ID %s не найдена", *categoryID)
	}

	return categoryID, nil
}

// prepareUnitsAndConversion подготавливает единицы измерения и коэффициент конвертации
func (s *ProcurementCatalogService) prepareUnitsAndConversion(
	tx *gorm.DB,
	item *CatalogItem,
) (baseUnit, inboundUnit, productionUnit string, conversionFactor float64, inboundUnitDisplay string, err error) {
	// TODO: Реализовать логику подготовки единиц из правила конвертации
	// Пока упрощенная версия
	uomNormalizer := NewUoMNormalizer()

	tempInboundUnit := item.InputUOM
	if tempInboundUnit == "" {
		tempInboundUnit = item.InputUnit
	}

	if tempInboundUnit == "" {
		tempInboundUnit = "кг"
	}

	baseUnit = uomNormalizer.ConvertToBaseUnit(tempInboundUnit)
	inboundUnit = uomNormalizer.NormalizeUnit(tempInboundUnit)
	productionUnit = uomNormalizer.NormalizeProductionUnit(tempInboundUnit)

	// Если указано правило конвертации, загружаем его
	if item.UoMRuleID != nil && *item.UoMRuleID != "" {
		var uomRule models.UoMConversionRule
		if err := tx.Where("id = ? AND deleted_at IS NULL", *item.UoMRuleID).First(&uomRule).Error; err == nil {
			inboundUnitDisplay = uomRule.InputUOM
			conversionFactor = uomRule.Multiplier
		}
	}

	if conversionFactor <= 0 {
		conversionFactor = uomNormalizer.CalculateConversionFactor(inboundUnit, baseUnit)
		if conversionFactor <= 0 {
			conversionFactor = 1000 // По умолчанию
		}
	}

	return baseUnit, inboundUnit, productionUnit, conversionFactor, inboundUnitDisplay, nil
}

// saveCatalogItem сохраняет запись в каталоге поставщиков
func (s *ProcurementCatalogService) saveCatalogItem(
	tx *gorm.DB,
	item *CatalogItem,
	nomenclatureID string,
	branchID string,
) error {
	if item.SupplierID == "" {
		return nil // Пропускаем товары без поставщика
	}

	var catalogItem models.SupplierCatalogItem
	if item.ID != "" {
		// Обновляем существующую запись
		if err := tx.First(&catalogItem, "id = ?", item.ID).Error; err != nil {
			catalogItem = models.SupplierCatalogItem{ID: item.ID}
		}
	} else {
		// Проверяем, существует ли уже запись
		if err := tx.Where("nomenclature_id = ? AND supplier_id = ? AND branch_id = ?",
			nomenclatureID, item.SupplierID, branchID).First(&catalogItem).Error; err != nil {
			catalogItem = models.SupplierCatalogItem{}
		}
	}

	// Обновляем поля
	catalogItem.NomenclatureID = nomenclatureID
	catalogItem.SupplierID = item.SupplierID
	catalogItem.BranchID = branchID
	catalogItem.Brand = item.Brand
	catalogItem.InputUnit = item.InputUnit // DEPRECATED
	catalogItem.UoMRuleID = item.UoMRuleID
	catalogItem.Price = item.Price
	catalogItem.MinOrderBatch = item.MinOrderBatch
	catalogItem.IsActive = item.Status == "active"

	// Обратная совместимость
	if item.UoMRuleID == nil || *item.UoMRuleID == "" {
		catalogItem.InputUOM = item.InputUOM
		if catalogItem.InputUOM == "" && item.InputUnit != "" {
			catalogItem.InputUOM = item.InputUnit
		}
		if item.ConversionMultiplier > 0 {
			catalogItem.ConversionMultiplier = item.ConversionMultiplier
		} else {
			catalogItem.ConversionMultiplier = 1.0
		}
	}

	if err := tx.Save(&catalogItem).Error; err != nil {
		return fmt.Errorf("ошибка сохранения каталога для товара %s: %w", item.Name, err)
	}

	return nil
}

