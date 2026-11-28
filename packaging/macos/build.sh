#!/bin/sh
# Builds the macOS installer of chiptales on a Mac with Go and the Xcode
# command line tools (see .github/CONTRIBUTING.md):
#
#   sh packaging/macos/build.sh v1.2.3
#
# It writes dist/chiptales-macos.pkg, which installs
# /Applications/chiptales.app and the command /usr/local/bin/chiptales, and
# dist/chiptales-macos.tar.gz with the program alone. The program
# is a universal binary (Apple silicon and Intel) built with cgo, so it
# reads from card readers through the PCSC framework of macOS.
set -eu

version=${1:-dev}
fv=${version#v}
[ "$fv" = dev ] && fv=0.0.0-dev
num=${fv%%-*} # bundle versions take digits and dots only

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
work=$root/build/macos
rm -rf "$work"
mkdir -p "$work" "$root/dist"
cd "$root"

# Without a deployment target the binary would need the macOS version of the
# build machine.
export MACOSX_DEPLOYMENT_TARGET=12.0
ldflags="-s -w -X github.com/krichle/chiptales/internal/about.version=$version -X github.com/krichle/chiptales/internal/about.commit=${GITHUB_SHA:-}"
CGO_ENABLED=1 GOARCH=arm64 CC="clang -arch arm64" go build -trimpath -ldflags "$ldflags" -o "$work/chiptales-arm64" .
CGO_ENABLED=1 GOARCH=amd64 CC="clang -arch x86_64" go build -trimpath -ldflags "$ldflags" -o "$work/chiptales-amd64" .
lipo -create -output "$work/chiptales" "$work/chiptales-arm64" "$work/chiptales-amd64"
# Apple silicon runs only signed code; an ad-hoc signature is enough.
codesign --force --sign - "$work/chiptales"

app=$work/root/Applications/chiptales.app
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
sed "s/@VERSION@/$num/g" "$here/Info.plist" >"$app/Contents/Info.plist"
cp "$work/chiptales" "$here/launch" "$app/Contents/MacOS/"
cp "$here/chiptales.command" assets/brand/chiptales.icns \
  LICENSE legal/LICENSE-docs legal/TRADEMARKS.md legal/THIRD_PARTY_NOTICES README.md docs/chiptales-user-guide.pdf \
  "$app/Contents/Resources/"
chmod 755 "$app/Contents/MacOS/chiptales" "$app/Contents/MacOS/launch" "$app/Contents/Resources/chiptales.command"

mkdir -p "$work/scripts" "$work/resources"
cp "$here/postinstall" "$work/scripts/"
chmod 755 "$work/scripts/postinstall"

# The app goes to /Applications even when another copy exists elsewhere.
pkgbuild --analyze --root "$work/root" "$work/component.plist"
plutil -replace 0.BundleIsRelocatable -bool NO "$work/component.plist"
pkgbuild --root "$work/root" --component-plist "$work/component.plist" --scripts "$work/scripts" \
  --identifier io.github.krichle.chiptales --version "$num" --install-location / "$work/chiptales.pkg"

cp LICENSE "$work/resources/LICENSE.txt"
cp "$here/conclusion.txt" "$work/resources/"
sed "s/@VERSION@/$num/g" "$here/distribution.xml" >"$work/distribution.xml"
productbuild --distribution "$work/distribution.xml" --resources "$work/resources" \
  --package-path "$work" "dist/chiptales-macos.pkg"

tar -czf "dist/chiptales-macos.tar.gz" -C "$work" chiptales \
  -C "$root" LICENSE legal/LICENSE-docs legal/TRADEMARKS.md legal/THIRD_PARTY_NOTICES README.md docs/chiptales-user-guide.pdf
