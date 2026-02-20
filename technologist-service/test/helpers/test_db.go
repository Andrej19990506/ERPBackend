package helpers

import (
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// SetupTestDB создает тестовую БД в памяти (SQLite) для unit тестов
func SetupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect to test database: %v", err)
	}
	return db
}

// SetupIntegrationDB создает подключение к PostgreSQL для интеграционных тестов
// Требует переменную окружения TEST_DATABASE_URL
func SetupIntegrationDB(t *testing.T) *gorm.DB {
	// TODO: реализовать подключение к PostgreSQL
	// Используется для integration тестов
	t.Skip("Integration DB setup not implemented yet")
	return nil
}

