package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"zephyrvpn/organization-service/internal/models"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// LegalEntityService управляет логикой юридических лиц с кэшированием
type LegalEntityService struct {
	db         *gorm.DB
	redis      *redis.Client
	cacheTTL   time.Duration
}

// NewLegalEntityService создает новый экземпляр LegalEntityService
func NewLegalEntityService(db *gorm.DB, redisClient *redis.Client, cacheTTLSeconds int) *LegalEntityService {
	return &LegalEntityService{
		db:       db,
		redis:    redisClient,
		cacheTTL: time.Duration(cacheTTLSeconds) * time.Second,
	}
}

// GetAllLegalEntitiesWithBranches возвращает все ИП с их филиалами
func (s *LegalEntityService) GetAllLegalEntitiesWithBranches(ctx context.Context) ([]models.LegalEntityWithBranches, error) {
	cacheKey := "organization:legal-entities:with-branches:all"
	
	// Проверяем кэш
	if s.redis != nil {
		if cached, err := s.redis.Get(ctx, cacheKey).Result(); err == nil && cached != "" {
			var entities []models.LegalEntityWithBranches
			if err := json.Unmarshal([]byte(cached), &entities); err == nil {
				log.Printf("✅ Cache hit for all legal entities with branches")
				return entities, nil
			}
		}
	}

	// Получаем все ИП
	var entities []models.LegalEntity
	if err := s.db.WithContext(ctx).Where("is_active = ? AND deleted_at IS NULL", true).Find(&entities).Error; err != nil {
		return nil, fmt.Errorf("ошибка получения юридических лиц: %w", err)
	}

	// Получаем все филиалы
	var allBranches []models.Branch
	if err := s.db.WithContext(ctx).Where("is_active = ? AND deleted_at IS NULL", true).Find(&allBranches).Error; err != nil {
		return nil, fmt.Errorf("ошибка получения филиалов: %w", err)
	}

	// Группируем филиалы по legal_entity_id
	branchesByEntityID := make(map[string][]models.Branch)
	for i := range allBranches {
		if allBranches[i].LegalEntityID != nil {
			entityID := *allBranches[i].LegalEntityID
			branchesByEntityID[entityID] = append(branchesByEntityID[entityID], allBranches[i])
		}
	}

	// Формируем результат
	result := make([]models.LegalEntityWithBranches, 0, len(entities))
	for i := range entities {
		branches := branchesByEntityID[entities[i].ID]
		if branches == nil {
			branches = []models.Branch{} // Пустой массив вместо nil
		}
		result = append(result, models.LegalEntityWithBranches{
			LegalEntity: entities[i],
			Branches:    branches,
		})
	}

	// Сохраняем в кэш
	if s.redis != nil && len(result) > 0 {
		data, err := json.Marshal(result)
		if err == nil {
			s.redis.Set(ctx, cacheKey, data, s.cacheTTL)
		}
	}

	return result, nil
}

// GetAllLegalEntities возвращает список всех активных юридических лиц
func (s *LegalEntityService) GetAllLegalEntities(ctx context.Context) ([]models.LegalEntity, error) {
	cacheKey := "organization:legal-entities:all"
	
	// Проверяем кэш
	if s.redis != nil {
		if cached, err := s.redis.Get(ctx, cacheKey).Result(); err == nil && cached != "" {
			var entities []models.LegalEntity
			if err := json.Unmarshal([]byte(cached), &entities); err == nil {
				log.Printf("✅ Cache hit for all legal entities")
				return entities, nil
			}
		}
	}

	// Получаем из БД
	var entities []models.LegalEntity
	if err := s.db.WithContext(ctx).Where("is_active = ? AND deleted_at IS NULL", true).Find(&entities).Error; err != nil {
		return nil, fmt.Errorf("ошибка получения юридических лиц: %w", err)
	}

	// Сохраняем в кэш
	if s.redis != nil && len(entities) > 0 {
		data, err := json.Marshal(entities)
		if err == nil {
			s.redis.Set(ctx, cacheKey, data, s.cacheTTL)
		}
	}

	return entities, nil
}

// GetLegalEntityByID возвращает юридическое лицо по ID
func (s *LegalEntityService) GetLegalEntityByID(ctx context.Context, id string) (*models.LegalEntity, error) {
	// Валидация ID
	if id == "" {
		return nil, fmt.Errorf("ID не может быть пустым")
	}
	
	// Проверяем формат UUID
	if _, err := uuid.Parse(id); err != nil {
		return nil, fmt.Errorf("неверный формат UUID: %s", id)
	}
	
	cacheKey := fmt.Sprintf("organization:legal-entity:%s", id)
	
	// Проверяем кэш
	if s.redis != nil {
		if cached, err := s.redis.Get(ctx, cacheKey).Result(); err == nil && cached != "" {
			var entity models.LegalEntity
			if err := json.Unmarshal([]byte(cached), &entity); err == nil {
				log.Printf("✅ Cache hit for legal entity %s", id)
				return &entity, nil
			}
		}
	}

	// Получаем из БД
	var entity models.LegalEntity
	if err := s.db.WithContext(ctx).Where("id = ? AND is_active = ? AND deleted_at IS NULL", id, true).First(&entity).Error; err != nil {
		return nil, fmt.Errorf("юридическое лицо с ID %s не найдено: %w", id, err)
	}

	// Сохраняем в кэш
	if s.redis != nil {
		data, err := json.Marshal(entity)
		if err == nil {
			s.redis.Set(ctx, cacheKey, data, s.cacheTTL)
		}
	}

	return &entity, nil
}

// CreateLegalEntity создает новое юридическое лицо
func (s *LegalEntityService) CreateLegalEntity(ctx context.Context, entity *models.LegalEntity) error {
	if err := s.db.WithContext(ctx).Create(entity).Error; err != nil {
		return fmt.Errorf("ошибка создания юридического лица: %w", err)
	}

	// Инвалидируем кэш
	s.invalidateCache(ctx)

	log.Printf("✅ Created legal entity: %s (ID: %s)", entity.Name, entity.ID)
	return nil
}

// UpdateLegalEntity обновляет существующее юридическое лицо
func (s *LegalEntityService) UpdateLegalEntity(ctx context.Context, id string, updatedEntity *models.LegalEntity) error {
	// Валидация ID
	if id == "" {
		return fmt.Errorf("ID не может быть пустым")
	}
	
	// Проверяем формат UUID
	if _, err := uuid.Parse(id); err != nil {
		return fmt.Errorf("неверный формат UUID: %s", id)
	}
	
	var entity models.LegalEntity
	if err := s.db.WithContext(ctx).First(&entity, "id = ?", id).Error; err != nil {
		return fmt.Errorf("юридическое лицо с ID %s не найдено: %w", id, err)
	}

	// Обновляем ИП (BeforeUpdate hook автоматически инкрементирует версию)
	if err := s.db.WithContext(ctx).Model(&entity).Updates(updatedEntity).Error; err != nil {
		return fmt.Errorf("ошибка обновления юридического лица: %w", err)
	}

	// Инвалидируем кэш
	s.invalidateCache(ctx)
	s.invalidateEntityCache(ctx, id)

	log.Printf("✅ Updated legal entity: %s (ID: %s)", entity.Name, id)
	return nil
}

// DeleteLegalEntity удаляет юридическое лицо (мягкое удаление)
func (s *LegalEntityService) DeleteLegalEntity(ctx context.Context, id string) error {
	// Валидация ID
	if id == "" {
		return fmt.Errorf("ID не может быть пустым")
	}
	
	// Проверяем формат UUID
	if _, err := uuid.Parse(id); err != nil {
		return fmt.Errorf("неверный формат UUID: %s", id)
	}
	
	if err := s.db.WithContext(ctx).Delete(&models.LegalEntity{}, "id = ?", id).Error; err != nil {
		return fmt.Errorf("ошибка удаления юридического лица: %w", err)
	}

	// Инвалидируем кэш
	s.invalidateCache(ctx)
	s.invalidateEntityCache(ctx, id)

	log.Printf("✅ Deleted legal entity (ID: %s)", id)
	return nil
}

// invalidateCache инвалидирует кэш всех юридических лиц
func (s *LegalEntityService) invalidateCache(ctx context.Context) {
	if s.redis == nil {
		return
	}
	s.redis.Del(ctx, "organization:legal-entities:all")
	s.redis.Del(ctx, "organization:legal-entities:with-branches:all") // Инвалидируем кэш с филиалами
}

// invalidateEntityCache инвалидирует кэш конкретного юридического лица
func (s *LegalEntityService) invalidateEntityCache(ctx context.Context, id string) {
	if s.redis == nil {
		return
	}
	s.redis.Del(ctx, fmt.Sprintf("organization:legal-entity:%s", id))
	s.redis.Del(ctx, "organization:legal-entities:with-branches:all") // Инвалидируем кэш с филиалами
}

