# syntax=docker/dockerfile:1

# ---------- 1. 前端构建（Vue 3 + Vite → public/admin） ----------
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# ---------- 2. 后端构建（Go 单二进制） ----------
FROM golang:1.27-alpine AS backend
WORKDIR /src
RUN apk add --no-cache ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/public/admin ./public/admin
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/modra .

# ---------- 3. 运行镜像 ----------
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S modra && adduser -S -G modra modra
WORKDIR /app
COPY --from=backend /out/modra /app/modra
COPY --from=backend /src/public/admin /app/public/admin
COPY --from=backend /src/public/cms-assets /app/public/cms-assets
COPY --from=backend /src/view /app/view
COPY --from=backend /src/config /app/config
RUN mkdir -p /app/storage/uploads /app/storage/chunks /app/storage/logs /app/public/cms-assets \
    && chown -R modra:modra /app/storage
USER modra
ENV RISEGO_APP_ADDR=:8080 \
    TZ=Asia/Shanghai
EXPOSE 8080
VOLUME ["/app/storage"]
HEALTHCHECK --interval=30s --timeout=3s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1:8080/readyz || exit 1
CMD ["/app/modra", "serve"]
