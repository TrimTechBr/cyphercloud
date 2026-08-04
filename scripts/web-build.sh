#!/usr/bin/env bash
# Builds the web frontend and embeds it into cmd/cyphercloud/web (picked up by //go:embed).
set -euo pipefail

echo "🌐 Building web interface..."
(cd web && pnpm install && pnpm run build)

echo "📦 Copying web artifacts..."
rm -rf cmd/cyphercloud/web
cp -r web/dist cmd/cyphercloud/web
