# syntax=docker/dockerfile:1
#
# Tianshu production image (single binary with embedded SPA assets).
#
# The runtime image is driven purely by environment variables:
#   - No YAML config is copied into the image. The server defaults to
#     `-config server/configs/config.yaml`, which does not exist in the image and
#     is silently ignored by config.Load (defaults + env vars only).
#   - Required runtime environment (supply with `--env-file` / orchestrator secrets):
#       TIANSHU_DATABASE__DSN=<postgres dsn>
#       TIANSHU_AUTH__JWT_SECRET=<random >=32-byte secret, never the dev default>
#     Production validation also requires TIANSHU_AUTH__COOKIE_SECURE=true and
#     rejects TIANSHU_DATABASE__AUTO_MIGRATE=true.
#   - Migrations are NOT applied on startup in production. Run them once before
#     starting the app (reads the same environment variables):
#       docker run --rm --env-file .env.production tianshu:latest -migrate-only

FROM node:24-alpine AS web-builder
WORKDIR /app/web

RUN corepack enable && corepack prepare pnpm@12.23.0 --activate

COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile

COPY web/ ./
RUN pnpm run build

FROM golang:1.27-alpine AS go-builder
WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY server/ ./server/
COPY web/embed_stub.go web/embed_prod.go ./web/
COPY --from=web-builder /app/web/dist ./web/dist

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -tags embed_web -ldflags="-s -w" -o /out/tianshu ./server/cmd/server

FROM alpine:3.21 AS runtime
WORKDIR /app

LABEL org.opencontainers.image.title="tianshu" \
      org.opencontainers.image.description="Tianshu single-binary admin console (Go API + embedded React SPA)"

RUN apk add --no-cache ca-certificates tzdata \
  && addgroup -S tianshu \
  && adduser -S -G tianshu tianshu \
  && mkdir -p /app/data \
  && chown tianshu:tianshu /app/data

COPY --from=go-builder /out/tianshu /app/tianshu

USER tianshu

# Production defaults. TIANSHU_DATABASE__DSN and TIANSHU_AUTH__JWT_SECRET must be
# provided at runtime; auth.cookie_secure=true is also enforced by production validation.
ENV TIANSHU_APP__ENV=production \
    TIANSHU_SERVER__HOST=0.0.0.0 \
    TIANSHU_SERVER__PORT=8080 \
    TIANSHU_AUTH__COOKIE_SECURE=true

EXPOSE 8080

HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1

ENTRYPOINT ["/app/tianshu"]
