#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p dist

GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/tunbox-windows-amd64.exe ./cmd/tunbox
GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/tunbox-linux-amd64       ./cmd/tunbox
GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/tunbox-macos-arm64       ./cmd/tunbox

echo "[MREIGUEL] El binaires el koll 7adhrin fi dist/"
ls -lh dist/
