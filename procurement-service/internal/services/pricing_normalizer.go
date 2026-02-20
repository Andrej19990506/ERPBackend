package services

import (
	"fmt"
	"log"
	"regexp"
	"strings"

	"gorm.io/gorm"
	"zephyrvpn/procurement-service/internal/models"
)

// PricingNormalizer нормализует цены (деление на размер упаковки и т.д.)
// Отвечает ТОЛЬКО за нормализацию цен
type PricingNormalizer struct {
	db *gorm.DB
}

// NewPricingNormalizer создает новый нормализатор цен
func NewPricingNormalizer(db *gorm.DB) *PricingNormalizer {
	return &PricingNormalizer{db: db}
}

// NormalizePrice нормализует цену - если цена указана за упаковку, делим на размер упаковки
// Пример: цена 1121₽ за ведро 10кг -> last_price = 1121 / 10 = 112.1₽/кг
func (p *PricingNormalizer) NormalizePrice(price float64, uomRuleID *string, inboundUnit string) (float64, float64, string) {
	if price <= 0 {
		return price, 0, ""
	}

	var packSize float64 = 0
	var inboundUnitDisplay string = ""

	// Если указано правило конвертации, извлекаем размер упаковки
	if uomRuleID != nil && *uomRuleID != "" {
		var uomRule models.UoMConversionRule
		if err := p.db.Where("id = ? AND deleted_at IS NULL", *uomRuleID).First(&uomRule).Error; err == nil {
			inboundUnitDisplay = uomRule.InputUOM
			ruleInputUOM := strings.ToLower(strings.TrimSpace(uomRule.InputUOM))
			inboundUnitLower := strings.ToLower(strings.TrimSpace(inboundUnit))

			// Если правило содержит "кг" или "kg", извлекаем размер упаковки
			if strings.Contains(ruleInputUOM, "кг") || strings.Contains(ruleInputUOM, "kg") {
				re := regexp.MustCompile(`(\d+(?:[.,]\d+)?)\s*(?:кг|kg)`)
				matches := re.FindStringSubmatch(ruleInputUOM)
				if len(matches) > 1 && (inboundUnitLower == "kg" || inboundUnitLower == "кг") {
					fmt.Sscanf(strings.Replace(matches[1], ",", ".", 1), "%f", &packSize)
				}
			}
		}
	}

	// Нормализуем цену
	if packSize > 0 {
		normalizedPrice := price / packSize
		log.Printf("💰 Нормализация цены: цена за упаковку %.2f₽ / размер упаковки %.2f = цена за единицу %.2f₽/%s",
			price, packSize, normalizedPrice, inboundUnit)
		return normalizedPrice, packSize, inboundUnitDisplay
	}

	return price, packSize, inboundUnitDisplay
}

