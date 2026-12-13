# syntax=docker/dockerfile:1
FROM node:24-bookworm-slim AS frontend
WORKDIR /src/web
COPY web/package*.json ./
RUN npm ci --ignore-scripts
COPY web/ ./
RUN npm run build

FROM golang:1.26.10-bookworm AS backend
WORKDIR /src
ARG TARGETARCH
RUN apt-get update && apt-get install -y --no-install-recommends \
    gcc \
    libayatana-appindicator3-dev \
    libgtk-3-dev \
    pkg-config \
    && rm -rf /var/lib/apt/lists/*
COPY go.mod go.sum ./
COPY plugin-sdk/go.mod ./plugin-sdk/go.mod
RUN go mod download
COPY . .
COPY --from=frontend /src/web/dist ./web/dist
RUN CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o /out/naviserver-server ./cmd/server
RUN mkdir -p /out/plugins/minecraft-java \
    && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/plugins/minecraft-java/minecraft-java ./cmd/plugins/minecraft-java \
    && /out/plugins/minecraft-java/minecraft-java --write-ui /out/plugins/minecraft-java \
    && /out/plugins/minecraft-java/minecraft-java --write-assets /out/plugins/minecraft-java \
    && /out/plugins/minecraft-java/minecraft-java --manifest > /out/plugins/minecraft-java/manifest.json
RUN arch="${TARGETARCH:-$(go env GOARCH)}" && if [ "${arch}" = "amd64" ]; then \
    mkdir -p /out/plugins/minecraft-bedrock \
    && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/plugins/minecraft-bedrock/minecraft-bedrock ./cmd/plugins/minecraft-bedrock \
    && /out/plugins/minecraft-bedrock/minecraft-bedrock --write-ui /out/plugins/minecraft-bedrock \
    && /out/plugins/minecraft-bedrock/minecraft-bedrock --write-assets /out/plugins/minecraft-bedrock \
    && /out/plugins/minecraft-bedrock/minecraft-bedrock --manifest > /out/plugins/minecraft-bedrock/manifest.json; \
    fi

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
