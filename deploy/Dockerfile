# syntax=docker/dockerfile:1.7
# Tailbee: single static binary with the web UI embedded. Build from the repo root:
#   docker build -f deploy/Dockerfile -t tailbee .

# Base images are overridable, e.g. to use a registry mirror:
#   --build-arg NODE_IMAGE=mirror.gcr.io/library/node:22-alpine
ARG NODE_IMAGE=node:22-alpine
ARG GO_IMAGE=golang:1.26-alpine
ARG RUNTIME_IMAGE=gcr.io/distroless/static-debian12

# Both build stages run on the builder's own CPU: the UI is the same everywhere and Go
# cross-compiles, so no other architecture has to be emulated.
FROM --platform=$BUILDPLATFORM ${NODE_IMAGE} AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
COPY api/ /src/api/
RUN mkdir -p /src/internal/web/dist && npx tsc -b && npx vite build

FROM --platform=$BUILDPLATFORM ${GO_IMAGE} AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/internal/web/dist ./internal/web/dist
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/tailbee ./cmd/hub \
 && mkdir -p /out/data

FROM ${RUNTIME_IMAGE}
COPY --from=build /out/tailbee /tailbee
# Owned by the nonroot user so `--user 65532` works too; the named volume inherits this.
COPY --from=build --chown=65532:65532 /out/data /data
ENV TAILBEE_DATA_DIR=/data TAILBEE_ADDR=:7070
EXPOSE 7070
VOLUME ["/data"]
# Runs as root by default because the Docker socket is root-owned; that keeps the one-line
# `docker run` zero-config. Tailbee only issues read calls. To run unprivileged, use
# `--user 65532 --group-add $(stat -c %g /var/run/docker.sock)` (see README).
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s CMD ["/tailbee", "healthcheck"]
ENTRYPOINT ["/tailbee"]
