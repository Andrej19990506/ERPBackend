FROM golang:1.24-alpine AS builder

# Устанавливаем protoc и необходимые инструменты
RUN apk add --no-cache protoc protobuf-dev

WORKDIR /app

# Копируем go mod файлы
COPY go.mod go.sum ./
RUN go mod download

# Устанавливаем protoc генераторы (используем версии из go.mod через go get, затем go install)
# Это использует уже скачанные зависимости из go mod download
RUN go get google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.10 && \
    go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.10 && \
    go get google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.1 && \
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.1

# Копируем proto файлы
COPY proto/recipe/recipe.proto ./proto/recipe/recipe.proto
COPY proto/auth.proto ./proto/auth.proto

# Генерируем proto код (в разные поддиректории для разных пакетов)
RUN mkdir -p internal/pb/auth internal/pb/recipe && \
    protoc --go_out=. --go_opt=paths=source_relative \
    --go-grpc_out=. --go-grpc_opt=paths=source_relative \
    proto/auth.proto && \
    protoc --go_out=. --go_opt=paths=source_relative \
    --go-grpc_out=. --go-grpc_opt=paths=source_relative \
    proto/recipe/recipe.proto && \
    mv proto/*.pb.go internal/pb/auth/ 2>/dev/null || true && \
    mv proto/recipe/*.pb.go internal/pb/recipe/ 2>/dev/null || true

# Копируем остальной исходный код
COPY . .

# Собираем приложение
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/bin/technologist-service ./cmd/server

# Финальный образ
FROM alpine:latest

RUN apk --no-cache add ca-certificates tzdata
WORKDIR /root/

COPY --from=builder /app/bin/technologist-service .

EXPOSE 8086 50056

CMD ["./technologist-service"]

