# Dunlin 部署

本文说明 Docker 镜像、GitHub Actions 构建、Docker Compose 示例、反向代理、健康检查与备份。
镜像包含 Go 后端与**内嵌的 React 前端**：同一个二进制、同一来源（`https://<你的域名>/`）提供界面与
`/api/v1/...`；镜像构建阶段用 Node 24 从当前 `frontend/` 源码真实构建前端并嵌入，运行阶段没有 Node。
前端页面（认证、主机、终端、快速连接、Files、Monitor、API Key、审计、设置）已全部实现（见 [frontend/README.md](../frontend/README.md)）。

所有配置都通过 `DUNLIN_*` 环境变量注入；程序**不读取**任何配置文件。完整变量表见
[backend/README.md](../backend/README.md)，接口约定见 [backend/API.md](../backend/API.md)。

## 1. 镜像与标签

- 镜像：`ghcr.io/teemosun/dunlin`（由 [Dockerfile](../Dockerfile) 构建）。
- 平台：仅 `linux/amd64`。不构建多架构镜像，也不使用 QEMU 模拟。
- 运行时：Alpine，非 root 用户 `dunlin`（uid/gid `10001`），数据目录 `/data`（`VOLUME`）。
- 入口：`docker/entrypoint.sh`。未设置 `DUNLIN_LISTEN_ADDR` 时设为 `0.0.0.0:${PORT:-8080}`，
  然后 `exec` 二进制。容器内默认监听所有网卡，由 `-p` 或 Compose 的端口映射决定对外暴露。
- 镜像内没有 Node/npm、编译工具、curl 或 sqlite3（前端在构建阶段编译进二进制）；健康检查使用 BusyBox 自带的 `wget`。
- 已安装 `ca-certificates`（出站 TLS，例如 HTTP 代理的 CONNECT/TLS）；MIT 许可证副本位于
  `/usr/share/licenses/dunlin/LICENSE`。

### 标签

镜像标签由 [.github/workflows/docker.yml](../.github/workflows/docker.yml) 中的 `docker/metadata-action`
生成：

| 标签 | 生成时机 |
| --- | --- |
| `latest` | 推送到默认分支 `main`（以及默认分支上的 `workflow_dispatch`） |
| `YYYYMMDD`（如 `20261231`） | 同上；同一天多次构建会覆盖当天的日期标签 |
| `1.2.3`、`1.2`、`1` | 推送语义化版本标签 `v1.2.3` 时 |
| `sha-<短 commit SHA>`（如 `sha-860c190`） | 每次推送构建 |

`latest` 与日期标签只在默认分支生成，避免 tag 构建与 main 构建在同一天互相覆盖。生产部署建议固定到
某个语义化版本或 `sha-<...>` 标签，而不是长期跟随 `latest`。

### GitHub Actions 与 GHCR

- 触发：push 到 `main`、推送 `v*.*.*` 标签、手动 `workflow_dispatch`；针对 `main` 的 PR 在改动
  Dockerfile、`.dockerignore`、`docker/`、`backend/`、`frontend/`、`scripts/`、`Makefile` 或该 workflow
  时只构建验证，不登录、不推送（前端改动也会真实走一遍 Node 构建阶段）。
- 权限：`contents: read`、`packages: write`；登录 GHCR 使用 `${{ github.actor }}` 与
  `${{ secrets.GITHUB_TOKEN }}`，不需要额外配置 PAT。
- 仅构建 `linux/amd64`，使用 GitHub Actions 缓存（`type=gha`）。产物推送到
  `ghcr.io/<owner>/<repo>`，本仓库即 `ghcr.io/teemosun/dunlin`。
- 新发布的 GHCR 包默认是**私有**的。公开拉取前，需要在仓库的 Packages 页面进入对应包的设置，
  把可见性改为 Public（企业/组织可能有自己的包可见性策略）。镜像的
  `org.opencontainers.image.source` 标签用于把包关联到仓库。
- 私有包拉取：用带 `read:packages` 权限的 PAT 登录：

  ```bash
  echo "$GHCR_TOKEN" | docker login ghcr.io -u <github-username> --password-stdin
  ```

  公开包可以匿名 `docker pull`，无需登录。

### 本地构建

```bash
docker build --platform linux/amd64 -t dunlin:local .
# 或
docker buildx build --platform linux/amd64 -t dunlin:local --load .
# 或（等价，带本地标签）
make docker
```

Dockerfile 是多阶段构建：

1. **web 阶段**（`node:24-alpine`）：只复制 `frontend/package.json`、`package-lock.json` 后
   `npm ci`（复用 npm 缓存层），再复制 `frontend/index.html`、`src/`、`public/` 与 Vite/TS 配置，
   运行 `npm run build` 生成 `dist/`（index.html、哈希 JS/CSS、字体、`theme-init.js`、`mark.svg`）。
2. **build 阶段**（`golang:1.27-alpine`）：复制 Go 模块与源码，用 web 阶段的 `dist/` 覆盖
   `backend/internal/webui/dist/`，再 `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w"`。
   镜像里的前端一定来自当前 `frontend/` 源码，不依赖仓库中可能残留的旧嵌入产物。
3. **runtime 阶段**（`alpine:3.25`）：只复制二进制、entrypoint/healthcheck 脚本与 MIT 许可证；
   非 root uid 10001、`/data`（0700）、`HEALTHCHECK`、`EXPOSE 8080` 与既有约定一致，没有 Node。

构建阶段需要下载 npm 包、Go 模块并安装 Alpine 软件包（`ca-certificates`）。网络受限时可使用 Docker
预定义的代理构建参数（不写进 Dockerfile 或镜像），例如：

```bash
docker build --platform linux/amd64 -t dunlin:local \
  --build-arg HTTP_PROXY=http://<proxy>:<port> \
  --build-arg HTTPS_PROXY=http://<proxy>:<port> \
  --build-arg NO_PROXY=localhost,127.0.0.1 .
```

`npm ci` 会打印 esbuild postinstall 未允许执行的警告；Vite 构建在该环境下正常（已实测），无需处理。
`node:24-alpine` 镜像首次构建需从 Docker Hub 拉取；内网环境请先在可联网机器上预拉取或使用镜像源。

## 2. 加密主密钥

`DUNLIN_ENCRYPTION_KEY` 是唯一必填的配置：32 字节随机密钥，编码为 Base64（标准或 URL 安全、带或不带
填充）或 64 位 hex。缺失、长度不对或格式错误时进程拒绝启动；不会自动生成，也不会落盘。

生成一次并长期复用：

```bash
openssl rand -base64 32
# 或：openssl rand -hex 32
```

- 把密钥存进密码管理器/密钥管理系统，**不要**提交到 Git、写入镜像、放进 `docker-compose.yml`，
  也不要和数据库备份放在同一个位置。
- 这个密钥用于加密主机凭据（密码、私钥、口令、代理密码）与 TOTP secret。**密钥丢失后这些已加密数据
  永远无法解密**：主机凭据需逐台重新录入；TOTP 可以先用恢复码登录再重新绑定。
- 更换密钥等同于丢弃旧的加密数据和未过期的 pending token；当前版本不支持密钥轮换。
- 无论用 `-e` 还是 `--env-file`，容器的环境变量对有权访问 Docker 的本机用户可见；请限制 Docker 权限。

## 3. 最小启动示例（docker run）

```bash
# 下面两步只在首次创建时执行一次；已有密钥时不要再生成，直接复用并备份。
install -d -m 700 "$HOME/.config/dunlin"
openssl rand -base64 32 > "$HOME/.config/dunlin/encryption-key"
chmod 600 "$HOME/.config/dunlin/encryption-key"

docker run -d --name dunlin --restart unless-stopped \
  -p 127.0.0.1:8080:8080 \
  -e DUNLIN_ENCRYPTION_KEY="$(cat "$HOME/.config/dunlin/encryption-key")" \
  -v dunlin-data:/data \
  ghcr.io/teemosun/dunlin:latest
```

只想暴露到本机回环地址时，上面的 `127.0.0.1:8080:8080` 就足够；对外访问请交给反向代理（第 5 节），
不要直接发布 `0.0.0.0:8080`。镜像已经提供的数据目录、监听地址、端口默认值：

| 设置 | 镜像默认 | 说明 |
| --- | --- | --- |
| `DUNLIN_DATA_DIR` | `/data` | SQLite 与后续数据都在这里，已随镜像创建并归属 uid 10001 |
| `PORT` | `8080` | entrypoint 用它拼出默认监听地址 `0.0.0.0:$PORT` |
| `DUNLIN_LISTEN_ADDR` | 未设置 | 未设置时由 entrypoint 设为 `0.0.0.0:${PORT:-8080}`；显式设置时优先 |
| 健康检查 | 镜像自带 | `GET /healthz`，见第 6 节 |

其余常用变量（均按需设置，不写死在镜像里）：`DUNLIN_LOG_LEVEL`（默认 `info`）、`DUNLIN_PUBLIC_URL`、
`DUNLIN_TRUSTED_PROXIES`、`DUNLIN_COOKIE_SECURE`（默认 `auto`）、`DUNLIN_SETUP_TOKEN`、
`DUNLIN_SESSION_TTL` 等；完整列表与语义见 [backend/README.md](../backend/README.md)。

需要更多变量时，建议用权限为 `0600` 的 env 文件，避免密钥留在 shell 历史里：

```bash
printf 'DUNLIN_ENCRYPTION_KEY=%s\n' "$(cat "$HOME/.config/dunlin/encryption-key")" \
  > "$HOME/.config/dunlin/dunlin.env"
chmod 600 "$HOME/.config/dunlin/dunlin.env"

docker run -d --name dunlin --restart unless-stopped \
  -p 127.0.0.1:8080:8080 \
  --env-file "$HOME/.config/dunlin/dunlin.env" \
  -v dunlin-data:/data \
  ghcr.io/teemosun/dunlin:latest
```

（`--env-file` 同样会被 `docker inspect` 看到，它只解决 shell 历史与文件权限问题。）

### 确认启动与首次初始化

```bash
curl -fsS http://127.0.0.1:8080/healthz
# {"status":"ok"}

curl -fsS http://127.0.0.1:8080/api/v1/auth/status
# {"initialized":false,"setup_token_required":false}
```

浏览器打开 `http://127.0.0.1:8080/` 会由镜像内嵌的前端根据 `/api/v1/auth/status` 自动进入
首次初始化（`/setup`）或登录页（`/login`）。也可以用 API 初始化管理员（完整字段与响应见
[backend/API.md](../backend/API.md)）：

```bash
curl -sS -c dunlin.cookies \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"replace-with-a-long-password"}' \
  http://127.0.0.1:8080/api/v1/auth/setup
```

若设置了 `DUNLIN_SETUP_TOKEN`，还需加请求头 `X-Setup-Token: <token>`。初始化成功返回 201、设置
HttpOnly 会话 Cookie，并在响应中返回 `csrf_token`；之后修改状态的请求都要带 `X-CSRF-Token`。
在把实例暴露到公网之前，建议先完成初始化；如果暂时无法完成，请设置 `DUNLIN_SETUP_TOKEN` 防止被他人抢占。

## 4. Docker Compose

仓库根目录的 [docker-compose.yml](../docker-compose.yml) 是示例部署：

- 镜像默认 `ghcr.io/teemosun/dunlin:latest`，可用 `DUNLIN_IMAGE` 覆盖（例如本地构建的 `dunlin:local`）。
- 只发布 `127.0.0.1:8080:8080`；容器内仍由 entrypoint 监听 `0.0.0.0:8080`。
- `DUNLIN_ENCRYPTION_KEY` 必须由外部提供；缺少时 Compose 会报错而不是以空值启动。
- 数据写入 compose 文件同目录的 `./data`（绑定挂载到容器 `/data`）；镜像自带健康检查。首次启动前需创建目录并交给容器用户（uid/gid 10001）。
- `restart: unless-stopped`，并给出 20 秒的停止宽限期，让后端完成优雅退出（后端默认等待 10 秒）。

### 启动

```bash
export DUNLIN_ENCRYPTION_KEY="$(cat "$HOME/.config/dunlin/encryption-key")"
docker compose up -d
docker compose ps
```

也可以使用未提交的 env 文件完成变量插值：

```bash
docker compose --env-file "$HOME/.config/dunlin/dunlin.env" up -d
```

Compose 会自动读取项目目录下的 `.env`，但该文件已被 `.gitignore`/`.dockerignore` 忽略；更推荐把密钥
放在仓库之外。修改配置示例（如反向代理相关变量）后，用下面的命令检查最终配置，再重建容器：

```bash
docker compose config
docker compose up -d
```

`docker compose config` 会把插值后的 `DUNLIN_ENCRYPTION_KEY` 等敏感值打印到终端，请勿把输出贴到公开
日志或 issue 中。

### 数据目录与权限

示例 compose 使用相对路径绑定挂载 `./data:/data`，数据直接落在 compose 文件同目录的 `data/` 下
（SQLite 文件 `dunlin.db` 及可能的 `-wal`/`-shm`）。首次启动前：

```bash
mkdir -p ./data
sudo chown -R 10001:10001 ./data
sudo chmod 700 ./data
```

容器以 uid/gid `10001` 运行；宿主机目录属主不匹配时会因无法写 SQLite 文件而启动失败。rootless Docker 或
启用用户命名空间时，需要按映射后的 uid 调整。

也可以改用 Docker 命名卷（`-v dunlin-data:/data`）；命名卷与绑定挂载二选一，已用其中一种的部署切换前
要先迁移数据，否则会以空库启动。

## 5. 反向代理与对外访问

镜像不提供内置 TLS/ACME，也不支持子路径部署（`BASE_PATH` 不在本期范围）。请让 Nginx、Caddy、Lucky 等
反向代理终止 TLS，并让 Dunlin 只监听/发布在回环地址或内网。

需要设置的关键变量：

| 变量 | 建议 | 说明 |
| --- | --- | --- |
| `DUNLIN_PUBLIC_URL` | `https://dunlin.example.com` | 浏览器实际访问的源，必须与浏览器地址栏的 scheme + host + port 完全一致；不能带路径、查询串或 userinfo。设置后 Origin 校验只接受该源，并按它决定 Secure Cookie 与 HSTS。 |
| `DUNLIN_TRUSTED_PROXIES` | 代理实际直连后端的 IP 或 CIDR，逗号分隔 | 只有当直连对端属于该列表时才信任 `X-Forwarded-For` / `X-Forwarded-Proto`。留空则一律不信任转发头。 |
| `DUNLIN_COOKIE_SECURE` | 保持默认 `auto` | TLS 终止在代理时，需让后端识别请求为 HTTPS（可信代理的 `X-Forwarded-Proto: https` 或 `DUNLIN_PUBLIC_URL=https://...`），Cookie 才会带 `Secure`。不要对公网实例设为 `false`。 |

`DUNLIN_TRUSTED_PROXIES` 的一个常见误区：代理在宿主机上请求 `127.0.0.1:8080` 时，经过 Docker 端口映射后，
后端看到的对端通常是 Docker 网络的网关地址（如 `172.18.0.1`），而不是 `127.0.0.1`。请用实际值，并尽量收窄
到代理所在地址/网段，例如：

```bash
# 示例：按 `docker network inspect <compose 网络>` 得到的网关调整
DUNLIN_TRUSTED_PROXIES=172.18.0.1
```

如果代理也是 Compose 网络中的容器，就填它的容器 IP/CIDR。不要为了省事信任所有来源。

反向代理需要保留 `Host` 并传递 `X-Forwarded-For`、`X-Forwarded-Proto`，同时转发 WebSocket 的
`Upgrade` / `Connection` 头。Nginx 示例（`map` 放在 `http` 块）：

```nginx
map $http_upgrade $connection_upgrade {
    default upgrade;
    ''      close;
}

server {
    listen 443 ssl;
    server_name dunlin.example.com;
    # ssl_certificate / ssl_certificate_key ...

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $connection_upgrade;
        proxy_read_timeout 3600s;
    }
}
```

Caddy 示例（自动处理 WebSocket 与转发头）：

```caddyfile
dunlin.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

使用 Lucky 等图形化代理时，同样要开启 WebSocket 支持，并确认转发头与上面一致。建议代理保留 `Host`，
并让 `DUNLIN_PUBLIC_URL` 与浏览器实际访问的源完全一致；`PUBLIC_URL` 留空或与访问源不一致时，登录与
WebSocket 的同源校验可能失败。

## 6. 健康检查

- 接口：`GET /healthz`，无需认证，不写访问日志。返回
  - `200 {"status":"ok"}`
  - 数据库 `Ping` 失败（2 秒超时）时 `503 {"status":"unavailable"}`
- Docker 镜像自带 `HEALTHCHECK`：每 30 秒一次、超时 5 秒、启动宽限 10 秒、连续 3 次失败标记为
  `unhealthy`。它用 `wget` 请求 `DUNLIN_LISTEN_ADDR`（或 `PORT` 推导出的地址）上的 `/healthz`；
  脚本名为 `/usr/local/bin/healthcheck.sh`。如果显式把 `DUNLIN_LISTEN_ADDR` 设成容器不可达的地址，
  健康检查也会失败。
- 查看状态：

  ```bash
  docker inspect --format '{{.State.Health.Status}}' dunlin
  docker inspect --format '{{json .State.Health}}' dunlin
  docker compose ps
  ```

- **健康检查本身不会让容器自动重启。** Docker/Compose 不会因为 `unhealthy` 重启容器；需要自动恢复时，
  请使用外部进程/服务管理器或监控。`restart: unless-stopped` 只处理进程退出。

## 6.1 日志

- 默认将结构化 JSON 日志写到 stdout（推荐 Docker / systemd 部署方式，由容器运行时或 journald 负责收集与轮转）。
- 直接运行二进制且没有外部日志收集时，可设置 `DUNLIN_LOG_FILE=/data/dunlin.log` 将同一 JSON 日志写入文件；
  配套变量：`DUNLIN_LOG_MAX_SIZE`（默认 `50MiB`）、`DUNLIN_LOG_MAX_BACKUPS`（默认 `5`，`0` 表示不保留旧文件）、
  `DUNLIN_LOG_COMPRESS`（默认 `false`，轮转后 gzip）。按大小轮转并保留固定数量的备份；**不按时间清理**，如需按时间
  清理请在宿主机配置 logrotate。配置了 `DUNLIN_LOG_FILE` 但无法打开文件（目录不存在/权限不足）时进程启动失败并报错，
  不会静默改回 stdout；日志目录需要预先存在并可被运行用户（容器内 uid 10001）写入，例如 `/data`。
- 日志不包含密码、私钥、token、恢复码、文件内容、命令文本或终端输出；详情见 [backend/README.md](../backend/README.md)。
- 同一日志文件不支持多个进程同时写入（单实例部署即可）。

## 7. 备份与恢复

数据在 compose 同目录的 `data/`（绑定挂载到容器 `/data`，SQLite 文件 `dunlin.db` 及可能的
`-wal`/`-shm`）。使用命名卷的部署则位于卷 `dunlin-data`。
**数据库快照与 `DUNLIN_ENCRYPTION_KEY` 必须分开备份**；两者缺一不可恢复已加密的数据。

### 备份数据目录

先停容器以获得一致性快照（镜像内没有 `sqlite3`，不做在线备份）。以下命令把归档写到宿主机当前目录的
`backups/`：

```bash
mkdir -p backups
docker compose stop dunlin
docker run --rm \
  -v "$PWD/data":/data:ro \
  alpine:3.25 \
  tar czf - -C /data . > "backups/dunlin-data-$(date +%F-%H%M%S).tgz"
docker compose start dunlin
```

（命名卷部署把 `"$PWD/data"` 换成 `dunlin-data`，并保留 `--user 10001:10001`。）

确认归档内容后再轮换旧备份。主密钥单独存放在密码管理器/密钥管理系统里；不要把密钥放进 `backups/`。

### 恢复

确认目标目录、归档和密钥都正确后再执行（会清空 `data/` 现有内容）：

```bash
docker compose stop dunlin
docker run --rm \
  -v "$PWD/data":/data \
  -v "$PWD/backups":/backup:ro \
  alpine:3.25 \
  sh -c 'rm -rf /data/* && tar xzf /backup/<archive>.tgz -C /data && chown -R 10001:10001 /data'
docker compose start dunlin
```

恢复后确认 `data/` 的属主为 `10001:10001`；命名卷部署把 `"$PWD/data"` 换成 `dunlin-data`。

启动时必须使用与备份时相同的 `DUNLIN_ENCRYPTION_KEY`。密钥丢失时：主机凭据无法解密，需要重新录入
（连接测试会报告 `credential_unreadable`）；TOTP 可用恢复码登录后重新绑定。当前版本没有密钥轮换或
管理 CLI。

## 8. 前端、静态资源与当前限制

### 镜像内的前端

- 镜像自带前端，由构建阶段的 Node 24 从当前 `frontend/` 源码构建；运行镜像没有 Node，也不需要
  任何静态文件卷。`backend/internal/webui` 用 `go:embed` 把产物编译进二进制，并同源提供。
- 根路径与客户端路由（`/login`、`/setup`、`/hosts/1/terminal` 等）返回 `index.html`；`/assets/*`、
  `/fonts/*`、`/theme-init.js`、`/mark.svg` 返回真实文件。不存在的资产与目录路径返回 JSON 404，
  不会回退到页面；未知的 `/api/...` 仍是 JSON `not_found`；`/healthz` 不变。
- 缓存：`index.html` 不缓存（`no-store`），哈希资产 `/assets/*` 长缓存（`immutable`），字体一天，
  稳定名文件（`theme-init.js`、`mark.svg`）`no-cache`。API、健康检查与错误响应仍为 `no-store`。
- 安全头（CSP、nosniff、frame、referrer、permissions-policy、CORP/COOP、HSTS）对所有响应保留；
  CSP 仍为无内联脚本/样式，未放宽。
- 不实现子路径部署（`base '/'`），不做响应压缩；需要压缩时在反向代理上开启 gzip/brotli。

### 从源码构建（不使用 Docker）

仓库的 Go 模块在 `backend/`，构建产物需先复制进嵌入目录。根目录 `Makefile` 提供：

```bash
make frontend    # cd frontend && npm ci && npm run build（需要 Node 24 / npm 11）
make sync-web    # 把 frontend/dist 复制到 backend/internal/webui/dist（并校验产物齐全）
make build       # sync-web + CGO_ENABLED=0 go build（输出 ./dunlin，含真实前端；缺 dist 时自动先 make frontend）
make test        # go test -count=1 ./...（不需要 Node；使用构建时嵌入的产物）
make vet         # go vet ./...
make bench       # 热点基准
make docker      # docker build --platform linux/amd64 -t dunlin:local .
make compose-check  # 用随机测试密钥校验 docker-compose.yml（不启动）
```

只运行 `cd backend && go build ./...` 或 `go test ./...` 不需要 Node 或网络；但干净 checkout 中
`backend/internal/webui/dist/` 只有 `.gitkeep`，这样构建出的二进制在 `/` 与所有前端路径返回一段
“前端尚未构建，请使用 make build 或 Docker”的说明页（API 正常）。**`make build` 或 Docker 镜像
一定包含真实前端**。不要提交 `frontend/dist` 或 `backend/internal/webui/dist/` 下的生成文件
（已被 `.gitignore` 忽略）。

前端开发使用 Vite：`cd frontend && npm run dev`，`/api` 与 `/healthz` 代理到 `127.0.0.1:8080`
（`VITE_API_TARGET` 可覆盖）；生产由 Go 同源提供，不依赖 Vite。

### 当前限制

- 仅支持 `linux/amd64`；不支持子路径部署。没有内置 TLS、Prometheus 指标、管理 CLI、配置文件读取或
  加密密钥轮换。
- 镜像不自动生成密钥；所有配置均由环境变量注入。
- 前端功能已全部实现；已知限制见 [frontend/README.md](../frontend/README.md) 与
  [backend/README.md](../backend/README.md) 的“已知限制”章节。
