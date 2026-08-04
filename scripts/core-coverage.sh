#!/usr/bin/env bash
# Enforces a minimum test coverage floor (CORE_COVERAGE_MIN, default 80.0) for pkg/core.
set -euo pipefail

CORE_COVERAGE_MIN="${CORE_COVERAGE_MIN:-80.0}"

echo "🧪 Checking pkg/core coverage..."
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT

go test ./pkg/core -covermode=atomic -coverprofile="$tmp"
total=$(go tool cover -func="$tmp" | awk '/^total:/ {gsub("%", "", $3); print $3}')

awk -v total="$total" -v min="$CORE_COVERAGE_MIN" 'BEGIN {
	if (total + 0 < min + 0) {
		printf("pkg/core coverage %.1f%% is below %.1f%%\n", total, min);
		exit 1;
	}
	printf("pkg/core coverage %.1f%% meets %.1f%% floor\n", total, min);
}'
