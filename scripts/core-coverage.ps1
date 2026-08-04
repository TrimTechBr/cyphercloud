# Enforces a minimum test coverage floor (CORE_COVERAGE_MIN, default 80.0) for pkg/core.
$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

$CoverageMin = if ($env:CORE_COVERAGE_MIN) { [double]$env:CORE_COVERAGE_MIN } else { 80.0 }

Write-Host "Checking pkg/core coverage..."
$tmp = [System.IO.Path]::GetTempFileName()
try {
    go test ./pkg/core -covermode=atomic -coverprofile=$tmp
    if ($LASTEXITCODE -ne 0) { throw "go test failed" }

    $output = (go tool cover -func=$tmp) -join "`n"
    $match = [regex]::Match($output, 'total:\s*\(statements\)\s*([0-9.]+)%')
    if (-not $match.Success) {
        Write-Host "Unable to determine pkg/core coverage"
        exit 1
    }

    $total = [double]$match.Groups[1].Value
    # Format with the invariant culture, not this machine's locale -- otherwise "80.0" can
    # print as "80,0" on a comma-decimal system, which is confusing in CI logs shared across
    # machines/locales even though the underlying comparison above is always locale-invariant.
    $ic = [System.Globalization.CultureInfo]::InvariantCulture
    $totalStr = $total.ToString("F1", $ic)
    $minStr = $CoverageMin.ToString("F1", $ic)
    if ($total -lt $CoverageMin) {
        Write-Host "pkg/core coverage $totalStr% is below $minStr%"
        exit 1
    }
    Write-Host "pkg/core coverage $totalStr% meets $minStr% floor"
} finally {
    Remove-Item -Force $tmp -ErrorAction SilentlyContinue
}
