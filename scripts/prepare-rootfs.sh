#!/usr/bin/env bash
set -euo pipefail

if [[ $EUID -ne 0 ]]; then echo 'Run with sudo: prepare-rootfs.sh DEST [UBUNTU_CODENAME]' >&2; exit 1; fi
if [[ $# -lt 1 || $# -gt 2 ]]; then echo 'Usage: prepare-rootfs.sh DEST [UBUNTU_CODENAME]' >&2; exit 2; fi
dest=$(realpath -m -- "$1")
codename=${2:-noble}
if [[ -e "$dest" && -n "$(find "$dest" -mindepth 1 -maxdepth 1 -print -quit)" ]]; then echo "Refusing non-empty destination: $dest" >&2; exit 1; fi
command -v debootstrap >/dev/null || { echo 'Install debootstrap first.' >&2; exit 1; }
mkdir -p -- "$dest"
debootstrap --variant=minbase "$codename" "$dest" http://archive.ubuntu.com/ubuntu/
if [[ ${SUDO_UID:-} =~ ^[0-9]+$ && ${SUDO_GID:-} =~ ^[0-9]+$ ]]; then
  chown -R -- "$SUDO_UID:$SUDO_GID" "$dest"
fi
