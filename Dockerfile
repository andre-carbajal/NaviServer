# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM oven/bun:1.5.0-slim AS frontend
WORKDIR /src/web
COPY web/package.json web/bun.lock ./
RUN --mount=type=cache,target=/root/.bun/install/cache \
    bun install --frozen-lockfile --ignore-scripts
COPY web/ ./
RUN bun ./build.ts

FROM --platform=$BUILDPLATFORM debian:bookworm-slim AS plugins
WORKDIR /src
ARG TARGETOS=linux
ARG TARGETARCH
RUN --mount=type=cache,id=apt-plugins,target=/var/cache/apt,sharing=locked \
    --mount=type=cache,id=apt-lists-plugins,target=/var/lib/apt/lists,sharing=locked \
    rm -f /etc/apt/apt.conf.d/docker-clean && \
    apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    python3
COPY internal/plugins/official_plugins.json ./internal/plugins/official_plugins.json
COPY scripts/fetch-official-plugins.sh ./scripts/fetch-official-plugins.sh
RUN TARGET_ARCH="${TARGETARCH:-$(dpkg --print-architecture)}" && \
    GOOS="${TARGETOS}" GOARCH="${TARGET_ARCH}" \
    bash ./scripts/fetch-official-plugins.sh \
    --os "${TARGETOS}" \
    --arch "${TARGET_ARCH}" \
    --out /out/plugins

FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm AS backend
WORKDIR /src
ARG TARGETOS=linux
ARG TARGETARCH
ARG NAVISERVER_VERSION=dev
ENV GONOPROXY=github.com/andre-carbajal/naviserver-plugin-sdk \
    GONOSUMDB=github.com/andre-carbajal/naviserver-plugin-sdk
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    TARGET_ARCH="${TARGETARCH:-$(go env GOARCH)}" && \
    GOOS="${TARGETOS}" GOARCH="${TARGET_ARCH}" CGO_ENABLED=0 \
    go build -tags headless -trimpath \
    -ldflags "-s -w -X 'naviserver/internal/updater.CurrentVersion=${NAVISERVER_VERSION}'" \
    -o /out/naviserver-server ./cmd/server

FROM ubuntu:24.04 AS runtime
ARG TARGETARCH
ARG UID=10001
ARG GID=10001
RUN --mount=type=cache,id=apt-runtime-${TARGETARCH},target=/var/cache/apt,sharing=locked \
    --mount=type=cache,id=apt-lists-runtime-${TARGETARCH},target=/var/lib/apt/lists,sharing=locked \
    rm -f /etc/apt/apt.conf.d/docker-clean && \
    apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    libcurl4 \
    libssl3 && \
    groupadd --gid "${GID}" naviserver && \
    useradd --uid "${UID}" --gid "${GID}" --create-home --shell /usr/sbin/nologin naviserver && \
    mkdir -p /data /app && chown -R "${UID}:${GID}" /data /app
WORKDIR /app
COPY --chown=naviserver:naviserver --from=backend /out/naviserver-server /app/naviserver-server
COPY --chown=naviserver:naviserver --from=plugins /out/plugins /app/plugins
COPY --chown=naviserver:naviserver --from=frontend /src/web/dist /app/web_dist
ENV HOME=/data XDG_CONFIG_HOME=/data NAVISERVER_HOST=0.0.0.0 NAVISERVER_PORT=23008
VOLUME ["/data"]
EXPOSE 23008
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/app/naviserver-server", "--healthcheck"]
USER naviserver
ENTRYPOINT ["/app/naviserver-server", "--headless"]
