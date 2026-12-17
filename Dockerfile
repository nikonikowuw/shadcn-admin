# syntax=docker/dockerfile:1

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

RUN apk add --no-cache ca-certificates tzdata \
  && addgroup -S tianshu \
  && adduser -S -G tianshu tianshu

COPY --from=go-builder /out/tianshu /app/tianshu
COPY server/configs/config.yaml /app/config.yaml

USER tianshu

ENV TIANSHU_SERVER__HOST=0.0.0.0 \
    TIANSHU_SERVER__PORT=8080

EXPOSE 8080

HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1

ENTRYPOINT ["/app/tianshu", "-config", "/app/config.yaml"]
