# Test Fixtures

Здесь хранятся тестовые данные для тестов.

## Структура

- `recipes.json` - примеры рецептов
- `ingredients.json` - примеры ингредиентов
- `versions.json` - примеры версий рецептов

## Использование

```go
import "zephyrvpn/technologist-service/test/fixtures"

func TestSomething(t *testing.T) {
    recipe := fixtures.LoadRecipe("margherita")
    // ...
}
```

