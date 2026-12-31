# Dunlin 镜像：Go 后端 + 内嵌 React 前端（单二进制）。
# 镜像自带由当前 frontend/ 源码在构建阶段真实构建的 UI；运行阶段没有 Node。
# 构建、运行、反向代理与备份说明见 docs/deployment.md。

# ---------- 前端构建阶段 ----------
# 用前端 lockfile 安装并构建，产物在 /src/frontend/dist；不依赖仓库里可能
# 过期的嵌入目录（该目录在 git 中只保留 .gitkeep）。
FROM --platform=$BUILDPLATFORM node:24-alpine AS web

WORKDIR /src/frontend

# 先只复制依赖清单，依赖未变化时可复用 npm 缓存层。
COPY frontend/package.json frontend/package-lock.json ./
# 构建机可能没有外网：这里沿用 Docker 预定义的代理构建参数（不写死代理地址）。
RUN --mount=type=cache,target=/root/.npm \
    npm ci --no-audit --no-fund

# 只复制构建需要的源码与静态资源；node_modules 来自上一阶段安装。
COPY frontend/index.html frontend/tsconfig.json frontend/vite.config.ts ./
COPY frontend/public ./public
COPY frontend/src ./src

RUN npm run build --silent

# ---------- Go 构建阶段 ----------
# 在构建机原生平台上编译，再交叉编译到目标平台（当前只发布 linux/amd64）。
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build

ARG TARGETOS
ARG TARGETARCH

WORKDIR /src/backend

# 先只复制模块文件下载依赖，依赖未变化时可复用这一层缓存。
COPY backend/go.mod backend/go.sum ./
RUN go mod download

# 后端源码（含 go:embed 的数据库迁移）。
COPY backend/ ./

# 用前端阶段真实构建的产物覆盖 go:embed 目录，保证镜像与当前 frontend 源码
# 一致；仓库内可能残留的旧构建产物不会进入镜像。
RUN rm -rf ./internal/webui/dist
COPY --from=web /src/frontend/dist ./internal/webui/dist

RUN CGO_ENABLED=0 GOOS="${TARGETOS:-linux}" GOARCH="${TARGETARCH:-amd64}" \
    go build -trimpath -ldflags="-s -w" -o /out/dunlin ./cmd/dunlin

# ---------- 运行阶段 ----------
FROM alpine:3.25 AS runtime

ARG VERSION=dev
ARG REVISION=""

LABEL org.opencontainers.image.title="Dunlin" \
      org.opencontainers.image.description="Self-hosted web terminal with server-side SSH sessions and an embedded browser UI" \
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
