# syntax=docker/dockerfile:1
# RackLume — multi-stage build: web UI (Vite) → Go binary → distroless runtime.

FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
# Vite writes to ../internal/web/dist
RUN mkdir -p ../internal/web && npm run build

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY --from=web /src/internal/web/dist/ internal/web/dist/
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/racklume ./cmd/racklume \
 && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
LABEL org.opencontainers.image.title="RackLume" \
      org.opencontainers.image.description="Homelab rack wallboard for TVs, desktop and mobile, built on Pulse" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.source="https://github.com/palermostest25/RackLume"
COPY --from=build /out/racklume /usr/local/bin/racklume
COPY --from=build --chown=65532:65532 /out/data /data
ENV RACKLUME_DATA_DIR=/data RACKLUME_LISTEN=:8080
USER 65532:65532
EXPOSE 8080
VOLUME ["/data"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/usr/local/bin/racklume", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/racklume"]
