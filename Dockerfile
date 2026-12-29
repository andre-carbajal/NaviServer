# syntax=docker/dockerfile:1
FROM oven/bun:1.5.0-slim AS frontend
WORKDIR /src/web
COPY web/package.json web/bun.lock ./
RUN bun install --frozen-lockfile --ignore-scripts
COPY web/ ./
RUN bun run build

FROM golang:1.27.5-bookworm AS backend
WORKDIR /src
ARG TARGETOS
ARG TARGETARCH
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    gcc \
    libayatana-appindicator3-dev \
    libgtk-3-dev \
    pkg-config \
    python3 \
    && rm -rf /var/lib/apt/lists/*
ENV GONOPROXY=github.com/andre-carbajal/naviserver-plugin-sdk \
    GONOSUMDB=github.com/andre-carbajal/naviserver-plugin-sdk
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /src/web/dist ./web/dist
RUN CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o /out/naviserver-server ./cmd/server
RUN bash ./scripts/fetch-official-plugins.sh \
    --os "${TARGETOS:-linux}" \
    --arch "${TARGETARCH:-$(go env GOARCH)}" \
    --out /out/plugins

FROM ubuntu:22.04 AS runtime
ARG UID=10001
ARG GID=10001
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    gzip \
    libayatana-appindicator3-1 \
    libgtk-3-0 \
    tar \
    unzip \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid "${GID}" naviserver \
    && useradd --uid "${UID}" --gid "${GID}" --create-home --shell /usr/sbin/nologin naviserver \
    && mkdir -p /data && chown -R "${UID}:${GID}" /data
WORKDIR /app
COPY --from=backend /out/naviserver-server /app/naviserver-server
COPY --from=backend /out/plugins /app/plugins
COPY --from=frontend /src/web/dist /app/web_dist
RUN chown -R naviserver:naviserver /app
ENV HOME=/data XDG_CONFIG_HOME=/data NAVISERVER_HOST=0.0.0.0 NAVISERVER_PORT=23008
VOLUME ["/data"]
EXPOSE 23008
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD curl --fail --silent http://127.0.0.1:23008/health || exit 1
USER naviserver
ENTRYPOINT ["/app/naviserver-server", "--headless"]
