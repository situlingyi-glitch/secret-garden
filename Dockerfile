# syntax=docker/dockerfile:1
# 多阶段构建：构建阶段编译 4 个入口，运行阶段只保留二进制与迁移脚本。
# 口径（架构 §1.4）：api / worker / cron 使用同一镜像、不同启动命令。

# ---------- 构建阶段 ----------
FROM golang:1.23-alpine AS builder
WORKDIR /src

ENV CGO_ENABLED=0 \
    GOOS=linux

# 依赖层单独缓存，源码变更不会重复下载模块
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
 && go build -trimpath -ldflags="-s -w" -o /out/cron ./cmd/cron \
 && go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

# ---------- 运行阶段 ----------
FROM alpine:3.20 AS runtime
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S app && adduser -S -G app app

WORKDIR /app
COPY --from=builder /out/ /app/
COPY --from=builder /src/migrations /app/migrations

USER app
EXPOSE 8080

# 默认启动 API；worker / cron 通过 command 覆盖
ENTRYPOINT ["/app/api"]
