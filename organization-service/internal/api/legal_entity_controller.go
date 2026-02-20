package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"zephyrvpn/organization-service/internal/models"
	"zephyrvpn/organization-service/internal/services"
)

// LegalEntityController управляет API endpoints для юридических лиц
type LegalEntityController struct {
	service *services.LegalEntityService
}

// NewLegalEntityController создает новый контроллер юридических лиц
func NewLegalEntityController(service *services.LegalEntityService) *LegalEntityController {
	return &LegalEntityController{service: service}
}

// GetLegalEntities возвращает список всех юридических лиц
// GET /api/v1/legal-entities?with_branches=true - получить ИП с филиалами
func (lec *LegalEntityController) GetLegalEntities(c *gin.Context) {
	// Проверяем параметр with_branches
	withBranches := c.Query("with_branches") == "true"
	
	if withBranches {
		// Возвращаем ИП с филиалами
		entities, err := lec.service.GetAllLegalEntitiesWithBranches(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"legal_entities": entities, "count": len(entities)})
	} else {
		// Возвращаем только ИП
		entities, err := lec.service.GetAllLegalEntities(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"legal_entities": entities, "count": len(entities)})
	}
}

// GetLegalEntity возвращает юридическое лицо по ID
// GET /api/v1/legal-entities/:id
func (lec *LegalEntityController) GetLegalEntity(c *gin.Context) {
	id := c.Param("id")
	entity, err := lec.service.GetLegalEntityByID(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, entity)
}

// CreateLegalEntity создает новое юридическое лицо
// POST /api/v1/legal-entities
func (lec *LegalEntityController) CreateLegalEntity(c *gin.Context) {
	var entity struct {
		Name     string `json:"name" binding:"required"`
		INN      string `json:"inn" binding:"required"`
		Type     string `json:"type"`
		IsActive bool   `json:"is_active"`
	}

	if err := c.ShouldBindJSON(&entity); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные данные",
			"details": err.Error(),
		})
		return
	}

	// Конвертируем в модель
	legalEntityModel := &models.LegalEntity{
		Name:     entity.Name,
		INN:      entity.INN,
		Type:     entity.Type,
		IsActive: entity.IsActive,
	}

	if legalEntityModel.Type == "" {
		legalEntityModel.Type = "IP"
	}
	if !legalEntityModel.IsActive {
		legalEntityModel.IsActive = true
	}

	if err := lec.service.CreateLegalEntity(c.Request.Context(), legalEntityModel); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, legalEntityModel)
}

// UpdateLegalEntity обновляет юридическое лицо
// PUT /api/v1/legal-entities/:id
func (lec *LegalEntityController) UpdateLegalEntity(c *gin.Context) {
	id := c.Param("id")

	var updatedEntity struct {
		Name     string `json:"name"`
		INN      string `json:"inn"`
		Type     string `json:"type"`
		IsActive *bool  `json:"is_active"`
	}

	if err := c.ShouldBindJSON(&updatedEntity); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные данные",
			"details": err.Error(),
		})
		return
	}

	legalEntity := &models.LegalEntity{
		Name: updatedEntity.Name,
		INN:  updatedEntity.INN,
		Type: updatedEntity.Type,
	}
	if updatedEntity.IsActive != nil {
		legalEntity.IsActive = *updatedEntity.IsActive
	}

	if err := lec.service.UpdateLegalEntity(c.Request.Context(), id, legalEntity); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Получаем обновленное юридическое лицо
	entity, err := lec.service.GetLegalEntityByID(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, entity)
}

// DeleteLegalEntity удаляет юридическое лицо
// DELETE /api/v1/legal-entities/:id
func (lec *LegalEntityController) DeleteLegalEntity(c *gin.Context) {
	id := c.Param("id")

	if err := lec.service.DeleteLegalEntity(c.Request.Context(), id); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Юридическое лицо удалено"})
}

