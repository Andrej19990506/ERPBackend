# Скрипт для генерации Go кода из .proto файлов
# Использует Docker для генерации

$protoDir = "proto"
$outputDir = "internal/pb"

Write-Host "🔧 Генерация Go кода из .proto файлов..." -ForegroundColor Cyan

# Создаем директорию для выходных файлов
if (-not (Test-Path $outputDir)) {
    New-Item -ItemType Directory -Path $outputDir -Force | Out-Null
}

# Проверяем наличие proto файлов
if (-not (Test-Path "$protoDir/organization.proto")) {
    Write-Host "❌ Файл $protoDir/organization.proto не найден!" -ForegroundColor Red
    exit 1
}

Write-Host "📦 Генерация organization.proto..." -ForegroundColor Yellow

# Используем Docker для генерации proto файлов
docker run --rm `
    -v "${PWD}:/workspace" `
    -w /workspace `
    -e "GO_OUT=/workspace/internal/pb" `
    golang:1.24-alpine sh -c "
        apk add --no-cache protoc protobuf-dev git &&
        go install google.golang.org/protobuf/cmd/protoc-gen-go@latest &&
        go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest &&
        mkdir -p /workspace/internal/pb &&
        protoc --go_out=/workspace/internal/pb --go_opt=paths=source_relative `
        --go-grpc_out=/workspace/internal/pb --go-grpc_opt=paths=source_relative `
        --proto_path=/workspace/proto `
        /workspace/proto/organization.proto
    "

if ($LASTEXITCODE -eq 0) {
    Write-Host "✅ Генерация завершена!" -ForegroundColor Green
    Write-Host "📁 Файлы созданы в: $outputDir" -ForegroundColor Cyan
} else {
    Write-Host "❌ Ошибка при генерации proto файлов!" -ForegroundColor Red
    exit 1
}
