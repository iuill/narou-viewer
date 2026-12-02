#!/bin/sh
set -eu

origin=${NAROU_VIEWER_PUBLIC_ASSET_BASE_URL:-}
[ -n "$origin" ] || exit 0

case "$origin" in
  *'
'*)
    echo "Invalid public icon origin" >&2
    exit 1
    ;;
esac
if ! printf '%s\n' "$origin" | LC_ALL=C grep -Eq '^https://([A-Za-z0-9.-]+|\[[0-9A-Fa-f:]+\])(:[0-9]+)?$'; then
  echo "Invalid public icon origin" >&2
  exit 1
fi

web_root=/usr/share/nginx/html
templates=/opt/narou-viewer
sed \
  -e "s|href=\"/favicon\\.ico\"|href=\"$origin/favicon.ico\"|g" \
  -e "s|href=\"/favicon-32x32\\.png\"|href=\"$origin/favicon-32x32.png\"|g" \
  -e "s|href=\"/apple-touch-icon\\.png\"|href=\"$origin/apple-touch-icon.png\"|g" \
  "$templates/index.html" > "$web_root/index.html"
sed \
  -e "s|\"src\": \"/pwa-192x192\\.png\"|\"src\": \"$origin/pwa-192x192.png\"|g" \
  -e "s|\"src\": \"/pwa-512x512\\.png\"|\"src\": \"$origin/pwa-512x512.png\"|g" \
  "$templates/manifest.webmanifest" > "$web_root/manifest.webmanifest"
