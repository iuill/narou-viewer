#!/usr/bin/env bash
set -euo pipefail

readonly version="2.0.3"
install_dir="${BETTERLEAKS_INSTALL_DIR:-${HOME}/.local/bin}"
binary="$install_dir/betterleaks"

if [[ -x "$binary" && "$($binary version 2>/dev/null | grep -Eo '[0-9]+(\.[0-9]+)+' | head -n1)" == "$version" ]]; then
  exit 0
fi

case "$(uname -s)" in
  Linux) os="linux" ;;
  *) echo "Betterleaks の自動導入に未対応のOSです: $(uname -s)" >&2; exit 1 ;;
esac

case "$(uname -m)" in
  x86_64|amd64) arch="x64" ;;
  arm64|aarch64) arch="arm64" ;;
  *) echo "Betterleaks の自動導入に未対応のCPUです: $(uname -m)" >&2; exit 1 ;;
esac

archive="betterleaks_${version}_${os}_${arch}.tar.gz"
case "${os}_${arch}" in
  linux_x64) checksum="08300905d9c526a19712779ba05084a734ed9fdcc633da72a8ec4a708a6ba2ac" ;;
  linux_arm64) checksum="8790663ed57553f56aa8b750773c745fc900a5bf88055a224317fea37f096927" ;;
esac

tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT
curl -fsSL "https://github.com/betterleaks/betterleaks/releases/download/v${version}/${archive}" -o "$tmpdir/$archive"
echo "$checksum  $tmpdir/$archive" | sha256sum -c - >/dev/null
mkdir -p "$install_dir"
tar -xzf "$tmpdir/$archive" -C "$tmpdir" betterleaks
install -m 0755 "$tmpdir/betterleaks" "$binary"

echo "Betterleaks v${version} を $binary に導入しました。"
