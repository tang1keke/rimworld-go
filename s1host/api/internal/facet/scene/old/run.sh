#!/usr/bin/env bash
# run.sh <old repository> <old revision:directory> [stock|kinds] > ../../testdata/<scene>_old.txt
# Plays the scenes on the old core, on the test host.
set -euo pipefail
old=$1 rev=$2 scene=${3:-stock}
here=$(cd "$(dirname "$0")" && pwd); root=$(git -C "$here" rev-parse --show-toplevel)
trap 'rm -rf "$here/.tree"' EXIT
mkdir -p "$here/.tree"
git -C "$old" archive "$rev" go.mod go.sum internal pkg | tar x -C "$here/.tree" --exclude='*_test.go' --exclude='testdata'
mkdir -p "$here/.tree/internal/scene" "$here/.tree/cmd/scene"
cp "$here/../stock.go" "$here/../kinds.go" "$here/.tree/internal/scene/"
cp "$here/main.go.txt" "$here/.tree/cmd/scene/main.go"
RGO_LANE=${RGO_LANE:-spark} RGO_PATHS="${here#"$root"/}" "${RGO_RUN:-$HOME/.local/share/rgo-tools/rgo-run}" "$root" "cd '${here#"$root"/}/.tree' && go run ./cmd/scene $scene"
