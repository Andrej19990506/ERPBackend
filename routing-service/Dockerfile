FROM golang:1.24-alpine AS builder

WORKDIR /app

# Устанавливаем protoc и необходимые инструменты
RUN apk add --no-cache protoc protobuf-dev git

# Копируем go mod файлы
COPY go.mod go.sum ./
RUN go mod download

# Копируем proto файлы
COPY proto/ ./proto/

# Устанавливаем protoc генераторы
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@latest && \
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# Генерируем proto код
RUN mkdir -p internal/pb && \
    protoc --go_out=. --go_opt=paths=source_relative \
    --go-grpc_out=. --go-grpc_opt=paths=source_relative \
    proto/routing.proto proto/order.proto && \
    mv proto/*.pb.go internal/pb/ 2>/dev/null || true

# Копируем остальной исходный код
COPY . .

# Собираем приложение
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/bin/routing-service ./cmd/server

# Финальный образ
FROM alpine:latest

RUN apk --no-cache add ca-certificates tzdata
WORKDIR /root/

COPY --from=builder /app/bin/routing-service .

EXPOSE 8089 50058

CMD ["./routing-service"]

