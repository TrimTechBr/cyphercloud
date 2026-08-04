#!/usr/bin/env bash
# Builds the cyphercloud binary and places it at dist/${BINARY_NAME}.
set -euo pipefail

BINARY_NAME="${BINARY_NAME:-cyphercloud}"
VERSION="${VERSION:-dev}"

echo "👷 Building ${BINARY_NAME}..."
(cd cmd/cyphercloud && go build -o "${BINARY_NAME}" -ldflags "-X main.Version=${VERSION}")

mkdir -p dist/
mv "cmd/cyphercloud/${BINARY_NAME}" "dist/${BINARY_NAME}"
