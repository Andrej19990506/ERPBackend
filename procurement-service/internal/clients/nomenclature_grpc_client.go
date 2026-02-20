package clients

import (
	"context"
	"log"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	nomenclaturepb "zephyrvpn/procurement-service/internal/pb"
)

// NomenclatureGRPCClient - gRPC клиент для nomenclature-service
type NomenclatureGRPCClient struct {
	conn   *grpc.ClientConn
	client nomenclaturepb.NomenclatureServiceClient
}

// NewNomenclatureGRPCClient создает новый gRPC клиент для nomenclature-service
func NewNomenclatureGRPCClient(nomenclatureServiceGRPC string) (*NomenclatureGRPCClient, error) {
	conn, err := grpc.NewClient(
		nomenclatureServiceGRPC,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithTimeout(30*time.Second),
	)
	if err != nil {
		return nil, err
	}

	return &NomenclatureGRPCClient{
		conn:   conn,
		client: nomenclaturepb.NewNomenclatureServiceClient(conn),
	}, nil
}

// Close закрывает соединение
func (c *NomenclatureGRPCClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

// CreateIngredient создает новый ингредиент через gRPC
func (c *NomenclatureGRPCClient) CreateIngredient(ctx context.Context, req *CreateIngredientRequest) (string, error) {
	pbReq := &nomenclaturepb.CreateIngredientRequest{
		Name:               req.Name,
		CategoryId:         req.CategoryID,
		BaseUnit:           req.BaseUnit,
		InboundUnit:        req.InboundUnit,
		InboundUnitDisplay: req.InboundUnitDisplay,
		ProductionUnit:     req.ProductionUnit,
		ConversionFactor:   req.ConversionFactor,
		CostPrice:          req.CostPrice,
		IsActive:           req.IsActive,
	}

	resp, err := c.client.CreateIngredient(ctx, pbReq)
	if err != nil {
		return "", err
	}

	if resp.Error != "" {
		return "", &ServiceError{Message: resp.Error}
	}

	return resp.Id, nil
}

// UpdateIngredient обновляет ингредиент через gRPC
func (c *NomenclatureGRPCClient) UpdateIngredient(ctx context.Context, ingredientID string, req *UpdateIngredientRequest) error {
	pbReq := &nomenclaturepb.UpdateIngredientRequest{
		IngredientId: ingredientID,
		Name:         req.Name,
		CostPrice:    req.CostPrice,
		CategoryId:   req.CategoryID,
		IsActive:     req.IsActive,
		BaseUnit:     req.BaseUnit,
		InboundUnit:  req.InboundUnit,
	}

	resp, err := c.client.UpdateIngredient(ctx, pbReq)
	if err != nil {
		return err
	}

	if resp.Error != "" {
		return &ServiceError{Message: resp.Error}
	}

	return nil
}

// GetItemByID получает товар по ID через gRPC
func (c *NomenclatureGRPCClient) GetItemByID(ctx context.Context, itemID string) (*NomenclatureItemResponse, error) {
	resp, err := c.client.GetItemByID(ctx, &nomenclaturepb.GetItemByIDRequest{
		ItemId: itemID,
	})
	if err != nil {
		return nil, err
	}

	if resp.Error != "" {
		return nil, &ServiceError{Message: resp.Error}
	}

	return &NomenclatureItemResponse{
		ID:                resp.Id,
		SKU:               resp.Sku,
		Name:              resp.Name,
		CategoryID:        &resp.CategoryId,
		CategoryName:      resp.CategoryName,
		BaseUnit:          resp.BaseUnit,
		InboundUnit:       resp.InboundUnit,
		InboundUnitDisplay: resp.InboundUnitDisplay,
		ProductionUnit:    resp.ProductionUnit,
		ConversionFactor: resp.ConversionFactor,
		CostPrice:         resp.CostPrice,
		SalesPrice:        resp.SalesPrice,
		IsActive:          resp.IsActive,
		IsSaleable:        resp.IsSaleable,
		ItemType:          resp.ItemType,
	}, nil
}

// DTOs (совместимы с HTTP клиентом)
type CreateIngredientRequest struct {
	Name               string
	CategoryID         *string
	BaseUnit           string
	InboundUnit        string
	InboundUnitDisplay string
	ProductionUnit     string
	ConversionFactor   float64
	CostPrice          float64
	IsActive           bool
}

type UpdateIngredientRequest struct {
	Name        string
	CostPrice   float64
	CategoryID  *string
	IsActive    *bool
	BaseUnit    string
	InboundUnit string
}

type NomenclatureItemResponse struct {
	ID                string
	SKU               string
	Name              string
	CategoryID        *string
	CategoryName      string
	BaseUnit          string
	InboundUnit       string
	InboundUnitDisplay string
	ProductionUnit    string
	ConversionFactor  float64
	CostPrice         float64
	SalesPrice        float64
	IsActive          bool
	IsSaleable        bool
	ItemType          string
}

type ServiceError struct {
	Message string
}

func (e *ServiceError) Error() string {
	return e.Message
}

