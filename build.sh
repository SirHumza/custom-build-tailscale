#!/usr/bin/env bash
# Build the OrbisTunnel PS4 payload (launcher ELF + Go image).
#
# Required:
#   GOROOT            patched Go 1.27.1 tree (see docs/BUILDING.md)
#   PS4_PAYLOAD_SDK   ps4-payload-sdk checkout (toolchain/orbis.sh)
#
# Outputs:
#   dist/orbistunnel.elf   small C launcher loaded by the ELF loader
#   dist/orbistunnel.go    Go PIE image loaded by the launcher at runtime

set -euo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
VERSION="${VERSION:-0.1.0}"
OUT="${OUT:-$ROOT/dist}"

: "${GOROOT:?set GOROOT to the patched Go 1.27.1 tree}"
: "${PS4_PAYLOAD_SDK:?set PS4_PAYLOAD_SDK to your ps4-payload-sdk checkout}"

mkdir -p "$OUT"

echo "==> building Go image ($VERSION)"
(
  cd "$ROOT/orbistunnel"
  env \
    PATH="$GOROOT/bin:$PATH" \
    GOROOT="$GOROOT" \
    GOCACHE="${GOCACHE:-$ROOT/.gocache}" \
    GOPATH="${GOPATH:-$HOME/go}" \
    GOTOOLCHAIN=local \
    GOFLAGS=-mod=mod \
    CGO_ENABLED=0 \
    GOOS=freebsd \
    GOARCH=amd64 \
    "$GOROOT/bin/go" build \
      -buildmode=pie \
      -trimpath \
      -ldflags="-s -w -X main.version=$VERSION" \
      -o "$OUT/orbistunnel.go" \
      .
)

echo "==> building PS4 launcher"
(
  export PATH="/usr/local/opt/llvm/bin:/opt/homebrew/opt/llvm/bin:/usr/local/bin:/usr/bin:/bin:$PATH"
  # orbis.sh sets PS4_PAYLOAD_SDK from its own location and exports CC.
  # shellcheck disable=SC1091
  source "$PS4_PAYLOAD_SDK/toolchain/orbis.sh"
  "$CC" -O2 -Wall -o "$OUT/orbistunnel.elf" \
    "$ROOT/launcher/main.c" \
    "$ROOT/launcher/goload.c" \
    "$ROOT/launcher/report.c"
)

echo "==> done"
ls -l "$OUT/orbistunnel.elf" "$OUT/orbistunnel.go"
