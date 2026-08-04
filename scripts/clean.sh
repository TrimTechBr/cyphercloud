#!/usr/bin/env bash
# Removes build artifacts and caches.
set -euo pipefail

echo "💧 Cleaning..."
go clean -cache
rm -rf dist/
rm -rf coverage.out
rm -rf .coverage/
