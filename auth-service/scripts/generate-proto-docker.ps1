# PowerShell script for generating proto code via Docker
# Uses lighter golang image with protoc installed

Write-Host "Generating proto code via Docker..." -ForegroundColor Cyan

$currentDir = Get-Location

# Use golang image with protoc (lighter than protoc-all)
docker run --rm `
  -v "${currentDir}:/workspace" `
  -w /workspace `
  golang:1.24-alpine `
  sh -c "apk add --no-cache protobuf protoc-gen-go protoc-gen-go-grpc && protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative proto/auth.proto"

if ($LASTEXITCODE -eq 0) {
    Write-Host "Generation completed!" -ForegroundColor Green
} else {
    Write-Host "Generation failed" -ForegroundColor Red
    exit 1
}
