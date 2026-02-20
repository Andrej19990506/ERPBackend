package grpc

import (
	"context"
	"log"
	"strings"

	"zephyrvpn/menu-service/internal/pb"
	"zephyrvpn/menu-service/internal/services"
)

// MenuGRPCServer реализует gRPC сервер для MenuService
type MenuGRPCServer struct {
	pb.UnimplementedMenuServiceServer
	menuService *services.MenuService
}

// NewMenuGRPCServer создает новый gRPC сервер для меню
func NewMenuGRPCServer(menuService *services.MenuService) *MenuGRPCServer {
	return &MenuGRPCServer{
		menuService: menuService,
	}
}

// GetMenu возвращает полное меню
func (s *MenuGRPCServer) GetMenu(ctx context.Context, req *pb.GetMenuRequest) (*pb.GetMenuResponse, error) {
	menu, err := s.menuService.GetMenu(ctx)
	if err != nil {
		log.Printf("❌ GetMenu gRPC error: %v", err)
		return &pb.GetMenuResponse{}, err
	}

	// Конвертируем models в protobuf
	pbPizzas := make([]*pb.Pizza, len(menu.Pizzas))
	for i, p := range menu.Pizzas {
		ingredientAmounts := make(map[string]int32)
		for k, v := range p.IngredientAmounts {
			ingredientAmounts[k] = int32(v)
		}
		pbPizzas[i] = &pb.Pizza{
			Name:              p.Name,
			Price:             int32(p.Price),
			Ingredients:       p.Ingredients,
			IngredientAmounts: ingredientAmounts,
			ImageUrl:          p.ImageURL,
			Description:       p.Description,
			Category:          p.Category,
			IsAvailable:       p.IsAvailable,
		}
	}

	pbExtras := make([]*pb.Extra, len(menu.Extras))
	for i, e := range menu.Extras {
		pbExtras[i] = &pb.Extra{
			Id:          uint32(e.ID),
			Name:        e.Name,
			Price:       int32(e.Price),
			ImageUrl:    e.ImageURL,
			IsAvailable: e.IsAvailable,
		}
	}

	pbSets := make([]*pb.PizzaSet, len(menu.Sets))
	for i, s := range menu.Sets {
		pbItems := make([]*pb.PizzaItem, len(s.Items))
		for j, item := range s.Items {
			pbItems[j] = &pb.PizzaItem{
				PizzaName: item.PizzaName,
				Quantity:  int32(item.Quantity),
			}
		}
		pbSets[i] = &pb.PizzaSet{
			Name:        s.Name,
			Description: s.Description,
			Price:       int32(s.Price),
			Items:       pbItems,
			ImageUrl:    s.ImageURL,
			IsAvailable: s.IsAvailable,
		}
	}

	return &pb.GetMenuResponse{
		Pizzas:      pbPizzas,
		Extras:      pbExtras,
		Sets:        pbSets,
		LastUpdated: menu.LastUpdated,
	}, nil
}

// GetPizzas возвращает только пиццы
func (s *MenuGRPCServer) GetPizzas(ctx context.Context, req *pb.GetPizzasRequest) (*pb.GetPizzasResponse, error) {
	pizzas, err := s.menuService.GetPizzas(ctx)
	if err != nil {
		log.Printf("❌ GetPizzas gRPC error: %v", err)
		return &pb.GetPizzasResponse{}, err
	}

	pbPizzas := make([]*pb.Pizza, len(pizzas))
	for i, p := range pizzas {
		ingredientAmounts := make(map[string]int32)
		for k, v := range p.IngredientAmounts {
			ingredientAmounts[k] = int32(v)
		}
		pbPizzas[i] = &pb.Pizza{
			Name:              p.Name,
			Price:             int32(p.Price),
			Ingredients:       p.Ingredients,
			IngredientAmounts: ingredientAmounts,
			ImageUrl:          p.ImageURL,
			Description:       p.Description,
			Category:          p.Category,
			IsAvailable:       p.IsAvailable,
		}
	}

	return &pb.GetPizzasResponse{
		Pizzas: pbPizzas,
	}, nil
}

// GetExtras возвращает только допы
func (s *MenuGRPCServer) GetExtras(ctx context.Context, req *pb.GetExtrasRequest) (*pb.GetExtrasResponse, error) {
	extras, err := s.menuService.GetExtras(ctx)
	if err != nil {
		log.Printf("❌ GetExtras gRPC error: %v", err)
		return &pb.GetExtrasResponse{}, err
	}

	pbExtras := make([]*pb.Extra, len(extras))
	for i, e := range extras {
		pbExtras[i] = &pb.Extra{
			Id:          uint32(e.ID),
			Name:        e.Name,
			Price:       int32(e.Price),
			ImageUrl:    e.ImageURL,
			IsAvailable: e.IsAvailable,
		}
	}

	return &pb.GetExtrasResponse{
		Extras: pbExtras,
	}, nil
}

// GetSets возвращает только наборы
func (s *MenuGRPCServer) GetSets(ctx context.Context, req *pb.GetSetsRequest) (*pb.GetSetsResponse, error) {
	sets, err := s.menuService.GetSets(ctx)
	if err != nil {
		log.Printf("❌ GetSets gRPC error: %v", err)
		return &pb.GetSetsResponse{}, err
	}

	pbSets := make([]*pb.PizzaSet, len(sets))
	for i, s := range sets {
		pbItems := make([]*pb.PizzaItem, len(s.Items))
		for j, item := range s.Items {
			pbItems[j] = &pb.PizzaItem{
				PizzaName: item.PizzaName,
				Quantity:  int32(item.Quantity),
			}
		}
		pbSets[i] = &pb.PizzaSet{
			Name:        s.Name,
			Description: s.Description,
			Price:       int32(s.Price),
			Items:       pbItems,
			ImageUrl:    s.ImageURL,
			IsAvailable: s.IsAvailable,
		}
	}

	return &pb.GetSetsResponse{
		Sets: pbSets,
	}, nil
}

// ValidatePizza проверяет существование пиццы в меню
// Возвращает ТОЛЬКО минимальные данные (PizzaInfo) - не все поля Pizza
func (s *MenuGRPCServer) ValidatePizza(ctx context.Context, req *pb.ValidatePizzaRequest) (*pb.ValidatePizzaResponse, error) {
	pizzas, err := s.menuService.GetPizzas(ctx)
	if err != nil {
		return &pb.ValidatePizzaResponse{Exists: false}, err
	}

	// Нормализуем название запроса (убираем префикс "Пицца " если есть, для гибкого поиска)
	normalizedReqName := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(req.PizzaName, "Пицца "), "пицца "))
	
	for _, p := range pizzas {
		// Нормализуем название пиццы из базы
		normalizedPizzaName := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(p.Name, "Пицца "), "пицца "))
		
		// Сравниваем нормализованные названия (точное совпадение или совпадение без префикса)
		if (p.Name == req.PizzaName || normalizedPizzaName == normalizedReqName) && p.IsAvailable {
			ingredientAmounts := make(map[string]int32)
			for k, v := range p.IngredientAmounts {
				ingredientAmounts[k] = int32(v)
			}
			// Возвращаем ТОЛЬКО минимальные данные
			return &pb.ValidatePizzaResponse{
				Exists: true,
				PizzaInfo: &pb.PizzaInfo{
					Name:              p.Name,
					Price:             int32(p.Price),
					Ingredients:       p.Ingredients,
					IngredientAmounts: ingredientAmounts,
					IsAvailable:       p.IsAvailable,
				},
				// Полная информация (опционально)
				Pizza: &pb.Pizza{
					Name:              p.Name,
					Price:             int32(p.Price),
					Ingredients:       p.Ingredients,
					IngredientAmounts: ingredientAmounts,
					ImageUrl:          p.ImageURL,
					Description:       p.Description,
					Category:          p.Category,
					IsAvailable:       p.IsAvailable,
				},
			}, nil
		}
	}

	return &pb.ValidatePizzaResponse{Exists: false}, nil
}

// ValidateExtra проверяет существование допа в меню
// Возвращает ТОЛЬКО минимальные данные (ExtraInfo) - не все поля Extra
func (s *MenuGRPCServer) ValidateExtra(ctx context.Context, req *pb.ValidateExtraRequest) (*pb.ValidateExtraResponse, error) {
	extras, err := s.menuService.GetExtras(ctx)
	if err != nil {
		return &pb.ValidateExtraResponse{Exists: false}, err
	}

	for _, e := range extras {
		if e.Name == req.ExtraName && e.IsAvailable {
			// Возвращаем ТОЛЬКО минимальные данные для order-service
			return &pb.ValidateExtraResponse{
				Exists: true,
				ExtraInfo: &pb.ExtraInfo{
					Name:        e.Name,
					Price:       int32(e.Price),
					IsAvailable: e.IsAvailable,
				},
				// Полная информация (опционально)
				Extra: &pb.Extra{
					Id:          uint32(e.ID),
					Name:        e.Name,
					Price:       int32(e.Price),
					ImageUrl:    e.ImageURL,
					IsAvailable: e.IsAvailable,
				},
			}, nil
		}
	}

	return &pb.ValidateExtraResponse{Exists: false}, nil
}

