# Build stage
FROM golang:1.24-alpine AS builder

WORKDIR /app

# Install dependencies for proto generation
RUN apk add --no-cache protoc protobuf-dev git

# Install proto plugins
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@latest && \
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy proto files and generate
COPY proto/ ./proto/
RUN mkdir -p internal/pb && \
    protoc --go_out=internal/pb --go_opt=paths=source_relative \
    --go-grpc_out=internal/pb --go-grpc_opt=paths=source_relative \
    --proto_path=proto \
    proto/slot.proto

# Copy source code
COPY . .

# Build
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/bin/slot-service ./cmd/server

# Final stage
FROM alpine:latest

RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app

COPY --from=builder /app/bin/slot-service .

EXPOSE 8091 50060

CMD ["./slot-service"]

