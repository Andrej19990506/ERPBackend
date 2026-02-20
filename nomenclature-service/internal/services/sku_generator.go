package services

import (
	"fmt"
	"time"
)

// SKUGenerator генерирует SKU для товаров
// Отвечает ТОЛЬКО за генерацию SKU
type SKUGenerator struct{}

// NewSKUGenerator создает новый генератор SKU
func NewSKUGenerator() *SKUGenerator {
	return &SKUGenerator{}
}

// GenerateSKUFromName генерирует SKU на основе названия товара
func (g *SKUGenerator) GenerateSKUFromName(name string) string {
	// Простая генерация: первые буквы слов + timestamp
	// В реальности можно использовать более сложную логику
	sku := ""
	words := []rune(name)
	if len(words) > 0 {
		sku += string(words[0])
	}
	for i := 1; i < len(words); i++ {
		if words[i-1] == ' ' {
			sku += string(words[i])
		}
	}
	if len(sku) > 10 {
		sku = sku[:10]
	}
	sku += fmt.Sprintf("%d", time.Now().Unix()%10000)
	return sku
}

