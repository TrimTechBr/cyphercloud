#!/usr/bin/env bash
# Cross-compiles the cyphercloud binary for every TARGET_KERNELS x TARGET_ARCHS combination,
# placing each one at dist/${BINARY_NAME}-<kernel>-<arch>[.exe].
set -euo pipefail

BINARY_NAME="${BINARY_NAME:-cyphercloud}"
VERSION="${VERSION:-dev}"
TARGET_KERNELS="${TARGET_KERNELS:-darwin linux windows}"
TARGET_ARCHS="${TARGET_ARCHS:-amd64 arm64}"

echo "👷 Building ${BINARY_NAME}..."
mkdir -p dist/

for kernel in $TARGET_KERNELS; do
	for arch in $TARGET_ARCHS; do
		echo "   - $kernel/$arch"
		out="${BINARY_NAME}"
		suffix=""
		if [ "$kernel" = "windows" ]; then
			out="${BINARY_NAME}.exe"
			suffix=".exe"
		fi
		(cd cmd/cyphercloud && GOOS="$kernel" GOARCH="$arch" go build -o "$out" -ldflags "-X main.Version=${VERSION}")
		mv "cmd/cyphercloud/${out}" "dist/${BINARY_NAME}-${kernel}-${arch}${suffix}"
	done
done

echo "🎉 Done!"
