package services

import (
	"context"
	"fmt"
	"log"

	"zephyrvpn/procurement-service/internal/models"
	"gorm.io/gorm"
)

// ProcurementCatalogService управляет каталогом поставщиков
// Отвечает ТОЛЬКО за CRUD каталога поставщиков (SupplierCatalogItem)
// Вся остальная логика вынесена в отдельные сервисы
// ВАЖНО: Реализует graceful degradation - работает даже если nomenclature-service недоступен
// Синхронизация с nomenclature-service происходит асинхронно через Kafka
type ProcurementCatalogService struct {
	db                      *gorm.DB
	nomenclatureService     NomenclatureServiceInterface // Используем интерфейс для поддержки как старого, так и нового подхода
	pricingNormalizer       *PricingNormalizer
	presentationService     *CatalogPresentationService
	syncProducer            *NomenclatureSyncProducer // Kafka producer для асинхронной синхронизации
}

// NewProcurementCatalogService создает новый экземпляр ProcurementCatalogService
func NewProcurementCatalogService(
	db *gorm.DB,
	nomenclatureService NomenclatureServiceInterface, // Принимаем интерфейс
	pricingNormalizer *PricingNormalizer,
	presentationService *CatalogPresentationService,
	syncProducer *NomenclatureSyncProducer, // Kafka producer для асинхронной синхронизации
) *ProcurementCatalogService {
	return &ProcurementCatalogService{
		db:                  db,
		nomenclatureService: nomenclatureService,
		pricingNormalizer:   pricingNormalizer,
		presentationService: presentationService,
		syncProducer:        syncProducer,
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

// Re-export типов из CatalogPresentationService для обратной совместимости
// Эти типы определены в catalog_presentation_service.go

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
		// 1. Пытаемся синхронизировать с nomenclature-service (best effort)
		// ВАЖНО: Не падаем если nomenclature-service недоступен - сохраняем локально
		nomenclatureID, syncErr := s.processNomenclatureItem(tx, &item, req.BranchID)
		
		// 2. Создаем или обновляем запись в каталоге поставщиков (даже если nomenclatureID = nil)
		if err := s.saveCatalogItem(tx, &item, nomenclatureID, req.BranchID); err != nil {
			tx.Rollback()
			return err
		}

		// 3. Если синхронная синхронизация не удалась, отправляем событие в Kafka для асинхронной синхронизации
		if syncErr != nil && s.syncProducer != nil {
			event := &NomenclatureSyncEvent{
				CatalogItemID:      item.ID,
				ItemName:           item.Name,
				CategoryID:         item.CategoryID,
				BaseUnit:           "", // Будет заполнено из prepareUnitsAndConversion
				InboundUnit:        "",
				InboundUnitDisplay: "",
				ProductionUnit:     "",
				ConversionFactor:   0,
				CostPrice:          item.Price,
				IsActive:           item.Status == "active",
			}
			
			// Получаем единицы измерения для события
			baseUnit, inboundUnit, productionUnit, conversionFactor, inboundUnitDisplay, _ :=
				s.prepareUnitsAndConversion(tx, &item)
			event.BaseUnit = baseUnit
			event.InboundUnit = inboundUnit
			event.ProductionUnit = productionUnit
			event.ConversionFactor = conversionFactor
			event.InboundUnitDisplay = inboundUnitDisplay

			if item.NomenclatureID == nil || *item.NomenclatureID == "" {
				// Создание нового товара
				if err := s.syncProducer.PublishCreateEvent(context.Background(), event); err != nil {
					log.Printf("⚠️ Ошибка отправки события создания в Kafka: %v", err)
					// Не падаем - событие можно отправить позже
				}
			} else {
				// Обновление существующего товара
				if err := s.syncProducer.PublishUpdateEvent(context.Background(), event); err != nil {
					log.Printf("⚠️ Ошибка отправки события обновления в Kafka: %v", err)
					// Не падаем - событие можно отправить позже
				}
			}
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

	// Пытаемся синхронизировать с nomenclature-service синхронно (best effort)
	var nomenclatureID *string
	var syncErr error
	
	if s.nomenclatureService != nil {
		id, err := s.nomenclatureService.CreateOrUpdateItem(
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
		if err == nil {
			nomenclatureID = &id
			log.Printf("✅ Товар '%s' синхронизирован с nomenclature-service (ID: %s)", item.Name, id)
		} else {
			syncErr = err
			log.Printf("⚠️ Ошибка синхронной синхронизации с nomenclature-service для '%s': %v. Будет синхронизировано асинхронно через Kafka", item.Name, err)
		}
	}

	// ВАЖНО: Даже если nomenclature-service недоступен, сохраняем каталог локально
	// Синхронизация произойдет асинхронно через Kafka когда nomenclature-service восстановится
	if nomenclatureID == nil {
		log.Printf("ℹ️ Товар '%s' будет сохранен без nomenclature_id, синхронизация через Kafka", item.Name)
	}

	return nomenclatureID, syncErr // Возвращаем ошибку, но не падаем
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
	nomenclatureID *string, // Опционально - может быть nil для асинхронной синхронизации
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
		// ВАЖНО: Если nomenclatureID = nil, ищем только по supplier_id и branch_id
		query := tx.Where("supplier_id = ? AND branch_id = ?", item.SupplierID, branchID)
		if nomenclatureID != nil {
			query = query.Where("nomenclature_id = ?", *nomenclatureID)
		} else {
			query = query.Where("nomenclature_id IS NULL")
		}
		if err := query.First(&catalogItem).Error; err != nil {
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

