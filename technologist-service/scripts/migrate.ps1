# PowerShell script для работы с миграциями Atlas
# Usage: .\scripts\migrate.ps1 [command]

param(
    [Parameter(Position=0)]
    [ValidateSet("new", "up", "down", "status", "validate", "sync", "diff")]
    [string]$Command = "status"
)

# Проверка Atlas (локальный или глобальный)
$atlas = Get-Command atlas -ErrorAction SilentlyContinue
$atlasExe = ".\atlas.exe"
if (-not $atlas) {
    if (Test-Path $atlasExe) {
        $atlas = $atlasExe
        Write-Host "Используется локальный Atlas: $atlasExe" -ForegroundColor Gray
    } else {
        Write-Host "❌ Atlas не найден!" -ForegroundColor Red
        Write-Host "Запустите: .\scripts\install-atlas.ps1" -ForegroundColor Yellow
        exit 1
    }
} else {
    $atlas = "atlas"
}

$env = $env:ATLAS_ENV
if (-not $env) {
    $env = "local"
}

Write-Host "Выполнение: atlas migrate $Command --env $env" -ForegroundColor Cyan

switch ($Command) {
    "new" {
        Write-Host "🔧 Генерация новой миграции из моделей..." -ForegroundColor Yellow
        & $atlas migrate diff --env $env --to "file://migrations"
    }
    "up" {
        Write-Host "⬆️ Применение миграций..." -ForegroundColor Yellow
        & $atlas migrate apply --env $env
    }
    "down" {
        Write-Host "⬇️ Откат последней миграции..." -ForegroundColor Yellow
        & $atlas migrate down --env $env 1
    }
    "status" {
        Write-Host "📊 Статус миграций..." -ForegroundColor Yellow
        & $atlas migrate status --env $env
    }
    "validate" {
        Write-Host "✅ Валидация миграций..." -ForegroundColor Yellow
        & $atlas migrate validate --env $env
    }
    "sync" {
        Write-Host "🔄 Синхронизация схемы БД с моделями (без миграций)..." -ForegroundColor Yellow
        & $atlas schema apply --env $env
    }
    "diff" {
        Write-Host "🔍 Просмотр различий между моделями и БД..." -ForegroundColor Yellow
        & $atlas schema diff --env $env
    }
}

