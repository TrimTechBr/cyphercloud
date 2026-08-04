#!/usr/bin/env bash
# Runs the web frontend's test suite.
set -euo pipefail

echo "🧪 Running web tests..."
(cd web && pnpm install && pnpm test)
