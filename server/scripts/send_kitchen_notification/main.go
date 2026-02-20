// Скрипт отправки тестового уведомления в Kafka топик kitchen-notifications.
// Цепочка: топик → KafkaNotificationsConsumer (бэкенд) → БД + WebSocket → KDS.
//
// Запуск из корня server:
//
//	BRANCH_ID=<uuid-филиала> go run ./scripts/send_kitchen_notification/
//
// BRANCH_ID — ID филиала (как в KDS после PIN-авторизации). Если не задан, скрипт выведет подсказку.
// Остальное из .env или env: KAFKA_BROKERS, KAFKA_USERNAME, KAFKA_PASSWORD, KAFKA_CA_CERT.
package main

import (
	"log"
	"os"

	"github.com/joho/godotenv"
	"zephyrvpn/server/internal/api"
	"zephyrvpn/server/internal/config"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Printf("ℹ️ .env не найден, используем переменные окружения")
	}
	cfg := config.Load()

	branchID := os.Getenv("BRANCH_ID")
	if branchID == "" {
		log.Printf("❌ Укажи BRANCH_ID (UUID филиала). Его можно взять из ответа PIN-авторизации в KDS или из таблицы branches.")
		log.Printf("   Пример: BRANCH_ID=550e8400-e29b-41d4-a716-446655440000 go run ./scripts/send_kitchen_notification/")
		os.Exit(1)
	}

	if cfg.KafkaBrokers == "" {
		log.Printf("❌ KAFKA_BROKERS не задан. Задай в .env или окружении.")
		os.Exit(1)
	}
	log.Printf("📡 Подключение к Kafka: %s", cfg.KafkaBrokers)

	producer := api.NewKitchenNotificationProducer(
		cfg.KafkaBrokers,
		cfg.KafkaUsername,
		cfg.KafkaPassword,
		cfg.KafkaCACert,
	)
	if producer == nil {
		log.Printf("❌ Не удалось создать Kafka producer (проверь KAFKA_BROKERS и при необходимости TLS/SASL).")
		os.Exit(1)
	}
	defer producer.Close()

	msg := api.KitchenNotificationMessage{
		BranchID:     branchID,
		StationID:    nil,
		CategoryCode: "technologist",
		Type:         "low_stock",
		Title:        "Тест: низкий остаток",
		Message:      "Скрипт отправил тестовое уведомление в топик kitchen-notifications. Проверь, что оно пришло в KDS.",
		Payload: map[string]interface{}{
			"ingredient_name":    "Сыр Моцарелла",
			"available_grams":    120.0,
			"required_grams":     200.0,
			"order_or_dish_name": "Пицца Классическая",
		},
	}

	producer.Publish(msg)
	log.Printf("✅ Сообщение отправлено в топик kitchen-notifications (branch_id=%s, type=%s).", branchID, msg.Type)
	log.Printf("   Дальше: consumer на бэкенде сохранит в БД и разошлёт по WebSocket — открой KDS и экран «Уведомления».")
}
