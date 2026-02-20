package events

import "time"

// RecipeCreatedEvent событие создания рецепта
type RecipeCreatedEvent struct {
	EventType     string    `json:"event_type"`
	EventID       string    `json:"event_id"`
	AggregateID   string    `json:"aggregate_id"`
	AggregateVersion int    `json:"aggregate_version"`
	Timestamp     time.Time `json:"timestamp"`
	Payload       RecipeCreatedPayload `json:"payload"`
}

type RecipeCreatedPayload struct {
	RecipeID      string    `json:"recipe_id"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	IsSemiFinished bool    `json:"is_semi_finished"`
	Ingredients   []IngredientPayload `json:"ingredients"`
	CreatedBy     string    `json:"created_by"`
	BranchID      string    `json:"branch_id"`
}

type IngredientPayload struct {
	NomenclatureID *string `json:"nomenclature_id,omitempty"`
	IngredientRecipeID *string `json:"ingredient_recipe_id,omitempty"`
	Quantity      float64 `json:"quantity"`
	Unit          string  `json:"unit"`
	IsOptional    bool    `json:"is_optional"`
}

// RecipeUpdatedEvent событие обновления рецепта
type RecipeUpdatedEvent struct {
	EventType     string    `json:"event_type"`
	EventID       string    `json:"event_id"`
	AggregateID   string    `json:"aggregate_id"`
	AggregateVersion int    `json:"aggregate_version"`
	Timestamp     time.Time `json:"timestamp"`
	Payload       RecipeUpdatedPayload `json:"payload"`
}

type RecipeUpdatedPayload struct {
	RecipeID      string    `json:"recipe_id"`
	Version       int       `json:"version"`
	Changes       map[string]interface{} `json:"changes"`
	UpdatedBy     string    `json:"updated_by"`
	ChangeReason  string    `json:"change_reason"`
}

// RecipeDeletedEvent событие удаления рецепта
type RecipeDeletedEvent struct {
	EventType     string    `json:"event_type"`
	EventID       string    `json:"event_id"`
	AggregateID   string    `json:"aggregate_id"`
	AggregateVersion int    `json:"aggregate_version"`
	Timestamp     time.Time `json:"timestamp"`
	Payload       RecipeDeletedPayload `json:"payload"`
}

type RecipeDeletedPayload struct {
	RecipeID   string `json:"recipe_id"`
	DeletedBy  string `json:"deleted_by"`
	Reason     string `json:"reason"`
}

