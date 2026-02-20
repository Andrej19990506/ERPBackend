-- Создаем папки для рецептов
INSERT INTO recipe_nodes (id, name, parent_id, is_folder, recipe_id, created_at, updated_at)
VALUES 
  ('aaaaaaaa-0000-0000-0000-000000000001'::uuid, 'Готовые блюда', NULL, TRUE, NULL, NOW(), NOW())
ON CONFLICT (id) DO NOTHING;

INSERT INTO recipe_nodes (id, name, parent_id, is_folder, recipe_id, created_at, updated_at)
VALUES 
  ('aaaaaaaa-0000-0000-0000-000000000002'::uuid, 'Полуфабрикаты', NULL, TRUE, NULL, NOW(), NOW())
ON CONFLICT (id) DO NOTHING;

-- Привязываем Пиццу Классическую к папке "Готовые блюда"
INSERT INTO recipe_nodes (id, name, parent_id, is_folder, recipe_id, created_at, updated_at)
SELECT 
  gen_random_uuid(),
  'Пицца Классическая',
  'aaaaaaaa-0000-0000-0000-000000000001'::uuid,
  FALSE,
  '0892fa7d-7c93-4628-aa6d-00b388e0a6de',
  NOW(),
  NOW()
WHERE EXISTS (SELECT 1 FROM recipes WHERE id = '0892fa7d-7c93-4628-aa6d-00b388e0a6de')
  AND NOT EXISTS (SELECT 1 FROM recipe_nodes WHERE recipe_id = '0892fa7d-7c93-4628-aa6d-00b388e0a6de');

-- Привязываем Соус Классический к папке "Полуфабрикаты"
INSERT INTO recipe_nodes (id, name, parent_id, is_folder, recipe_id, created_at, updated_at)
SELECT 
  gen_random_uuid(),
  'Соус Классический (полуфабрикат)',
  'aaaaaaaa-0000-0000-0000-000000000002'::uuid,
  FALSE,
  '598694e9-fd82-46d8-b6da-8c8357b370c8',
  NOW(),
  NOW()
WHERE EXISTS (SELECT 1 FROM recipes WHERE id = '598694e9-fd82-46d8-b6da-8c8357b370c8')
  AND NOT EXISTS (SELECT 1 FROM recipe_nodes WHERE recipe_id = '598694e9-fd82-46d8-b6da-8c8357b370c8');

-- Проверяем что создалось
SELECT 
  rn.id,
  rn.name,
  rn.is_folder,
  rn.parent_id,
  CASE WHEN rn.parent_id IS NOT NULL THEN 
    (SELECT name FROM recipe_nodes WHERE id = rn.parent_id)
  ELSE NULL END as parent_name
FROM recipe_nodes rn
ORDER BY rn.is_folder DESC, rn.name;

