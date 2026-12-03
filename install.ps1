# kbu installer for Windows
# Usage: irm https://raw.githubusercontent.com/vulcanshen/kbu/main/install.ps1 | iex

$ErrorActionPreference = "Stop"

$repo = "vulcanshen/kbu"
$installDir = "$env:LOCALAPPDATA\kbu"

# Detect architecture
$arch = if ([Environment]::Is64BitOperatingSystem) {
    if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
} else {
    Write-Host "Error: 32-bit systems are not supported." -ForegroundColor Red
    exit 1
}

# Get latest release tag: where github.com/$repo/releases/latest leads, the
# redirect not followed, never a pre-release (as install.sh). Not GitHub's
# API: to a network not signed in it answers 60 times an hour, then says 403.
Write-Host "Fetching latest release..." -ForegroundColor Cyan
Add-Type -AssemblyName System.Net.Http
$handler = New-Object System.Net.Http.HttpClientHandler
$handler.AllowAutoRedirect = $false
$client = New-Object System.Net.Http.HttpClient($handler)
try {
    $location = $client.GetAsync("https://github.com/$repo/releases/latest").Result.Headers.Location
} catch {
    $location = $null
} finally {
    $client.Dispose()
}
if (-not $location -or "$location" -notmatch "/releases/tag/(v?([^/]+))$") {
    Write-Host "Error: Cannot find the latest release of $repo on GitHub." -ForegroundColor Red
    Write-Host "Check your connection, or download it from https://github.com/$repo/releases" -ForegroundColor Yellow
    exit 1
}
$tag = $Matches[1]
$version = $Matches[2]
Write-Host "Latest version: $version"

# Download
$fileName = "kbu_${version}_windows_${arch}.zip"
$downloadUrl = "https://github.com/$repo/releases/download/$tag/$fileName"
$tempFile = Join-Path $env:TEMP $fileName

Write-Host "Downloading $fileName..." -ForegroundColor Cyan
Invoke-WebRequest -Uri $downloadUrl -OutFile $tempFile -UseBasicParsing

# Extract
if (Test-Path $installDir) {
    try {
        Remove-Item $installDir -Recurse -Force -ErrorAction Stop
    } catch {
        Write-Host ""
        Write-Host "Error: Cannot update kbu — the file is in use." -ForegroundColor Red
        Write-Host "Please close kbu first, then run this installer again." -ForegroundColor Yellow
        Remove-Item $tempFile -ErrorAction SilentlyContinue
        exit 1
    }
}
New-Item -ItemType Directory -Path $installDir -Force | Out-Null
Expand-Archive -Path $tempFile -DestinationPath $installDir -Force
Remove-Item $tempFile

# Add to PATH if not already there
$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if ($userPath -notlike "*$installDir*") {
    [Environment]::SetEnvironmentVariable("Path", "$userPath;$installDir", "User")
    Write-Host "Added $installDir to PATH." -ForegroundColor Green
    Write-Host "Please restart your terminal for PATH changes to take effect." -ForegroundColor Yellow
} else {
    Write-Host "$installDir is already in PATH." -ForegroundColor Green
}

Write-Host ""
Write-Host "kbu $version installed successfully!" -ForegroundColor Green
Write-Host "Run 'kbu version' to verify." -ForegroundColor Cyan
