DELETE FROM production_acts;
DELETE FROM stock_movements;
DELETE FROM stock_batches;
DELETE FROM recipe_ingredients;
DELETE FROM recipes;
DELETE FROM nomenclature_items WHERE sku LIKE 'RAW-%' OR sku LIKE 'SFG-%' OR sku LIKE 'FIN-%';
DELETE FROM nomenclature_categories WHERE name IN ('Мясо', 'Овощи и фрукты', 'Выпечка', 'Соусы и специи');
