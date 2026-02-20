package models

// RecipeUsageTree представляет дерево использования рецепта
// (какие рецепты используют этот как ингредиент)
type RecipeUsageTree struct {
	RecipeID      string   `json:"recipe_id"`
	RecipeName    string   `json:"recipe_name"`
	IsSemiFinished bool    `json:"is_semi_finished"`
	UsedIn        []RecipeUsageTree `json:"used_in"` // Рекурсивная структура
}

