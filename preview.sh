#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
export CLANG_MODULE_CACHE_PATH="$PWD/build/swift-cache"
out="$PWD/build/Preview.app"
mkdir -p "$out"
cp -R build/Crusal.app/Contents "$out/"
swiftc -D QA -parse-as-library cmd/Crusal.swift cmd/Updates.swift cmd/Preview.swift -o "$out/Contents/MacOS/Crusal"
codesign --force --sign - "$out"
qa=$(mktemp -d)
support="Library/Application Support"
mkdir -p "$qa/$support"
mkdir -p "$qa/$support/orraah"
printf '%s\n' '[{"name":"zod"},{"name":"nus"},{"name":"marzod"}]' > "$qa/$support/orraah/orraah_ships.json"
CRUSAL_REGISTRY_ONLY=1 HOME="$qa" "$out/Contents/MacOS/Crusal"
