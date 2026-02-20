package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"zephyrvpn/organization-service/internal/kafka"
	"zephyrvpn/organization-service/internal/models"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// BranchService управляет логикой филиалов с кэшированием
type BranchService struct {
	db       *gorm.DB
	redis    *redis.Client
	cacheTTL time.Duration
	producer *kafka.Producer // Kafka producer для публикации событий
}

// NewBranchService создает новый экземпляр BranchService
func NewBranchService(db *gorm.DB, redisClient *redis.Client, cacheTTLSeconds int, producer *kafka.Producer) *BranchService {
	return &BranchService{
		db:       db,
		redis:    redisClient,
		cacheTTL: time.Duration(cacheTTLSeconds) * time.Second,
		producer: producer,
	}
}

// GetAllBranches возвращает список всех активных филиалов
// Если передан legalEntityID, возвращает только филиалы этого ИП
func (s *BranchService) GetAllBranches(ctx context.Context, legalEntityID *string) ([]models.Branch, error) {
	cacheKey := "organization:branches:all"
	if legalEntityID != nil && *legalEntityID != "" {
		cacheKey = fmt.Sprintf("organization:branches:legal-entity:%s", *legalEntityID)
	}

	// Проверяем кэш
	if s.redis != nil {
		if cached, err := s.redis.Get(ctx, cacheKey).Result(); err == nil && cached != "" {
			var branches []models.Branch
			if err := json.Unmarshal([]byte(cached), &branches); err == nil {
				log.Printf("✅ Cache hit for branches (legal_entity_id: %v)", legalEntityID)
				return branches, nil
			}
		}
	}

	// Получаем из БД
	var branches []models.Branch
	query := s.db.WithContext(ctx).Where("is_active = ? AND deleted_at IS NULL", true)

	if legalEntityID != nil && *legalEntityID != "" {
		// Проверяем формат UUID
		if _, err := uuid.Parse(*legalEntityID); err != nil {
			return nil, fmt.Errorf("неверный формат UUID для legal_entity_id: %s", *legalEntityID)
		}
		query = query.Where("legal_entity_id = ?", *legalEntityID)
	}

	if err := query.Preload("LegalEntity").Find(&branches).Error; err != nil {
		return nil, fmt.Errorf("ошибка получения филиалов: %w", err)
	}

	// Сохраняем в кэш
	if s.redis != nil && len(branches) > 0 {
		data, err := json.Marshal(branches)
		if err == nil {
			s.redis.Set(ctx, cacheKey, data, s.cacheTTL)
		}
	}

	return branches, nil
}

// GetBranchByID возвращает филиал по ID
func (s *BranchService) GetBranchByID(ctx context.Context, id string) (*models.Branch, error) {
	// Валидация ID
	if id == "" {
		return nil, fmt.Errorf("ID не может быть пустым")
	}
	
	// Проверяем формат UUID
	if _, err := uuid.Parse(id); err != nil {
		return nil, fmt.Errorf("неверный формат UUID: %s", id)
	}
	
	cacheKey := fmt.Sprintf("organization:branch:%s", id)

	// Проверяем кэш
	if s.redis != nil {
		if cached, err := s.redis.Get(ctx, cacheKey).Result(); err == nil && cached != "" {
			var branch models.Branch
			if err := json.Unmarshal([]byte(cached), &branch); err == nil {
				log.Printf("✅ Cache hit for branch %s", id)
				return &branch, nil
			}
		}
	}

	// Получаем из БД
	var branch models.Branch
	if err := s.db.WithContext(ctx).Preload("LegalEntity").First(&branch, "id = ?", id).Error; err != nil {
		return nil, fmt.Errorf("филиал с ID %s не найден: %w", id, err)
	}

	// Сохраняем в кэш
	if s.redis != nil {
		data, err := json.Marshal(branch)
		if err == nil {
			s.redis.Set(ctx, cacheKey, data, s.cacheTTL)
		}
	}

	return &branch, nil
}

// CreateBranch создает новый филиал
func (s *BranchService) CreateBranch(ctx context.Context, branch *models.Branch) error {
	// Валидация: legal_entity_id обязателен
	if branch.LegalEntityID == nil || *branch.LegalEntityID == "" {
		return fmt.Errorf("legal_entity_id обязателен для создания филиала")
	}

	// Проверяем формат UUID legal_entity_id
	if _, err := uuid.Parse(*branch.LegalEntityID); err != nil {
		return fmt.Errorf("неверный формат UUID для legal_entity_id: %s", *branch.LegalEntityID)
	}

	// Проверяем, что LegalEntity существует
	var legalEntity models.LegalEntity
	if err := s.db.WithContext(ctx).First(&legalEntity, "id = ?", *branch.LegalEntityID).Error; err != nil {
		return fmt.Errorf("юридическое лицо с ID %s не найдено: %w", *branch.LegalEntityID, err)
	}

	// Устанавливаем версию при создании
	if branch.Version == 0 {
		branch.Version = 1
	}

	if err := s.db.WithContext(ctx).Create(branch).Error; err != nil {
		return fmt.Errorf("ошибка создания филиала: %w", err)
	}

	// Инвалидируем кэш
	s.invalidateCache(ctx, branch.LegalEntityID)

	log.Printf("✅ Created branch: %s (ID: %s, LegalEntity: %s)", branch.Name, branch.ID, *branch.LegalEntityID)
	return nil
}

// UpdateBranch обновляет существующий филиал
func (s *BranchService) UpdateBranch(ctx context.Context, id string, updatedBranch *models.Branch) error {
	// Валидация ID
	if id == "" {
		return fmt.Errorf("ID не может быть пустым")
	}
	
	// Проверяем формат UUID
	if _, err := uuid.Parse(id); err != nil {
		return fmt.Errorf("неверный формат UUID: %s", id)
	}
	
	var branch models.Branch
	if err := s.db.WithContext(ctx).First(&branch, "id = ?", id).Error; err != nil {
		return fmt.Errorf("филиал с ID %s не найден: %w", id, err)
	}

	// Сохраняем старое значение IsTemporaryClosed для проверки изменений
	wasTemporaryClosed := branch.IsTemporaryClosed

	// Если обновляется legal_entity_id, проверяем его существование
	if updatedBranch.LegalEntityID != nil && *updatedBranch.LegalEntityID != "" {
		// Проверяем формат UUID
		if _, err := uuid.Parse(*updatedBranch.LegalEntityID); err != nil {
			return fmt.Errorf("неверный формат UUID для legal_entity_id: %s", *updatedBranch.LegalEntityID)
		}
		
		var legalEntity models.LegalEntity
		if err := s.db.WithContext(ctx).First(&legalEntity, "id = ?", *updatedBranch.LegalEntityID).Error; err != nil {
			return fmt.Errorf("юридическое лицо с ID %s не найдено: %w", *updatedBranch.LegalEntityID, err)
		}
	}

	// GORM автоматически инкрементирует версию через BeforeUpdate hook
	if err := s.db.WithContext(ctx).Model(&branch).Updates(updatedBranch).Error; err != nil {
		return fmt.Errorf("ошибка обновления филиала: %w", err)
	}

	// Получаем обновленный филиал для публикации события
	var updatedBranchFull models.Branch
	if err := s.db.WithContext(ctx).First(&updatedBranchFull, "id = ?", id).Error; err != nil {
		return fmt.Errorf("ошибка получения обновленного филиала: %w", err)
	}

	// Публикуем событие в Kafka при изменении статуса закрытия
	if s.producer != nil {
		if !wasTemporaryClosed && updatedBranchFull.IsTemporaryClosed {
			// Филиал закрыт
			reason := updatedBranchFull.TemporaryClosedReason
			if reason == "" {
				reason = "экстренное закрытие"
			}
			if err := s.producer.PublishBranchClosed(ctx, &updatedBranchFull, reason); err != nil {
				log.Printf("⚠️ Failed to publish branch.closed event: %v", err)
				// Не возвращаем ошибку, чтобы не блокировать обновление
			}
		} else if wasTemporaryClosed && !updatedBranchFull.IsTemporaryClosed {
			// Филиал открыт
			if err := s.producer.PublishBranchOpened(ctx, &updatedBranchFull); err != nil {
				log.Printf("⚠️ Failed to publish branch.opened event: %v", err)
				// Не возвращаем ошибку, чтобы не блокировать обновление
			}
		}
	}

	// Инвалидируем кэш
	s.invalidateCache(ctx, branch.LegalEntityID)
	if updatedBranch.LegalEntityID != nil && *updatedBranch.LegalEntityID != *branch.LegalEntityID {
		s.invalidateCache(ctx, updatedBranch.LegalEntityID)
	}
	s.invalidateBranchCache(ctx, id)

	log.Printf("✅ Updated branch: %s (ID: %s)", branch.Name, id)
	return nil
}

// DeleteBranch удаляет филиал (мягкое удаление)
func (s *BranchService) DeleteBranch(ctx context.Context, id string) error {
	// Валидация ID
	if id == "" {
		return fmt.Errorf("ID не может быть пустым")
	}
	
	// Проверяем формат UUID
	if _, err := uuid.Parse(id); err != nil {
		return fmt.Errorf("неверный формат UUID: %s", id)
	}
	
	var branch models.Branch
	if err := s.db.WithContext(ctx).First(&branch, "id = ?", id).Error; err != nil {
		return fmt.Errorf("филиал с ID %s не найден: %w", id, err)
	}

	if err := s.db.WithContext(ctx).Delete(&branch, "id = ?", id).Error; err != nil {
		return fmt.Errorf("ошибка удаления филиала: %w", err)
	}

	// Инвалидируем кэш
	s.invalidateCache(ctx, branch.LegalEntityID)
	s.invalidateBranchCache(ctx, id)

	log.Printf("✅ Deleted branch (ID: %s)", id)
	return nil
}

// invalidateCache инвалидирует кэш филиалов
func (s *BranchService) invalidateCache(ctx context.Context, legalEntityID *string) {
	if s.redis == nil {
		return
	}
	// Удаляем общий кэш
	s.redis.Del(ctx, "organization:branches:all")
	// Удаляем кэш для конкретного ИП
	if legalEntityID != nil {
		s.redis.Del(ctx, fmt.Sprintf("organization:branches:legal-entity:%s", *legalEntityID))
	}
	// Инвалидируем кэш ИП с филиалами
	s.redis.Del(ctx, "organization:legal-entities:with-branches:all")
}

// invalidateBranchCache инвалидирует кэш конкретного филиала
func (s *BranchService) invalidateBranchCache(ctx context.Context, id string) {
	if s.redis == nil {
		return
	}
	s.redis.Del(ctx, fmt.Sprintf("organization:branch:%s", id))
}

