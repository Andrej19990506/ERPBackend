-- Создаём рецепт-шаблон «Своя пицца» (идемпотентно).
INSERT INTO recipes (id, name, description, is_semi_finished, is_active, is_custom_builder, base_price, builder_config, portion_size, unit, created_at, updated_at)
VALUES (
  'a0000000-0000-4000-8000-000000000001',
  'Своя пицца',
  'Конструктор: выберите размер, тесто и топпинги. Цена = основа + сумма выбранных ингредиентов.',
  false,
  true,
  true,
  300,
  '{"size_options":[{"id":"26","label":"26 см","price":250},{"id":"32","label":"32 см","price":350},{"id":"40","label":"40 см","price":450}],"dough_options":[{"id":"thin","label":"Тонкое"},{"id":"classic","label":"Классическое"},{"id":"thick","label":"Толстое"}],"min_toppings":0,"max_toppings":12}',
  1,
  'pcs',
  now(),
  now()
)
ON CONFLICT (id) DO UPDATE SET
  name = EXCLUDED.name,
  is_custom_builder = true,
  base_price = EXCLUDED.base_price,
  builder_config = EXCLUDED.builder_config,
  updated_at = now();

