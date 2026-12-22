#!/bin/sh
# Takes the pictures in docs/img with the real screens, a copy of the app's
# config folder and a pretend PC (-fake). Run from layers/:  make screenshots
# SPDX-License-Identifier: GPL-3.0-or-later
set -eu
cd "$(dirname "$0")/.."
export GOTOOLCHAIN="${GOTOOLCHAIN:-local}"
build=build/shots
rm -rf "$build"
mkdir -p "$build" docs/img
(cd ui && CGO_ENABLED=0 go build -o "../$build/moonlight-ui" .)

# shot NAME PAIRED KEYS: start from a fresh copy of the shipped config, press KEYS,
# keep the last picture
shot() {
    name=$1 paired=$2 keys=$3
    app=$build/app-$name
    mkdir -p "$app"
    cp -r ../moonlight/config "$app/config"
    [ "$paired" = yes ] && touch "$app/config/pairdone"
    "$build/moonlight-ui" -dir "$app" -cmdfile "$build/cmd-$name" -fake -png "$build/png-$name" -keys "$keys"
    n=0
    if [ -n "$keys" ]; then n=$(printf '%s' "$keys" | tr ',' '\n' | grep -c .); fi
    cp "$build/png-$name/$(printf 'frame-%03d.png' $((n + 1)))" "docs/img/$name.png"
    echo "docs/img/$name.png"
}

shot menu    yes ""
shot pairing no  "a"
shot apps    yes "down,a"
shot video   yes "down,down,down,down,down,a"
shot layers  yes "down,down,down,down,down,down,a"
