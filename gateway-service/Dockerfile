FROM golang:1.24-alpine AS builder

# Устанавливаем protoc и необходимые инструменты
RUN apk add --no-cache protoc protobuf-dev

WORKDIR /app

# Копируем go mod файлы
COPY go.mod go.sum ./
RUN go mod download

# Копируем исходный код (включая измененные файлы)
# Важно: копируем файлы, которые часто меняются, отдельно для инвалидации кеша
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY proto/ ./proto/

# Генерируем proto код (как в auth-service)
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@latest && \
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest && \
    protoc --go_out=. --go_opt=paths=source_relative \
    --go-grpc_out=. --go-grpc_opt=paths=source_relative \
    proto/auth.proto && \
    mv proto/*.pb.go internal/pb/ 2>/dev/null || true

# Собираем приложение
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/bin/gateway-service ./cmd/server

# Финальный образ
FROM alpine:latest

RUN apk --no-cache add ca-certificates tzdata
WORKDIR /root/

COPY --from=builder /app/bin/gateway-service .

EXPOSE 8080

CMD ["./gateway-service"]

