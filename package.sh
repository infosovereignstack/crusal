#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
version=0.3.0-beta.1
name="Crusal-$version-arm64.zip"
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
  ./build.sh
  app=build/Crusal.app
  test "$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist")" = "${version%%-*}"
  for executable in "$app"/Contents/MacOS/*; do
    test "$(lipo -archs "$executable")" = arm64
    vtool -show-build "$executable" | grep -q 'minos 13\.0$'
  done
  ditto -c -k --keepParent --norsrc "$app" "$name"
  ditto -x -k "$name" check
  codesign --verify --strict --deep check/Crusal.app
  shasum -a 256 "$name" > "$name.sha256"
)
mv "$stage/$name" "$stage/$name.sha256" build/
cat "build/$name.sha256"
