# syntax=docker/dockerfile:1

ARG GO_VERSION=1.27
ARG DEBIAN_VERSION=bookworm

FROM golang:${GO_VERSION}-${DEBIAN_VERSION} AS builder

WORKDIR /src

ENV CGO_ENABLED=1

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/equipment \
    ./cmd/server

FROM debian:${DEBIAN_VERSION}-slim

RUN apt-get update \
    && apt-get install --yes --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /app/data \
    && chown -R 10001:10001 /app

WORKDIR /app

COPY --from=builder --chown=10001:10001 /out/equipment /app/equipment

ENV APP_ADDR=0.0.0.0:8080 \
    DATABASE_PATH=/app/data/equipment.db \
    UPLOAD_DIR=/app/data/uploads

USER 10001:10001

EXPOSE 8080
VOLUME ["/app/data"]

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD ["curl", "--fail", "--silent", "--show-error", "http://127.0.0.1:8080/healthz"]

ENTRYPOINT ["/app/equipment"]
