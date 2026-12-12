#!/bin/bash
set -euo pipefail

if [[ $# != 2 || ! -f "$1" || ! -x "$1" || "$2" != *.app ]]; then
    echo "使い方: $0 path/to/decide path/to/Decide.app" >&2
    exit 2
fi

src="$(cd "$(dirname "$0")" && pwd)"
app="$2"
swift build --package-path "$src" -c release --product Decide
bin="$(swift build --package-path "$src" -c release --show-bin-path)"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Helpers"
cp "$src/Info.plist" "$app/Contents/"
cp "$bin/Decide" "$app/Contents/MacOS/Decide"
cp "$1" "$app/Contents/Helpers/decide"
codesign --force --sign - "$app/Contents/Helpers/decide"
codesign --force --sign - "$app"
codesign --verify --deep --strict "$app"
