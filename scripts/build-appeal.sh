#!/usr/bin/env bash
# Builds the programs of the holder's page into the pages' folder: public/appeal by default.
# Run it after `go run . -appeal`, which writes the page itself. It needs Go and Node.
set -euo pipefail
cd "$(dirname "$0")/.."
out=${1:-public}/appeal
mkdir -p "$out"
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o "$out/appeal.wasm" ./cmd/appeal
# The loader that comes with the Go release that built the program.
cp -f "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out/"
# The wallet's library, in one file.
[ -d wallet/node_modules ] || npm ci --prefix wallet
[[ $out = /* ]] || out=../$out
(cd wallet && npm run build -- --outfile="$out/wallet.js")
