#!/usr/bin/env bash
set -euo pipefail

BUNDLE_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
ASSET_DIR="$BUNDLE_DIR/offline-assets"
GO_ARCHIVE="$ASSET_DIR/go1.27.4.linux-amd64.tar.gz"
ROOTFS_ARCHIVE="$ASSET_DIR/ubuntu-22.04-minimal-cloudimg-amd64-root.tar.xz"
GO_SHA256='7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840'

if [[ $(uname -m) != x86_64 ]]; then
  echo "This offline bundle targets Linux x86_64; detected $(uname -m)." >&2
  exit 1
fi
for file in "$GO_ARCHIVE" "$ROOTFS_ARCHIVE" "$ASSET_DIR/ubuntu-jammy-SHA256SUMS"; do
  if [[ ! -s $file ]]; then echo "Missing or incomplete offline asset: $file" >&2; exit 1; fi
done

actual_go=$(sha256sum "$GO_ARCHIVE" | awk '{print $1}')
if [[ $actual_go != "$GO_SHA256" ]]; then echo 'Go toolchain checksum mismatch.' >&2; exit 1; fi
rootfs_name=$(basename "$ROOTFS_ARCHIVE")
rootfs_sum=$(awk -v name="$rootfs_name" '$2 == name || $2 == ("*" name) {print}' "$ASSET_DIR/ubuntu-jammy-SHA256SUMS")
if [[ -z $rootfs_sum ]]; then echo "No official SHA-256 entry found for $rootfs_name." >&2; exit 1; fi
printf '%s\n' "$rootfs_sum" | (cd "$ASSET_DIR" && sha256sum -c -)

TOOLCHAIN="$BUNDLE_DIR/.offline-toolchain"
mkdir -p "$TOOLCHAIN"
if [[ ! -x "$TOOLCHAIN/go/bin/go" ]]; then
  if [[ -e "$TOOLCHAIN/go" ]]; then echo "Refusing to replace existing toolchain path: $TOOLCHAIN/go" >&2; exit 1; fi
  mkdir "$TOOLCHAIN/unpack"
  tar -xzf "$GO_ARCHIVE" -C "$TOOLCHAIN/unpack"
  mv "$TOOLCHAIN/unpack/go" "$TOOLCHAIN/go"
  rmdir "$TOOLCHAIN/unpack"
fi

ROOTFS="$BUNDLE_DIR/rootfs"
if [[ -x "$ROOTFS/bin/sh" ]]; then
  echo "Using existing rootfs at $ROOTFS"
elif [[ -e "$ROOTFS" ]] && [[ -n $(find "$ROOTFS" -mindepth 1 -maxdepth 1 -print -quit) ]]; then
  echo "Refusing to unpack over non-empty directory: $ROOTFS" >&2
  exit 1
else
  mkdir -p "$ROOTFS"
  echo 'Unpacking bundled Ubuntu 22.04 root filesystem (sudo is needed to preserve ownership)…'
  if (( EUID == 0 )); then
    tar --numeric-owner -xJf "$ROOTFS_ARCHIVE" -C "$ROOTFS"
  else
    sudo tar --numeric-owner -xJf "$ROOTFS_ARCHIVE" -C "$ROOTFS"
  fi
fi

if [[ ! -x "$ROOTFS/bin/sh" ]]; then echo "Root filesystem is missing /bin/sh: $ROOTFS" >&2; exit 1; fi
if [[ ! -f "$ROOTFS/usr/lib/x86_64-linux-gnu/ld-linux-x86-64.so.2" ]]; then
  echo "Root filesystem is incomplete: the Ubuntu x86_64 dynamic loader is missing from $ROOTFS." >&2
  echo 'Use a fresh rootfs directory and rerun setup-offline.sh; existing container data will not be overwritten.' >&2
  exit 1
fi
mkdir -p "$BUNDLE_DIR/bin"
echo 'Building ForgeBox with the bundled Go toolchain (network is not used)…'
(
  cd "$BUNDLE_DIR"
  GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    "$TOOLCHAIN/go/bin/go" build -trimpath -ldflags='-s -w' -o "$BUNDLE_DIR/bin/forgebox" ./cmd/forgebox
)
chmod +x "$BUNDLE_DIR/bin/forgebox"

echo
echo 'Offline setup complete.'
echo "Project: $BUNDLE_DIR"
echo "Rootfs:  $ROOTFS"
echo
echo 'Next, inspect this Linux host:'
echo "  sudo '$BUNDLE_DIR/bin/forgebox' doctor"
echo
echo 'Start the local dashboard:'
echo "  sudo '$BUNDLE_DIR/bin/forgebox' dashboard"
echo 'Then open http://127.0.0.1:8787 in a browser.'
echo
echo 'For the interactive container demo, run this in another WSL terminal:'
echo "  sudo '$BUNDLE_DIR/bin/forgebox' run --name demo --rootfs '$ROOTFS' --memory 256m -- /bin/sh"
