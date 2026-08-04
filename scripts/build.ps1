# Builds the cyphercloud binary and places it at dist/${BinaryName}.exe.
$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

$BinaryName = if ($env:BINARY_NAME) { $env:BINARY_NAME } else { "cyphercloud" }
$Version = if ($env:VERSION) { $env:VERSION } else { "dev" }
$ExeName = "$BinaryName.exe"

Write-Host "Building $BinaryName..."
Push-Location cmd/cyphercloud
try {
    go build -o $ExeName -ldflags "-X main.Version=$Version"
    if ($LASTEXITCODE -ne 0) { throw "go build failed" }
} finally {
    Pop-Location
}

if (!(Test-Path -LiteralPath "dist")) { New-Item -ItemType Directory -Path "dist" | Out-Null }
Move-Item -Force "cmd/cyphercloud/$ExeName" "dist/$ExeName"
