# syntax=docker/dockerfile:1.7
# Koozle: single static binary with the web UI embedded. Build from the repo root:
#   docker build -f deploy/Dockerfile -t koozle .

# Base images are overridable, e.g. to use a registry mirror:
#   --build-arg NODE_IMAGE=mirror.gcr.io/library/node:22-alpine
ARG NODE_IMAGE=node:22-alpine
ARG GO_IMAGE=golang:1.26-alpine
ARG RUNTIME_IMAGE=gcr.io/distroless/static-debian12

FROM ${NODE_IMAGE} AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
COPY api/ /src/api/
RUN mkdir -p /src/internal/web/dist && npx tsc -b && npx vite build

FROM ${GO_IMAGE} AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/internal/web/dist ./internal/web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/koozle ./cmd/hub \
 && mkdir -p /out/data

FROM ${RUNTIME_IMAGE}
COPY --from=build /out/koozle /koozle
# Owned by the nonroot user so `--user 65532` works too; the named volume inherits this.
COPY --from=build --chown=65532:65532 /out/data /data
ENV KOOZLE_DATA_DIR=/data KOOZLE_ADDR=:7070
EXPOSE 7070
VOLUME ["/data"]
# Runs as root by default because the Docker socket is root-owned; that keeps the one-line
# `docker run` zero-config. Koozle only issues read calls. To run unprivileged, use
# `--user 65532 --group-add $(stat -c %g /var/run/docker.sock)` (see README).
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s CMD ["/koozle", "healthcheck"]
ENTRYPOINT ["/koozle"]
