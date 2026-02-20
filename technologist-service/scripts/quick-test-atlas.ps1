# Quick test script - проверяет только конфигурацию без установки
Write-Host "=== QUICK ATLAS TEST ===" -ForegroundColor Cyan
Write-Host ""

# Проверка конфигурации
Write-Host "1. Checking atlas.hcl..." -ForegroundColor Yellow
if (Test-Path "atlas.hcl") {
    Write-Host "   OK: atlas.hcl exists" -ForegroundColor Green
    $content = Get-Content "atlas.hcl" -Raw
    if ($content -match "external_schema.*gorm") {
        Write-Host "   OK: GORM provider configured" -ForegroundColor Green
    }
} else {
    Write-Host "   ERROR: atlas.hcl not found" -ForegroundColor Red
    exit 1
}

Write-Host ""

# Проверка моделей
Write-Host "2. Checking models..." -ForegroundColor Yellow
$models = Get-ChildItem internal\models\*.go -ErrorAction SilentlyContinue
Write-Host "   Found: $($models.Count) model files" -ForegroundColor Green

Write-Host ""

# Проверка компиляции
Write-Host "3. Testing model compilation..." -ForegroundColor Yellow
go build ./internal/models 2>&1 | Out-Null
if ($LASTEXITCODE -eq 0) {
    Write-Host "   OK: Models compile successfully" -ForegroundColor Green
} else {
    Write-Host "   ERROR: Models don't compile" -ForegroundColor Red
    go build ./internal/models
    exit 1
}

Write-Host ""

# Проверка зависимостей
Write-Host "4. Checking dependencies..." -ForegroundColor Yellow
$goMod = Get-Content "go.mod" -Raw
if ($goMod -match "atlas-provider-gorm") {
    Write-Host "   OK: atlas-provider-gorm in go.mod" -ForegroundColor Green
} else {
    Write-Host "   WARNING: atlas-provider-gorm not in go.mod" -ForegroundColor Yellow
    Write-Host "   Run: go get ariga.io/atlas-provider-gorm" -ForegroundColor Gray
}

Write-Host ""

Write-Host "=== SUMMARY ===" -ForegroundColor Cyan
Write-Host "Configuration: OK" -ForegroundColor Green
Write-Host "Models: OK ($($models.Count) files)" -ForegroundColor Green
Write-Host ""
Write-Host "To use Atlas:" -ForegroundColor Yellow
Write-Host "1. Install Atlas: choco install atlas" -ForegroundColor White
Write-Host "2. Or download: https://release.ariga.io/atlas/latest" -ForegroundColor White
Write-Host "3. Then run: .\scripts\migrate.ps1 new" -ForegroundColor White
Write-Host ""

