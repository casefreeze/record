#!/usr/bin/env bash
# Builds the program of the try-it-yourself page into the pages' folder: public/try by default.
# Run it after `go run . -try`, which writes the page itself.
set -euo pipefail
cd "$(dirname "$0")/.."
out=${1:-public}/try
mkdir -p "$out"
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o "$out/try.wasm" ./cmd/try
# The loader that comes with the Go release that built the program.
cp -f "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out/"
