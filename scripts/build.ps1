# Builds the Windows executable into dist\2a-mikrotik-manager.exe
$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")
New-Item -ItemType Directory -Force -Path dist | Out-Null
Write-Host "==> tests"
go test ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Write-Host "==> building windows/amd64"
$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"
go build -trimpath -ldflags "-s -w" -o dist\2a-mikrotik-manager.exe .
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Get-ChildItem dist
