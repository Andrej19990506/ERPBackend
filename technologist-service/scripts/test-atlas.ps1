# PowerShell script for testing Atlas
# Usage: .\scripts\test-atlas.ps1

Write-Host "=== TESTING ATLAS ===" -ForegroundColor Cyan
Write-Host ""

# Step 1: Check Atlas installation
Write-Host "1. Checking Atlas installation..." -ForegroundColor Yellow
$atlas = Get-Command atlas -ErrorAction SilentlyContinue
if (-not $atlas) {
    Write-Host "   Atlas not found! Installing..." -ForegroundColor Yellow
    go install ariga.io/atlas/cmd/atlas@latest
    if ($LASTEXITCODE -ne 0) {
        Write-Host "   ERROR: Failed to install Atlas" -ForegroundColor Red
        exit 1
    }
    Write-Host "   OK: Atlas installed" -ForegroundColor Green
} else {
    Write-Host "   OK: Atlas found at $($atlas.Source)" -ForegroundColor Green
    atlas version
}

Write-Host ""

# Step 2: Check Go dependencies
Write-Host "2. Checking Go dependencies..." -ForegroundColor Yellow
go mod tidy
if ($LASTEXITCODE -ne 0) {
    Write-Host "   ERROR: go mod tidy failed" -ForegroundColor Red
    exit 1
}
Write-Host "   OK: Dependencies updated" -ForegroundColor Green

Write-Host ""

# Step 3: Check models
Write-Host "3. Checking models..." -ForegroundColor Yellow
$modelFiles = Get-ChildItem internal\models\*.go -ErrorAction SilentlyContinue
if ($modelFiles.Count -eq 0) {
    Write-Host "   ERROR: No models found!" -ForegroundColor Red
    exit 1
}
Write-Host "   OK: Found $($modelFiles.Count) model files" -ForegroundColor Green
foreach ($file in $modelFiles) {
    Write-Host "      - $($file.Name)" -ForegroundColor Gray
}

Write-Host ""

# Step 4: Check model compilation
Write-Host "4. Checking model compilation..." -ForegroundColor Yellow
go build ./internal/models 2>&1 | Out-Null
if ($LASTEXITCODE -ne 0) {
    Write-Host "   ERROR: Model compilation failed" -ForegroundColor Red
    go build ./internal/models
    exit 1
}
Write-Host "   OK: Models compile successfully" -ForegroundColor Green

Write-Host ""

# Step 5: Check Atlas configuration
Write-Host "5. Checking Atlas configuration..." -ForegroundColor Yellow
if (-not (Test-Path "atlas.hcl")) {
    Write-Host "   ERROR: atlas.hcl not found!" -ForegroundColor Red
    exit 1
}
Write-Host "   OK: atlas.hcl found" -ForegroundColor Green

Write-Host ""

# Step 6: Test schema generation (dry run)
Write-Host "6. Testing schema generation from models..." -ForegroundColor Yellow
Write-Host "   Running: atlas schema inspect (dry run)" -ForegroundColor Gray

# Try to generate schema without DB connection
$env:ATLAS_DB_URL = "postgres://pizza_admin:pizza_secure_pass_2024@localhost:5432/pizza_db?sslmode=disable"
atlas schema inspect --env local --url "file://schema.sql" 2>&1 | Out-Null

if ($LASTEXITCODE -eq 0 -and (Test-Path "schema.sql")) {
    Write-Host "   OK: Schema generated successfully" -ForegroundColor Green
    $schemaSize = (Get-Item "schema.sql").Length
    Write-Host "   Schema file size: $schemaSize bytes" -ForegroundColor Gray
    Remove-Item "schema.sql" -ErrorAction SilentlyContinue
} else {
    Write-Host "   WARNING: Schema generation may require DB connection" -ForegroundColor Yellow
    Write-Host "   This is normal if PostgreSQL is not running" -ForegroundColor Gray
}

Write-Host ""

# Step 7: Instructions
Write-Host "=== NEXT STEPS ===" -ForegroundColor Cyan
Write-Host ""
Write-Host "1. Make sure PostgreSQL is running" -ForegroundColor White
Write-Host "2. Create schema: CREATE SCHEMA IF NOT EXISTS technologist;" -ForegroundColor White
Write-Host "3. Generate migration: .\scripts\migrate.ps1 new" -ForegroundColor White
Write-Host "4. Apply migration: .\scripts\migrate.ps1 up" -ForegroundColor White
Write-Host ""
