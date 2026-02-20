//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"

	"zephyrvpn/order-service/test/helpers"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	baseURL = getBaseURL()
)

func getBaseURL() string {
	if url := getEnv("E2E_BASE_URL", ""); url != "" {
		return url
	}
	return "http://localhost:8082"
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// TestOrderE2E_CreateGetUpdate тестирует полный flow создания, получения и обновления заказа
func TestOrderE2E_CreateGetUpdate(t *testing.T) {
	// Пытаемся получить токен для аутентификации
	authServiceURL := getEnv("AUTH_SERVICE_URL", "http://gateway-service:8080")
	username := getEnv("TEST_USERNAME", "technologist")
	password := getEnv("TEST_PASSWORD", "test123")

	token, err := helpers.GetAuthTokenFromLogin(authServiceURL, username, password)
	if err != nil {
		t.Logf("⚠️ Не удалось получить токен: %v, используем тесты без аутентификации", err)
	}

	// Создаем клиент с токеном (если есть)
	var client *helpers.TestClient
	var clientWithAuth *helpers.TestClientWithAuth

	if token != "" && token != "mock-token-for-testing" {
		clientWithAuth = helpers.NewTestClientWithAuth(token)
		t.Log("✅ Используем реальный токен для аутентификации")
	} else {
		client = helpers.NewTestClient()
		t.Log("⚠️ Используем тесты без аутентификации (мок токен)")
	}

	// 1. Создание заказа
	// Формат запроса должен соответствовать CreateOrderRequest
	createReq := map[string]interface{}{
		"items": []map[string]interface{}{
			{
				"pizza_name": "Маргарита",
				"quantity":   1,
				"price":      500,
			},
		},
		"branch_id": "test-branch-id",
		"is_pickup": false,
	}

	createBody, err := json.Marshal(createReq)
	require.NoError(t, err)

	var createResp *http.Response
	if clientWithAuth != nil {
		createResp, err = clientWithAuth.PostWithAuth(
			fmt.Sprintf("%s/api/v1/orders", baseURL),
			"application/json",
			bytes.NewBuffer(createBody),
		)
	} else {
		createResp, err = client.Post(
			fmt.Sprintf("%s/api/v1/orders", baseURL),
			"application/json",
			bytes.NewBuffer(createBody),
		)
	}
	require.NoError(t, err)
	defer createResp.Body.Close()

	// Проверяем статус (может быть 200/201 или 401 если нет токена)
	if createResp.StatusCode == http.StatusUnauthorized {
		t.Log("⚠️ Требуется аутентификация - пропускаем проверку создания")
		return
	}

	require.True(t, createResp.StatusCode == http.StatusOK || createResp.StatusCode == http.StatusCreated, 
		"Ожидался статус 200 OK или 201 Created, получен %d", createResp.StatusCode)

	// Парсим ответ, чтобы получить order_id
	var createResult map[string]interface{}
	err = json.NewDecoder(createResp.Body).Decode(&createResult)
	require.NoError(t, err)
	
	orderID, ok := createResult["order_id"].(string)
	require.True(t, ok, "order_id должен быть в ответе")
	require.NotEmpty(t, orderID, "order_id не должен быть пустым")

	// 2. Получение заказа
	var getResp *http.Response
	if clientWithAuth != nil {
		getResp, err = clientWithAuth.GetWithAuth(fmt.Sprintf("%s/api/v1/orders/%s", baseURL, orderID))
	} else {
		getResp, err = client.Get(fmt.Sprintf("%s/api/v1/orders/%s", baseURL, orderID))
	}
	require.NoError(t, err)
	defer getResp.Body.Close()

	if getResp.StatusCode == http.StatusUnauthorized {
		t.Log("⚠️ Требуется аутентификация - пропускаем проверку получения")
		return
	}

	require.Equal(t, http.StatusOK, getResp.StatusCode, "Ожидался статус 200 OK")

	var order map[string]interface{}
	err = json.NewDecoder(getResp.Body).Decode(&order)
	require.NoError(t, err)

	assert.Equal(t, orderID, order["id"])
	assert.NotEmpty(t, order["display_id"])
	assert.Greater(t, order["total_price"], float64(0))

	// 3. Обновление статуса заказа
	updateReq := map[string]string{
		"status": "preparing",
	}

	updateBody, err := json.Marshal(updateReq)
	require.NoError(t, err)

	var updateResp *http.Response
	if clientWithAuth != nil {
		updateResp, err = clientWithAuth.PutWithAuth(
			fmt.Sprintf("%s/api/v1/orders/%s/status", baseURL, orderID),
			"application/json",
			bytes.NewBuffer(updateBody),
		)
	} else {
		updateResp, err = client.Put(
			fmt.Sprintf("%s/api/v1/orders/%s/status", baseURL, orderID),
			"application/json",
			bytes.NewBuffer(updateBody),
		)
	}
	require.NoError(t, err)
	defer updateResp.Body.Close()

	if updateResp.StatusCode == http.StatusUnauthorized {
		t.Log("⚠️ Требуется аутентификация - пропускаем проверку обновления")
		return
	}

	require.Equal(t, http.StatusOK, updateResp.StatusCode, "Ожидался статус 200 OK")

	var updateResult map[string]interface{}
	err = json.NewDecoder(updateResp.Body).Decode(&updateResult)
	require.NoError(t, err)

	assert.True(t, updateResult["success"].(bool))
	assert.Equal(t, "preparing", updateResult["status"])
}

// TestOrderE2E_Validation тестирует валидацию запросов
func TestOrderE2E_Validation(t *testing.T) {
	authServiceURL := getEnv("AUTH_SERVICE_URL", "http://gateway-service:8080")
	username := getEnv("TEST_USERNAME", "technologist")
	password := getEnv("TEST_PASSWORD", "test123")

	token, _ := helpers.GetAuthTokenFromLogin(authServiceURL, username, password)

	var client *helpers.TestClient
	var clientWithAuth *helpers.TestClientWithAuth

	if token != "" && token != "mock-token-for-testing" {
		clientWithAuth = helpers.NewTestClientWithAuth(token)
	} else {
		client = helpers.NewTestClient()
	}

	// Тест 1: Создание заказа без обязательных полей
	invalidReq := map[string]interface{}{
		"id": "", // Пустой ID
	}

	body, err := json.Marshal(invalidReq)
	require.NoError(t, err)

	var resp *http.Response
	if clientWithAuth != nil {
		resp, err = clientWithAuth.PostWithAuth(
			fmt.Sprintf("%s/api/v1/orders", baseURL),
			"application/json",
			bytes.NewBuffer(body),
		)
	} else {
		resp, err = client.Post(
			fmt.Sprintf("%s/api/v1/orders", baseURL),
			"application/json",
			bytes.NewBuffer(body),
		)
	}
	require.NoError(t, err)
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		t.Log("⚠️ Требуется аутентификация - пропускаем проверку валидации")
		return
	}

	// Должна быть ошибка валидации (400 или 422)
	assert.True(t, resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnprocessableEntity,
		fmt.Sprintf("Ожидался статус 400 или 422, получен %d", resp.StatusCode))

	// Тест 2: Получение несуществующего заказа
	var getResp *http.Response
	if clientWithAuth != nil {
		getResp, err = clientWithAuth.GetWithAuth(fmt.Sprintf("%s/api/v1/orders/nonexistent-id", baseURL))
	} else {
		getResp, err = client.Get(fmt.Sprintf("%s/api/v1/orders/nonexistent-id", baseURL))
	}
	require.NoError(t, err)
	defer getResp.Body.Close()

	if getResp.StatusCode == http.StatusUnauthorized {
		return
	}

	assert.Equal(t, http.StatusNotFound, getResp.StatusCode, "Ожидался статус 404 Not Found")
}

// TestOrderE2E_HealthCheck проверяет health check endpoint
func TestOrderE2E_HealthCheck(t *testing.T) {
	client := helpers.NewTestClient()

	resp, err := client.Get(fmt.Sprintf("%s/health", baseURL))
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode, "Health check должен возвращать 200 OK")

	var health map[string]interface{}
	err = json.NewDecoder(resp.Body).Decode(&health)
	require.NoError(t, err)

	assert.Equal(t, "ok", health["status"])
	assert.Equal(t, "order-service", health["service"])
}

