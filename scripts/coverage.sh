#!/usr/bin/env bash
# Generates an HTML test coverage report for the whole module at .coverage/coverage.html.
set -euo pipefail

mkdir -p .coverage
echo "🧪 Generating coverage report for cmd/cyphercloud..."
go test ./... -coverprofile=.coverage/coverage.out
go tool cover -func=.coverage/coverage.out | sed 's/^/   /g'
go tool cover -html=.coverage/coverage.out -o .coverage/coverage.html
echo "🌎 Coverage report generated at ./.coverage/coverage.html"
