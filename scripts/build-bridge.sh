#!/usr/bin/env bash
# Builds the bridge for this machine into bin/, where the plugin looks for it
# while developing: dcmygom.exe on Windows, dcmygom elsewhere. A release ships
# one archive per platform: scripts/package.sh
set -euo pipefail

cd "$(dirname "$0")/.."
mkdir -p bin

name=dcmygom
if [ "$(go env GOOS)" = "windows" ]; then
  name=dcmygom.exe
fi

CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "bin/${name}" ./internal/cmd/dcmygom
echo "built bin/${name} for $(go env GOOS)/$(go env GOARCH)"
