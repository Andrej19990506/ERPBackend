package main

import (
	"fmt"
	"log"

	"github.com/joho/godotenv"
	"zephyrvpn/server/internal/database"
)

func main() {
	godotenv.Load()

	db, err := database.ConnectPostgres("postgres://pizza_admin:pizza_secure_pass_2024@localhost:5432/pizza_db?sslmode=disable")
	if err != nil {
		log.Fatal(err)
	}
	defer database.ClosePostgres(db)

	var results []struct {
		Phone       string
		UserStatus  string
		StaffStatus string
		RoleName    string
	}

	db.Raw(`
		SELECT 
			u.phone, 
			u.status as user_status, 
			s.status as staff_status,
			s.role_name
		FROM users u
		JOIN staff s ON s.user_id = u.id
		WHERE s.deleted_at IS NULL
	`).Scan(&results)

	fmt.Println("📋 Пользователи в БД:")
	for _, r := range results {
		fmt.Printf("PIN: %s | User Status: %s | Staff Status: %s | Role: %s\n",
			r.Phone, r.UserStatus, r.StaffStatus, r.RoleName)
	}
}
