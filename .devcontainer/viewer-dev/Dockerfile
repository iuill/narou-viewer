FROM mcr.microsoft.com/devcontainers/typescript-node:5-24-trixie

# Node の security patch は .node-version と揃え、base image の同梱版に依存しない。
ENV TZ=Asia/Tokyo

# Go のバージョン更新時は、両アーキテクチャの公式 SHA-256 も更新する。
ARG GO_VERSION=1.27.5
ARG GO_LINUX_AMD64_SHA256=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91
ARG GO_LINUX_ARM64_SHA256=6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb

RUN apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get upgrade -y \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
    bubblewrap \
    fonts-ipaexfont-gothic \
    fonts-ipaexfont-mincho \
    fonts-noto-cjk \
    fonts-noto-cjk-extra \
    locales \
    python-is-python3 \
    ripgrep \
    sqlite3 \
    time \
    tzdata \
 && sed -i 's/^# *ja_JP.UTF-8 UTF-8/ja_JP.UTF-8 UTF-8/' /etc/locale.gen \
 && locale-gen ja_JP.UTF-8 \
 && update-locale LANG=ja_JP.UTF-8 LC_ALL=ja_JP.UTF-8 \
 && fc-cache -f \
 && ln -snf "/usr/share/zoneinfo/$TZ" /etc/localtime \
 && echo "$TZ" > /etc/timezone \
 && apt-get clean \
 && rm -rf /var/lib/apt/lists/*

ENV LANG=ja_JP.UTF-8 \
    LC_ALL=ja_JP.UTF-8 \
    GOTOOLCHAIN=local

RUN set -eux; \
    arch="$(dpkg --print-architecture)"; \
    case "${arch}" in \
      amd64) go_arch="amd64"; go_checksum="${GO_LINUX_AMD64_SHA256}" ;; \
      arm64) go_arch="arm64"; go_checksum="${GO_LINUX_ARM64_SHA256}" ;; \
      *) echo "unsupported architecture: ${arch}" >&2; exit 1 ;; \
    esac; \
    rm -rf /usr/local/go; \
    tmpdir="$(mktemp -d)"; \
    curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-${go_arch}.tar.gz" -o "${tmpdir}/go.tar.gz"; \
    echo "${go_checksum}  ${tmpdir}/go.tar.gz" | sha256sum -c -; \
    tar -C /usr/local -xzf "${tmpdir}/go.tar.gz"; \
    rm -rf "${tmpdir}"; \
    ln -sf /usr/local/go/bin/go /usr/local/bin/go; \
    ln -sf /usr/local/go/bin/gofmt /usr/local/bin/gofmt; \
    /usr/local/go/bin/go version | grep -F "go${GO_VERSION} "

ENV PATH=/usr/local/go/bin:${PATH}

COPY --from=node:24.24.0-trixie-slim /usr/local/bin/node /usr/local/bin/node

# コンテナ再作成のたびに install-bun-and-deps.sh がツール群を再ダウンロードしないよう
# イメージに焼き込む。BUN_VERSIONはrootの.bun-version、その他は同スクリプトの
# デフォルトと一致させる。不一致でもpostCreate側がBunを入れ直すため動作は維持される。
ARG GITHUB_COPILOT_VERSION=1.0.124
ARG BUN_VERSION=1.4.5
# Coding-agent screenshot/browser-control CLI. This is intentionally separate
# from E2E Playwright, which is pinned by @playwright/test and the
# playwright-e2e image tag.
ARG PLAYWRIGHT_CLI_VERSION=0.1.25
ARG SERENA_AGENT_VERSION=2.1.0
ARG UV_VERSION=0.13.13
ARG SCC_VERSION=v3.7.0
ARG SCC_LINUX_X86_64_SHA256=3d9d65b00ca874c2b29151abe7e1480736f5229edc3ce8e4b2791460cdfabf5a
ARG BETTERLEAKS_VERSION=2.0.3
ARG BETTERLEAKS_LINUX_X64_SHA256=08300905d9c526a19712779ba05084a734ed9fdcc633da72a8ec4a708a6ba2ac
ARG BETTERLEAKS_LINUX_ARM64_SHA256=8790663ed57553f56aa8b750773c745fc900a5bf88055a224317fea37f096927

RUN set -eux; \
    arch="$(dpkg --print-architecture)"; \
    if [ "${arch}" = "amd64" ]; then \
      tmpdir="$(mktemp -d)"; \
      curl -fsSL "https://github.com/boyter/scc/releases/download/${SCC_VERSION}/scc_Linux_x86_64.tar.gz" -o "${tmpdir}/scc_Linux_x86_64.tar.gz"; \
      echo "${SCC_LINUX_X86_64_SHA256}  ${tmpdir}/scc_Linux_x86_64.tar.gz" | sha256sum -c -; \
      tar -xzf "${tmpdir}/scc_Linux_x86_64.tar.gz" -C "${tmpdir}"; \
      install -m 0755 "${tmpdir}/scc" /usr/local/bin/scc; \
      rm -rf "${tmpdir}"; \
    else \
      echo "scc is not preinstalled for architecture ${arch}; postCreate can install it when a pinned archive is configured."; \
    fi

RUN set -eux; \
    arch="$(dpkg --print-architecture)"; \
    case "${arch}" in \
      amd64) betterleaks_arch="x64"; checksum="${BETTERLEAKS_LINUX_X64_SHA256}" ;; \
      arm64) betterleaks_arch="arm64"; checksum="${BETTERLEAKS_LINUX_ARM64_SHA256}" ;; \
      *) echo "unsupported architecture: ${arch}" >&2; exit 1 ;; \
    esac; \
    archive="betterleaks_${BETTERLEAKS_VERSION}_linux_${betterleaks_arch}.tar.gz"; \
    tmpdir="$(mktemp -d)"; \
    curl -fsSL "https://github.com/betterleaks/betterleaks/releases/download/v${BETTERLEAKS_VERSION}/${archive}" -o "${tmpdir}/${archive}"; \
    echo "${checksum}  ${tmpdir}/${archive}" | sha256sum -c -; \
    tar -xzf "${tmpdir}/${archive}" -C "${tmpdir}" betterleaks; \
    install -m 0755 "${tmpdir}/betterleaks" /usr/local/bin/betterleaks; \
    rm -rf "${tmpdir}"

RUN su node -c "umask 0002 && npm install -g '@playwright/cli@${PLAYWRIGHT_CLI_VERSION}'"

# remoteUser (node) のホームに置くことで postCreate のインストール済み判定を通す
USER node

COPY install-pinned-tool.sh /tmp/install-pinned-tool.sh

RUN bash /tmp/install-pinned-tool.sh bun "${BUN_VERSION}" /home/node/.bun/bin \
 && test "$(/home/node/.bun/bin/bun --version)" = "${BUN_VERSION}" \
 && /home/node/.bun/bin/bun add -g "@github/copilot@${GITHUB_COPILOT_VERSION}" \
 && mkdir -p /home/node/.bun/install/cache /home/node/.codex

COPY serena-overrides.txt /tmp/serena-overrides.txt
RUN bash /tmp/install-pinned-tool.sh uv "${UV_VERSION}" /home/node/.local/bin \
 && /home/node/.local/bin/uv tool install -p 3.13 --overrides /tmp/serena-overrides.txt "serena-agent==${SERENA_AGENT_VERSION}"

RUN sudo apt-get update \
 && playwright-cli install-browser chromium --with-deps \
 && playwright-cli install-browser webkit --with-deps \
 && sudo apt-get clean \
 && sudo rm -rf /var/lib/apt/lists/*

USER root
