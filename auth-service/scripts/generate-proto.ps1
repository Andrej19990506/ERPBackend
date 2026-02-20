# PowerShell script for generating proto code via Docker
# Same approach as in main server

Write-Host "Generating proto code via Docker..." -ForegroundColor Cyan

$currentDir = Get-Location

# Use golang:alpine image (same as main server)
# Генерируем в internal/pb/ (как в основном сервере)
docker run --rm `
  -v "${currentDir}:/app" `
  -w /app `
  golang:1.24-alpine `
  sh -c "apk add --no-cache protoc protobuf-dev && go install google.golang.org/protobuf/cmd/protoc-gen-go@latest && go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest && protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative internal/proto/auth.proto && mv internal/proto/*.pb.go internal/pb/ 2>/dev/null || true"

if ($LASTEXITCODE -eq 0) {
    Write-Host "Proto generation completed!" -ForegroundColor Green
} else {
    Write-Host "Proto generation failed" -ForegroundColor Red
    exit 1
}

