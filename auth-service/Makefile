.PHONY: proto generate build run docker-build docker-run docker-stop

# Генерация protobuf файлов (через Docker) - как в основном сервере
# Для Windows PowerShell используйте: docker run --rm -v "${PWD}:/app" ...
proto:
	@echo "Generating proto code..."
	@docker run --rm -v "$(shell pwd):/app" -w /app golang:1.24-alpine sh -c "apk add --no-cache protoc protobuf-dev && go install google.golang.org/protobuf/cmd/protoc-gen-go@latest && go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest && protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative internal/proto/auth.proto"
	@echo "Proto generation completed!"


# Установка зависимостей
deps:
	go mod download
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# Запуск сервера локально
run:
	go run cmd/server/main.go

# Сборка
build:
	go build -o bin/auth-service cmd/server/main.go

# Docker команды (используется основной docker-compose из server/)
# Запуск из директории server/:
#   docker-compose build auth-service
#   docker-compose up -d auth-service
#   docker-compose logs -f auth-service
