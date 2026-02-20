package services

import (
	"log"
	"strings"

	"zephyrvpn/nomenclature-service/internal/models"
)

// UoMNormalizer нормализует единицы измерения и конвертацию
// Отвечает ТОЛЬКО за работу с единицами измерения
type UoMNormalizer struct{}

// NewUoMNormalizer создает новый нормализатор единиц измерения
func NewUoMNormalizer() *UoMNormalizer {
	return &UoMNormalizer{}
}

// CalculateConversionFactor вычисляет коэффициент конвертации на основе единиц измерения
func (n *UoMNormalizer) CalculateConversionFactor(inboundUnit, baseUnit string) float64 {
	inboundUnitNormalized := strings.ToLower(strings.TrimSpace(inboundUnit))
	baseUnitNormalized := strings.ToLower(strings.TrimSpace(baseUnit))

	// Стандартные конвертации
	if (inboundUnitNormalized == "кг" || inboundUnitNormalized == "kg") &&
		(baseUnitNormalized == "г" || baseUnitNormalized == "g") {
		return 1000 // 1 кг = 1000 г
	}
	if (inboundUnitNormalized == "л" || inboundUnitNormalized == "l") &&
		(baseUnitNormalized == "мл" || baseUnitNormalized == "ml") {
		return 1000 // 1 л = 1000 мл
	}
	if (inboundUnitNormalized == "г" || inboundUnitNormalized == "g") &&
		(baseUnitNormalized == "кг" || baseUnitNormalized == "kg") {
		return 0.001 // 1 г = 0.001 кг (обратная конвертация)
	}
	if (inboundUnitNormalized == "мл" || inboundUnitNormalized == "ml") &&
		(baseUnitNormalized == "л" || baseUnitNormalized == "l") {
		return 0.001 // 1 мл = 0.001 л (обратная конвертация)
	}

	// Если единицы совпадают, коэффициент = 1
	if inboundUnitNormalized == baseUnitNormalized {
		return 1
	}

	// Если единицы не совпадают, но нет стандартной конвертации, возвращаем 0
	return 0
}

// ValidateAndFixUnitSettings валидирует и исправляет конфликты единиц измерения
// КРИТИЧЕСКИ ВАЖНО: BaseUnit должен быть минимальной единицей (г/мл), а не крупной (кг/л)
// Это фундаментальное требование складского учета для правильной работы WAC и расчетов
func (n *UoMNormalizer) ValidateAndFixUnitSettings(item *models.NomenclatureItem) {
	baseUnitNormalized := strings.ToLower(strings.TrimSpace(item.BaseUnit))
	oldBaseUnit := item.BaseUnit
	needsFix := false

	// Исправляем BaseUnit: если установлен "кг" или "kg", меняем на "g"
	if baseUnitNormalized == "кг" || baseUnitNormalized == "kg" {
		item.BaseUnit = "g"
		needsFix = true
	} else if baseUnitNormalized == "л" || baseUnitNormalized == "l" {
		// Исправляем BaseUnit: если установлен "л" или "l", меняем на "ml"
		item.BaseUnit = "ml"
		needsFix = true
	}

	if needsFix {
		log.Printf("✅ ИСПРАВЛЕНИЕ: BaseUnit для товара '%s': '%s' → '%s' (складской учет требует мелкие единицы)",
			item.Name, oldBaseUnit, item.BaseUnit)

		// Также корректируем ConversionFactor если он был рассчитан неправильно
		if item.ConversionFactor > 0 {
			expectedFactor := n.CalculateConversionFactor(item.InboundUnit, item.BaseUnit)

			if expectedFactor > 0 && item.ConversionFactor != expectedFactor {
				oldFactor := item.ConversionFactor
				item.ConversionFactor = expectedFactor
				log.Printf("✅ ИСПРАВЛЕНИЕ: ConversionFactor для товара '%s': %.2f → %.2f (%s → %s)",
					item.Name, oldFactor, expectedFactor, item.InboundUnit, item.BaseUnit)
			}
		}
	}
}

// NormalizeUnit нормализует единицу измерения (кг -> kg, л -> l)
func (n *UoMNormalizer) NormalizeUnit(unit string) string {
	unitMap := map[string]string{
		"кг": "kg",
		"л":  "l",
		"г":  "g",
		"мл": "ml",
		"шт": "pcs",
	}
	unitLower := strings.ToLower(strings.TrimSpace(unit))
	if normalized, ok := unitMap[unitLower]; ok {
		return normalized
	}
	return unitLower
}

// ConvertToBaseUnit конвертирует единицу в базовую (кг -> g, л -> ml)
func (n *UoMNormalizer) ConvertToBaseUnit(unit string) string {
	unitLower := strings.ToLower(strings.TrimSpace(unit))
	if unitLower == "кг" || unitLower == "kg" {
		return "g"
	}
	if unitLower == "л" || unitLower == "l" {
		return "ml"
	}
	return unitLower
}

// NormalizeProductionUnit нормализует единицу измерения для производства
func (n *UoMNormalizer) NormalizeProductionUnit(unit string) string {
	unitMap := map[string]string{
		"упак": "g",
		"кг":   "g",
		"л":    "ml",
		"шт":   "g",
		"г":    "g",
		"мл":   "ml",
	}
	unitLower := strings.ToLower(strings.TrimSpace(unit))
	if normalized, ok := unitMap[unitLower]; ok {
		return normalized
	}
	return "g"
}

