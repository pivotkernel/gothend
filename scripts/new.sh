#!/usr/bin/env bash
# Compatibility wrapper; prefer `gothend new`.
#   scripts/new.sh ../billing github.com/acme/billing [--grpc --postgres]
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
dir="$1"; module="$2"; shift 2
exec go run "$root/cmd/gothend" new "$dir" --module "$module" --replace "$root" "$@"
