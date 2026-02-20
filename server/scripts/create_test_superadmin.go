package main

import (
	"log"
	"os"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type SuperAdmin struct {
	ID            string  `gorm:"type:uuid;primaryKey"`
	Username      string  `gorm:"type:varchar(100);uniqueIndex;not null"`
	PasswordHash  string  `gorm:"type:varchar(255);not null"`
	LegalEntityID *string `gorm:"type:uuid;index"`
	IsActive      bool    `gorm:"default:true"`
}

func (SuperAdmin) TableName() string {
	return "super_admins"
}

func main() {
	// Загружаем переменные окружения
	if err := godotenv.Load(); err != nil {
		log.Printf("⚠️ .env файл не найден, используем переменные окружения системы")
	}

	// Получаем DATABASE_URL
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://pizza_admin:pizza_secure_pass_2024@localhost:5432/pizza_db?sslmode=disable"
	}

	// Подключаемся к БД
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		log.Fatalf("❌ Ошибка подключения к БД: %v", err)
	}

	// Генерируем хеш пароля
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("test123"), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("❌ Ошибка генерации хеша пароля: %v", err)
	}

	// Проверяем, существует ли уже пользователь
	var existing SuperAdmin
	if err := db.Where("username = ?", "technologist").First(&existing).Error; err == nil {
		log.Printf("ℹ️ SuperAdmin 'technologist' уже существует, обновляем пароль...")
		existing.PasswordHash = string(passwordHash)
		existing.IsActive = true
		if err := db.Save(&existing).Error; err != nil {
			log.Fatalf("❌ Ошибка обновления SuperAdmin: %v", err)
		}
		log.Printf("✅ SuperAdmin 'technologist' обновлен")
		return
	}

	// Создаем нового SuperAdmin
	admin := SuperAdmin{
		Username:     "technologist",
		PasswordHash: string(passwordHash),
		IsActive:     true,
	}

	// Генерируем UUID для ID
	admin.ID = uuid.New().String()

	if err := db.Create(&admin).Error; err != nil {
		log.Fatalf("❌ Ошибка создания SuperAdmin: %v", err)
	}

	log.Printf("✅ Создан тестовый SuperAdmin: username=technologist, password=test123")
}
