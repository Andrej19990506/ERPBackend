package config

import (
	"os"
)

type Config struct {
	ServerPort      string
	AuthServiceGRPC string // gRPC адрес auth-service
	AuthServiceHTTP string // HTTP адрес auth-service (для login/refresh)
	
	// Адреса микросервисов
	OrderServiceURL      string
	MenuServiceURL      string
	InventoryServiceURL  string
	FinanceServiceURL     string
	RecipeServiceURL      string
	TechnologistServiceURL string
	
	Environment string
}

func Load() *Config {
	return &Config{
		ServerPort:      getEnv("PORT", "8080"),
		AuthServiceGRPC: getEnv("AUTH_SERVICE_GRPC", "auth-service:50052"),
		AuthServiceHTTP: getEnv("AUTH_SERVICE_HTTP", "http://auth-service:8081"),
		
		OrderServiceURL:      getEnv("ORDER_SERVICE_URL", "http://order-service:8082"),
		MenuServiceURL:       getEnv("MENU_SERVICE_URL", "http://menu-service:8083"),
		InventoryServiceURL:  getEnv("INVENTORY_SERVICE_URL", "http://inventory-service:8084"),
		FinanceServiceURL:    getEnv("FINANCE_SERVICE_URL", "http://finance-service:8084"),
		RecipeServiceURL:     getEnv("RECIPE_SERVICE_URL", "http://recipe-service:8085"),
		TechnologistServiceURL: getEnv("TECHNOLOGIST_SERVICE_URL", "http://technologist-service:8086"),
		
		Environment: getEnv("ENV", "development"),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

