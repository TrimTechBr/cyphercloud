#!/usr/bin/env bash
# Runs the just-built cyphercloud binary's web interface. Assumes `build` already ran.
set -euo pipefail

BINARY_NAME="${BINARY_NAME:-cyphercloud}"

"./dist/${BINARY_NAME}" web
