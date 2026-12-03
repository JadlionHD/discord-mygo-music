#!/usr/bin/env bash
# Builds a release archive per platform and architecture into dist/: each holds
# the whole plugin, with that platform's bridge at bin/dcmygom.exe, as index.js
# asks for it. MyGo's installer picks the archive named for the machine it runs on.
set -euo pipefail

cd "$(dirname "$0")/.."
exec go run ./internal/cmd/pack
