FROM golang:1.24-alpine AS builder

# protoc будет установлен позже при генерации proto

WORKDIR /app

# Копируем go mod файлы
COPY go.mod go.sum ./
RUN go mod download

# Копируем исходный код
COPY . .

# Генерируем proto код (как в основном сервере)
RUN apk add --no-cache protoc protobuf-dev && \
    go install google.golang.org/protobuf/cmd/protoc-gen-go@latest && \
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest && \
    protoc --go_out=. --go_opt=paths=source_relative \
    --go-grpc_out=. --go-grpc_opt=paths=source_relative \
    internal/proto/auth.proto

# Собираем приложение
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/bin/auth-service ./cmd/server

# Финальный образ
FROM alpine:latest

RUN apk --no-cache add ca-certificates tzdata
WORKDIR /root/

COPY --from=builder /app/bin/auth-service .

EXPOSE 8081 50052

CMD ["./auth-service"]

