#!/bin/sh
# Builds the Linux app (x64) into release/TropicalPeer-<version>.AppImage
# and, where dpkg-deb is available, release/tropicalpeer_<version>_amd64.deb.
#
#   sh scripts/build-linux.sh
#
# Needs Go, Node.js, a C compiler, squashfs-tools and the GTK 3 and
# WebKitGTK 4.1 development packages. Installs the Wails CLI if missing.
# The builds run on systems with the same or a newer glibc than this one,
# so releases are built on an old Ubuntu (see .github/workflows/build.yml).
# The rendezvous server has its own script: build-server.sh.
set -eu
cd "$(dirname "$0")/.."

step() { printf '\n\033[32m==> %s\033[0m\n' "$1"; }
need() { command -v "$1" >/dev/null 2>&1 || { echo "$1 not found. $2" >&2; exit 1; }; }

libs='Install the build packages:
  Debian, Ubuntu: sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev squashfs-tools
  Fedora:         sudo dnf install gcc pkgconf gtk3-devel webkit2gtk4.1-devel squashfs-tools
  Arch:           sudo pacman -S base-devel gtk3 webkit2gtk-4.1 squashfs-tools'
[ "$(uname -m)" = x86_64 ] || { echo 'This script builds on x64 machines only.' >&2; exit 1; }
need go 'Install Go from https://go.dev/dl/ (the version in go.mod or newer).'
need npm 'Install Node.js 20 or newer from https://nodejs.org/.'
need curl 'Install curl.'
need pkg-config "$libs"
need mksquashfs "$libs"
pkg-config --exists gtk+-3.0 webkit2gtk-4.1 || { echo "$libs" >&2; exit 1; }
export PATH="$(go env GOPATH)/bin:$PATH"
if ! command -v wails >/dev/null 2>&1; then
  step 'Installing the Wails CLI'
  go install github.com/wailsapp/wails/v2/cmd/wails@v2.16.0
fi

step 'Checking the language files'
go test ./locales

step "Building the app (installs the interface's packages the first time)"
version=$(sed -n 's/.*"productVersion": *"\([^"]*\)".*/\1/p' wails.json)
wails build -clean -platform linux/amd64 -tags webkit2_41 -ldflags "-X TropicalPeer/internal/appcore.Version=$version"

mkdir -p release
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
id=app.tropicalpeer

# The files both packages install.
root="$work/root"
install -Dm755 build/bin/TropicalPeer "$root/usr/bin/tropicalpeer"
install -Dm644 "build/linux/$id.desktop" "$root/usr/share/applications/$id.desktop"
install -Dm644 build/linux/icon.png "$root/usr/share/icons/hicolor/256x256/apps/$id.png"

step 'Making the AppImage'
# An AppImage is the runtime, which mounts and starts it, followed by a
# squashfs of the app. Pinned, as it becomes part of every release.
runtime="$work/runtime"
curl -fsSL -o "$runtime" https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-x86_64
echo "2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d  $runtime" | sha256sum -c - >/dev/null
dir="$work/AppDir"
cp -R "$root" "$dir"
install -m755 build/linux/AppRun "$dir/AppRun"
cp "build/linux/$id.desktop" "$dir/"
cp build/linux/icon.png "$dir/$id.png"
ln -s "$id.png" "$dir/.DirIcon"
mksquashfs "$dir" "$work/app.squashfs" -root-owned -noappend -comp zstd -quiet -no-progress
appimage="release/TropicalPeer-$version.AppImage"
cat "$runtime" "$work/app.squashfs" > "$appimage"
chmod 755 "$appimage"
step "Done: $(pwd)/$appimage ($(du -h "$appimage" | awk '{print $1}'))"

command -v dpkg-deb >/dev/null 2>&1 || exit 0
step 'Making the .deb package'
deb="release/tropicalpeer_${version}_amd64.deb"
# The oldest glibc the program can start with.
glibc=$(objdump -T "$root/usr/bin/tropicalpeer" | grep -o 'GLIBC_[0-9.]*' | sed 's/GLIBC_//' | sort -Vu | tail -1)
mkdir "$root/DEBIAN"
install -Dm644 LICENSE "$root/usr/share/doc/tropicalpeer/copyright"
cat > "$root/DEBIAN/control" <<END
Package: tropicalpeer
Version: $version
Architecture: amd64
Maintainer: TropicalPeer
Installed-Size: $(du -sk "$root/usr" | awk '{print $1}')
Depends: libc6 (>= $glibc), libgtk-3-0t64 | libgtk-3-0, libwebkit2gtk-4.1-0
Recommends: xdg-utils
Section: net
Priority: optional
Description: Peer-to-peer file drop
 Sends files straight from one device to another, across the internet,
 with no account and no cloud storage in between.
END
dpkg-deb --root-owner-group --build "$root" "$deb" >/dev/null
step "Done: $(pwd)/$deb ($(du -h "$deb" | awk '{print $1}'))"
