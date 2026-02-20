# PowerShell script для генерации proto кода
# Usage: .\scripts\generate-proto.ps1

Write-Host "Generating proto code..." -ForegroundColor Cyan

# Проверка protoc
$protoc = Get-Command protoc -ErrorAction SilentlyContinue
if (-not $protoc) {
    Write-Host "ERROR: protoc not found!" -ForegroundColor Red
    Write-Host "Install protoc: https://grpc.io/docs/protoc-installation/" -ForegroundColor Yellow
    exit 1
}

# Установка генераторов Go
Write-Host "Installing Go protoc generators..." -ForegroundColor Yellow
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# Создание директории для сгенерированного кода
New-Item -ItemType Directory -Path "internal\pb" -Force | Out-Null

# Генерация кода для recipe.proto
Write-Host "Generating code from recipe.proto..." -ForegroundColor Yellow
protoc --go_out=. --go_opt=paths=source_relative `
    --go-grpc_out=. --go-grpc_opt=paths=source_relative `
    proto/recipe/recipe.proto

# Перемещение сгенерированных файлов recipe
if (Test-Path "proto\recipe\*.pb.go") {
    Move-Item -Path "proto\recipe\*.pb.go" -Destination "internal\pb\" -Force
}

# Генерация кода для auth.proto
Write-Host "Generating code from auth.proto..." -ForegroundColor Yellow
protoc --go_out=. --go_opt=paths=source_relative `
    --go-grpc_out=. --go-grpc_opt=paths=source_relative `
    proto/auth.proto

# Перемещение сгенерированных файлов auth
if (Test-Path "proto\*.pb.go") {
    Move-Item -Path "proto\*.pb.go" -Destination "internal\pb\" -Force
}

Write-Host "Proto code generated successfully!" -ForegroundColor Green

