package services

import (
	"fmt"
	"log"

	"zephyrvpn/technologist-service/internal/models"

	"gorm.io/gorm"
)

// RecipeNodeService управляет иерархией папок для рецептов
type RecipeNodeService struct {
	db *gorm.DB
}

// NewRecipeNodeService создает новый сервис узлов
func NewRecipeNodeService(db *gorm.DB) *RecipeNodeService {
	return &RecipeNodeService{db: db}
}

// GetFolderContent возвращает содержимое папки (дочерние узлы)
func (s *RecipeNodeService) GetFolderContent(parentID *string) ([]models.RecipeNode, error) {
	var nodes []models.RecipeNode
	query := s.db.Preload("Recipe").Preload("Recipe.Ingredients")
	
	if parentID == nil || *parentID == "" {
		// Корневой уровень - узлы без родителя
		query = query.Where("parent_id IS NULL")
	} else {
		query = query.Where("parent_id = ?", *parentID)
	}
	
	// Подсчитываем количество дочерних элементов для каждого узла
	if err := query.Order("is_folder DESC, name ASC").Find(&nodes).Error; err != nil {
		return nil, fmt.Errorf("ошибка получения содержимого папки: %w", err)
	}
	
	// Подсчитываем количество дочерних элементов
	for i := range nodes {
		var count int64
		s.db.Model(&models.RecipeNode{}).Where("parent_id = ?", nodes[i].ID).Count(&count)
		nodes[i].ChildrenCount = int(count)
	}
	
	return nodes, nil
}

// CreateNode создает новый узел (папку или рецепт)
func (s *RecipeNodeService) CreateNode(name string, parentID *string, isFolder bool, recipeID *string) (*models.RecipeNode, error) {
	// Валидация
	if name == "" {
		return nil, fmt.Errorf("название узла не может быть пустым")
	}
	
	// Если это не папка, должен быть указан recipeID
	if !isFolder && recipeID == nil {
		return nil, fmt.Errorf("для узла-рецепта должен быть указан recipe_id")
	}
	
	// Если это папка, recipeID должен быть NULL
	if isFolder && recipeID != nil {
		return nil, fmt.Errorf("для папки не должен быть указан recipe_id")
	}
	
	// Проверяем, что родитель существует (если указан)
	if parentID != nil && *parentID != "" {
		var parent models.RecipeNode
		if err := s.db.First(&parent, "id = ?", *parentID).Error; err != nil {
			return nil, fmt.Errorf("родительская папка не найдена: %w", err)
		}
		
		// Проверяем, что родитель - это папка
		if !parent.IsFolder {
			return nil, fmt.Errorf("родитель должен быть папкой")
		}
	}
	
	node := &models.RecipeNode{
		Name:     name,
		ParentID: parentID,
		IsFolder: isFolder,
		RecipeID: recipeID,
	}
	
	if err := s.db.Create(node).Error; err != nil {
		return nil, fmt.Errorf("ошибка создания узла: %w", err)
	}
	
	log.Printf("✅ CreateNode: создан узел ID=%s, Name=%s, IsFolder=%v", node.ID, node.Name, node.IsFolder)
	return node, nil
}

// GetNodePath возвращает путь к узлу (массив узлов от корня до текущего)
func (s *RecipeNodeService) GetNodePath(nodeID string) ([]models.RecipeNode, error) {
	var path []models.RecipeNode
	currentID := &nodeID
	
	for currentID != nil {
		var node models.RecipeNode
		if err := s.db.First(&node, "id = ?", *currentID).Error; err != nil {
			return nil, fmt.Errorf("узел не найден: %w", err)
		}
		
		// Добавляем в начало пути
		path = append([]models.RecipeNode{node}, path...)
		
		// Переходим к родителю
		currentID = node.ParentID
	}
	
	return path, nil
}

// UpdateNode обновляет узел
func (s *RecipeNodeService) UpdateNode(nodeID string, updates map[string]interface{}) (*models.RecipeNode, error) {
	var node models.RecipeNode
	if err := s.db.First(&node, "id = ?", nodeID).Error; err != nil {
		return nil, fmt.Errorf("узел не найден: %w", err)
	}
	
	// Валидация: если меняем parent_id, проверяем что новый родитель существует и это папка
	if newParentID, ok := updates["parent_id"].(*string); ok && newParentID != nil {
		var parent models.RecipeNode
		if err := s.db.First(&parent, "id = ?", *newParentID).Error; err != nil {
			return nil, fmt.Errorf("родительская папка не найдена: %w", err)
		}
		if !parent.IsFolder {
			return nil, fmt.Errorf("родитель должен быть папкой")
		}
		// Проверяем циклические зависимости
		path, _ := s.GetNodePath(*newParentID)
		for _, p := range path {
			if p.ID == nodeID {
				return nil, fmt.Errorf("нельзя переместить папку в свою дочернюю папку")
			}
		}
	}
	
	if err := s.db.Model(&node).Updates(updates).Error; err != nil {
		return nil, fmt.Errorf("ошибка обновления узла: %w", err)
	}
	
	log.Printf("✅ UpdateNode: обновлен узел ID=%s", nodeID)
	return &node, nil
}

// DeleteNode удаляет узел
func (s *RecipeNodeService) DeleteNode(nodeID string) error {
	var node models.RecipeNode
	if err := s.db.First(&node, "id = ?", nodeID).Error; err != nil {
		return fmt.Errorf("узел не найден: %w", err)
	}
	
	// Проверяем, есть ли дочерние элементы
	var count int64
	s.db.Model(&models.RecipeNode{}).Where("parent_id = ?", nodeID).Count(&count)
	if count > 0 {
		return fmt.Errorf("нельзя удалить узел с дочерними элементами (сначала удалите или переместите дочерние элементы)")
	}
	
	if err := s.db.Delete(&node).Error; err != nil {
		return fmt.Errorf("ошибка удаления узла: %w", err)
	}
	
	log.Printf("✅ DeleteNode: удален узел ID=%s", nodeID)
	return nil
}

