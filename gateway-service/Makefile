.PHONY: proto generate build run docker-build docker-run docker-stop

# Генерация protobuf файлов (через Docker) - как в auth-service
proto:
	@echo "Generating proto code..."
	@docker run --rm -v "$(shell pwd):/app" -w /app golang:1.24-alpine sh -c "apk add --no-cache protoc protobuf-dev && go install google.golang.org/protobuf/cmd/protoc-gen-go@latest && go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest && protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative proto/auth.proto && mv proto/*.pb.go internal/pb/ 2>/dev/null || true"
	@echo "Proto generation completed!"

# Установка зависимостей
deps:
	go mod download

# Запуск сервера локально
run:
	go run cmd/server/main.go

# Сборка
build:
	go build -o bin/gateway-service cmd/server/main.go

# Docker команды (используется основной docker-compose из server/)
# Запуск из директории server/:
#   docker-compose build gateway-service
#   docker-compose up -d gateway-service
#   docker-compose logs -f gateway-service

