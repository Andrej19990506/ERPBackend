-- Конструктор «Своя пицца»: рецепт-шаблон + группы модификаторов + модификаторы (best practice, без fallback).

-- 1. Поля в recipes для рецепта-конструктора
ALTER TABLE recipes
  ADD COLUMN IF NOT EXISTS is_custom_builder boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS base_price integer NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS builder_config text;

COMMENT ON COLUMN recipes.is_custom_builder IS 'true = рецепт «Своя пицца», шаблон без полного BOM';
COMMENT ON COLUMN recipes.base_price IS 'Базовая цена основы (тесто+соус) в рублях для конструктора';
COMMENT ON COLUMN recipes.builder_config IS 'JSON: size_options, dough_options, min_toppings, max_toppings';

-- 2. Группы модификаторов (Мясные, Овощи, Сыры, Соусы)
CREATE TABLE IF NOT EXISTS modifier_groups (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name varchar(100) NOT NULL,
  min_select integer NOT NULL DEFAULT 0,
  max_select integer,
  sort_order integer NOT NULL DEFAULT 0,
  multiple_allowed boolean NOT NULL DEFAULT true,
  is_active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz
);

CREATE INDEX IF NOT EXISTS idx_modifier_groups_deleted_at ON modifier_groups(deleted_at);

-- 3. Модификаторы (топпинги) внутри группы — ссылка на номенклатуру, price_delta, вес
CREATE TABLE IF NOT EXISTS modifiers (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  modifier_group_id uuid NOT NULL REFERENCES modifier_groups(id) ON DELETE CASCADE,
  nomenclature_id uuid NOT NULL REFERENCES nomenclature_items(id) ON DELETE RESTRICT,
  display_name varchar(255),
  default_quantity integer NOT NULL DEFAULT 0,
  price_delta integer NOT NULL DEFAULT 0,
  weight_grams decimal(10,2) NOT NULL DEFAULT 0,
  image_url varchar(500),
  sort_order integer NOT NULL DEFAULT 0,
  is_active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz
);

CREATE INDEX IF NOT EXISTS idx_modifiers_modifier_group_id ON modifiers(modifier_group_id);
CREATE INDEX IF NOT EXISTS idx_modifiers_nomenclature_id ON modifiers(nomenclature_id);
CREATE INDEX IF NOT EXISTS idx_modifiers_deleted_at ON modifiers(deleted_at);

-- 4. Связь рецепт-конструктор → группы (какие группы показывать и в каком порядке)
CREATE TABLE IF NOT EXISTS recipe_modifier_groups (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  recipe_id uuid NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
  modifier_group_id uuid NOT NULL REFERENCES modifier_groups(id) ON DELETE CASCADE,
  sort_order integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(recipe_id, modifier_group_id)
);

CREATE INDEX IF NOT EXISTS idx_recipe_modifier_groups_recipe_id ON recipe_modifier_groups(recipe_id);
CREATE INDEX IF NOT EXISTS idx_recipe_modifier_groups_modifier_group_id ON recipe_modifier_groups(modifier_group_id);

