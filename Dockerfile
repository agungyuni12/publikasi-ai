# syntax=docker/dockerfile:1.7

FROM node:22-bookworm-slim AS frontend
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY index.html vite.config.ts tsconfig.json tsconfig.app.json tsconfig.node.json tailwind.config.js postcss.config.js ./
COPY src ./src
RUN npm run build

FROM golang:1.26-bookworm AS backend
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN go build -trimpath -ldflags="-s -w" -o /out/publikasi-server ./cmd/server

FROM debian:trixie-slim
ENV DEBIAN_FRONTEND=noninteractive \
    LANG=C.UTF-8 \
    LC_ALL=C.UTF-8 \
    TZ=Asia/Makassar \
    HOME=/home/app

RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates \
        curl \
        fontconfig \
        fonts-liberation \
        ghostscript \
        libreoffice-calc \
        libreoffice-writer \
        librsvg2-bin \
        poppler-utils \
        python3 \
        python3-venv \
        tzdata \
        unzip \
    && rm -rf /var/lib/apt/lists/*

RUN python3 -m venv /opt/venv \
    && /opt/venv/bin/pip install --no-cache-dir --upgrade pip \
    && /opt/venv/bin/pip install --no-cache-dir coreidml==1.5.0

RUN useradd --create-home --uid 10001 app

WORKDIR /app
COPY --from=frontend /src/dist ./dist
COPY --from=backend /out/publikasi-server ./publikasi-server
COPY deploy/bin ./bin
COPY deploy/fonts /usr/share/fonts/truetype/custom/
COPY deploy/links ./links

RUN fc-cache -f \
    && chmod 0755 /app/bin/indd /app/bin/indd-preview \
    && mkdir -p /data/storage \
    && chown -R app:app /app /data

USER app

ENV APP_ADDR=:8080 \
    STORAGE_DIR=/data/storage \
    FRONTEND_DIST=/app/dist \
    INDD_CONVERTER=/app/bin/indd \
    INDD_PREVIEW_BIN=/app/bin/indd-preview \
    PREVIEW_PYTHON=/opt/venv/bin/python \
    PREVIEW_FONTS_DIR=/usr/share/fonts/truetype/custom \
    PREVIEW_LINKS_DIR=/app/links

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=5 \
    CMD python3 -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8080/health')" || exit 1

ENTRYPOINT ["/app/publikasi-server"]
