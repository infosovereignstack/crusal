#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
export GOCACHE="${GOCACHE:-$PWD/build/go-cache}"
export CLANG_MODULE_CACHE_PATH="$PWD/build/swift-cache"
out=build/Crusal.app/Contents
mkdir -p "$out/MacOS" "$out/Resources/ui"
MACOSX_DEPLOYMENT_TARGET=13.0 GOARCH=arm64 go build -buildvcs=false -trimpath -o "$out/MacOS/crusal-agent" .
swiftc -target arm64-apple-macosx13.0 -parse-as-library -O cmd/Crusal.swift cmd/Updates.swift -o "$out/MacOS/Crusal"
swift cmd/icon.swift
# Use Apple's small-icon encoding for Finder and the Dock.
/usr/bin/iconutil -c icns -o "$out/Resources/Crusal.icns" build/Crusal.iconset
cp cmd/Info.plist "$out/"
rm -f "$out/Resources/ui/wall.jpg"
cp ui/*.{html,js,css,svg,ttf,txt} "$out/Resources/ui/"
{
  echo "Go standard library"
  goroot=$(go env GOROOT)
  if [ -f "$goroot/LICENSE" ]; then cat "$goroot/LICENSE"; else cat "$goroot/../LICENSE"; fi
  go list -deps -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}} {{.Module.Dir}}{{end}}{{end}}' . | sort -u | while read -r module folder; do
    if [ -n "$module" ]; then
      printf '\n%s\n' "$module"
      cat "$folder/LICENSE"
    fi
  done
} > "$out/Resources/Notices.txt"
codesign --force --sign - "$out/MacOS/crusal-agent"
codesign --force --sign - build/Crusal.app
codesign --verify --strict --deep build/Crusal.app
echo "Built $PWD/build/Crusal.app"
