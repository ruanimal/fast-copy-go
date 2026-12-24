#!/usr/bin/env bash
set -euo pipefail

# The macOS build makes an .app bundle for each architecture without a disk
# image, which only macOS can build; release each app as a zip instead.
slug=$(python3 -c 'import json; print(json.load(open("mygo.json"))["slug"])')
version=$(python3 -c 'import json; print(json.load(open("mygo.json"))["version"])')

for arch in amd64 arm64; do
  dir="dist/darwin-$arch"
  shopt -s nullglob
  apps=("$dir"/*.app)
  shopt -u nullglob
  if [ "${#apps[@]}" -ne 1 ]; then
    echo "Expected one .app in $dir, found ${#apps[@]}" >&2
    exit 1
  fi
  name="$slug-$version-darwin-$arch.zip"
  rm -f "$dir/$name"
  ( cd "$dir" && zip -qry "$name" "$(basename "${apps[0]}")" )
  echo "Created $dir/$name"
done
