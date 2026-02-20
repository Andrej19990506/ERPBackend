# Script to install Atlas
Write-Host "=== ATLAS INSTALLATION ===" -ForegroundColor Cyan
Write-Host ""

# Check if already installed
$atlas = Get-Command atlas -ErrorAction SilentlyContinue
if ($atlas) {
    Write-Host "✅ Atlas already installed: $($atlas.Source)" -ForegroundColor Green
    atlas version
    exit 0
}

Write-Host "Atlas not found. Installation options:" -ForegroundColor Yellow
Write-Host ""

# Option 1: Download binary
Write-Host "Option 1: Download binary (recommended)" -ForegroundColor Cyan
$atlasUrl = "https://release.ariga.io/atlas/atlas-windows-amd64-latest.exe"
$atlasExe = "$PSScriptRoot\..\atlas.exe"

Write-Host "Downloading from: $atlasUrl" -ForegroundColor Gray
try {
    Invoke-WebRequest -Uri $atlasUrl -OutFile $atlasExe -ErrorAction Stop
    Write-Host "✅ Atlas downloaded to: $atlasExe" -ForegroundColor Green
    
    # Test it
    Write-Host "Testing..." -ForegroundColor Yellow
    & $atlasExe version
    
    Write-Host ""
    Write-Host "✅ Installation complete!" -ForegroundColor Green
    Write-Host "You can use: .\atlas.exe [command]" -ForegroundColor Yellow
    Write-Host "Or add to PATH for global access" -ForegroundColor Yellow
    
} catch {
    Write-Host "❌ Download failed: $_" -ForegroundColor Red
    Write-Host ""
    Write-Host "Manual installation:" -ForegroundColor Yellow
    Write-Host "1. Download: $atlasUrl" -ForegroundColor White
    Write-Host "2. Save as: atlas.exe" -ForegroundColor White
    Write-Host "3. Place in project root or add to PATH" -ForegroundColor White
}

