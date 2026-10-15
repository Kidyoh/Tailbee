# syntax=docker/dockerfile:1.7
# Koozle: single static binary with the web UI embedded. Build from the repo root:
#   docker build -f deploy/Dockerfile -t koozle .

FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
COPY api/ /src/api/
RUN mkdir -p /src/internal/web/dist && npx tsc -b && npx vite build

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/internal/web/dist ./internal/web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/koozle ./cmd/hub \
 && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/koozle /koozle
# /data must be writable by the nonroot user; the named volume inherits this ownership.
COPY --from=build --chown=65532:65532 /out/data /data
ENV KOOZLE_DATA_DIR=/data KOOZLE_ADDR=:7070
EXPOSE 7070
VOLUME ["/data"]
# Reading the Docker socket usually needs root or the docker group; see README.
USER 65532:65532
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s CMD ["/koozle", "healthcheck"]
ENTRYPOINT ["/koozle"]
