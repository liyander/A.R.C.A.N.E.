# syntax=docker/dockerfile:1
#
# Multi-stage build: static frontend export -> Go single binary (frontend embedded) -> runtime image.
# The original Docker Hub image (autumn27/artex) is gone, so this repository now supports self-service builds from pure source:
#   docker compose build        # or docker build -t artex:local .
# TARGETARCH is injected automatically by buildx (amd64/arm64); Go cross-compiles without QEMU;
# the runtime layer only installs tools, and all compilation happens in the build stages.
# On networks in mainland China you can override the module proxy (defaults are already China-friendly):
#   --build-arg GOPROXY=https://goproxy.cn,direct
#   --build-arg NPM_REGISTRY=https://registry.npmmirror.com
# Releases use --build-arg ARTEX_BINARY_SOURCE=prebuilt to reuse the verified release binary;
# the default still builds from source and downloads no prebuilt ARTEX artifacts.
ARG ARTEX_BINARY_SOURCE=source

########## Stage 1: static frontend export ##########
FROM --platform=$BUILDPLATFORM node:22-bookworm AS web
ARG NPM_REGISTRY=https://registry.npmmirror.com
WORKDIR /web
# --ignore-scripts: skip prepare (husky) -- there is no .git in the container, so husky would fail;
# the Next.js/Biome platform binaries come through optionalDependencies and don't depend on lifecycle scripts.
COPY web/package.json web/package-lock.json ./
RUN npm config set registry "$NPM_REGISTRY" && npm ci --ignore-scripts
COPY web/ ./
RUN NEXT_EXPORT=1 npm run build:static

########## Stage 2: Go backend (frontend embedded, static build) ##########
FROM --platform=$BUILDPLATFORM golang:1.26-bookworm AS gobuild
ARG TARGETOS
ARG TARGETARCH
ARG ARTEX_BUILD_VERSION=dev
ARG GOPROXY=https://goproxy.cn,https://proxy.golang.org,direct
WORKDIR /src
COPY go.mod go.sum ./
# This repository uses the local norma via replace; its module declaration must be provided before downloading dependencies.
COPY norma/go.mod norma/go.sum ./norma/
RUN go mod download
COPY . .
# Static frontend output is copied in from the web stage (.dockerignore already excludes the host's dist, so no conflict)
COPY --from=web /web/out/ server/webui/dist/
RUN version="${ARTEX_BUILD_VERSION#v}" \
    && CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" go build \
       -tags embedui -trimpath -ldflags "-s -w -X main.version=${version}" \
       -o /out/artex ./cmd/artex

FROM scratch AS source
COPY --from=gobuild /out/artex /out/artex

########## Optional Release input: do not recompile the verified binary ##########
FROM scratch AS prebuilt
ARG TARGETARCH
COPY dist/${TARGETARCH}/artex /out/artex

FROM ${ARTEX_BINARY_SOURCE} AS binary

########## Stage 3: runtime image (same as the original: tools + Playwright preinstalled) ##########
FROM python:3.12-slim-bookworm AS runtime
ARG NPM_REGISTRY=https://registry.npmmirror.com
# Aligned with the exact MCP/CLI dependencies below, so tools don't look for another, uninstalled Chromium version.
ARG PLAYWRIGHT_VERSION=1.64.0-alpha-1790635538000
ARG PLAYWRIGHT_MCP_VERSION=0.0.83
ARG PLAYWRIGHT_CLI_VERSION=0.1.22
ARG PLAYWRIGHT_DOWNLOAD_HOST
# The npm registry can be overridden; browsers come from the official CDN by default, or a mirror can be set via build arg.
ENV npm_config_registry=$NPM_REGISTRY \
    PLAYWRIGHT_DOWNLOAD_HOST=$PLAYWRIGHT_DOWNLOAD_HOST
# Common tools: ripgrep / curl / vim, plus a set of recon staples (add or remove as needed).
# Node and the frontend build both use 22.x, avoiding the end-of-life 20.x.
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates ripgrep curl wget vim git jq unzip \
      dnsutils iputils-ping netcat-openbsd inetutils-telnet whois nmap \
    && curl -fsSL https://deb.nodesource.com/setup_22.x | bash - \
    && apt-get install -y --no-install-recommends nodejs \
    && rm -rf /var/lib/apt/lists/*
# Preinstall Playwright MCP and CLI (globally) so nothing is downloaded via npx at runtime.
# @playwright/mcp: the browser MCP runs `npx @playwright/mcp` directly (installed globally, no -y/@latest needed).
# @playwright/cli: provides playwright-cli; after install, run --help to verify it executes.
# Then install playwright (for browser management) and use --with-deps to provision chromium and its system dependencies,
# so MCP/CLI inside the container work on first start without downloading a browser.
RUN npm install -g "@playwright/mcp@${PLAYWRIGHT_MCP_VERSION}" \
      "@playwright/cli@${PLAYWRIGHT_CLI_VERSION}" "playwright@${PLAYWRIGHT_VERSION}" \
    && playwright-cli --help \
    && playwright install --with-deps chromium \
    && node -e 'const fs = require("node:fs"), cp = require("node:child_process"); const root = cp.execFileSync("npm", ["root", "-g"], {encoding:"utf8"}).trim(); fs.symlinkSync(require(root + "/playwright").chromium.executablePath(), "/usr/local/bin/artex-chromium");' \
    && rm -rf /var/lib/apt/lists/*
# MCP/CLI use the Chromium installed in the container by default; no Chrome, display server, or runtime download needed.
# The container runs as root, so Chromium's process sandbox is unavailable; override this in custom non-root deployments.
ENV PLAYWRIGHT_MCP_EXECUTABLE_PATH=/usr/local/bin/artex-chromium \
    PLAYWRIGHT_MCP_HEADLESS=true \
    PLAYWRIGHT_MCP_SANDBOX=false
WORKDIR /app
# The built-in browser MCP uses npx @playwright/mcp. npm exec does not guarantee resolving global packages;
# expose the preinstalled dependencies on the app's local dependency path so subdirectories can also start the same version offline.
RUN ln -s "$(npm root -g)" /app/node_modules \
    && npx --offline --no-install @playwright/mcp --help > /dev/null
# Single binary produced by the build stage (frontend embedded)
COPY --from=binary /out/artex /app/artex
# Supervisor start script: after the process exits, it decides from the exit code whether to restart it; one-click update from the web page relies on it to swap binaries.
# It also forwards SIGTERM to artex -- docker stop only signals PID 1;
# without forwarding, artex never receives it and cannot shut down gracefully, and gets SIGKILLed after 10 seconds.
COPY start.sh /app/start.sh
RUN chmod +x /app/artex /app/start.sh
COPY skills/ /app/skills/
# data/ (SQLite + jwt.key) persistence point
VOLUME ["/app/data"]
EXPOSE 2705 8788
ENTRYPOINT ["/app/start.sh"]
CMD ["-addr", ":2705", "-proxy", ":8788"]
