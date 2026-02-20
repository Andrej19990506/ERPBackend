package models

// Menu представляет полное меню
type Menu struct {
	Pizzas      []Pizza    `json:"pizzas"`
	Extras      []Extra    `json:"extras"`
	Sets        []PizzaSet `json:"sets"`
	LastUpdated string     `json:"last_updated"` // RFC3339
}

// Pizza представляет пиццу в меню
type Pizza struct {
	Name              string          `json:"name"`
	Price             int             `json:"price"`
	Ingredients       []string        `json:"ingredients"`
	IngredientAmounts map[string]int  `json:"ingredient_amounts,omitempty"`
	ImageURL          string          `json:"image_url,omitempty"`
	Description       string          `json:"description,omitempty"`
	Category          string          `json:"category,omitempty"`
	IsAvailable       bool            `json:"is_available"`
}

// Extra представляет доп в меню
type Extra struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	Price       int    `json:"price"`
	ImageURL    string `json:"image_url,omitempty"`
	IsAvailable bool   `json:"is_available"`
}

// PizzaSet представляет набор пицц
type PizzaSet struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Price       int         `json:"price"`
	Items       []PizzaItem `json:"items"`
	ImageURL    string      `json:"image_url,omitempty"`
	IsAvailable bool        `json:"is_available"`
}

// PizzaItem представляет элемент набора
type PizzaItem struct {
	PizzaName string `json:"pizza_name"`
	Quantity  int    `json:"quantity"`
}

