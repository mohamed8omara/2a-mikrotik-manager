#!/usr/bin/env bash
# Builds the Windows executable (and a Linux one for testing).
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p dist
echo "==> tests"
go test ./...
echo "==> windows/amd64"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/2a-mikrotik-manager.exe .
echo "==> linux/amd64 (للتجربة على لينكس)"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/2a-mikrotik-manager .
ls -lh dist
