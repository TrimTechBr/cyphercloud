# Removes build artifacts and caches. Also stops any running cyphercloud process, since a
# locked binary in dist/ would otherwise make Remove-Item fail on Windows.
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$ErrorActionPreference = "Stop"

Write-Host "Cleaning..."
$proc = Get-Process -Name "cyphercloud" -ErrorAction SilentlyContinue
if ($proc) { Stop-Process -Name "cyphercloud" -Force -ErrorAction SilentlyContinue }

go clean -cache
if (Test-Path -LiteralPath "dist") { Remove-Item -Recurse -Force "dist" }
if (Test-Path -LiteralPath "coverage.out") { Remove-Item -Force "coverage.out" }
if (Test-Path -LiteralPath ".coverage") { Remove-Item -Recurse -Force ".coverage" }
