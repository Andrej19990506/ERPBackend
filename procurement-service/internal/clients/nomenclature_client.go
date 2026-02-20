package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// NomenclatureClient - HTTP клиент для nomenclature-service
type NomenclatureClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewNomenclatureClient создает новый HTTP клиент для nomenclature-service
func NewNomenclatureClient(baseURL string) *NomenclatureClient {
	return &NomenclatureClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// CreateIngredientRequest - запрос на создание ингредиента
type CreateIngredientRequest struct {
	Name              string   `json:"name"`
	CategoryID        *string  `json:"category_id,omitempty"`
	BaseUnit          string   `json:"base_unit,omitempty"`
	InboundUnit       string   `json:"inbound_unit,omitempty"`
	InboundUnitDisplay string  `json:"inbound_unit_display,omitempty"`
	ProductionUnit    string   `json:"production_unit,omitempty"`
	ConversionFactor  float64  `json:"conversion_factor,omitempty"`
	CostPrice         float64  `json:"cost_price"`
	IsActive          bool     `json:"is_active"`
}

// UpdateIngredientRequest - запрос на обновление ингредиента
type UpdateIngredientRequest struct {
	Name         string   `json:"name,omitempty"`
	CostPrice    float64  `json:"cost_price,omitempty"`
	CategoryID   *string  `json:"category_id,omitempty"`
	IsActive     *bool    `json:"is_active,omitempty"`
	BaseUnit     string   `json:"base_unit,omitempty"`
	InboundUnit  string   `json:"inbound_unit,omitempty"`
}

// NomenclatureItemResponse - ответ от nomenclature-service
type NomenclatureItemResponse struct {
	ID                string  `json:"id"`
	SKU               string  `json:"sku"`
	Name              string  `json:"name"`
	CategoryID        *string `json:"category_id"`
	CategoryName      string  `json:"category_name"`
	BaseUnit          string  `json:"base_unit"`
	InboundUnit       string  `json:"inbound_unit"`
	InboundUnitDisplay string `json:"inbound_unit_display"`
	ProductionUnit    string  `json:"production_unit"`
	ConversionFactor  float64 `json:"conversion_factor"`
	CostPrice         float64 `json:"cost_price"`
	SalesPrice        float64 `json:"sales_price"`
	IsActive          bool    `json:"is_active"`
	IsSaleable        bool    `json:"is_saleable"`
	ItemType          string  `json:"item_type"`
}

// CreateIngredient создает новый ингредиент через nomenclature-service
func (c *NomenclatureClient) CreateIngredient(ctx context.Context, req CreateIngredientRequest, token string) (string, error) {
	url := fmt.Sprintf("%s/v1/nomenclature/ingredients", c.baseURL)
	
	jsonData, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("ошибка сериализации запроса: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("ошибка создания запроса: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	if token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("ошибка выполнения запроса: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("ошибка чтения ответа: %w", err)
	}

	if resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("ошибка создания ингредиента (status %d): %s", resp.StatusCode, string(body))
	}

	var itemResp NomenclatureItemResponse
	if err := json.Unmarshal(body, &itemResp); err != nil {
		return "", fmt.Errorf("ошибка десериализации ответа: %w", err)
	}

	return itemResp.ID, nil
}

// UpdateIngredient обновляет ингредиент через nomenclature-service
func (c *NomenclatureClient) UpdateIngredient(ctx context.Context, ingredientID string, req UpdateIngredientRequest, token string) error {
	url := fmt.Sprintf("%s/v1/nomenclature/ingredients/%s", c.baseURL, ingredientID)
	
	jsonData, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("ошибка сериализации запроса: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "PATCH", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("ошибка создания запроса: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	if token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("ошибка выполнения запроса: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("ошибка обновления ингредиента (status %d): %s", resp.StatusCode, string(body))
	}

	return nil
}

// GetIngredient получает ингредиент по ID
func (c *NomenclatureClient) GetIngredient(ctx context.Context, ingredientID string) (*NomenclatureItemResponse, error) {
	url := fmt.Sprintf("%s/v1/nomenclature/ingredients/%s", c.baseURL, ingredientID)
	
	httpReq, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("ошибка создания запроса: %w", err)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ошибка выполнения запроса: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("ошибка чтения ответа: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ошибка получения ингредиента (status %d): %s", resp.StatusCode, string(body))
	}

	var itemResp NomenclatureItemResponse
	if err := json.Unmarshal(body, &itemResp); err != nil {
		return nil, fmt.Errorf("ошибка десериализации ответа: %w", err)
	}

	return &itemResp, nil
}

