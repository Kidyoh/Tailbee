# Tailbee's public demo on a Hugging Face Docker Space.
#
# Copy this file and README.md into a new Space (SDK: Docker). The Space builds Tailbee from
# GitHub, so a "Factory rebuild" in the Space settings picks up the latest code. Set
# TAILBEE_REF (Space variable or --build-arg) to build a branch or tag other than main, and
# TAILBEE_REPO to build from another repository (it must be public).
ARG TAILBEE_REPO=kidyoh/tailbee
ARG TAILBEE_REF=main

FROM alpine:3.22 AS source
ARG TAILBEE_REPO
ARG TAILBEE_REF
RUN apk add --no-cache git && git clone --depth 1 --branch "${TAILBEE_REF}" "https://github.com/${TAILBEE_REPO}" /src

FROM node:22-alpine AS web
WORKDIR /src/web
COPY --from=source /src/web/package.json /src/web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY --from=source /src/web/ ./
COPY --from=source /src/api/ /src/api/
RUN mkdir -p /src/internal/web/dist && npx tsc -b && npx vite build

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY --from=source /src/go.mod /src/go.sum ./
RUN go mod download
COPY --from=source /src/ ./
COPY --from=web /src/internal/web/dist ./internal/web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=demo" -o /out/tailbee ./cmd/hub && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/tailbee /tailbee
# Spaces run the container as user 1000.
COPY --from=build --chown=1000:1000 /out/data /data
USER 1000
# Sandbox: a shared demo account, alerts never sent, visitors' changes reset daily.
# Hugging Face's proxy terminates HTTPS and connects from a private address.
ENV TAILBEE_ADDR=:7860 \
    TAILBEE_DATA_DIR=/data \
    TAILBEE_SANDBOX=true \
    TAILBEE_DEMO=true \
    TAILBEE_DOCKER=false \
    TAILBEE_RETENTION=2d \
    TAILBEE_RETENTION_SIZE=2GB \
    TAILBEE_SECURE_COOKIE=true \
    TAILBEE_TRUSTED_PROXIES=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,127.0.0.1/32 \
    TAILBEE_LOG_FORMAT=json
EXPOSE 7860
ENTRYPOINT ["/tailbee"]
