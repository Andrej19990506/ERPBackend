package main

import (
	"log"
	"os"

	"github.com/joho/godotenv"
	"zephyrvpn/server/internal/database"
	"zephyrvpn/server/internal/models"
)

func main() {
	godotenv.Load()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgresql://postgres:rPEvOkkZODprarABhizIsExjaEXNIuyu@crossover.proxy.rlwy.net:39404/railway"
	}

	db, err := database.ConnectPostgres(dbURL)
	if err != nil {
		log.Fatal(err)
	}
	defer database.ClosePostgres(db)

	// Удаляем старую таблицу
	log.Println("🗑️ Удаление старой таблицы staff...")
	db.Exec("DROP TABLE IF EXISTS staff CASCADE")

	// Создаем новую с правильной схемой
	log.Println("🔨 Создание новой таблицы staff...")
	if err := db.AutoMigrate(&models.Staff{}); err != nil {
		log.Fatalf("❌ Ошибка миграции: %v", err)
	}

	log.Println("✅ Таблица staff пересоздана успешно!")
}
