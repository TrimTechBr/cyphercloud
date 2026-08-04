# Generates an HTML test coverage report for the whole module at .coverage/coverage.html.
$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

New-Item -ItemType Directory -Path ".coverage" -Force | Out-Null
Write-Host "Generating coverage report for cmd/cyphercloud..."
go test ./... -coverprofile=".coverage/coverage.out"
if ($LASTEXITCODE -ne 0) { throw "go test failed" }

go tool cover -func=".coverage/coverage.out" | ForEach-Object { Write-Host "   $_" }
go tool cover -html=".coverage/coverage.out" -o ".coverage/coverage.html"
Write-Host "Coverage report generated at ./.coverage/coverage.html"
