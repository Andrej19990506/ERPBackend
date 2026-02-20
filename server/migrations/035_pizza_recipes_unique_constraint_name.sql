-- Приводим имена UNIQUE-ограничений к тем, что ожидает GORM (uni_<table>_<column>),
-- чтобы AutoMigrate не падал с "constraint does not exist" при DROP.

-- pizza_recipes.name: в 001 создано как UNIQUE → PostgreSQL дал имя pizza_recipes_name_key
ALTER TABLE pizza_recipes DROP CONSTRAINT IF EXISTS pizza_recipes_name_key;
ALTER TABLE pizza_recipes DROP CONSTRAINT IF EXISTS uni_pizza_recipes_name;
ALTER TABLE pizza_recipes ADD CONSTRAINT uni_pizza_recipes_name UNIQUE (name);
