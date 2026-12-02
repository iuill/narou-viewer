FROM oven/bun:1.4.4 AS build

WORKDIR /workspace

COPY package.json bun.lock bunfig.toml .bun-version tsconfig.base.json ./
COPY scripts/run-with-root-env.mjs ./scripts/run-with-root-env.mjs
COPY apps/viewer-web/package.json apps/viewer-web/tsconfig.json ./apps/viewer-web/

RUN bun run install:locked

COPY apps/viewer-web ./apps/viewer-web

ARG VITE_APP_GIT_SHA=""
ARG VITE_APP_GIT_COMMIT_DATE=""
ARG VITE_PUBLIC_ASSET_BASE_URL=""

RUN if [ -z "${VITE_APP_GIT_SHA}" ] || [ -z "${VITE_APP_GIT_COMMIT_DATE}" ]; then \
    printf '%s\n' "VITE_APP_GIT_SHA and VITE_APP_GIT_COMMIT_DATE are required for production viewer-web builds." >&2; \
    exit 1; \
  fi; \
  VITE_APP_GIT_SHA="${VITE_APP_GIT_SHA}" \
  VITE_APP_GIT_COMMIT_DATE="${VITE_APP_GIT_COMMIT_DATE}" \
  VITE_PUBLIC_ASSET_BASE_URL="${VITE_PUBLIC_ASSET_BASE_URL}" \
  bun run build:web

FROM nginx:1.30.7-alpine3.24

# nginx 本体・module は公式イメージで管理し、OS パッケージの security fix を取り込む。
RUN apk upgrade --no-cache --ignore 'nginx*'

COPY --from=build /workspace/apps/viewer-web/dist /usr/share/nginx/html
COPY deploy/viewer-web/default.conf /etc/nginx/conf.d/default.conf

COPY --from=build /workspace/apps/viewer-web/dist/index.html /workspace/apps/viewer-web/dist/manifest.webmanifest /opt/narou-viewer/
COPY --chmod=755 deploy/viewer-web/25-configure-public-icons.sh /docker-entrypoint.d/25-configure-public-icons.sh
