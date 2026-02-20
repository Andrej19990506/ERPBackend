package recipe

import (
	"gorm.io/gorm"
)

// RecipeRepository - репозиторий для работы с рецептами (техкарты, ингредиенты, дозировки)
// Отвечает ТОЛЬКО за CRUD рецептов - без логики публикации
type RecipeRepository struct {
	db *gorm.DB
}

// NewRecipeRepository создает новый репозиторий рецептов
func NewRecipeRepository(db *gorm.DB) *RecipeRepository {
	return &RecipeRepository{db: db}
}

// TODO: Реализовать методы:
// - GetRecipe(recipeID string) - получить рецепт по ID
// - GetRecipes(includeInactive bool) - список всех рецептов
// - CreateRecipe(recipe *Recipe) - создать рецепт
// - UpdateRecipe(recipeID string, recipe *Recipe) - обновить рецепт
// - DeleteRecipe(recipeID string) - удалить рецепт
// - GetRecipeIngredients(recipeID string) - получить ингредиенты рецепта
// - AddIngredient(recipeID string, ingredient *RecipeIngredient) - добавить ингредиент
// - RemoveIngredient(recipeID string, ingredientID string) - удалить ингредиент

