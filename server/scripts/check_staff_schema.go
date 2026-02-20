package main

import (
	"fmt"
	"log"
	"os"

	"github.com/joho/godotenv"
	"zephyrvpn/server/internal/database"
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

	var results []struct {
		ColumnName string
		DataType   string
		IsNullable string
	}

	db.Raw(`
		SELECT column_name, data_type, is_nullable 
		FROM information_schema.columns 
		WHERE table_name = 'staff' 
		ORDER BY ordinal_position
	`).Scan(&results)

	fmt.Println("📋 Схема таблицы staff в Railway:")
	for _, r := range results {
		fmt.Printf("%s | %s | nullable=%s\n", r.ColumnName, r.DataType, r.IsNullable)
	}
}
