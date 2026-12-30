#!/usr/bin/env bash
set -euo pipefail

tool="${1:?tool is required}"
version="${2:?version is required}"
install_dir="${3:?install directory is required}"

case "${tool}:${version}:$(uname -m)" in
  bun:1.4.5:x86_64)
    archive="bun-linux-x64.zip"
    checksum="94559b3b528995a49452f9f2404cec74f2efd7d06e0a000a8cd214b02c3666eb"
    ;;
  bun:1.4.5:aarch64|bun:1.4.5:arm64)
    archive="bun-linux-aarch64.zip"
    checksum="18656a3bf0ea5641f5796ae4213b75255579a70a0fded2f337933785568cdf84"
    ;;
  uv:0.13.13:x86_64)
    archive="uv-x86_64-unknown-linux-gnu.tar.gz"
    checksum="f5721ccf97321af0b405ca7d615a830a332848e3dfb293bcd93e95c829ab37a9"
    ;;
  uv:0.13.13:aarch64|uv:0.13.13:arm64)
    archive="uv-aarch64-unknown-linux-gnu.tar.gz"
    checksum="0fde2c32458c8679c6abfd391a99a3c313527d777859ac2331aa9882bff0aa9e"
    ;;
  *)
    echo "Unsupported tool version or architecture; review and pin its checksum first: ${tool}@${version}" >&2
    exit 1
    ;;
esac

case "${tool}" in
  bun) url="https://github.com/oven-sh/bun/releases/download/bun-v${version}/${archive}" ;;
  uv) url="https://github.com/astral-sh/uv/releases/download/${version}/${archive}" ;;
esac

temporary_dir="$(mktemp -d)"
trap 'rm -rf "$temporary_dir"' EXIT
curl -fsSL "${url}" -o "${temporary_dir}/${archive}"
echo "${checksum}  ${temporary_dir}/${archive}" | sha256sum -c -
mkdir -p "${install_dir}"

case "${tool}" in
  bun)
    unzip -q "${temporary_dir}/${archive}" -d "${temporary_dir}"
    install -m 0755 "${temporary_dir}/${archive%.zip}/bun" "${install_dir}/bun"
    ;;
  uv)
    tar -xzf "${temporary_dir}/${archive}" -C "${temporary_dir}"
    install -m 0755 "${temporary_dir}/${archive%.tar.gz}/uv" "${install_dir}/uv"
    install -m 0755 "${temporary_dir}/${archive%.tar.gz}/uvx" "${install_dir}/uvx"
    ;;
esac
