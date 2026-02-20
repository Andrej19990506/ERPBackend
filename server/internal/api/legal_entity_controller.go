package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"zephyrvpn/server/internal/models"
	"zephyrvpn/server/internal/services"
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
// GET /api/v1/legal-entities
func (lec *LegalEntityController) GetLegalEntities(c *gin.Context) {
	entities, err := lec.service.GetAllLegalEntities()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"legal_entities": entities, "count": len(entities)})
}

// GetLegalEntity возвращает юридическое лицо по ID
// GET /api/v1/legal-entities/:id
func (lec *LegalEntityController) GetLegalEntity(c *gin.Context) {
	id := c.Param("id")
	entity, err := lec.service.GetLegalEntityByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, entity)
}

// CreateLegalEntity создает новое юридическое лицо
// POST /api/v1/legal-entities
func (lec *LegalEntityController) CreateLegalEntity(c *gin.Context) {
	var entity models.LegalEntity
	if err := c.ShouldBindJSON(&entity); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные данные",
			"details": err.Error(),
		})
		return
	}

	if err := lec.service.CreateLegalEntity(&entity); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, entity)
}

// UpdateLegalEntity обновляет юридическое лицо
// PUT /api/v1/legal-entities/:id
func (lec *LegalEntityController) UpdateLegalEntity(c *gin.Context) {
	id := c.Param("id")

	var updatedEntity models.LegalEntity
	if err := c.ShouldBindJSON(&updatedEntity); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные данные",
			"details": err.Error(),
		})
		return
	}

	if err := lec.service.UpdateLegalEntity(id, &updatedEntity); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Получаем обновленное юридическое лицо
	entity, err := lec.service.GetLegalEntityByID(id)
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

	if err := lec.service.DeleteLegalEntity(id); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Юридическое лицо удалено"})
}
