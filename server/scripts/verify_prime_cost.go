// verify_prime_cost — проверка расчёта себестоимости через API prime-cost-preview.
// Берёт рецепт из БД по имени или ID, подставляет его ингредиенты в запрос.
//
// Запуск (сервер должен быть поднят, БД доступна):
//
//	go run scripts/verify_prime_cost.go
//
// Переменные окружения (опционально):
//
//	RECIPE_NAME  — название рецепта (по умолчанию "Соус Классический")
//	RECIPE_ID    — ID рецепта (если задан, имеет приоритет над RECIPE_NAME)
//	BASE_URL     — базовый URL API (по умолчанию http://localhost:8080)
//	BRANCH_ID    — ID филиала (если не задан, берётся первый из БД)
//	DATABASE_URL, PGHOST, PGUSER, PGPASSWORD, PGDATABASE — как в seed (для подключения к БД)
//	EXPECTED_PRIME_COST — ожидаемая себестоимость; при расхождении exit 1
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"zephyrvpn/server/internal/database"
	"zephyrvpn/server/internal/models"
)

const (
	defaultBaseURL    = "http://localhost:8080"
	defaultRecipeName = "Соус Классический"
)

func main() {
	_ = godotenv.Load()

	// Подключение к БД (та же логика, что в seed_test_data.go)
	dbURL := getDatabaseURL()
	db, err := database.ConnectPostgres(dbURL)
	if err != nil {
		log.Fatalf("Ошибка подключения к БД: %v", err)
	}
	defer database.ClosePostgres(db)

	// Рецепт: по ID или по имени
	recipeID := os.Getenv("RECIPE_ID")
	recipeName := os.Getenv("RECIPE_NAME")
	if recipeName == "" {
		recipeName = defaultRecipeName
	}

	var recipe models.Recipe
	if recipeID != "" {
		if err := db.Preload("Ingredients").First(&recipe, "id = ?", recipeID).Error; err != nil {
			log.Fatalf("Рецепт с ID %s не найден: %v", recipeID, err)
		}
	} else {
		if err := db.Preload("Ingredients").First(&recipe, "name = ? AND deleted_at IS NULL", recipeName).Error; err != nil {
			log.Fatalf("Рецепт «%s» не найден: %v", recipeName, err)
		}
	}

	log.Printf("Рецепт: %s (ID: %s), порция: %.2f %s, ингредиентов: %d",
		recipe.Name, recipe.ID, recipe.PortionSize, recipe.Unit, len(recipe.Ingredients))

	if len(recipe.Ingredients) == 0 {
		log.Fatalf("В рецепте нет ингредиентов")
	}

	// Первый филиал из БД
	var branch models.Branch
	if err := db.First(&branch).Error; err != nil {
		log.Fatalf("Нет филиалов в БД: %v", err)
	}
	branchID := branch.ID
	if bid := os.Getenv("BRANCH_ID"); bid != "" {
		branchID = bid
	}

	// Собираем ингредиенты для API из БД
	ingredients := make([]map[string]interface{}, 0, len(recipe.Ingredients))
	for _, ing := range recipe.Ingredients {
		qty := ing.NetQuantity
		if qty <= 0 {
			qty = ing.GrossQuantity
		}
		unit := strings.TrimSpace(ing.Unit)
		if unit == "" {
			unit = "g"
		}
		item := map[string]interface{}{
			"quantity": qty,
			"unit":     strings.ToLower(unit),
		}
		if ing.NomenclatureID != nil && *ing.NomenclatureID != "" {
			item["nomenclature_id"] = *ing.NomenclatureID
			item["ingredient_recipe_id"] = nil
		} else if ing.IngredientRecipeID != nil && *ing.IngredientRecipeID != "" {
			item["nomenclature_id"] = nil
			item["ingredient_recipe_id"] = *ing.IngredientRecipeID
		} else {
			log.Printf("Пропуск ингредиента без nomenclature_id и ingredient_recipe_id")
			continue
		}
		ingredients = append(ingredients, item)
	}

	if len(ingredients) == 0 {
		log.Fatalf("Нет валидных ингредиентов (nomenclature_id или ingredient_recipe_id)")
	}

	portionSize := recipe.PortionSize
	if portionSize <= 0 {
		portionSize = 1
	}

	// Запрос к API
	baseURL := os.Getenv("BASE_URL")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	baseURL = strings.TrimSuffix(baseURL, "/")

	payload := map[string]interface{}{
		"branch_id":    branchID,
		"portion_size": portionSize,
		"ingredients":  ingredients,
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequest("POST", baseURL+"/api/v1/inventory/stock/recipes/prime-cost-preview", bytes.NewReader(body))
	if err != nil {
		log.Fatalf("Ошибка создания запроса: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("Ошибка запроса к API: %v", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	var result struct {
		PrimeCost   float64 `json:"prime_cost"`
		CostPerGram float64 `json:"cost_per_gram"`
		PortionSize float64 `json:"portion_size"`
		BranchID    string  `json:"branch_id"`
		Error       string  `json:"error"`
		Details     string  `json:"details"`
	}
	_ = json.Unmarshal(respBody, &result)

	if resp.StatusCode != http.StatusOK {
		fmt.Printf("HTTP %d: %s\n", resp.StatusCode, string(respBody))
		if result.Error != "" {
			fmt.Printf("error: %s\n", result.Error)
			if result.Details != "" {
				fmt.Printf("details: %s\n", result.Details)
			}
		}
		os.Exit(1)
	}

	fmt.Println("--- Результат prime-cost-preview ---")
	fmt.Printf("prime_cost:     %.2f ₽\n", result.PrimeCost)
	fmt.Printf("cost_per_gram:  %.6f ₽/г\n", result.CostPerGram)
	fmt.Printf("portion_size:   %.2f г\n", result.PortionSize)
	fmt.Printf("branch_id:      %s\n", result.BranchID)

	// Сравнение с GET prime-cost для сохранённого рецепта (опционально)
	getURL := fmt.Sprintf("%s/api/v1/inventory/stock/recipes/%s/prime-cost?branch_id=%s", baseURL, recipe.ID, branchID)
	resp2, err := client.Get(getURL)
	if err == nil && resp2.StatusCode == http.StatusOK {
		defer resp2.Body.Close()
		var saved struct {
			PrimeCost float64 `json:"prime_cost"`
		}
		b, _ := io.ReadAll(resp2.Body)
		_ = json.Unmarshal(b, &saved)
		fmt.Println("--- Сравнение с GET /recipes/:id/prime-cost ---")
		fmt.Printf("preview: %.2f ₽, saved: %.2f ₽\n", result.PrimeCost, saved.PrimeCost)
		if saved.PrimeCost > 0 {
			diff := result.PrimeCost - saved.PrimeCost
			if diff < 0 {
				diff = -diff
			}
			if diff <= 0.01 {
				fmt.Println("Совпадает.")
			} else {
				fmt.Printf("Расхождение: %.2f ₽\n", diff)
			}
		}
	}

	if expected := os.Getenv("EXPECTED_PRIME_COST"); expected != "" {
		var exp float64
		if _, err := fmt.Sscanf(expected, "%f", &exp); err == nil {
			diff := result.PrimeCost - exp
			if diff < 0 {
				diff = -diff
			}
			if diff > 0.01 {
				fmt.Fprintf(os.Stderr, "Расхождение с EXPECTED_PRIME_COST: ожидалось %.2f, получено %.2f\n", exp, result.PrimeCost)
				os.Exit(1)
			}
			fmt.Println("Ожидаемая себестоимость (EXPECTED_PRIME_COST) совпадает.")
		}
	}
}

func getDatabaseURL() string {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = os.Getenv("POSTGRES_URL")
	}
	if url == "" {
		url = os.Getenv("PGDATABASE_URL")
	}
	if url == "" {
		pgHost := os.Getenv("PGHOST")
		pgPort := os.Getenv("PGPORT")
		if pgPort == "" {
			pgPort = "5432"
		}
		pgUser := os.Getenv("PGUSER")
		if pgUser == "" {
			pgUser = "pizza_admin"
		}
		pgPassword := os.Getenv("PGPASSWORD")
		if pgPassword == "" {
			pgPassword = "pizza_secure_pass_2024"
		}
		pgDatabase := os.Getenv("PGDATABASE")
		if pgDatabase == "" {
			pgDatabase = "pizza_db"
		}
		if pgHost != "" {
			url = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
				pgUser, pgPassword, pgHost, pgPort, pgDatabase)
		} else {
			url = "postgres://pizza_admin:pizza_secure_pass_2024@localhost:5432/pizza_db?sslmode=disable"
		}
	}
	// postgresql:// → postgres://
	if strings.HasPrefix(url, "postgresql://") {
		url = strings.Replace(url, "postgresql://", "postgres://", 1)
	}
	return url
}
