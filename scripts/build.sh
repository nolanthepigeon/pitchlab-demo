#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

echo "[1/4] Building minified frontend bundle (no source maps)..."
node tools/build-deploy.mjs

echo "[2/4] Syncing production frontend assets into internal/web/dist_prod..."
mkdir -p internal/web/dist_prod
find internal/web/dist_prod -mindepth 1 ! -name '.keep' -exec rm -rf {} +
cp -r .deploy/* internal/web/dist_prod/

mkdir -p build

echo "[3/4] Compiling Linux and Windows amd64 binaries..."
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o build/pitchlab-server-linux-amd64 ./cmd/server

CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o build/pitchlab-server-windows-amd64.exe ./cmd/server
echo "[4/4] Packaging binaries, deployment templates and operator docs..."
go run ./scripts

ls -lh build/
