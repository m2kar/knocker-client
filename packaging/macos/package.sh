#!/bin/sh
set -eu

tag=${1:?missing release tag}
arch=${2:?missing Go architecture}
work=$(mktemp -d "${RUNNER_TEMP:-/tmp}/knocker-macos.XXXXXX")
trap 'rm -rf "$work"' 0
mkdir -p dist "$work/AppIcon.iconset" "$work/stage"
build=Knocker\ Client.app
app=$work/stage/$build
iconset=$work/AppIcon.iconset
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"

python3 packaging/macos/icon.py > "$work/icon.svg"
for size in 16 32 128 256 512; do
    rsvg-convert -w "$size" -h "$size" "$work/icon.svg" -o "$iconset/icon_${size}x${size}.png"
    retina=$((size * 2))
    rsvg-convert -w "$retina" -h "$retina" "$work/icon.svg" -o "$iconset/icon_${size}x${size}@2x.png"
done
icon=$app/Contents/Resources/AppIcon.icns
iconutil -c icns "$iconset" -o "$icon"

install -m 0755 packaging/macos/KnockerLauncher "$app/Contents/MacOS/KnockerLauncher"
install -m 0644 packaging/macos/Info.plist "$app/Contents/Info.plist"
plutil -replace CFBundleShortVersionString -string "${tag#v}" "$app/Contents/Info.plist"
plutil -replace CFBundleVersion -string "${tag#v}" "$app/Contents/Info.plist"
plutil -lint "$app/Contents/Info.plist"
CGO_ENABLED=0 GOOS=darwin GOARCH="$arch" go build -trimpath -ldflags="-s -w -X main.version=$tag" -o "$app/Contents/MacOS/knocker-client" .
sh -n "$app/Contents/MacOS/KnockerLauncher"
codesign --force --deep --sign - "$app"
codesign --verify --deep --strict "$app"

dmg=$(pwd -P)/dist/knocker-client-darwin-$arch.dmg
if ! create-dmg --volname 'Knocker Client' --volicon "$icon" \
    --window-size 580 360 --icon-size 100 --icon "$build" 145 170 \
    --hide-extension "$build" --app-drop-link 435 170 "$dmg" "$work/stage"; then
    rm -f "$dmg" "$work/stage/Applications"
    ln -s /Applications "$work/stage/Applications"
    hdiutil create -volname 'Knocker Client' -srcfolder "$work/stage" -format UDZO "$dmg"
fi
hdiutil verify "$dmg"
