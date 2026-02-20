package api

import (
	"fmt"
	"log"
	"strings"

	"gorm.io/gorm"
	"zephyrvpn/server/internal/models"
	"zephyrvpn/server/internal/services"
)

// GetRecipeIDByPizzaName находит Recipe ID по названию пиццы (для проверки остатков).
// Не обрабатывает комбо-имена — используйте expandComboItems перед вызовом.
func GetRecipeIDByPizzaName(db *gorm.DB, pizzaName string) (string, error) {
	if db == nil {
		return "", fmt.Errorf("db не задан")
	}
	var nomenclature models.NomenclatureItem
	if err := db.Where("name = ? AND is_saleable = true AND is_ready_for_sale = true AND is_active = true AND deleted_at IS NULL", pizzaName).
		First(&nomenclature).Error; err != nil {
		var recipe models.Recipe
		if err := db.Where("name = ? AND is_active = true AND deleted_at IS NULL", pizzaName).
			First(&recipe).Error; err != nil {
			return "", fmt.Errorf("рецепт не найден для пиццы '%s'", pizzaName)
		}
		return recipe.ID, nil
	}
	var recipe models.Recipe
	if err := db.Where("menu_item_id = ? AND is_active = true AND deleted_at IS NULL", nomenclature.ID).
		First(&recipe).Error; err != nil {
		if err := db.Where("name = ? AND is_active = true AND deleted_at IS NULL", pizzaName).
			First(&recipe).Error; err != nil {
			return "", fmt.Errorf("рецепт не найден для пиццы '%s'", pizzaName)
		}
	}
	return recipe.ID, nil
}

// expandComboItems разворачивает комбо-позиции (½ + ½) в отдельные позиции по одной половине.
// Это нужно для проверки остатков каждой составляющей независимо.
func expandComboItems(items []models.PizzaItem) []models.PizzaItem {
	expanded := make([]models.PizzaItem, 0, len(items))
	for _, item := range items {
		halves := comboHalvesFromItem(item)
		if len(halves) == 0 {
			expanded = append(expanded, item)
			continue
		}
		// Каждую половину добавляем как отдельную позицию с тем же количеством
		for _, halfName := range halves {
			half := item
			half.PizzaName = halfName
			half.IsCombo = false
			half.ComboHalves = nil
			expanded = append(expanded, half)
		}
	}
	return expanded
}

// comboHalvesFromItem извлекает имена половин из комбо-позиции.
// Приоритет: ComboHalves; fallback — парсинг имени вида "½ А + ½ Б".
func comboHalvesFromItem(item models.PizzaItem) []string {
	if item.IsCombo && len(item.ComboHalves) > 0 {
		return item.ComboHalves
	}
	if strings.Contains(item.PizzaName, " + ") {
		parts := strings.Split(item.PizzaName, " + ")
		result := make([]string, 0, len(parts))
		for _, p := range parts {
			name := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(p), "½ "))
			if name != "" {
				result = append(result, name)
			}
		}
		if len(result) > 1 {
			return result
		}
	}
	return nil
}

// CheckInventoryAndNotify проверяет остатки по позициям заказа; при нехватке шлёт уведомление в Kafka (KDS).
// Заказ не блокируется. Вызывается из HTTP и gRPC потоков создания заказа.
// Комбо-пиццы (½+½) разворачиваются в отдельные позиции для проверки каждой половины.
func CheckInventoryAndNotify(items []models.PizzaItem, branchID string, stockService *services.StockService, db *gorm.DB, notificationProducer *KitchenNotificationProducer) {
	if branchID == "" || stockService == nil || db == nil {
		return
	}
	if notificationProducer == nil {
		return
	}

	// Разворачиваем комбо в отдельные позиции перед проверкой
	checkItems := expandComboItems(items)

	for _, item := range checkItems {
		recipeID, err := GetRecipeIDByPizzaName(db, item.PizzaName)
		if err != nil {
			log.Printf("⚠️ CheckInventoryAndNotify: %v", err)
			notificationProducer.Publish(KitchenNotificationMessage{
				BranchID:     branchID,
				CategoryCode: models.NotificationCategoryTechnologist,
				Type:         models.KitchenNotificationInsufficientIngredient,
				Title:        "Нехватка ингредиентов по заказу",
				Message:      err.Error(),
				Payload:      map[string]interface{}{"details": err.Error()},
			})
			return
		}
		if err := stockService.CheckRecipeAvailability(recipeID, float64(item.Quantity), branchID); err != nil {
			msg := fmt.Sprintf("пицца '%s' (x%d): %v", item.PizzaName, item.Quantity, err)
			notificationProducer.Publish(KitchenNotificationMessage{
				BranchID:     branchID,
				CategoryCode: models.NotificationCategoryTechnologist,
				Type:         models.KitchenNotificationInsufficientIngredient,
				Title:        "Нехватка ингредиентов по заказу",
				Message:      msg,
				Payload:      map[string]interface{}{"details": msg},
			})
			return
		}
		for _, extraName := range item.Extras {
			extra, exists := models.GetExtra(extraName)
			if !exists || extra.ID == 0 {
				continue
			}
			if err := stockService.CheckExtraAvailability(extra.ID, item.Quantity, branchID); err != nil {
				msg := fmt.Sprintf("доп '%s' для пиццы '%s': %v", extraName, item.PizzaName, err)
				notificationProducer.Publish(KitchenNotificationMessage{
					BranchID:     branchID,
					CategoryCode: models.NotificationCategoryTechnologist,
					Type:         models.KitchenNotificationInsufficientIngredient,
					Title:        "Нехватка ингредиентов по заказу",
					Message:      msg,
					Payload:      map[string]interface{}{"details": msg},
				})
				return
			}
		}
	}
}
