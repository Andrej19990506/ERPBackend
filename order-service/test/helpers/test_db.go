package helpers

import (
	"os"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// SetupTestDB создает тестовую БД PostgreSQL для интеграционных тестов
func SetupTestDB(t *testing.T) *gorm.DB {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://pizza_admin:pizza_secure_pass_2024@localhost:5432/pizza_db?sslmode=disable"
	}

	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect to test database: %v", err)
	}

	return db
}

// CleanupTestDB очищает тестовые данные
func CleanupTestDB(t *testing.T, db *gorm.DB) {
	// Удаляем тестовые заказы
	if err := db.Exec("DELETE FROM orders WHERE id LIKE 'test-%'").Error; err != nil {
		t.Logf("Warning: failed to cleanup test orders: %v", err)
	}
}

