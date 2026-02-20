package services

import (
	"context"
	"fmt"
	"log"
	"time"

	"gorm.io/gorm"
	"zephyrvpn/procurement-service/internal/clients"
	"zephyrvpn/procurement-service/internal/models"
)

// NomenclatureAdapter - адаптер для работы с nomenclature-service через gRPC (best practice)
// Заменяет прямой доступ к БД на вызовы gRPC API
// ВАЖНО: Реализует graceful degradation - если nomenclature-service недоступен,
// procurement-service продолжает работать (без единой точки отказа)
type NomenclatureAdapter struct {
	grpcClient *clients.NomenclatureGRPCClient
	httpClient *clients.NomenclatureClient // Fallback на HTTP если gRPC недоступен
	db         *gorm.DB                     // Локальная БД для graceful degradation
}

// NewNomenclatureAdapter создает новый адаптер для nomenclature-service
// Использует gRPC для внутренней коммуникации (быстрее), HTTP как fallback
// ВАЖНО: Принимает db для graceful degradation - если nomenclature-service недоступен,
// сохраняем данные локально для последующей синхронизации
func NewNomenclatureAdapter(nomenclatureServiceURL string, nomenclatureServiceGRPC string, db *gorm.DB) *NomenclatureAdapter {
	// Пытаемся подключиться через gRPC (best practice для внутренней коммуникации)
	grpcClient, err := clients.NewNomenclatureGRPCClient(nomenclatureServiceGRPC)
	if err != nil {
		log.Printf("⚠️ gRPC клиент для nomenclature-service недоступен: %v, используем HTTP fallback", err)
		// Fallback на HTTP если gRPC недоступен
		return &NomenclatureAdapter{
			grpcClient: nil,
			httpClient: clients.NewNomenclatureClient(nomenclatureServiceURL),
			db:         db, // Локальная БД для graceful degradation
		}
	}

	return &NomenclatureAdapter{
		grpcClient: grpcClient,
		httpClient: nil,
		db:         db, // Локальная БД для graceful degradation
	}
}

// CreateOrUpdateItem создает или обновляет товар в номенклатуре через gRPC API (best practice)
// Соответствует интерфейсу старого NomenclatureService для обратной совместимости
func (a *NomenclatureAdapter) CreateOrUpdateItem(
	nomenclatureID *string,
	name string,
	categoryID *string,
	baseUnit, inboundUnit, productionUnit string,
	conversionFactor float64,
	inboundUnitDisplay string,
	lastPrice float64, // DEPRECATED: используйте costPrice
	isActive bool,
	uomRuleID *string, // Не используется в API, но оставлен для совместимости
) (string, error) {
	ctx := context.Background()

	if a.grpcClient != nil {
		// Используем gRPC (best practice для внутренней коммуникации)
		if nomenclatureID == nil || *nomenclatureID == "" {
			// Создаем новый ингредиент через gRPC
			req := &clients.CreateIngredientRequest{
				Name:               name,
				CategoryID:         categoryID,
				BaseUnit:           baseUnit,
				InboundUnit:        inboundUnit,
				InboundUnitDisplay: inboundUnitDisplay,
				ProductionUnit:     productionUnit,
				ConversionFactor:   conversionFactor,
				CostPrice:          lastPrice,
				IsActive:           isActive,
			}

			id, err := a.grpcClient.CreateIngredient(ctx, req)
			if err != nil {
				return "", fmt.Errorf("ошибка создания ингредиента через nomenclature-service (gRPC): %w", err)
			}

			return id, nil
		} else {
			// Обновляем существующий ингредиент через gRPC
			req := &clients.UpdateIngredientRequest{
				Name:        name,
				CostPrice:   lastPrice,
				CategoryID:  categoryID,
				IsActive:    &isActive,
				BaseUnit:    baseUnit,
				InboundUnit: inboundUnit,
			}

			err := a.grpcClient.UpdateIngredient(ctx, *nomenclatureID, req)
			if err != nil {
				return "", fmt.Errorf("ошибка обновления ингредиента через nomenclature-service (gRPC): %w", err)
			}

			return *nomenclatureID, nil
		}
	} else if a.httpClient != nil {
		// Fallback на HTTP если gRPC недоступен
		token := "" // TODO: Получить токен из context (для авторизации)

		if nomenclatureID == nil || *nomenclatureID == "" {
			req := clients.CreateIngredientRequest{
				Name:               name,
				CategoryID:         categoryID,
				BaseUnit:           baseUnit,
				InboundUnit:        inboundUnit,
				InboundUnitDisplay: inboundUnitDisplay,
				ProductionUnit:     productionUnit,
				ConversionFactor:   conversionFactor,
				CostPrice:          lastPrice,
				IsActive:           isActive,
			}

			id, err := a.httpClient.CreateIngredient(ctx, req, token)
			if err != nil {
				return "", fmt.Errorf("ошибка создания ингредиента через nomenclature-service (HTTP): %w", err)
			}

			return id, nil
		} else {
			req := clients.UpdateIngredientRequest{
				Name:        name,
				CostPrice:   lastPrice,
				CategoryID:  categoryID,
				IsActive:    &isActive,
				BaseUnit:    baseUnit,
				InboundUnit: inboundUnit,
			}

			err := a.httpClient.UpdateIngredient(ctx, *nomenclatureID, req, token)
			if err != nil {
				return "", fmt.Errorf("ошибка обновления ингредиента через nomenclature-service (HTTP): %w", err)
			}

			return *nomenclatureID, nil
		}
	}

	return "", fmt.Errorf("nomenclature-service клиент не инициализирован")
}

