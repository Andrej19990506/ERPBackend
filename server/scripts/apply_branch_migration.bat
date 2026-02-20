@echo off
REM Скрипт для применения миграции 041_add_city_and_coordinates_to_branches.sql
REM Добавляет поля city, latitude, longitude в таблицу branches

set CONTAINER_NAME=zephyrvpn_postgres
set MIGRATION_FILE=migrations\041_add_city_and_coordinates_to_branches.sql

echo ========================================
echo Применение миграции 041_add_city_and_coordinates_to_branches.sql
echo ========================================
echo.

REM Проверяем, что контейнер запущен
docker ps --filter "name=%CONTAINER_NAME%" --format "{{.Names}}" | findstr /C:"%CONTAINER_NAME%" >nul
if errorlevel 1 (
    echo ❌ Контейнер %CONTAINER_NAME% не запущен!
    echo 💡 Запустите: docker-compose up -d postgres
    pause
    exit /b 1
)

echo ✅ Контейнер %CONTAINER_NAME% найден
echo.

REM Применяем миграцию
echo Применение миграции...
docker exec -i %CONTAINER_NAME% psql -U pizza_admin -d pizza_db < %MIGRATION_FILE%

if errorlevel 1 (
    echo.
    echo ❌ Ошибка применения миграции!
    pause
    exit /b 1
)

echo.
echo ✅ Миграция успешно применена!
echo.
echo Добавлены поля:
echo   - city (VARCHAR(100)) - город филиала
echo   - latitude (DECIMAL(10,8)) - широта
echo   - longitude (DECIMAL(11,8)) - долгота
echo.
echo Созданы индексы:
echo   - idx_branches_city - для поиска по городу
echo   - idx_branches_coordinates - для геопоиска
echo.
pause

