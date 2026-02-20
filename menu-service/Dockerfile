FROM golang:1.24-alpine AS builder

# Устанавливаем protoc и необходимые инструменты
RUN apk add --no-cache protoc protobuf-dev

WORKDIR /app

# Копируем go mod файлы
COPY go.mod go.sum ./
RUN go mod download

# Копируем ТОЛЬКО proto файлы (для кеширования слоя генерации)
COPY proto/menu.proto ./proto/menu.proto

# Устанавливаем protoc генераторы
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@latest && \
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# Генерируем proto код (этот слой закешируется, если proto не менялись)
RUN mkdir -p internal/pb && \
    protoc --go_out=. --go_opt=paths=source_relative \
    --go-grpc_out=. --go-grpc_opt=paths=source_relative \
    proto/menu.proto && \
    mv proto/*.pb.go internal/pb/ 2>/dev/null || true

# Копируем остальной исходный код (после генерации proto)
COPY . .

# Собираем приложение
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/bin/menu-service ./cmd/server

# Финальный образ
FROM alpine:latest

RUN apk --no-cache add ca-certificates tzdata
WORKDIR /root/

COPY --from=builder /app/bin/menu-service .

EXPOSE 8083 50054

CMD ["./menu-service"]

