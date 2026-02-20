FROM golang:1.24-alpine AS builder

WORKDIR /app

# Устанавливаем protoc и необходимые инструменты
RUN apk add --no-cache protoc protobuf-dev

# Копируем go mod файлы procurement-service
COPY procurement-service/go.mod procurement-service/go.sum ./
RUN go mod download

# Копируем proto файл из proto-registry
COPY server/proto-registry/nomenclature/v1/nomenclature/nomenclature.proto ./proto/nomenclature.proto

# Устанавливаем protoc генераторы
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@latest && \
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# Генерируем proto код напрямую в internal/pb
RUN mkdir -p internal/pb && \
    protoc --go_out=internal/pb --go_opt=paths=source_relative \
    --go-grpc_out=internal/pb --go-grpc_opt=paths=source_relative \
    --proto_path=proto \
    proto/nomenclature.proto

# Копируем остальной исходный код procurement-service
COPY procurement-service/ .

# Собираем приложение
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/bin/procurement-service ./cmd/server

# Финальный образ
FROM alpine:latest

RUN apk --no-cache add ca-certificates tzdata
WORKDIR /root/

COPY --from=builder /app/bin/procurement-service .

EXPOSE 8084

CMD ["./procurement-service"]

