# Runs the just-built cyphercloud binary's web interface. Assumes `build` already ran.
$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

$BinaryName = if ($env:BINARY_NAME) { $env:BINARY_NAME } else { "cyphercloud" }

& "./dist/$BinaryName.exe" web
if ($LASTEXITCODE -ne 0) { throw "cyphercloud web exited with code $LASTEXITCODE" }
