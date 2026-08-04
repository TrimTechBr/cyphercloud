# Cross-compiles the cyphercloud binary for every TARGET_KERNELS x TARGET_ARCHS combination,
# placing each one at dist/${BinaryName}-<kernel>-<arch>[.exe].
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$ErrorActionPreference = "Stop"

$BinaryName = if ($env:BINARY_NAME) { $env:BINARY_NAME } else { "cyphercloud" }
$Version = if ($env:VERSION) { $env:VERSION } else { "dev" }
$Kernels = if ($env:TARGET_KERNELS) { $env:TARGET_KERNELS -split '\s+' } else { @("darwin", "linux", "windows") }
$Archs = if ($env:TARGET_ARCHS) { $env:TARGET_ARCHS -split '\s+' } else { @("amd64", "arm64") }

Write-Host "Building $BinaryName..."
if (!(Test-Path -LiteralPath "dist")) { New-Item -ItemType Directory -Path "dist" | Out-Null }

foreach ($kernel in $Kernels) {
    foreach ($arch in $Archs) {
        Write-Host "   - $kernel/$arch"
        $suffix = if ($kernel -eq "windows") { ".exe" } else { "" }
        $out = "$BinaryName$suffix"

        Push-Location cmd/cyphercloud
        try {
            $env:GOOS = $kernel
            $env:GOARCH = $arch
            go build -o $out -ldflags "-X main.Version=$Version"
            if ($LASTEXITCODE -ne 0) { throw "go build failed for $kernel/$arch" }
        } finally {
            Remove-Item Env:\GOOS -ErrorAction SilentlyContinue
            Remove-Item Env:\GOARCH -ErrorAction SilentlyContinue
            Pop-Location
        }

        Move-Item -Force "cmd/cyphercloud/$out" "dist/$BinaryName-$kernel-$arch$suffix"
    }
}

Write-Host "Done!"
