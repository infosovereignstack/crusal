#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
version=$(plutil -extract CFBundleShortVersionString raw cmd/Info.plist)
export DMGBUILD="${DMGBUILD:-$PWD/build/dmg-tools/bin/dmgbuild}"
if [[ ! -x "$DMGBUILD" ]]; then
  echo "Install dmgbuild as described in README.md" >&2
  exit 1
fi
name="Crusal-$version-arm64.dmg"
if [[ -n "$(git status --porcelain)" ]]; then
  echo "Commit or set aside source changes before packaging." >&2
  exit 1
fi
mkdir -p build
stage=$(mktemp -d "$PWD/build/release.XXXXXXXX")
git archive HEAD | tar -xf - -C "$stage"
export GOCACHE="${GOCACHE:-$PWD/build/go-cache}"
(
  cd "$stage"
  export CLANG_MODULE_CACHE_PATH="$PWD/build/swift-cache"
  ./build.sh
  app=build/Crusal.app
  test "$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist")" = "${version%%-*}"
  for executable in "$app"/Contents/MacOS/*; do
    test "$(lipo -archs "$executable")" = arm64
    vtool -show-build "$executable" | grep -q 'minos 13\.0$'
  done
  "$DMGBUILD" -s cmd/dmg.py "Install Crusal" "$name"
  hdiutil verify "$name"
  mount="$stage/check"
  mkdir "$mount"
  hdiutil attach -readonly -nobrowse -noautoopen -mountpoint "$mount" "$name"
  trap 'hdiutil detach "$mount"' EXIT
  test "$(readlink "$mount/Applications")" = /Applications
  test -f "$mount/.DS_Store"
  codesign --verify --strict --deep "$mount/Crusal.app"
  diff -r "$app/Contents" "$mount/Crusal.app/Contents"
  ditto "$mount/Crusal.app" "$stage/installed/Crusal.app"
  codesign --verify --strict --deep "$stage/installed/Crusal.app"
  swift cmd/CheckIcon.swift "$stage/installed/Crusal.app"
  hdiutil detach "$mount"
  trap - EXIT
  shasum -a 256 "$name" > "$name.sha256"
)
mv "$stage/$name" "$stage/$name.sha256" build/
cat "build/$name.sha256"
