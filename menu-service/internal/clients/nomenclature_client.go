package clients

import (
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

// NomenclatureItemResponse - ответ от nomenclature-service
type NomenclatureItemResponse struct {
	ID                string  `json:"id"`
	SKU               string  `json:"sku"`
	Name              string  `json:"name"`
	CategoryID        *string `json:"category_id"`
	CategoryName      string  `json:"category_name"`
	BaseUnit          string  `json:"base_unit"`
	InboundUnit       string  `json:"inbound_unit"`
	CostPrice         float64 `json:"cost_price"`
	SalesPrice        float64 `json:"sales_price"`
	IsActive          bool    `json:"is_active"`
	IsSaleable        bool    `json:"is_saleable"`
	ItemType          string  `json:"item_type"`
}

// GetItemByID получает товар по ID
func (c *NomenclatureClient) GetItemByID(ctx context.Context, itemID string) (*NomenclatureItemResponse, error) {
	url := fmt.Sprintf("%s/v1/nomenclature/%s", c.baseURL, itemID)
	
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
		return nil, fmt.Errorf("ошибка получения товара (status %d): %s", resp.StatusCode, string(body))
	}

	var itemResp NomenclatureItemResponse
	if err := json.Unmarshal(body, &itemResp); err != nil {
		return nil, fmt.Errorf("ошибка десериализации ответа: %w", err)
	}

	return &itemResp, nil
}

// GetItemsByIDs получает несколько товаров по ID (batch запрос)
func (c *NomenclatureClient) GetItemsByIDs(ctx context.Context, itemIDs []string) (map[string]*NomenclatureItemResponse, error) {
	result := make(map[string]*NomenclatureItemResponse)
	
	// Параллельно загружаем все товары
	for _, id := range itemIDs {
		item, err := c.GetItemByID(ctx, id)
		if err != nil {
			// Пропускаем ошибки для отдельных товаров
			continue
		}
		result[id] = item
	}
	
	return result, nil
}

