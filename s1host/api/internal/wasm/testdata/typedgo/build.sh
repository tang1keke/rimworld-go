#!/bin/sh
set -eu
HERE=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
TOOLS=/tmp/rgo-w9/tools
if test "$#" -gt 0; then TOOLS="$1"; fi
TINYGOROOT="$TOOLS/tinygo"
export TINYGOROOT
PATH="$TINYGOROOT/bin:$PATH"
export PATH
LD_LIBRARY_PATH="/nix/store/4zmr3iw5s719y5zz7h2dnym67x2i6n23-ncurses-6.6/lib"
export LD_LIBRARY_PATH
for variant in spawn spawn_alt stock wall message message_alt trap mod; do
  tinygo build -target=wasm-unknown -buildmode=c-shared -opt=2 -scheduler=none \
    "-tags=typed_$variant" -o "$HERE/$variant.wasm" "$HERE/guest"
done
