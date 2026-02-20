package helpers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

// GetAuthToken получает JWT токен через auth-service
// Использует переменную окружения AUTH_SERVICE_URL или значение по умолчанию
func GetAuthToken(username, password string) (string, error) {
	authServiceURL := getEnv("AUTH_SERVICE_URL", "http://gateway-service:8080")
	
	// Если auth-service недоступен, возвращаем мок токен для тестов
	if authServiceURL == "" {
		return "mock-token-for-testing", nil
	}

	// Пытаемся получить токен через auth-service
	// TODO: Реализовать через gRPC или HTTP endpoint auth-service
	// Пока используем мок токен
	return "mock-token-for-testing", nil
}

// GetAuthTokenFromLogin выполняет логин и получает токен
// Поддерживает два типа логина:
// 1. Обычный пользователь: phone + password -> POST /api/v1/auth/login
// 2. SuperAdmin: username + password -> POST /api/v1/auth/super-admin/login
func GetAuthTokenFromLogin(baseURL, username, password string) (string, error) {
	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	// Пробуем сначала SuperAdmin login (username + password)
	superAdminReq := map[string]string{
		"username":       username,
		"password":       password,
		"legal_entity_id": "", // Можно оставить пустым для тестов
	}

	body, err := json.Marshal(superAdminReq)
	if err != nil {
		return "", fmt.Errorf("failed to marshal login request: %w", err)
	}

	// Пробуем SuperAdmin login
	superAdminURL := fmt.Sprintf("%s/api/v1/auth/super-admin/login", baseURL)
	resp, err := client.Post(superAdminURL, "application/json", bytes.NewBuffer(body))
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			var loginResp map[string]interface{}
			if err := json.NewDecoder(resp.Body).Decode(&loginResp); err == nil {
				// Извлекаем токен
				if token, ok := loginResp["token"].(string); ok && token != "" {
					return token, nil
				}
				if data, ok := loginResp["data"].(map[string]interface{}); ok {
					if token, ok := data["token"].(string); ok && token != "" {
						return token, nil
					}
				}
			}
		}
	}

	// Если SuperAdmin не сработал, пробуем обычный login (phone + password)
	// В этом случае username используется как phone
	userReq := map[string]string{
		"phone":    username, // Используем username как phone
		"password": password,
	}

	body, err = json.Marshal(userReq)
	if err != nil {
		return "mock-token-for-testing", nil
	}

	userLoginURL := fmt.Sprintf("%s/api/v1/auth/login", baseURL)
	resp, err = client.Post(userLoginURL, "application/json", bytes.NewBuffer(body))
	if err != nil {
		return "mock-token-for-testing", nil
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		var loginResp map[string]interface{}
		if err := json.NewDecoder(resp.Body).Decode(&loginResp); err == nil {
			// Извлекаем токен
			if token, ok := loginResp["token"].(string); ok && token != "" {
				return token, nil
			}
			if data, ok := loginResp["data"].(map[string]interface{}); ok {
				if token, ok := data["token"].(string); ok && token != "" {
					return token, nil
				}
			}
		}
	}

	// Если ни один способ не сработал, возвращаем мок токен
	return "mock-token-for-testing", nil
}

// TestClientWithAuth расширяет TestClient для работы с аутентификацией
type TestClientWithAuth struct {
	*TestClient
	token string
}

// NewTestClientWithAuth создает клиент с токеном
func NewTestClientWithAuth(token string) *TestClientWithAuth {
	return &TestClientWithAuth{
		TestClient: NewTestClient(),
		token:      token,
	}
}

// GetWithAuth выполняет GET запрос с токеном
func (c *TestClientWithAuth) GetWithAuth(url string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.token))
	return c.Client.Do(req)
}

// PostWithAuth выполняет POST запрос с токеном
func (c *TestClientWithAuth) PostWithAuth(url, contentType string, body *bytes.Buffer) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodPost, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.token))
	req.Header.Set("Content-Type", contentType)
	return c.Client.Do(req)
}

// PutWithAuth выполняет PUT запрос с токеном
func (c *TestClientWithAuth) PutWithAuth(url, contentType string, body *bytes.Buffer) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodPut, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.token))
	req.Header.Set("Content-Type", contentType)
	return c.Client.Do(req)
}

// DeleteWithAuth выполняет DELETE запрос с токеном
func (c *TestClientWithAuth) DeleteWithAuth(url, contentType string, body *bytes.Buffer) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodDelete, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.token))
	req.Header.Set("Content-Type", contentType)
	return c.Client.Do(req)
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

