# Dunlin 镜像。当前阶段只包含 Go API 服务，尚未内嵌前端。
# 构建、运行、反向代理与备份说明见 docs/deployment.md。

# ---------- 构建阶段 ----------
# 在构建机原生平台上编译，再交叉编译到目标平台（当前只发布 linux/amd64）。
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build

ARG TARGETOS
ARG TARGETARCH

WORKDIR /src/backend

# 先只复制模块文件下载依赖，依赖未变化时可复用这一层缓存。
COPY backend/go.mod backend/go.sum ./
RUN go mod download

# 后端源码（含 go:embed 的数据库迁移）。
# 后续内嵌前端时：在前端构建阶段生成静态资源，复制到后端 go:embed 的目录里，
# 再执行下面的 go build；运行阶段与镜像入口无需改变。
COPY backend/ ./

RUN CGO_ENABLED=0 GOOS="${TARGETOS:-linux}" GOARCH="${TARGETARCH:-amd64}" \
    go build -trimpath -ldflags="-s -w" -o /out/dunlin ./cmd/dunlin

# ---------- 运行阶段 ----------
FROM alpine:3.25 AS runtime

ARG VERSION=dev
ARG REVISION=""

LABEL org.opencontainers.image.title="Dunlin" \
      org.opencontainers.image.description="Self-hosted web terminal with server-side SSH sessions (API server; web UI not yet embedded)" \
      org.opencontainers.image.url="https://github.com/teemosun/dunlin" \
      org.opencontainers.image.source="https://github.com/teemosun/dunlin" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"

# ca-certificates：出站 TLS（如 HTTP 代理的 CONNECT/TLS）需要系统根证书。
# 健康检查使用 BusyBox 自带的 wget，不额外安装 curl。
# 固定 uid/gid 10001，/data 归该用户所有（目录权限 0700）。
RUN apk add --no-cache ca-certificates \
    && addgroup -g 10001 -S dunlin \
    && adduser -u 10001 -S -D -H -G dunlin -s /sbin/nologin dunlin \
    && mkdir -p /data \
    && mkdir -p /usr/share/licenses/dunlin \
    && chown 10001:10001 /data \
    && chmod 0700 /data

COPY --from=build --chmod=0755 /out/dunlin /usr/local/bin/dunlin
COPY --chmod=0755 docker/entrypoint.sh docker/healthcheck.sh /usr/local/bin/
COPY --chmod=0644 LICENSE /usr/share/licenses/dunlin/LICENSE

# DUNLIN_LISTEN_ADDR 不在此设置：entrypoint 会在未设置时使用 0.0.0.0:${PORT:-8080}。
ENV DUNLIN_DATA_DIR=/data \
    PORT=8080

WORKDIR /data
USER 10001:10001
VOLUME ["/data"]
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/usr/local/bin/healthcheck.sh"]

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
