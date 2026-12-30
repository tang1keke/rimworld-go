#!/usr/bin/env bash
# run.sh <old repository> <old revision:directory> <scene>
# Plays a scene of ../*.go on the old core, on the test host, into ../../testdata/<scene>_old.txt.
set -euo pipefail
old=$1 rev=$2 scene=$3
here=$(cd "$(dirname "$0")" && pwd); root=$(git -C "$here" rev-parse --show-toplevel)
to=$here/../../testdata/${scene}_old.txt
trap 'rm -rf "$here/.tree" "$to.new"' EXIT
mkdir -p "$here/.tree"
git -C "$old" archive "$rev" go.mod go.sum internal pkg | tar x -C "$here/.tree" --exclude='*_test.go' --exclude='testdata'
mkdir -p "$here/.tree/internal/scene" "$here/.tree/cmd/scene"
cp "$here"/../*.go "$here/.tree/internal/scene/"
rm "$here/.tree/internal/scene/random.go" # reads through accessors that the old core has not got
cp "$here/main.go.txt" "$here/.tree/cmd/scene/main.go"
RGO_LANE=${RGO_LANE:-spark} RGO_PATHS="${here#"$root"/}" "${RGO_RUN:-$HOME/.local/share/rgo-tools/rgo-run}" "$root" "cd '${here#"$root"/}/.tree' && go run ./cmd/scene $scene" > "$to.new"
mv "$to.new" "$to"
