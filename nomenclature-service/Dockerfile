FROM golang:1.24-alpine AS builder

WORKDIR /app

# Устанавливаем protoc и необходимые инструменты
RUN apk add --no-cache protoc protobuf-dev

# Копируем go mod файлы
COPY go.mod go.sum ./
RUN go mod download

# Копируем ТОЛЬКО proto файлы (для кеширования слоя генерации)
COPY internal/proto/ ./internal/proto/

# Устанавливаем protoc генераторы
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@latest && \
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# Генерируем proto код (этот слой закешируется, если proto не менялись)
RUN mkdir -p internal/pb && \
    protoc --go_out=. --go_opt=paths=source_relative \
    --go-grpc_out=. --go-grpc_opt=paths=source_relative \
    internal/proto/nomenclature.proto internal/proto/auth.proto && \
    mv internal/proto/*.pb.go internal/pb/ 2>/dev/null || true

# Копируем остальной исходный код (после генерации proto)
COPY . .

# Собираем приложение
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/bin/nomenclature-service ./cmd/server

# Финальный образ
FROM alpine:latest

RUN apk --no-cache add ca-certificates tzdata
WORKDIR /root/

COPY --from=builder /app/bin/nomenclature-service .

EXPOSE 8085 50055

CMD ["./nomenclature-service"]

