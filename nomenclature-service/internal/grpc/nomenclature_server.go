package grpc

import (
	"context"

	"zephyrvpn/nomenclature-service/internal/models"
	"zephyrvpn/nomenclature-service/internal/pb"
	"zephyrvpn/nomenclature-service/internal/services"
)

// NomenclatureServer реализует gRPC сервис для номенклатуры
type NomenclatureServer struct {
	pb.UnimplementedNomenclatureServiceServer
	crudService *services.NomenclatureCRUDService
}

// NewNomenclatureServer создает новый gRPC сервер
func NewNomenclatureServer(crudService *services.NomenclatureCRUDService) *NomenclatureServer {
	return &NomenclatureServer{
		crudService: crudService,
	}
}

// GetItemByID получает товар по ID
func (s *NomenclatureServer) GetItemByID(ctx context.Context, req *pb.GetItemByIDRequest) (*pb.NomenclatureItemResponse, error) {
	item, err := s.crudService.GetItemByID(req.ItemId)
	if err != nil {
		return &pb.NomenclatureItemResponse{
			Error: err.Error(),
		}, nil
	}

	return s.itemToProto(item), nil
}

// GetItemBySKU получает товар по SKU
func (s *NomenclatureServer) GetItemBySKU(ctx context.Context, req *pb.GetItemBySKURequest) (*pb.NomenclatureItemResponse, error) {
	item, err := s.crudService.GetItemBySKU(req.Sku)
	if err != nil {
		return &pb.NomenclatureItemResponse{
			Error: err.Error(),
		}, nil
	}

	return s.itemToProto(item), nil
}

// ValidatePizza проверяет существование пиццы и возвращает минимальные данные
// Используется order-service для валидации заказов
func (s *NomenclatureServer) ValidatePizza(ctx context.Context, req *pb.ValidatePizzaRequest) (*pb.ValidatePizzaResponse, error) {
	// Ищем пиццу по имени (IsSaleable = true)
	items, err := s.crudService.GetAllItems()
	if err != nil {
		return &pb.ValidatePizzaResponse{
			Exists: false,
			Error:  err.Error(),
		}, nil
	}

	var pizza *pb.NomenclatureItemResponse
	for _, item := range items {
		if item.Name == req.PizzaName && item.IsSaleable && item.IsActive {
			pizza = s.itemToProto(&item)
			break
		}
	}

	if pizza == nil {
		return &pb.ValidatePizzaResponse{
			Exists: false,
			Error:  "Пицца не найдена",
		}, nil
	}

	// TODO: Загрузить ингредиенты из recipes через recipe-service
	// Пока возвращаем только базовую информацию
	return &pb.ValidatePizzaResponse{
		Exists:          true,
		PizzaId:         pizza.Id,
		PizzaName:       pizza.Name,
		SalesPrice:      pizza.SalesPrice,
		Ingredients:     []string{}, // TODO: Загрузить из recipes
		IngredientAmounts: make(map[string]int32), // TODO: Загрузить из recipes
		IsAvailable:     pizza.IsActive,
	}, nil
}

// GetIngredient получает ингредиент по ID (только для закупщика)
func (s *NomenclatureServer) GetIngredient(ctx context.Context, req *pb.GetIngredientRequest) (*pb.NomenclatureItemResponse, error) {
	item, err := s.crudService.GetItemByID(req.IngredientId)
	if err != nil {
		return &pb.NomenclatureItemResponse{
			Error: err.Error(),
		}, nil
	}

	// Проверяем, что это ингредиент (не блюдо)
	if item.IsSaleable {
		return &pb.NomenclatureItemResponse{
			Error: "Это блюдо, используйте GetDish",
		}, nil
	}

	return s.itemToProto(item), nil
}

// GetDish получает блюдо по ID (только для маркетолога)
func (s *NomenclatureServer) GetDish(ctx context.Context, req *pb.GetDishRequest) (*pb.NomenclatureItemResponse, error) {
	item, err := s.crudService.GetItemByID(req.DishId)
	if err != nil {
		return &pb.NomenclatureItemResponse{
			Error: err.Error(),
		}, nil
	}

	// Проверяем, что это блюдо
	if !item.IsSaleable {
		return &pb.NomenclatureItemResponse{
			Error: "Это ингредиент, используйте GetIngredient",
		}, nil
	}

	return s.itemToProto(item), nil
}

// itemToProto конвертирует модель в proto сообщение
func (s *NomenclatureServer) itemToProto(item *models.NomenclatureItem) *pb.NomenclatureItemResponse {
	if item == nil {
		return &pb.NomenclatureItemResponse{
			Error: "Товар не найден",
		}
	}

	categoryID := ""
	if item.CategoryID != nil {
		categoryID = *item.CategoryID
	}

	return &pb.NomenclatureItemResponse{
		Id:                 item.ID,
		Sku:                item.SKU,
		Name:               item.Name,
		CategoryId:         categoryID,
		CategoryName:       item.CategoryName,
		CategoryColor:      item.CategoryColor,
		BaseUnit:           item.BaseUnit,
		InboundUnit:        item.InboundUnit,
		InboundUnitDisplay: item.InboundUnitDisplay,
		ProductionUnit:     item.ProductionUnit,
		ConversionFactor:   item.ConversionFactor,
		CostPrice:          item.CostPrice,
		SalesPrice:         item.SalesPrice,
		IsActive:           item.IsActive,
		IsSaleable:         item.IsSaleable,
		IsReadyForSale:     item.IsReadyForSale,
		ImageUrl:           item.ImageURL,
		Description:        item.Description,
		Composition:        item.Composition,
		ItemType:           item.ItemType,
	}
}

// CreateIngredient создает новый ингредиент через gRPC
func (s *NomenclatureServer) CreateIngredient(ctx context.Context, req *pb.CreateIngredientRequest) (*pb.NomenclatureItemResponse, error) {
	item := &models.NomenclatureItem{
		Name:               req.Name,
		IsSaleable:         false, // Ингредиенты не продаются
		ItemType:           "RAW",
		BaseUnit:           req.BaseUnit,
		InboundUnit:        req.InboundUnit,
		InboundUnitDisplay: req.InboundUnitDisplay,
		ProductionUnit:     req.ProductionUnit,
		ConversionFactor:   req.ConversionFactor,
		CostPrice:          req.CostPrice,
		IsActive:           req.IsActive,
	}

	if req.CategoryId != "" {
		item.CategoryID = &req.CategoryId
	}

	if err := s.crudService.CreateItem(item); err != nil {
		return &pb.NomenclatureItemResponse{
			Error: err.Error(),
		}, nil
	}

	return s.itemToProto(item), nil
}

// UpdateIngredient обновляет ингредиент через gRPC
func (s *NomenclatureServer) UpdateIngredient(ctx context.Context, req *pb.UpdateIngredientRequest) (*pb.NomenclatureItemResponse, error) {
	// Получаем существующий товар
	item, err := s.crudService.GetItemByID(req.IngredientId)
	if err != nil {
		return &pb.NomenclatureItemResponse{
			Error: err.Error(),
		}, nil
	}

	// Проверяем, что это ингредиент
	if item.IsSaleable {
		return &pb.NomenclatureItemResponse{
			Error: "Это блюдо, используйте UpdateDish",
		}, nil
	}

	// Обновляем только разрешенные поля
	if req.Name != "" {
		item.Name = req.Name
	}
	if req.CostPrice > 0 {
		item.CostPrice = req.CostPrice
	}
	if req.CategoryId != "" {
		item.CategoryID = &req.CategoryId
	}
	if req.IsActive {
		item.IsActive = req.IsActive
	}
	if req.BaseUnit != "" {
		item.BaseUnit = req.BaseUnit
	}
	if req.InboundUnit != "" {
		item.InboundUnit = req.InboundUnit
	}

	if err := s.crudService.UpdateItem(req.IngredientId, item); err != nil {
		return &pb.NomenclatureItemResponse{
			Error: err.Error(),
		}, nil
	}

	// Получаем обновленный товар
	updatedItem, err := s.crudService.GetItemByID(req.IngredientId)
	if err != nil {
		return &pb.NomenclatureItemResponse{
			Error: err.Error(),
		}, nil
	}

	return s.itemToProto(updatedItem), nil
}

