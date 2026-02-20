# PowerShell script для установки Atlas CLI
# Usage: .\scripts\setup-atlas.ps1

Write-Host "Установка Atlas CLI..." -ForegroundColor Cyan

# Проверка наличия Atlas
$atlas = Get-Command atlas -ErrorAction SilentlyContinue
if ($atlas) {
    Write-Host "✅ Atlas уже установлен: $($atlas.Source)" -ForegroundColor Green
    atlas version
    exit 0
}

Write-Host "Atlas не найден. Варианты установки:" -ForegroundColor Yellow
Write-Host ""
Write-Host "1. Через Chocolatey:" -ForegroundColor Cyan
Write-Host "   choco install atlas" -ForegroundColor White
Write-Host ""
Write-Host "2. Через Scoop:" -ForegroundColor Cyan
Write-Host "   scoop install atlas" -ForegroundColor White
Write-Host ""
Write-Host "3. Ручная установка:" -ForegroundColor Cyan
Write-Host "   Скачайте: https://release.ariga.io/atlas/atlas-windows-amd64-latest.exe" -ForegroundColor White
Write-Host "   Переименуйте в atlas.exe и добавьте в PATH" -ForegroundColor White
Write-Host ""
Write-Host "4. Через Go:" -ForegroundColor Cyan
Write-Host "   go install ariga.io/atlas/cmd/atlas@latest" -ForegroundColor White
Write-Host ""

$install = Read-Host "Установить через Go? (y/n)"
if ($install -eq "y" -or $install -eq "Y") {
    Write-Host "Установка через Go..." -ForegroundColor Yellow
    go install ariga.io/atlas/cmd/atlas@latest
    
    $goBin = (go env GOPATH) + "\bin"
    if (Test-Path "$goBin\atlas.exe") {
        Write-Host "✅ Atlas установлен в $goBin\atlas.exe" -ForegroundColor Green
        Write-Host "Добавьте $goBin в PATH или используйте полный путь" -ForegroundColor Yellow
        atlas version
    } else {
        Write-Host "❌ Установка не удалась" -ForegroundColor Red
    }
}

