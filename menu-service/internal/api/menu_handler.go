package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"zephyrvpn/menu-service/internal/services"
)

// MenuHandler обрабатывает HTTP запросы для меню
type MenuHandler struct {
	menuService *services.MenuService
}

// NewMenuHandler создает новый handler
func NewMenuHandler(menuService *services.MenuService) *MenuHandler {
	return &MenuHandler{
		menuService: menuService,
	}
}

// GetMenu возвращает полное меню
func (h *MenuHandler) GetMenu(c *gin.Context) {
	menu, err := h.menuService.GetMenu(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load menu", "details": err.Error()})
		return
	}
	c.JSON(http.StatusOK, menu)
}

// GetPizzas возвращает только пиццы
func (h *MenuHandler) GetPizzas(c *gin.Context) {
	pizzas, err := h.menuService.GetPizzas(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load pizzas", "details": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"pizzas": pizzas})
}

// GetExtras возвращает только допы
func (h *MenuHandler) GetExtras(c *gin.Context) {
	extras, err := h.menuService.GetExtras(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load extras", "details": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"extras": extras})
}

// GetSets возвращает только наборы
func (h *MenuHandler) GetSets(c *gin.Context) {
	sets, err := h.menuService.GetSets(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load sets", "details": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"sets": sets})
}

// InvalidateCache очищает кэш меню (для админки)
func (h *MenuHandler) InvalidateCache(c *gin.Context) {
	if err := h.menuService.InvalidateCache(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to invalidate cache", "details": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Cache invalidated"})
}

// ForceReload принудительно перезагружает меню из БД и обновляет кеш
func (h *MenuHandler) ForceReload(c *gin.Context) {
	if err := h.menuService.ForceReload(c.Request.Context()); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to reload menu", "details": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Menu reloaded from database"})
}

