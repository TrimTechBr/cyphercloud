# Builds the web frontend and embeds it into cmd/cyphercloud/web (picked up by //go:embed).
$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

Write-Host "Building web interface..."
Push-Location web
try {
    pnpm install
    if ($LASTEXITCODE -ne 0) { throw "pnpm install failed" }
    pnpm run build
    if ($LASTEXITCODE -ne 0) { throw "pnpm run build failed" }
} finally {
    Pop-Location
}

Write-Host "Copying web artifacts..."
if (Test-Path -LiteralPath "cmd/cyphercloud/web") { Remove-Item -Recurse -Force "cmd/cyphercloud/web" }
Copy-Item -Recurse -Force "web/dist" "cmd/cyphercloud/web"
