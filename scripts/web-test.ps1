# Runs the web frontend's test suite.
$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

Write-Host "Running web tests..."
Push-Location web
try {
    pnpm install
    if ($LASTEXITCODE -ne 0) { throw "pnpm install failed" }
    pnpm test
    if ($LASTEXITCODE -ne 0) { throw "pnpm test failed" }
} finally {
    Pop-Location
}
