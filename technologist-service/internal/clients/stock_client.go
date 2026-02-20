package clients

import (
	"context"
	"log"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// StockClient - клиент для работы с StockService через gRPC
// Пока используем моки, пока StockService не перенесен
type StockClient struct {
	conn   *grpc.ClientConn
	grpcURL string
	// TODO: добавить proto client когда будет StockService
	// stockpb.StockServiceClient
}

// NewStockClient создает новый клиент для StockService
func NewStockClient(grpcURL string) *StockClient {
	return &StockClient{
		grpcURL: grpcURL,
	}
}

// Connect подключается к StockService
func (c *StockClient) Connect() error {
	if c.grpcURL == "" {
		log.Println("⚠️ StockService gRPC URL не указан, используем моки")
		return nil
	}

	conn, err := grpc.NewClient(
		c.grpcURL,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Printf("⚠️ Не удалось подключиться к StockService: %v (используем моки)", err)
		return nil // Не критично, используем моки
	}

	c.conn = conn
	log.Println("✅ Подключен к StockService")
	return nil
}

// Close закрывает соединение
func (c *StockClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

// GetFoodCostVariance возвращает колебания цен на ключевые ингредиенты
// TODO: реализовать через gRPC когда будет StockService
func (c *StockClient) GetFoodCostVariance(ctx context.Context, branchID string, nomenclatureIDs []string) ([]FoodCostVariance, error) {
	if c.conn == nil {
		// Мок: возвращаем пустой список
		log.Println("⚠️ StockService недоступен, возвращаем мок данные")
		return []FoodCostVariance{}, nil
	}

	// TODO: вызвать gRPC метод когда будет StockService
	// resp, err := c.stockClient.GetFoodCostVariance(ctx, &stockpb.GetFoodCostVarianceRequest{
	//     BranchId: branchID,
	//     NomenclatureIds: nomenclatureIDs,
	// })
	
	return []FoodCostVariance{}, nil
}

// GetWasteLossReport возвращает отчет о потерях
// TODO: реализовать через gRPC когда будет StockService
func (c *StockClient) GetWasteLossReport(ctx context.Context, branchID string, hours int) ([]WasteLossItem, error) {
	if c.conn == nil {
		log.Println("⚠️ StockService недоступен, возвращаем мок данные")
		return []WasteLossItem{}, nil
	}

	// TODO: вызвать gRPC метод
	return []WasteLossItem{}, nil
}

// GetCriticalStockAlerts возвращает критические остатки
// TODO: реализовать через gRPC когда будет StockService
func (c *StockClient) GetCriticalStockAlerts(ctx context.Context, branchID string, recipeIDs []string) ([]CriticalStockAlert, error) {
	if c.conn == nil {
		log.Println("⚠️ StockService недоступен, возвращаем мок данные")
		return []CriticalStockAlert{}, nil
	}

	// TODO: вызвать gRPC метод
	return []CriticalStockAlert{}, nil
}

// FoodCostVariance представляет колебания цен на ингредиент
type FoodCostVariance struct {
	NomenclatureID    string
	Name              string
	CurrentPrice      float64
	PreviousPrice     float64
	PriceChange       float64
	PriceChangePercent float64
	Unit              string
	IsKeyIngredient   bool
}

// WasteLossItem представляет потери товара
type WasteLossItem struct {
	NomenclatureID string
	Name           string
	WasteQuantity  float64
	Unit           string
	WasteValue     float64
	MovementCount  int
}

// CriticalStockAlert представляет критический остаток
type CriticalStockAlert struct {
	NomenclatureID  string
	Name             string
	CurrentStock     float64
	MinStockLevel    float64
	ShortageQty      float64
	Unit             string
	AffectedRecipes  []string
}

