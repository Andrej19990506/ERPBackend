.PHONY: install-atlas migrate-new migrate-up migrate-down migrate-status migrate-validate test test-unit test-integration test-e2e test-docker

# Установка Atlas CLI
install-atlas:
	@echo "📦 Установка Atlas CLI..."
	@if ! command -v atlas &> /dev/null; then \
		echo "Установите Atlas: https://atlasgo.io/getting-started"; \
		echo "Windows: choco install atlas"; \
		echo "или скачайте: https://release.ariga.io/atlas/atlas-windows-amd64-latest.exe"; \
		exit 1; \
	fi
	@echo "✅ Atlas установлен"

# Создание новой миграции (генерирует из изменений в моделях)
migrate-new:
	@echo "🔧 Генерация новой миграции из моделей..."
	@atlas migrate diff --env local --to "file://migrations"

# Применение миграций
migrate-up:
	@echo "⬆️ Применение миграций..."
	@atlas migrate apply --env local

# Откат последней миграции
migrate-down:
	@echo "⬇️ Откат последней миграции..."
	@atlas migrate down --env local 1

# Статус миграций
migrate-status:
	@echo "📊 Статус миграций..."
	@atlas migrate status --env local

# Валидация миграций
migrate-validate:
	@echo "✅ Валидация миграций..."
	@atlas migrate validate --env local

# Синхронизация схемы (без миграций, для разработки)
migrate-sync:
	@echo "🔄 Синхронизация схемы БД с моделями..."
	@atlas schema apply --env local

# Просмотр diff между моделями и БД
migrate-diff:
	@echo "🔍 Просмотр различий между моделями и БД..."
	@atlas schema diff --env local

# ============================================
# Тесты
# ============================================

# Запуск всех тестов
test:
	@echo "🧪 Запуск всех тестов..."
	@go test ./... -v

# Unit тесты (быстрые, без внешних зависимостей)
test-unit:
	@echo "🧪 Запуск unit тестов..."
	@go test ./internal/... -v

# Интеграционные тесты (требуют БД)
test-integration:
	@echo "🧪 Запуск интеграционных тестов..."
	@go test ./test/integration/... -v -tags=integration

# E2E тесты (требуют запущенный сервис)
test-e2e:
	@echo "🧪 Запуск E2E тестов..."
	@go test ./test/e2e/... -v -tags=e2e

# Тесты в Docker
test-docker:
	@echo "🧪 Запуск тестов в Docker..."
	@cd ../server && docker-compose --profile test run --rm technologist-service-test

# Покрытие кода
test-coverage:
	@echo "📊 Генерация отчета о покрытии..."
	@go test ./... -coverprofile=coverage.out
	@go tool cover -html=coverage.out -o coverage.html
	@echo "✅ Отчет сохранен в coverage.html"
