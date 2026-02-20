.PHONY: install lint generate

# Установка Buf (если не установлен)
install:
	@echo "📦 Установка Buf..."
	@if ! command -v buf &> /dev/null; then \
		echo "Установите Buf: https://buf.build/docs/installation"; \
		exit 1; \
	fi
	@echo "✅ Buf установлен"

# Линтинг всех модулей
lint:
	@echo "🔍 Линтинг proto файлов..."
	@cd auth/v1 && buf lint
	@cd menu/v1 && buf lint
	@cd nomenclature/v1 && buf lint
	@cd order/v1 && buf lint
	@echo "✅ Линтинг завершен"

# Генерация кода для всех модулей
generate:
	@echo "🔧 Генерация Go кода..."
	@cd auth/v1 && buf generate
	@cd menu/v1 && buf generate
	@cd nomenclature/v1 && buf generate
	@cd order/v1 && buf generate
	@echo "✅ Генерация завершена"


