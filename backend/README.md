# Dunlin 后端

Dunlin 的 Go 后端：自托管、单管理员的 Web 终端服务端。本目录当前完成 **BT1（后端基础与认证）**、
**BT2（主机、凭据与 SSH 连接）**、**BT3（终端会话保活与 WebSocket）**、**BT4（SFTP 文件管理）**、**BT5（监控采集与保留）** 与 **BT6（API Key 管理与 Agent API：主机/会话/终端交互/一次性命令/SFTP/监控读取/审计读取）**：
SQLite 持久化与迁移、环境变量配置、HTTP 安全基线、单管理员账号与安全、TOTP + 恢复码、登录限流/临时锁定、活跃会话管理、
审计日志；主机/分组/排序/颜色/图标/备注、每主机默认终端设置、AES-256-GCM 加密且只写不读回的凭据、known_hosts 首次确认与变更拒绝、
在线状态/延迟探测；支持密码、私钥（含口令）、跳板机/ProxyJump、SOCKS5/HTTP 出站的统一 SSH 连接服务层；
服务端持有的 SSH 终端会话（断开自动挂起、重连自动接回、手动挂起/恢复、回放 + VT 快照恢复画面、应用层心跳与 SSH keepalive、
终端 resize、大输出背压、会话列表/重命名/结束/清理、优雅退出处理）与终端 WebSocket 协议，
以及终端快速连接（不保存主机/凭据，A15 的终端形态）；SFTP 文件管理
（目录浏览、流式上传、单文件 Range 断点续传下载、多选流式 zip、mkdir/rename/copy/move/delete/chmod、文本/图片/PDF 安全预览）
与文件写操作审计；通过 SSH 定时采集的主机监控（CPU/内存/Swap/磁盘容量与 I/O/网络/负载/uptime/温度/进程数/Top N 进程，
SQLite 存储、默认保留 1 年、失败退避、读取 API）；以及每个 Key 独立 7 项权限的 API Key 管理（完整密钥只在创建时显示一次、
库中仅存 SHA-256、可吊销）与 Agent API（`Authorization: Bearer` 鉴权，含主机 CRUD/凭据、会话管理、终端交互 WebSocket、
一次性命令、SFTP、监控读取、审计读取）。

> 前端：`internal/webui` 用 `go:embed` 嵌入构建后的 React 单页应用，Go 二进制同源提供界面与 API；
> 嵌入产物由 `make sync-web`（或 Docker 构建阶段）生成，仓库只跟踪占位。见下文“前端嵌入与静态资源服务”。
> 接口与 WebSocket 协议清单见 [API.md](./API.md)（终端协议在 5B 节，SFTP 接口在 5C 节，监控读取在 5D 节，Agent API 在 5E 节），未实现项见本文末尾。

## 目录结构

```text
backend/
├── cmd/dunlin/                 # 进程入口：加载配置、启动 HTTP、信号与优雅退出
├── internal/
│   ├── apikeys/                # API Key：生成/哈希/权限模型/存储/管理服务/Bearer 认证/审计埋点
│   ├── app/                    # 组装 DB、服务与 HTTP handler；集成测试
│   ├── audit/                  # 审计表写入服务与查询（含 since/until 时间范围）
│   ├── auth/                   # 账号/登录/TOTP/恢复码/会话/限流/审计埋点
│   ├── commands/               # 一次性命令执行：SSH exec、超时/取消、输出上限与审计
│   ├── config/                 # DUNLIN_* 环境变量解析与校验
│   ├── database/               # SQLite 打开、连接参数、迁移执行
│   │   └── migrations/*.sql    # 只增不改的 schema 迁移
│   ├── hostkey/                # 主机密钥信息、host:port 规范化、pending token 签名/校验
│   ├── hosts/                  # 主机/分组/凭据/known_hosts 业务服务、校验、测试与审计
│   ├── hoststore/              # hosts/host_groups/known_hosts 数据访问
│   ├── httpapi/                # 路由、中间件、handler、JSON 响应（含 API Key 管理 API 与 Agent API/Bearer 中间件）
│   ├── logging/                # JSON slog logger 构建 + 可选的按大小轮转文件 writer（备份上限/gzip）
│   ├── metricstore/            # 监控时序数据访问：样本/进程快照/状态、分桶聚合、按批清理
│   ├── monitoring/             # 监控：POSIX 采集脚本、解析、后台调度/退避/并发、读取服务
│   ├── secretbox/              # AES-256-GCM 加密封装（TOTP secret、主机凭据）
│   ├── sftp/                   # SFTP 文件管理：浏览/上传/下载/zip/操作/预览，大小与并发限制
│   ├── sshconn/                # 统一 SSH 连接层：代理/跳板机/认证/主机密钥校验
│   ├── sshtest/                # 仅供测试的进程内 SSH 服务器（shell/exec/SFTP 子系统）与 SOCKS5/HTTP 代理
│   ├── store/                  # users/sessions/mfa_challenges/recovery_codes 数据访问
│   ├── terminal/               # 服务端终端会话：SSH shell、VT 模拟器、回放、心跳/keepalive、WebSocket 协议
│   ├── termstore/              # terminal_sessions 数据访问（只存元数据，不存输出/凭据）
│   ├── totp/                   # RFC 6238 TOTP（HMAC-SHA1、6 位、30 秒）
│   └── webui/                  # 前端嵌入与静态服务：go:embed、SPA 回退、缓存头、HTTP 处理器与测试
│       ├── dist/               # 构建产物放置处（git 只跟踪 .gitkeep；make sync-web 写入）
│       └── placeholder/        # 未构建前端时的说明页（随二进制嵌入）
├── bench/memprobe/             # J14 内存测量工具（启动真实二进制 + 进程内 SSH 目标）
├── API.md                      # 当前所有 HTTP 接口
├── go.mod / go.sum
└── README.md
```

## 快速开始

要求 **Go 1.26+**（`go.mod` 的 `go 1.26.0`；`modernc.org/sqlite` 要求）。

```bash
cd backend

# 32 字节加密主密钥（必填）。生成一次并妥善保存，不能与 SQLite 文件放在一起备份。
export DUNLIN_ENCRYPTION_KEY="$(openssl rand -base64 32)"

# 可选：自定义监听地址与数据目录
export DUNLIN_LISTEN_ADDR=127.0.0.1:8080
export DUNLIN_DATA_DIR=./data

go run ./cmd/dunlin
```

首次启动后，服务只监听本机回环地址，**没有任何默认账号**。通过 API 初始化管理员
（密码至少 12 个字符；完整字段与响应见 [API.md](./API.md)）：

```bash
BASE=http://127.0.0.1:8080

curl -s "$BASE/api/v1/auth/status"
# {"initialized":false,"setup_token_required":false}

curl -s -c /tmp/dunlin.cookies \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"replace-with-a-long-password"}' \
  "$BASE/api/v1/auth/setup"
# 201；响应中返回 csrf_token，并设置 HttpOnly 会话 Cookie
```

之后所有会修改状态的请求都要带 `X-CSRF-Token: <csrf_token>`（会话 Cookie 也会自动携带）。
`csrf_token` 可在 `/api/v1/auth/me` 随时重新获取。若不想让未初始化实例被他人抢占，请在首次暴露前设置
`DUNLIN_SETUP_TOKEN`（≥16 字符），初始化时在 `X-Setup-Token` 头中提供。

构建单二进制（纯 Go，`CGO_ENABLED=0`）：

```bash
CGO_ENABLED=0 go build -o ./bin/dunlin ./cmd/dunlin
```

### 前端嵌入与静态资源服务

前端是 `frontend/` 下的 React SPA（Vite，`base: '/'`）。Go 模块根是 `backend/`，`go:embed`
不能引用 `../frontend/dist`，因此构建产物先复制到模块内的 `internal/webui/dist/` 再编译：

- 仓库**只跟踪** `internal/webui/dist/.gitkeep`；`dist/` 内容是生成物，已被 `backend/.gitignore`
  忽略，避免前端并行开发时提交过期产物。
- 在仓库根目录运行 `make frontend`（`npm ci && npm run build`）后运行 `make sync-web`（或直接
  `make build`）：脚本把 `frontend/dist` 复制到嵌入目录，并校验 `index.html`、`assets/`、`fonts/`、
  `theme-init.js`、`mark.svg` 齐全。
- 干净 checkout 上直接 `go build ./...` / `go test ./...`（无需 Node、无需网络）会得到一个**占位页**
  二进制：`/` 与所有 SPA 路由返回一段说明 HTML（提示运行 `make build` 或使用 Docker 镜像），
  不会伪装成真实界面；`/api/...` 与 `/healthz` 不受影响。`make build` 或 Docker 镜像一定包含由当前
  `frontend/` 源码真实构建的界面（Docker 的 Node 阶段重新构建并覆盖嵌入目录）。
- 本地完整构建：`make build` 产出仓库根目录的 `./dunlin`（或 `make build BINARY=...`）。
- 前端开发用 Vite dev server（`cd frontend && npm run dev`，默认 `5173`），`/api` 与 `/healthz`
  代理到 `127.0.0.1:8080`；此时不经过 Go 的静态服务。生产/联调时由 Go 同源提供。

路由行为（`internal/webui` + `httpapi`）：

| 请求 | 响应 |
| --- | --- |
| `GET/HEAD /`、`/login`、`/setup`、`/hosts/1/terminal`、`/servers` 等前端路径（含尾斜杠） | `index.html`，`200 text/html`，`Cache-Control: no-store` |
| `GET/HEAD /assets/*`、`/fonts/*`、`/theme-init.js`、`/mark.svg` 等存在的文件 | 对应文件与 Content-Type；见下方缓存 |
| 不存在的 `/assets/*`、`/fonts/*`、任何带扩展名的路径、目录路径 | JSON `404 not_found`（**不会**回退到 index.html，也不列目录） |
| `/api/...` 未匹配路径（任意方法） | JSON `404 not_found`，`Cache-Control: no-store` |
| 已知 API 路径的错误方法 | JSON `404 not_found`（沿用既有约定，不返回 405） |
| `/healthz` | 不变：`GET` 返回健康 JSON；非 GET 仍是 JSON 404 |
| 前端路径的非 GET/HEAD 方法 | JSON `405 method_not_allowed`，`Allow: GET, HEAD` |

- 路径穿越：处理器把 URL 路径清理为 `fs.FS` 名称，拒绝 `..` 段、点文件（如 `.gitkeep`）、
  反斜杠与 NUL；`fs.FS` 只读、无法逃出嵌入目录。
- 缓存：`index.html` 与 SPA 回退为 `no-store`；`/assets/*` 为
  `public, max-age=31536000, immutable`（Vite 文件名带内容哈希）；`/fonts/*` 为 `public, max-age=86400`；
  `theme-init.js`、`mark.svg` 等稳定文件名为 `no-cache`（下次加载重新验证）。这些头的优先级高于
  中间件全局设置的 `Cache-Control: no-store`，但只作用于静态响应，API 与 404 仍为 `no-store`。
- 安全头不变：CSP（`default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; ...`，
  无 `unsafe-inline`/`unsafe-eval`）、`nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy`、
  `Permissions-Policy`、CORP/COOP、HTTPS 下的 HSTS 对所有响应（包括静态与 404）生效。
  前端 `index.html` 无内联脚本/样式，主题初始化脚本是同源外部文件 `theme-init.js`。
- 不实现子路径部署（`base '/'`）；不做响应压缩（Vite 产物已较小，交给反向代理/浏览器协商）。
- HEAD 与条件请求/`Range` 由 `http.FileServer` 的语义处理（嵌入文件实现了 `io.ReadSeeker`），
  ETag/Last-Modified 取决于 `fs.FS`；目录请求一律 404。

测试：`internal/webui/handler_test.go` 用内存 `fstest.MapFS` 覆盖 index/静态文件/回退/缺失资产/
目录/点文件/路径穿越/HEAD/缓存头/405；`internal/app/webui_test.go` 通过完整中间件栈覆盖 `/` 与
深链 HTML、资产类型与缓存、API 404 保持 JSON、未认证 API 401、`/healthz`、405 与占位页构建。
`app.Options.WebUI` / `httpapi.Options.WebUI` 可注入替代 `fs.FS`，测试与构建不依赖磁盘上的 `frontend/`。

## 环境变量

所有配置都来自环境变量，前缀 `DUNLIN_`；程序**不读取** `.env` 或任何配置文件（请用 systemd/docker/compose 注入）。
空值一律视为未设置。时长使用 Go duration 格式（`30s`、`15m`、`168h`；不支持 `7d`）。

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `DUNLIN_LISTEN_ADDR` | `127.0.0.1:8080` | HTTP 监听地址。Docker 中设为 `0.0.0.0:$PORT`；本地默认只监听回环。 |
| `DUNLIN_DATA_DIR` | `./data` | 数据目录；启动时创建（0700）。当前仅用于存放默认数据库文件。 |
| `DUNLIN_DB_PATH` | `$DUNLIN_DATA_DIR/dunlin.db` | SQLite 文件路径；父目录会自动创建（0700），数据库文件权限设为 0600（尽力而为）。 |
| `DUNLIN_LOG_LEVEL` | `info` | `debug` / `info` / `warn` / `error`。 |
| `DUNLIN_LOG_FILE` | 空 | 可选的文件日志路径。**留空（默认）保持输出到 stdout**（Docker/systemd 推荐）；设置后同一份 JSON 结构化日志改写入该文件并按大小轮转。父目录必须存在（不会自动创建）；无法打开时进程启动失败并在 stderr 报错，不会静默丢日志。 |
| `DUNLIN_LOG_MAX_SIZE` | `50MiB` | `DUNLIN_LOG_FILE` 的单文件轮转阈值（1024 B–1 GiB）。可写 `50MB`（十进制）或 `50MiB`（二进制），也可写裸整数，裸整数按 MiB 计（如 `20` = 20 MiB）。每次写入前检查，达到阈值即滚动；单条记录超过阈值时整条写入、文件可短暂超出阈值一条记录。 |
| `DUNLIN_LOG_MAX_BACKUPS` | `5` | 保留的旧日志文件个数（0–1000）；`0` 表示不保留旧文件，滚动时直接丢弃旧内容。 |
| `DUNLIN_LOG_COMPRESS` | `false` | `true` 时旧文件压缩为 `.gz`（`dunlin.log.1.gz` …）；默认不压缩。 |
| `DUNLIN_PUBLIC_URL` | 空 | 浏览器实际访问的源，如 `https://dunlin.example.com`。设置后 **Origin 校验只接受该源**，并按它决定 Secure Cookie 与 HSTS；留空则按 `Host` + 请求协议推导。不得包含路径、查询串或 userinfo（不支持子路径部署）。 |
| `DUNLIN_TRUSTED_PROXIES` | 空 | 逗号分隔的反向代理 IP 或 CIDR（如 `127.0.0.1,10.0.0.0/8,::1`）。只有直连对端属于该列表时，才信任 `X-Forwarded-For` 与 `X-Forwarded-Proto`。留空表示**一律不信任**转发头。 |
| `DUNLIN_COOKIE_SECURE` | `auto` | `auto`：请求为 HTTPS（TLS、受信代理的 `X-Forwarded-Proto: https`，或 `DUNLIN_PUBLIC_URL` 为 https）时给 Cookie 加 `Secure`；`true`/`false` 强制开关。 |
| `DUNLIN_SESSION_TTL` | `168h` | 登录会话的**绝对**有效期，不滑动续期。 |
| `DUNLIN_SETUP_TOKEN` | 空 | 设置后首次初始化必须在 `X-Setup-Token` 头中提供该值（至少 16 字符）；初始化完成后不再需要。 |
| `DUNLIN_ENCRYPTION_KEY` | **必填，无默认** | 32 字节主密钥：Base64（标准或 URL 安全，带/不带填充）或 64 位 hex。用于 AES-256-GCM 加密 TOTP secret、主机凭据（密码/私钥/口令/代理密码），并派生 pending host key token 的 HMAC 签名密钥。**不要写入仓库**；不落库、不写日志。 |
| `DUNLIN_UNLOCK_ON_START` | `false` | 启动时清除管理员失败计数与账号锁定（不改 TOTP、不删会话）。单管理员被锁时的应急恢复开关。 |
| `DUNLIN_SHUTDOWN_TIMEOUT` | `10s` | 收到 SIGINT/SIGTERM 后等待在途请求完成的时间。 |
| `DUNLIN_SSH_CONNECT_TIMEOUT` | `10s` | 一次 SSH 连接尝试的总超时（含代理、跳板机链、握手与认证）；连接测试/探测同样使用。 |
| `DUNLIN_HOST_KEY_PENDING_TTL` | `10m` | 未信任主机密钥的确认 token 有效期；过期后需重新测试以获取新 token。 |
| `DUNLIN_TERMINAL_HEARTBEAT_INTERVAL` | `15s` | 终端 WebSocket 应用层心跳间隔：向浏览器发送 JSON `ping` 的频率。 |
| `DUNLIN_TERMINAL_HEARTBEAT_TIMEOUT` | `45s` | WebSocket 客户端静默超时：超过该时长未收到任何客户端消息（通常为 `pong`）即断开（关闭码 `4002`）并自动挂起会话。 |
| `DUNLIN_TERMINAL_SSH_KEEPALIVE_INTERVAL` | `15s` | 每个存活终端会话（含已挂起）向 SSH 服务器发送 `keepalive@openssh.com` 的间隔。 |
| `DUNLIN_TERMINAL_SSH_KEEPALIVE_TIMEOUT` | `45s` | SSH keepalive 无回复/失败的容忍时长；超时关闭 SSH 连接，会话以 `connection_lost` 结束。 |
| `DUNLIN_TERMINAL_REPLAY_BYTES` | `2097152`（2 MiB） | 每会话原始输出回放环形缓冲上限（1024–64 MiB）；超出丢弃最旧字节，重连时 `replay_truncated=true`。 |
| `DUNLIN_TERMINAL_OUTPUT_BUFFER_BYTES` | `262144`（256 KiB） | 每个浏览器接入的待发送队列上限（1024–16 MiB）。队列写满时 SSH 读取被阻塞形成背压；持续写满超过 5 秒则丢弃该接入并挂起会话。 |
| `DUNLIN_TERMINAL_SCROLLBACK_LINES` | `1000` | 服务端 VT 模拟器回滚行数上限（1–100000）。默认 1000 是在可回看历史与内存之间的折中（每个 VT 单元格约 112 B；1000 行约 12 MiB/会话，5000 行约 44 MiB/会话）；低内存部署可调至 200–500。 |
| `DUNLIN_TERMINAL_MAX_SESSIONS` | `16` | 同时存活的终端会话数上限（运行中 + 已挂起，1–1000）；达到上限时创建返回 `409 too_many_sessions`。已结束记录不计入。 |
| `DUNLIN_SFTP_MAX_UPLOAD_BYTES` | `1073741824`（1 GiB） | 单个上传文件（一次上传请求）的字节上限（1024–1 TiB）；超出返回 `413 file_too_large`，临时文件被清理。 |
| `DUNLIN_SFTP_MAX_DOWNLOAD_BYTES` | `1073741824`（1 GiB） | 单个下载文件与内联预览（图片/PDF）的字节上限（1024–1 TiB）；超出返回 `413 file_too_large`。 |
| `DUNLIN_SFTP_ZIP_MAX_BYTES` | `1073741824`（1 GiB） | 一次流式 zip 的**总未压缩大小**上限（1024–1 TiB）；超出返回 `413 file_too_large`。 |
| `DUNLIN_SFTP_ZIP_MAX_FILES` | `2000` | 一次流式 zip 的条目数上限（含目录，1–100000）；超出返回 `422 too_many_files`。 |
| `DUNLIN_SFTP_LIST_MAX_ENTRIES` | `5000` | 单次目录列表返回的最大条目数（1–100000）；超出时 `truncated=true`（按名称排序取前 N 项）。 |
| `DUNLIN_SFTP_PREVIEW_MAX_BYTES` | `262144`（256 KiB） | 文本预览最多读取并内联返回的字节数（1024–16 MiB）；超出时 `truncated=true`。 |
| `DUNLIN_SFTP_MAX_CONCURRENT` | `8` | 同时进行的 SFTP 请求（所有操作）上限（1–64）；达到上限立即返回 `429 too_many_sftp_requests` + `Retry-After: 1`，服务端不排队。 |
| `DUNLIN_SFTP_OP_TIMEOUT` | `30s` | 非传输 SFTP 操作（列表/预览/stat/mkdir/rename/move/chmod）的超时；与 `DUNLIN_SSH_CONNECT_TIMEOUT` 叠加。最大 24h。 |
| `DUNLIN_SFTP_TRANSFER_TIMEOUT` | `30m` | 一次上传/下载/zip/复制/删除请求的总超时（含连接建立与流式传输）。最大 24h。超时或客户端断开都会关闭 SSH/SFTP 连接并取消请求。 |
| `DUNLIN_MONITORING_ENABLED` | `true` | 是否启动后台 SSH 监控采集。设为 `false` 时完全不采集（也不写样本），但已存历史仍可通过 5D 的读取接口查询。 |
| `DUNLIN_MONITORING_INTERVAL` | `60s` | 每台主机的采集周期（1s–24h）。每个周期内的短采样窗口见下。 |
| `DUNLIN_MONITORING_RETENTION` | `8760h`（1 年） | 基础指标样本与 Top 进程快照的**共同**保留期（1h–87600h）；超期按批删除。调小会按比例降低磁盘占用。 |
| `DUNLIN_MONITORING_TOP_N` | `5` | 每次采样保存的 Top 进程数（0–100）；`0` 表示不采集进程（省去进程快照表的大部分写入与体积）。 |
| `DUNLIN_MONITORING_CONCURRENCY` | `4` | 同时进行的采集（以及同时打开的 SSH 连接）上限（1–64）。 |
| `DUNLIN_MONITORING_TIMEOUT` | `20s` | 单次采集的总超时（拨号 + 远程脚本 + 解析，1s–10m）。 |
| `DUNLIN_MONITORING_SAMPLE_WINDOW` | `1s` | 远程脚本内用于 CPU/磁盘 I/O/网络速率与进程 CPU 差值的采样窗口，整秒（1s–1m，且不得大于采集周期）。每台主机的每次采集都会在目标机上 `sleep` 该时长。 |
| `DUNLIN_MONITORING_MAX_BACKOFF` | `15m` | 采集失败后指数退避的封顶值（不得小于采集周期，≤24h）。第 n 次连续失败等待 `min(interval×2^(n−1), 该值)`。 |
| `DUNLIN_MONITORING_CLEANUP_INTERVAL` | `30m` | 过期样本清理的周期（1s–24h）；启动时也会先清理一次。 |
| `DUNLIN_MONITORING_PRUNE_BATCH` | `500` | 清理时每个事务（每台主机）删除的过期样本行数上限（1–10000），用于限制 SQLite 写锁时间。 |
| `DUNLIN_LOGIN_MAX_ATTEMPTS` | `5` | 管理员连续密码失败达到该次数后临时锁定账号（1–1000）。 |
| `DUNLIN_LOGIN_LOCK_DURATION` | `15m` | 账号锁定时长；同时作为密码失败计数的时间窗口。 |
| `DUNLIN_LOGIN_IP_MAX_FAILURES` | `20` | 同一客户端 IP 的失败凭证校验次数上限（覆盖密码登录、TOTP/恢复码、当前密码重认证），达到后临时封禁该 IP。 |
| `DUNLIN_LOGIN_IP_WINDOW` | `15m` | IP 失败计数窗口。 |
| `DUNLIN_LOGIN_IP_BLOCK_DURATION` | `15m` | IP 达到失败上限后的封禁时长。 |
| `DUNLIN_ARGON2_MEMORY_KIB` | `65536`（64 MiB） | Argon2id 内存开销（1024–1048576 KiB）。 |
| `DUNLIN_ARGON2_ITERATIONS` | `3` | Argon2id 迭代次数（1–100）。 |
| `DUNLIN_ARGON2_PARALLELISM` | `2` | Argon2id 并行度（1–64）。 |

Argon2 salt 长度固定 16 字节、派生密钥 32 字节（不在环境变量中开放）。降低 Argon2 参数会削弱密码哈希强度，仅建议用于本机测试。

固定策略（代码常量，不是配置）：密码 12–256 个字符；用户名 3–32 个字符（`A-Za-z0-9._-`）；
MFA challenge 5 分钟有效、最多 5 次尝试；恢复码 10 个；请求体上限 1 MiB；会话 `last_seen_at`
最多每 60 秒更新一次。

### 关于 `DUNLIN_ENCRYPTION_KEY`

- 它是**唯一**的加密主密钥来源：不提供自动生成或落盘回退，缺失时进程拒绝启动。
- 数据库文件与密钥必须**分开备份**：数据库泄露但密钥未泄露时，TOTP secret 与主机凭据仍受保护；
  密钥丢失时已存的 TOTP secret 与主机凭据（主机密码、私钥、口令、代理密码）永远无法解密。
  TOTP 可先用恢复码登录，再用密码 + 另一个恢复码关闭 TOTP 并重新绑定；主机凭据需逐台重新录入
  （连接测试会返回 `credential_unreadable`）。更换密钥等同于丢弃旧的加密数据与未过期的 pending token。
- 主机凭据的 AAD 绑定主机 id 与字段名（`dunlin:host:<id>:<field>:v1`）；pending host key token 的签名密钥
  由主密钥经 HMAC-SHA256 派生（`dunlin:host-key-pending:v1`），均不落库。
- 本期不支持密钥轮换。

## 数据库与迁移

- **驱动**：`modernc.org/sqlite`（纯 Go SQLite），不依赖 CGO；`CGO_ENABLED=0` 可静态构建。
  选择它而不是 `mattn/go-sqlite3`，是因为部署目标是单二进制/精简容器，且需要跨环境避免 C 工具链依赖。
- **连接**：单连接池（`MaxOpenConns=1`）。单用户服务下这样最简单、可预测，避免 `SQLITE_BUSY`
  与写事务交错；DML 事务使用 `BEGIN IMMEDIATE`（DSN `_txlock=immediate`）。
- **PRAGMA**：`journal_mode=WAL`、`foreign_keys=1`、`synchronous=NORMAL`、`busy_timeout=5000`。
- **时间**：SQLite 里统一存 Unix 秒（INTEGER，UTC）；API 返回 RFC 3339（UTC，秒精度）。
  例外：监控时序表（`monitor_samples` / `monitor_processes`）存 Unix **毫秒**（读取 API 仍输出 RFC 3339）。
- **迁移**：`internal/database/migrations/*.sql`，通过 `go:embed` 打包，按文件名数字前缀升序执行；
  已执行版本记录在 `schema_migrations(version, name, applied_at)`。每个迁移与其记录在同一事务中提交，
  失败不会留下半套 schema。**迁移文件只增不改**：已发布的文件不可编辑，只能追加新版本。
- **迁移内容（0001）**：`users`（单管理员，`id=1` 由 CHECK 约束强制）、`sessions`、
  `mfa_challenges`、`recovery_codes`、`audit_logs`。
- **迁移内容（0002）**：`host_groups`、`hosts`（配置、凭据密文列、最近探测结果）、`known_hosts`。
- **迁移内容（0003）**：`terminal_sessions`（终端会话元数据）。
- **迁移内容（0004）**：`monitor_samples`、`monitor_processes`、`monitor_host_state`（主机监控，见“主机监控采集与保留”节）。
- **迁移内容（0005）**：`api_keys`（API Key 元数据，见 5E 节）。
- **迁移内容（0006）**：`terminal_sessions.quick`（标记不保存主机的快速连接会话；`host_id` 仍为 NULL，用于与“已保存主机后来被删除”的会话区分）。

新增迁移示例：新建 `internal/database/migrations/0007_xxx.sql`，重启（或运行测试）即可自动应用。

### 备份 / 恢复

- 备份 SQLite：停服后复制 `DUNLIN_DB_PATH`（若存在 `-wal`/`-shm` 一并复制），或使用 SQLite 在线备份
  （`sqlite3 dunlin.db ".backup ..."`）。数据目录权限为 0700，数据库文件为 0600。
- 主密钥 `DUNLIN_ENCRYPTION_KEY` 单独保存在密钥管理/环境变量中，**不要**与数据库快照一起放在同一份备份里。
  数据库快照包含 TOTP secret 与主机凭据的密文、known_hosts 公钥/指纹（非秘密）与凭据的存在性元数据。
- 恢复时数据库与主密钥必须成对；重建实例后通过 `DUNLIN_SETUP_TOKEN` 不会重置管理员（已初始化时 setup 返回 409）。
- 当前没有管理 CLI；忘记密码/丢失恢复码时的唯一路径是恢复或清理数据库（本期不做 CLI）。

## 主机、凭据与 SSH 连接

### 数据模型（迁移 0002）

- `host_groups`：分组（文件夹），`name` 唯一，`sort_order` 决定顺序。
- `hosts`：名称、地址、端口（默认 22）、用户名、TERM（默认 `xterm-256color`）、环境变量（JSON 对象）、分组、
  排序、颜色、图标、备注、`auth_type`（`password` / `private_key`）、跳板机引用（`jump_host_id`）、
  出站代理配置、凭据密文列、最近一次探测结果、时间戳。
- `known_hosts`：按规范化的 `host:port`（IPv6 加方括号）唯一的主机密钥：算法、authorized_keys 公钥、
  SHA-256 指纹、时间。已保存主机与快速连接共用同一张表。

地址会规范化：IPv4/IPv6 使用规范表示（IPv6 去掉方括号，如 `2001:db8::1`）；主机名转小写并去掉末尾 `.`；
不允许内嵌端口、路径或空格。`POST /hosts` 与 `PUT /hosts/{id}` 都是**整份配置替换**（SSH 凭据与代理密码除外），
`sort_order` 由客户端显式给出，列表按 `sort_order, id` 排序。分组删除后其主机变为未分组；被其它主机用作跳板机的
主机不能删除（`409 host_in_use`，消息列出引用方）。跳板机链最多 5 跳且禁止环；`jump_host_id` 与出站代理
不能同时配置在同一主机上（跳板机自身仍可配置自己的代理或跳板机）。

### 凭据（只写不读回）

- SSH 凭据与代理密码分别通过 `PUT /hosts/{id}/credential`、`PUT /hosts/{id}/proxy-credential` 整份替换写入，
  `DELETE` 清除。任何响应、列表、审计与日志都不含明文；响应只返回
  `credential.{password,private_key,passphrase}` 与 `proxy.has_password` 布尔标记。
- 存储使用 `internal/secretbox`（AES-256-GCM）；AAD 绑定 `dunlin:host:<id>:<field>:v1`（字段为 `password`、
  `private_key`、`passphrase`、`proxy_password`），密文被复制到其它主机/字段会解密失败。主密钥是
  `DUNLIN_ENCRYPTION_KEY`，更换后旧凭据不可解密（测试结果为 `credential_unreadable`，需重新录入）。
- 密码/口令/代理密码 1–1024 字节；私钥 ≤ 32 KiB，写入时即用 `golang.org/x/crypto/ssh` 解析校验，
  带口令私钥必须提供正确口令；支持 PEM/OpenSSH 的 RSA/ECDSA/Ed25519 私钥（DSA 不支持）。
  `auth_type` 由主机配置决定；写凭据时可同时提交 `auth_type` 原子切换。
- 凭据内联于每个主机，不做跨主机复用（D4 不做独立凭据库）。设置/删除凭据会清空 `last_probe`。
- 关闭代理（`proxy_type=none`）时自动清除代理密码；修改代理地址/端口/用户名不会自动清除旧代理密码，
  需要时请重新写入或删除。

### SSH 连接路径（统一服务层）

`internal/sshconn` 是唯一的 SSH 拨号实现；`internal/hosts` 的 `DialHost(ctx, id)` / `DialQuick(ctx, input)`
负责解密凭据、解析跳板机链后调用它。**后续终端、SFTP、监控采集与状态探测必须复用这两个入口**，不得自行 `ssh.Dial`。

一次连接（含每一跳）的步骤：

1. 解析目标与 `auth_type`：`password` 或 `private_key`（含可选口令）。
2. 出站代理：`none` 直连；`socks5`（RFC 1928 CONNECT + 可选 RFC 1929 用户名/口令认证）或
   `http`（HTTP CONNECT + 可选 Basic 认证）先连代理并建立隧道。实现内置于 `internal/sshconn`，不引入额外依赖。
3. 跳板机：递归建立到跳板机的完整连接（跳板机自身可再配代理/跳板机），再通过 SSH `direct-tcpip` 通道
   （`ssh.Client.DialContext`）连接目标 `host:port`。
4. SSH 握手与认证（客户端标识 `SSH-2.0-Dunlin`）；**每一跳**都查询 known_hosts：未固定或指纹不一致立即中止，
   不会自动信任，也不会继续认证。
5. 返回 `*sshconn.Conn`：持有 `*ssh.Client`（终端/SFTP/监控可直接使用）、观测到的 `HostKey`、`ServerVersion`、
   连接耗时 `Latency`；`Close()` 同时关闭目标及其跳板机链。

整体超时由 `DUNLIN_SSH_CONNECT_TIMEOUT` 控制（含代理与跳板机）。跳板机链错误带 `jump host "name": ...` 上下文；
主机密钥错误保留实际失败那一跳的 `host:port`。

### 主机密钥确认流程（known_hosts）

首次连接不信任、变更拒绝；前端调用流程：

1. 调用 `POST /api/v1/hosts/{id}/test`（或快速连接 `POST /api/v1/ssh/test`）。
2. 若该 `host:port` 尚未固定，HTTP 200 的结果为 `ok:false, code:"host_key_unverified"`，并带
   `host_key`（`host_key`、`algorithm`、`fingerprint_sha256`、`public_key`、`trusted:false`）与 `pending_token`。
   前端展示 SHA256 指纹，由管理员与服务端核对。
3. 管理员确认后调用 `POST /api/v1/known-hosts/trust`（`{"token":"..."}`）写入 `known_hosts`。
   token 是服务端在看到该密钥后签发的短期 HMAC 令牌（默认 10 分钟，`DUNLIN_HOST_KEY_PENDING_TTL`），绑定
   `host:port` + 算法 + 公钥 + 指纹；客户端无法伪造密钥。该 API 仍需登录 + CSRF。
4. 重新测试/连接即通过。同一密钥重复确认是幂等操作。
5. 若服务器密钥与已固定指纹不一致：结果为 `ok:false, code:"host_key_mismatch"`，带 `host_key`（观测值）与
   `expected`（已固定值），**不签发 pending token**。必须通过 `DELETE /api/v1/known-hosts/{id}` 显式移除旧密钥，
   再重新测试并确认新密钥；`trust` 不会覆盖不同的已固定密钥（`409 host_key_mismatch`）。
6. 跳板机的密钥同样需要确认：测试目标时若跳板机密钥未固定，结果中的 `host_key` 指向跳板机的 `host:port`；
   确认该 token 后重试即可。

`known_hosts` 以 `host:port` 为键：同一地址被多个主机或快速连接使用时共享信任；修改主机地址不会迁移旧固定记录
（可用 `GET /api/v1/known-hosts` 查看并通过 `DELETE` 清理）。删除主机不会删除 known_hosts 记录。

### 连接测试、在线状态与延迟

- `POST /api/v1/hosts/{id}/test` 使用与终端/SFTP/监控完全相同的连接路径做一次真实 SSH 连接（不打开会话），
  返回 `ok`、`latency_ms`（建立 SSH 连接的总耗时，含代理/跳板机）、`server_version`、`host_key`；失败时返回
  稳定的 `code`/`message`（见 API.md 的结果码表）。结果写入 `last_probe`（`ok`、`latency_ms`、`error_code`、
  `checked_at`）供主机列表展示在线状态；主机配置或凭据变更会清空 `last_probe`。当前只有按需探测，没有后台定时探测。
- `POST /api/v1/ssh/test`（快速连接）：使用请求中的目标、凭据、代理与可选跳板机（必须是已保存主机）发起连接，
  **不保存**目标与凭据；同样先完成 known_hosts 校验与确认。该接口只做连通性与主机密钥验证，不打开会话；
  终端形态使用 `POST /api/v1/terminal/sessions/quick`（见下文“终端快速连接”）。
- 测试/探测本身不写审计（避免噪声）；主机、分组、凭据与 known_hosts 的变更会写审计。
- 主机 `color`/`icon` 由前端解释（后端只校验长度与控制字符，不强制取值）；`notes` ≤ 4096 字符；
  `term` ≤ 64 字符；`env` 最多 64 项、值 ≤ 1024 字符、编码后 ≤ 16 KiB。`term`/`env` 供后续终端建立会话时设置。
  **`env` 属于主机配置、以明文存库**，不要在其中放置密码/密钥（主机凭据请使用凭据接口）。

## 终端会话保活与 WebSocket（BT3）

终端会话是**服务端持有的 SSH shell**：浏览器只是窗口。接口细节（REST 与会话对象）和完整的 WebSocket 协议
见 [API.md 5B 节](./API.md)；这里记录实现结构与关键决定。

### 状态模型与持久化

- `running`：SSH shell 存活且被持有，`attached` 表示当前是否有浏览器接入（创建后、手动 `resume` 后可能暂时无接入）。
- `suspended`：SSH shell 仍存活但已挂起。浏览器接入断开（网络中断/关标签/心跳超时/慢消费者）自动挂起；手动
  `POST /suspend` 或浏览器 `close action=suspend` 也会挂起并主动断开当前接入。
- `ended`：SSH shell 已结束（`user_requested` / `shell_exited` / `connection_lost` / `server_shutdown` / `server_restart`）；
  记录保留在会话列表中，**不自动回收**，只能 `DELETE` 手动清理。运行中/已挂起会话也不自动回收（B11 不做）；
  `DUNLIN_TERMINAL_MAX_SESSIONS` 只限制存活会话数量。
- 任何 attach 都会把会话（重新）置为 `running` 并自动接回同一 `session id`（刷新页面/关标签后仍可接回，B4）；同一
  会话只允许一个接入，新接入接管旧接入（旧连接关闭码 `4001`，B10 不做多标签同看）。
- 迁移 `internal/database/migrations/0003_terminal_sessions.sql` 只持久化元数据：id、标题、主机快照
  （名称/地址/端口/用户名/term）、大小、状态、结束原因与时间戳；迁移 0006 追加 `quick` 标记（不保存主机的快速连接
  会话）。**不持久化** SSH 连接、VT 屏幕、回滚、回放或任何输出，也不持久化凭据、私钥、口令、代理密码或 pending token。
- 服务重启不恢复会话（B12 不做，不依赖 tmux）：启动时把仍为 `running`/`suspended` 的旧记录改写为
  `ended` + `end_reason=server_restart`；旧 id 不可再接回，只能从列表清理。

### 建立与画面恢复（回放 + VT 快照）

- 创建会话：`hosts.GetHost` 取主机配置（`term`、`env` 等），再用唯一连接路径 `hosts.DialHost` 建立 SSH 连接
  （凭据解密、代理、跳板机、逐跳 known_hosts 校验与连接测试完全一致）。随后 `RequestPty(term, rows, cols)`、
  应用主机 `env`、`Shell()` 启动 login shell。创建失败返回稳定错误码（未信任主机密钥 `host_key_unverified`、
  指纹变化 `host_key_mismatch`、认证失败 `auth_failed` 等，映射见 API.md 错误码表），不会创建记录。
  已保存主机的会话创建不返回 pending token（需先 `POST /hosts/{id}/test` + `trust`）。
- 终端快速连接（`POST /api/v1/terminal/sessions/quick`，A15）：请求体与 `POST /ssh/test` 使用同一组目标/凭据/代理/
  跳板机字段，另可带 `title`、`term`（默认 `xterm-256color`）、`cols`、`rows`。创建走同一 `hosts.DialQuick` 统一连接
  路径（逐跳 known_hosts、代理、已保存跳板机），启动 PTY + login shell 后进入与已保存主机会话完全相同的生命周期
  （列表/重命名/挂起/恢复/结束/删除、WebSocket 回放/快照/心跳/keepalive/resize/背压/关闭码）。快速连接**不写入**
  `hosts` 或凭据，除管理员显式 `trust` 写入 `known_hosts` 外不产生任何持久数据：会话行 `host_id` 为 NULL、`quick=true`，
  只存地址/端口/用户名/term 快照（`host_name` 是 `user@address:port` 的可读标签）；凭据只用于本次连接，不落库、
  不进审计/日志/响应。快速连接没有
  已保存主机的 `env` 设置（不带环境变量），`term` 默认 `xterm-256color` 且可按请求覆盖。
  - 主机密钥：与 `POST /ssh/test` 一致，首次返回 `409 host_key_unverified` + `host_key`（观测值）+ `pending_token`
    （只对快速连接生效；已保存主机创建保持不返回 token 的既有契约）；客户端调用 `POST /known-hosts/trust` 后重试创建
    即可。指纹变化返回 `409 host_key_mismatch` + `host_key` + `expected`、无 token，且不能通过 trust 覆盖；跳板机的
    密钥未确认时错误中的 `host_key` 指向实际失败的那一跳。鉴权/校验错误映射见 API.md 5B 节与错误码表。
  - 快速连接会话计入 `DUNLIN_TERMINAL_MAX_SESSIONS`，服务重启不恢复（沿用 `server_restart` 清理）。
- SSH 输出读取协程把原始字节依次送入：服务端 VT 模拟器 → 回放环形缓冲 → 当前浏览器接入队列。VT 模拟器产生的查询回应
  （光标位置、设备属性等）通过其输入管回写到 SSH stdin，保证远端程序拿到的终端行为一致。
- 回放缓冲：每会话按字节有界的环形缓冲（`DUNLIN_TERMINAL_REPLAY_BYTES`，默认 2 MiB），保留最近原始输出；超出丢弃最旧
  字节并在 `hello` 中标记 `replay_truncated`。重连时客户端先收到回放帧（`0x01`），写入 xterm 滚动历史。
- VT 快照：每会话一个服务端 VT 状态（`charm.land/cvt` 的并发安全模拟器 + 可配置回滚行数
  `DUNLIN_TERMINAL_SCROLLBACK_LINES`）。接入时在同一临界区内取 `hello`、回放与快照：`0x02` 快照帧是自包含的 ANSI 重绘
  负载——备用屏幕状态、清可见屏（`\x1b[2J\x1b[H`，不清客户端回滚）、带样式的行（`\r\n` 换行）、光标位置与可见性；
  `hello.snapshot` 另带尺寸、备用屏幕、光标与远程标题。随后才发送实时输出（`0x03`），不丢不重。
- 终端标题（OSC 0/2）由 VT 回调转成 `title` 事件；远端 shell 的 `exit-status` 或连接断开决定 `shell_exited` /
  `connection_lost`。

### 心跳、keepalive 与背压

- **应用层心跳**：WebSocket 写协程按 `DUNLIN_TERMINAL_HEARTBEAT_INTERVAL`（默认 15s）发送 JSON `ping`；读循环用看门狗
  计时，客户端超过 `DUNLIN_TERMINAL_HEARTBEAT_TIMEOUT`（默认 45s）没有任何消息即关闭 `4002` 并自动挂起。任何客户端消息
  （`pong`、`ping`、`resize`、`close`）都会重置计时。
- **SSH keepalive**：每会话独立协程按 `DUNLIN_TERMINAL_SSH_KEEPALIVE_INTERVAL`（默认 15s）发送
  `keepalive@openssh.com` 全局请求（`want_reply`），对已挂起会话同样生效；`DUNLIN_TERMINAL_SSH_KEEPALIVE_TIMEOUT`
  （默认 45s）内无回复或请求失败 → 关闭 SSH 连接，会话 `ended` + `connection_lost`。
- **背压**：每个接入有按字节有界的发送队列（`DUNLIN_TERMINAL_OUTPUT_BUFFER_BYTES`，默认 256 KiB；`hello`/回放/快照在
  同一队列中先入队，容量额外包含它们）。浏览器变慢 → 队列写满 → SSH 读取协程在会话锁之外等待（不阻塞 attach/detach/
  rename）→ SSH 通道窗口关闭，远端 shell 被背压阻塞。持续写满超过 5 秒（内部宽限期）则丢弃该接入（关闭码 `4002`，
  `reason=slow_consumer`）并自动挂起；SSH 会话继续运行，输出继续进入 VT 与回放，重新接入可恢复。**已接入时不会静默
  丢弃输出**；单帧写入超时 10 秒。
- `resize` 消息调用 SSH `window-change` 并同步调整服务端 VT 尺寸（1–1000），写入会话记录。

### 关闭标签、列表与优雅退出

- 浏览器在关标签前可发送 `close`（`action=suspend` 保留 SSH 并挂起；`action=end` 结束 SSH）；直接断开则自动挂起。
  关闭码与自动重连建议见 API.md 5B.4。
- 会话列表 `GET /api/v1/terminal/sessions` 返回运行中/已挂起/已结束记录；`PUT` 重命名（含已结束记录）、`POST /end`
  结束 SSH、`POST /suspend` / `POST /resume` 手动挂起/恢复、`DELETE` 只清理已结束记录（运行中/已挂起返回
  `409 session_active`）。
- **优雅退出**：`cmd/dunlin` 收到 SIGINT/SIGTERM 后并行执行 `srv.Shutdown`（停止接受新连接并等待普通请求）与
  `App.Shutdown`（结束全部终端会话：向浏览器发 `ended(server_shutdown)` 与关闭码 `4004`、关闭 SSH、记录
  `ended/server_shutdown`、写审计），两者共享 `DUNLIN_SHUTDOWN_TIMEOUT`，然后关闭数据库。退出期间创建/接入返回
  `503 server_shutting_down`。被 hijack 的 WebSocket 不归 `http.Server.Shutdown` 管理，因此由终端管理器显式关闭。
- 服务重启不恢复会话：见“状态模型与持久化”。

### 新增依赖与内存

| 依赖 | 许可证 | 用途 / 理由 |
| --- | --- | --- |
| `charm.land/cvt v1.1.0` | MIT | 服务端 VT 终端模拟器：解析 ANSI 序列、宽字符/组合字符、备用屏幕、光标/标题与滚动缓冲，并可渲染带样式的屏幕快照。是 `github.com/charmbracelet/x/vt`（已标记 deprecated）的官方后继（`charm.land` 模块路径），纯 Go、无 CGO。未选用 tmux：不依赖目标机环境，且可在服务端做确定性快照/回放（B5、B12 不做 tmux 接管）。 |
| `github.com/coder/websocket v1.8.17` | ISC（MIT 风格） | 轻量 WebSocket 实现：支持 `http.Hijacker`（与现有 `statusWriter` 的 `Hijack`/`Unwrap` 兼容）、并发写、应用层 ping/close 码、逐帧读写上下文。相比 Gorilla（已归档）维护活跃、依赖面小。 |
| 传递依赖 | MIT/BSD/Apache 类 | `charmbracelet/ultraviolet`、`x/ansi`、`x/term`、`colorprofile`、`clipperhouse/uax29`、`muesli/cancelreader`、`rivo/uniseg`、`xo/terminfo`、`lucasb-eyer/go-colorful`、`mattn/go-runewidth` 等，均为纯 Go 小库。 |

- 每会话常驻开销：一个 VT 屏幕（`cols × rows` 单元）+ 回滚行（默认 1000 行，仅实际写入的行占用）+ 最多 2 MiB 回放缓冲 +
  每个接入最多约 256 KiB 发送队列（外加接入瞬间的回放/快照副本，接入完成后释放）。会话元数据入库，与终端输出无关。
- **回滚行是单会话内存的主要项**（2026-12 实测，`bench/memprobe`）：cvt 每个单元格约 112 B，回滚满 1000 行约 12 MiB、满 5000 行约 44 MiB
  （其中约 40 MiB 为回滚）；500 行约 8.7 MiB；200 行约 6.3 MiB；1 行约 4.7 MiB（剩余部分为输出队列、回放与模拟器基础开销）。
  回滚只用于窗口尺寸变化时的重排与 cvt 内部行为，**快照只渲染可见屏幕**。低内存部署应调小
  `DUNLIN_TERMINAL_SCROLLBACK_LINES`（如 200–1000）；这会减少可回滚的屏幕历史，但不改变快照、回放或协议。
- 回放/队列/回滚均可通过 `DUNLIN_TERMINAL_*` 调小以适配低内存环境；J14 的实测结果与复现方法见「性能与内存」。
- **客户端帧大小上限**：服务端回放按 64 KiB 分块，实时输出按一次 SSH 读取（通常 ≤32 KiB）成帧，快照为一整屏；服务端不限制
  客户端读取上限。`github.com/coder/websocket` 默认 `SetReadLimit` 为 32 KiB，会拒绝合法的大帧（32 KiB+1 标签）；浏览器
  xterm.js 与其它客户端应把读取上限设为 ≥1 MiB。

## SFTP 文件管理（BT4）

接口细节（对象字段、请求/响应、错误码、Range、zip、预览安全）见 [API.md 5C 节](./API.md)；这里记录实现结构、资源与安全决定。
代码在 `internal/sftp`（业务逻辑）、`internal/httpapi/handlers_sftp.go`（HTTP 层）与 `internal/sshtest`（测试用 SFTP 子系统）。

### 连接与错误

- 每个 SFTP 请求都调用 `hosts.DialHost` 建立**独立的 SSH 连接**：解密凭据、代理、跳板机、**逐跳 known_hosts 校验**与
  连接测试/终端完全同一条路径；没有任何自行 `ssh.Dial` 的代码。请求结束（包括取消/超时）立即关闭 SFTP 子系统与 SSH 连接
  （含跳板机链），不保留长连接池。
- 主机/连接错误直接映射为与终端一致的结果码：`host_key_unverified`（附 `host_key` 与 `pending_token`，仍需
  `POST /known-hosts/trust` 确认）、`host_key_mismatch`（附 `host_key` 与 `expected`，不签 token）、`credential_missing`、
  `credential_unreadable`、`private_key_invalid`、`private_key_passphrase_required`、`auth_failed`、`connection_failed`。
  远端 SFTP 状态码映射为 `no_such_file` / `permission_denied` / `file_exists` / `is_directory` / `not_directory` /
  `directory_not_empty` / `not_supported` / `remote_failure`。`internal/sftp` 不记录文件内容，错误消息不含凭据或密码。
- 路径只作为 SFTP 协议字符串发给目标服务器，Dunlin 不在本机打开它们；不做沙箱/权限分级（F13 不做）。路径中的控制字符
  与非法 UTF-8、超长路径在连接前拒绝；响应头（`Content-Disposition`）由 `mime.FormatMediaType` 生成，防止 CR/LF 注入。

### 流式、内存与限制（F2/F3/F8）

- **上传**：raw body → 32 KiB 固定缓冲 → 目标目录下隐藏临时文件 `.dunlin-upload-<随机>.part` → 成功后改名到目标；
  失败/超时/取消都会删除临时文件（取消后原连接已关闭，会在 15s 内重新通过 `DialHost` 清理一次，尽力而为）。
  不缓冲整个文件；`overwrite=true` 依赖服务器的 `posix-rename@openssh.com` 原子替换，否则返回 `not_supported`（不先删旧文件）。
- **下载**：打开 SFTP 文件后按 32 KiB 缓冲流式写出；`Range` 在服务端用 `Seek` 定位后只读所需区间，不整文件驻留内存；
  `ETag` = 大小 + 修改时间，`If-Range` 仅精确匹配时应用 Range。多范围不支持（416）。
- **zip**：在响应写出过程中即时生成，不落盘、无临时文件、无整包内存；先遍历并检查条目数/总大小，再流式写入；
  `Content-Length` 不发（chunked），压缩流不可续传、无 `transfer id`，文档明确“不可恢复，只能重来”。
  条目名只取所选路径基名与相对子路径，绝不绝对路径/`..`/空分量/反斜杠，防御 zip slip。
- **并发与超时**：进程内信号量把同时 SFTP 请求限制为 `DUNLIN_SFTP_MAX_CONCURRENT`（默认 8），超限直接
  `429 too_many_sftp_requests`（`Retry-After: 1`），**不排队**；浏览器传输队列据此决定并发与重试。非传输操作
  `DUNLIN_SFTP_OP_TIMEOUT`（默认 30s），传输 `DUNLIN_SFTP_TRANSFER_TIMEOUT`（默认 30m）。HTTP 层为流式响应延长
  `ResponseController` 的连接读写期限（生产 `http.Server` 的 30s/60s 默认值不足以覆盖大文件）；超时后取消上下文并关闭连接，
  阻塞中的 SFTP I/O 随之中断。
- **取消**：浏览器中止请求 → 请求 context 取消 → `context.AfterFunc` 关闭 SSH 连接 → 服务端循环退出并释放并发槽；
  上传清理临时文件（见上）。**重试**：客户端重新发请求；单文件下载可用 Range 续传，zip 不可续传，上传从头开始。
- **为什么不设服务端任务队列**：传输是字节流；服务端保持无状态后无需持久化任务、无需跨重启恢复，也没有后台重试/定时调度
  （未批准功能）。队列、进度、暂停/取消/重试由前端基于上述能力实现；服务端的可观察信号是字节流、`429` 背压与 Range/ETag。
- **限制默认值**：上传/下载/zip 总大小 1 GiB、zip 条目 2000、列表 5000 项、文本预览 256 KiB、并发 8、操作 30s、传输 30m。
  全部为 `DUNLIN_SFTP_*`，低内存/小带宽部署可调小（测试通过注入小限制验证 413/422/截断/429）。

### 预览安全（F6）

- `GET .../preview` 返回 JSON 清单：文本内容内联为 JSON 字符串（最多 `DUNLIN_SFTP_PREVIEW_MAX_BYTES`，超出
  `truncated=true` 并截在 UTF-8 字符边界）；图片/PDF 只返回 `content_url`；二进制/未知为 `previewable=false, reason`。
- **HTML/SVG/XML 等主动内容永远按文本处理**（`text/plain` 语义或 JSON 字符串），不会被当作同源页面执行。
- `GET .../preview/content` 只服务安全光栅图片（png/jpeg/gif/webp/bmp/ico/avif）与 PDF：明确白名单 MIME、
  `Content-Disposition: inline`（安全转义）、`X-Content-Type-Options: nosniff`、并覆盖 CSP 为
  `default-src 'none'; sandbox`。SVG 走文本而非图片端点；其它类型 422 `not_previewable`。
- 预览不写审计（只读、频繁）；响应不缓存（`Cache-Control: no-store` 全局头）。

### 目录操作（F4）

- `mkdir`（单层）、`rename`（同目录新名字）、`copy`（文件/符号链接；目录需 `recursive=true`，流式复制、重建符号链接、
  保留权限，失败尽力回滚未完成目标）、`move`（SFTP rename；跨文件系统失败需 copy+delete）、`delete`（按序、非原子；
  目录递归需 `recursive=true`；根目录永远拒绝；同请求不能含父子路径）、`chmod`（仅 `0000`–`0777`，拒绝 setuid/setgid/sticky）。
  目标已存在一律不覆盖（`409 file_exists`）；根目录的 rename/move/copy/delete/chmod 均拒绝（`400 path_not_allowed`）。
  每个写操作成功后写审计（`sftp.mkdir/rename/copy/move/delete/chmod/upload`），`details` 不含文件内容。
- 目录列表按名称排序、限制条目数并支持 `truncated`；名称含控制字符/非法 UTF-8 的远端条目在列表中跳过（API 无法安全寻址）。

### 新增依赖与内存

| 依赖 | 许可证 | 用途 / 理由 |
| --- | --- | --- |
| `github.com/pkg/sftp v1.13.13` | BSD-2-Clause | 标准 SFTP v3 客户端与测试用服务端（`sftp.NewServer`）：流式读写、Range `Seek`、`RemoveAll`、`posix-rename` 扩展、目录列举、`Chmod`、符号链接；纯 Go、无 CGO，维护活跃（v1.13.13，2026-11 发布），模块 `go 1.25`。测试侧只在 `internal/sshtest` 使用其服务端，生产二进制只链接客户端代码。 |
| `github.com/kr/fs v0.1.0`（间接） | BSD-3-Clause（Go 作者版权） | `pkg/sftp` 的 `Walk` 辅助依赖；不直接使用，体积极小。 |

- 内存：每个请求固定约 32 KiB 复制缓冲 + SFTP 协议包缓冲（`pkg/sftp` 内部默认 32 KiB 包/少量并发槽）；无整文件/整包缓冲、
  无任务表、无持久化传输状态。并发请求数上限默认 8，因此峰值内存与连接数有界；zip 额外只保留条目元数据（受 `ZIP_MAX_FILES` 限制）。
- 测试用 SFTP 服务端复用现有 `sshtest` 的 SSH 服务器与认证/主机密钥路径（`ServerOptions.SFTPRoot`），在临时目录上运行，
  不放宽生产代码的 known_hosts 校验。
## 主机监控采集与保留（BT5）

后台采集器随服务启动（`DUNLIN_MONITORING_ENABLED`，默认启用），对**每台已保存主机**按 `DUNLIN_MONITORING_INTERVAL`
（默认 60s）定时采集；不在目标机安装 agent，也不用 proxy/ssh 之外的东西。采集、解析、写入、清理都在服务端完成，
只读接口见 [API.md](./API.md) 5D 节。识别的指标与口径以 5D.1 为准，下面只列架构与运维要点。

### 架构

- **连接路径**：`internal/monitoring` 通过 `hosts.DialHost(id)` 取得 SSH 连接，因此凭据解密、出站代理、跳板机、
  known_hosts 校验与终端/SFTP **完全相同**；采集**不会**触发交互式主机密钥确认，也不会自动 `trust`：
  未固定/指纹变化的主机只记录一次失败（`host_key_unverified` / `host_key_mismatch`），由管理员先走
  `POST /hosts/{id}/test` + `POST /known-hosts/trust`。缺少凭据同样记为失败（`credential_missing`），不崩溃。
- **采集脚本**：`internal/monitoring/script.go` 内嵌一个只读 POSIX shell 脚本（`sh -s`，脚本经 stdin 传入，
  不依赖 bash/Python），只读 `/proc`、`/sys`，使用 `awk`/`sort`/`df`/`sed`/`grep`/`wc`/`getconf`。脚本输出
  `DUNLIN-MON BEGIN <段>` / `END` 分段文本，`internal/monitoring/parse.go` 逐行解析；缺段/坏行→`nil`，不会失败整个样本。
  目标机没有可读 `/proc/stat` 时输出 `unsupported` 段，记为 `unsupported_host`，不写伪造样本。
- **采样口径**：每次采集脚本内先取快照、`sleep` 一个采样窗口（默认 1s）、再取快照；CPU%、磁盘 I/O、网络速率、
  Top 进程 CPU 都是**同一个窗口内两次快照的差值**，负载/内存/容量/温度/uptime/进程数为采集时读数。Top 进程
  在同一窗口取值并按 CPU% 降序取前 N（默认 5）。所有数值型指标在模型中可空，缺失时一律 `NULL`/JSON `null`，**不伪造 0**。
- **调度与并发**：一个调度循环每个周期列出主机（每轮自动发现新增/删除的主机），对到期且不在退避的主机启动采集
  goroutine，全局并发受 `DUNLIN_MONITORING_CONCURRENCY`（默认 4）限制；单次采集（拨号 + exec + 解析）受
  `DUNLIN_MONITORING_TIMEOUT` 限制。到期但并发已满的主机留到下一个周期，不丢。删除的主机其运行时状态被丢弃。
- **失败与退避**：每主机独立指数退避（`min(interval×2^(n−1), DUNLIN_MONITORING_MAX_BACKOFF)`，默认 60s→15m 封顶），
  成功后清零。重复的同类失败只在首次/分类变化时打一条 warn，其余 debug，避免失败主机每 60s 刷日志。
  最近成功/失败时间、失败分类（`monitor_host_state.last_error`）与连续失败次数持久化，供 5D.3/5D.5 展示。
- **退避重置**：采集器每轮比较主机的非秘密配置签名（名称/地址/端口/用户名/认证类型、凭据存在性布尔值、跳板机、
  代理、known_hosts 固定指纹、`updated_at`）。**修改主机配置、重写/清除凭据、重新固定或删除 known_hosts 记录**
  都会使该主机的失败计数与退避重置，并在下一次调度立即重试（持久化的 `consecutive_failures` 同步清零）。
- **生命周期**：采集器在 `app.New` 末尾 `Start`（`DUNLIN_MONITORING_ENABLED=false` 时为 no-op）。退出时
  `App.Shutdown` 与 HTTP 优雅退出、终端会话结束并行：`monitoring.Stop` 取消调度循环与在途采集（取消连接/会话）、
  等待采集 goroutine 结束，受 `DUNLIN_SHUTDOWN_TIMEOUT` 约束；在途采集的样本在取消前已完成的部分仍会尽力落盘
  （短超时、脱离取消的写上下文），随后才关库。`App.Close()` 也会先停采集器。可重复构造/启动/停止。
- **配置变更**：全部在启动时读取；修改 `DUNLIN_MONITORING_*` 后重启生效。

### 存储、保留与体积

- 迁移 `0004_monitoring.sql`：`monitor_samples`（每样本一行基础指标，主键 `(host_id, ts)` `WITHOUT ROWID`）、
  `monitor_processes`（**每样本一行**，`processes` 为紧凑 JSON 数组 `[pid, name, cpu_pct, memory_pct, rss_bytes]`，
  同主键）、`monitor_host_state`（每主机状态）。所有指标列可空；除主键外没有额外二级索引（时间范围查询与按主机清理
  都走主键）。时间戳为 Unix 毫秒（API 输出 RFC 3339）。
- **Top 进程用一行紧凑 JSON 而不是每进程一行**：每 60s 每主机 5 个进程若各占一行会产生约 260 万行/年的索引与
  写入放大；每样本一行让 `monitor_processes` 与基础样本同为 525,600 行/年，读取时展开为进程对象数组。
- **保留与清理**：基础样本与 Top 进程共用 `DUNLIN_MONITORING_RETENTION`（默认 8760h = 1 年），同一截止时间一起删除；
  启动时清理一次，之后每 `DUNLIN_MONITORING_CLEANUP_INTERVAL`（默认 30m）清理一次；按主机、按
  `DUNLIN_MONITORING_PRUNE_BATCH`（默认 500 行/事务）分批删，每个事务很短，避免长写锁。清理不依赖采集是否成功，
  服务重启后继续（**重启不会重置保留**）。
- **级联删除**：删除主机时 `monitor_samples`/`monitor_processes`/`monitor_host_state` 通过 `ON DELETE CASCADE`
  一并删除；**known_hosts 不受影响**（沿用“删除主机不删除 known_hosts”的约定）。
- **磁盘占用（估算）**：默认 60s、Top 5、1 年时，每主机 525,600 条基础样本 + 525,600 行进程快照（各含 5 个进程）。
  在本机用真实列宽实测约 **210 MB / 主机 / 年**（约 400 B/样本，基础样本与进程快照各约一半；SQLite 4 KiB 页开销已计入，
  进程名偏短时更小，Top N 更大时更大）。5 台主机约 1 GB/年，10 台约 2.1 GB/年。要控制体积可调小保留期、调小 Top N
  （`DUNLIN_MONITORING_TOP_N=0` 只存基础指标，约省 40–50%），或调大采集间隔。数字为估算/单机实测，未覆盖所有文件系统；
  SQLite 文件增长后不会因清理而自动收缩（`VACUUM` 不在范围内），但页可复用。

### 读取与安全

- 读取接口全部是 `GET`，用现有登录会话 Cookie 鉴权，不需要 CSRF token；错误格式/结果码沿用现有约定（新增 `sample_not_found`）。
- 读取接口**不写审计**（监控页会频繁轮询）；自动采集也不逐条写审计（仅服务端日志），避免噪声。
- 日志不输出密码、私钥、口令、代理密码、令牌、完整远程输出或 `/proc` 内容；失败状态只保存稳定分类字符串。
- 采集使用统一的 `DialHost`，所以主机密钥的确认与指纹变化拒绝与终端一致；后台采集不会修改 known_hosts。

### 测试

- `internal/monitoring` 单测：采集脚本输出解析（完整/缺失段→`NULL`/坏行/非 Linux `unsupported`）、脚本模板占位符与
  `sh -n` 语法检查、在本机（Linux）真实执行脚本并解析、后台调度/并发上限（stub HostSource 统计峰值）、失败退避与
  封顶、`Stop` 中断在途采集且不记录失败、可重复启动/停止、禁用时不采集、保留清理（样本与进程同一截止时间）。
- `internal/app/monitoring_test.go` 集成测试（真实 HTTP + 真实 SQLite + `httptest` + 进程内 SSH 服务器 `sshtest`
  的可控 `exec` 处理器 + 假时钟）：采集→入库→latest/history/processes/status 读取、历史降采样与桶对齐、参数校验
  与错误映射（400/404、`sample_not_found`、未认证 401）、失败分类（`exec_failed`/`unsupported_host`/`parse_failed`）、
  `host_key_unverified` 不触发信任且不复制密码到日志、缺少凭据、退避防重试与指数增长、主机配置/凭据变更重置退避并
  立即重试、恢复后成功且保留失败历史、重启后数据保留并继续清理、删除主机级联清理、禁用采集时读取仍可用、
  关闭不泄漏 goroutine。
- `internal/metricstore` 单测：NULL 存储（`SQL NULL` 非 0）、同一时间戳替换、成功/失败状态与重置、分桶聚合与
  空桶省略、1440 桶上限、按批清理（样本与进程）、删除主机级联且 known_hosts 保留。另有一个默认跳过的
  `TestSizeProbe`（`DUNLIN_SIZE_PROBE=1`）用于复测一年数据体积。
- `internal/database` 新增监控迁移形态测试（可空列、`(host_id, ts)` 主键、无二级索引、级联删除与 known_hosts 保留）。
- `internal/sshtest` 增加可选的 `ExecHandler`（默认关闭，不影响既有测试）；`go test -race` 覆盖
  `./internal/monitoring/`、`./internal/metricstore/` 与 `./internal/app/ -run TestMonitoring`。
## API Key 与 Agent API（BT6）

### 数据模型（迁移 0005）

`api_keys` 表：`id`、`name`、`prefix`（`dunlin_` + 前 8 位，公开可识别）、`last4`、`key_hash`（完整密钥的 SHA-256 十六进制，
唯一）、`permissions`（7 项权限名的 JSON 数组）、`created_at`、`last_used_at`、`revoked_at`。活动（未吊销）Key 名称唯一，
吊销后释放名称。**不存明文密钥**；密钥不加密存储（不需要还原）。

### 密钥格式与存储

- 格式：`dunlin_` + 32 字节 `crypto/rand` 随机数的 base64url（无填充）编码，总长 50 字符（256 bit 熵）。
- 完整密钥只在 `POST /api/v1/api-keys` 的创建响应里返回一次；列表/详情/审计/日志只有 `prefix` 与 `last4`。
- 查找：先按 `prefix` 取候选（索引），再用 `SHA-256` + `crypto/subtle` 常量时间比较；前缀不是认证依据。
- `last_used_at` 最多每 60 秒写库一次（内存节流）；吊销后立即失效。
- 活动 Key 上限 **50**（代码常量）；名称 1–64 字符且不含控制字符；权限集合必填、只允许 7 个已知名称、至少一项为真。

### 权限模型（每个 Key 独立）

| 权限 | 能力 |
| --- | --- |
| `hosts` | 主机 CRUD/读取、凭据/代理密码写入与清除、连接测试、主机分组、known_hosts |
| `sessions` | 终端会话列表/创建/查看/重命名/挂起/恢复/结束/清理 |
| `terminal_io` | 终端交互：WebSocket 接入（输出/回放/快照、输入、resize、心跳） |
| `commands` | 一次性命令执行（SSH exec） |
| `sftp` | SFTP：浏览、上传（流式）、下载（单文件 Range/多选 zip）、mkdir/rename/copy/move/delete/chmod、预览 |
| `metrics` | 监控读取：历史、最新快照、Top 进程、采集状态（只读） |
| `audit` | 读取审计日志 |

**`sessions` 与 `terminal_io` 的边界**：会话管理只需 `sessions`；Agent 终端 WebSocket 接入会恢复/标记 attached 会话，
因此同时要求 `sessions` + `terminal_io`（缺哪个，403 的 `required_permissions` 就列出哪个）。只有 `terminal_io` 的 Key 无法
列出或接入会话（避免“看不到列表却能盲接 id”）。完整端点×权限矩阵见 API.md 5E.2。

### Agent SFTP 与监控读取

- **SFTP（`sftp` 权限）**：`/api/v1/agent/sftp/hosts/{host}/...` 与 Web 5C 完全同路径语义/请求体/限制/错误码，只把 Cookie 换成
  Bearer、去掉 CSRF。复用同一 `sftp.Service`（`hosts.DialHost`、`DUNLIN_SFTP_MAX_CONCURRENT`、超时与大小限制一致）；
  写操作（mkdir/rename/copy/move/delete/chmod/upload）写 `sftp.*` 审计且 actor 为 API Key；列表/下载（含 Range）/zip/预览不写审计。
  预览清单里的 `content_url` 指向 Agent 命名空间（`/api/v1/agent/sftp/hosts/{host}/preview/content?...`），文本预览用 JSON
  返回、图片/PDF 内容端点带 `sandbox` CSP（同 5C.7）；HTML/SVG 文本永不以可执行 MIME 返回。
- **监控读取（`metrics` 权限）**：`GET /api/v1/agent/monitoring/status`、`GET /api/v1/agent/hosts/{id}/monitoring/{history,latest,processes}`；
  参数、响应、结果码与 5D 相同（`range`/`from`/`to`/`bucket`/`max_points`、`at`；`404 not_found`/`sample_not_found`、
  `400 validation_error`）。仅 GET、只读、不写审计、不触发采集。

### 鉴权与边界

- Web 管理 API（`/api/v1/api-keys` 等）：登录会话 Cookie + `X-CSRF-Token`（沿用现有约定）；Bearer 不能用于管理 API。
- Agent API（`/api/v1/agent/...`）：**仅** `Authorization: Bearer <api-key>`；不接受 Cookie（`403 cookie_not_allowed`），
  即使同时带 Bearer 也拒绝；不使用 CSRF。
- Agent API 拒绝任何带 `Origin` 头的请求（`403 origin_not_allowed`，含 WebSocket 握手）。API Key 不被浏览器自动附带，
  浏览器无法用 API Key 发起 Agent API 请求是设计意图；脚本/Agent 不要发送 `Origin`/`Referer`。
- 401 `invalid_api_key`（缺失/格式错误/未知/已吊销）先于 403 `permission_denied`（`error.required_permissions` 列出缺失权限）。
- 完整密钥/哈希不进入日志（访问日志只记方法/路径/状态/耗时，不记头与体）、审计或错误响应。

### 终端交互

Agent 终端 WebSocket 复用 5B 的协议与语义（`hello` + 回放 + VT 快照 + 实时输出同一临界区；单接入；心跳；背压；关闭码
4000–4004），端点为 `GET /api/v1/agent/terminal/sessions/{id}/ws`，Bearer 鉴权、无需 CSRF/Origin。Agent 接入/断开各写一条
`agent.terminal.attached` / `agent.terminal.detached` 审计（含输入字节数、resize 次数、时长；不含内容）。

### 一次性命令

`POST /api/v1/agent/commands`：通过 `hosts.DialHost`（统一连接层）连接已保存主机，SSH `exec` 一条命令（无 PTY），等待结束，
返回 `stdout`、`stderr`、`exit_code`、`duration_ms`、`timed_out`、`truncated` 等。非零退出码与超时都是 HTTP 200 的正常结果；
连接/认证/主机密钥错误沿用连接层结果码与既有 HTTP 映射。超时（默认 30s，最大 300s，可按请求设置）与客户端取消会关闭
SSH 会话与连接。输出每路默认上限 1 MiB（最大 4 MiB），超出标记截断。命令文本原样发给远端，**不在本地 shell 执行、
不做引号处理**（quoting 由调用方负责）；不写审计的命令文本或输出。

### API Key 相关审计

`api_key.created` / `api_key.updated` / `api_key.revoked`（含 `prefix`/`permissions`，不含密钥）；Agent 发起的写操作复用
现有 `host.*`、`terminal.session.*` 等动作名，但 actor 为 `api_key:<名称>`、`actor_user_id=null`、`details.api_key_id`；
命令为 `agent.command.executed` / `agent.command.failed`。纯读取（列表/审计查询）不写审计；Agent WS 接入/断开写审计。

## 安全设计

### 密码与账号

- **Argon2id**（PHC 字符串 `$argon2id$v=19$m=...,t=...,p=...$salt$hash`），默认 64 MiB / 3 / 2；校验时按哈希内参数重算，
  对参数做了上限保护，避免篡改数据库导致过大内存分配。
- 用户名**区分大小写**（单管理员，无多用户）；初始化与登录都会去除首尾空白后按原样比较。
- 登录时对不存在的用户名也执行一次等价的 Argon2id 计算（dummy hash），降低用户名枚举的时间差。
- 密码只存入 Argon2id 哈希；返回给客户端的任何响应与日志都不含密码。

### 会话

- 会话是**服务端记录**，Cookie 仅保存随机令牌（32 字节，Base64URL）；数据库只存令牌的 SHA-256 哈希。
- Cookie：`dunlin_session`，`HttpOnly`、`SameSite=Lax`、`Path=/`、无 `Domain`、`Max-Age=DUNLIN_SESSION_TTL`，
  HTTPS 时加 `Secure`（`DUNLIN_COOKIE_SECURE=auto` 的默认行为）。
- 会话绝对过期；`last_seen_at` 仅在空闲 ≥60 秒时刷新。`/api/v1/auth/me` 返回每个会话的 CSRF token。
- 修改密码会撤销**除当前会话外**的所有会话，并作废所有未完成的 MFA challenge；当前会话保留并继续可用。
- 查看 `/api/v1/auth/sessions` 可看到会话 id、创建/最后活跃/过期时间、IP、User-Agent；撤销单个会话
  （包括当前会话）会立即失效，撤销当前会话同时清除 Cookie。
- 会话令牌、会话 ID 都不是审计秘密；令牌不会出现在响应（除 Cookie 本身）或日志中。

### CSRF 与同源

- 对 `POST/PUT/PATCH/DELETE` 等不安全方法：
  1. 若请求带 `Origin`（或 `Referer`），必须与部署源一致，否则 `403 origin_not_allowed`；
  2. 若请求携带**有效**会话 Cookie，则必须带 `X-CSRF-Token`，且与会话绑定 token 恒时比较，否则 `403 csrf_failed`。
- CSRF token 通过 JSON（登录/setup 响应、`/auth/me`）下发，**不写 Cookie**，前端保存在内存并放到请求头。
  每个会话一个 token；新的登录会话会得到新的 token。
- 没有有效的会话 Cookie 时，登录/setup/TOTP 登录等登录前接口不要求 CSRF token，但仍受 Origin/Referer 校验约束。
  注意：如果请求携带有效会话 Cookie，则包括 `/auth/login`、`/auth/setup` 在内的所有不安全请求都要求 CSRF token。
- 不启用 CORS；浏览器跨源请求会被 Origin 校验与 CSRF token 双重拦截。
- **WebSocket 同源校验（终端已接入）**：`GET /api/v1/terminal/sessions/{id}/ws` 在 Upgrade 之前调用
  `(*Server).WebSocketOriginAllowed(r)`：握手必须带匹配部署源的 `Origin`（缺省、`null` 或不匹配一律
  `403 origin_not_allowed`）。鉴权只用 HttpOnly 会话 Cookie（不使用 CSRF token、URL 参数或子协议）；
  同源 `Origin` 校验用于防止跨站 WebSocket 劫持。后续 WebSocket 处理器必须沿用同样做法；未来 API Key
  鉴权的非浏览器客户端另行处理。
- 可信代理下的源推导：`DUNLIN_PUBLIC_URL` 优先，否则 `Host` +（TLS 或受信代理的 `X-Forwarded-Proto`）。
  代理必须保留原始 `Host`；本服务不读取 `X-Forwarded-Host`。

### 登录限速与临时锁定

| 机制 | 触发 | 解除 | 响应 |
| --- | --- | --- | --- |
| 账号锁定 | 管理员连续密码失败达到 `DUNLIN_LOGIN_MAX_ATTEMPTS`（默认 5），窗口为 `DUNLIN_LOGIN_LOCK_DURATION` | 到期自动解除（默认 15m）；或重启并设置 `DUNLIN_UNLOCK_ON_START=true` | 第 5 次失败及锁定期间均 `429 account_locked`，带 `Retry-After` |
| IP 封禁 | 同一 IP 在 `DUNLIN_LOGIN_IP_WINDOW` 内累计失败达到 `DUNLIN_LOGIN_IP_MAX_FAILURES`（默认 20）；计入密码错误、TOTP/恢复码错误、重认证密码错误 | 到期自动解除（默认 15m）；进程重启清空（内存状态） | `429 rate_limited`，带 `Retry-After` |
| MFA challenge | 同一 challenge 验证码错误 5 次或超过 5 分钟 | challenge 被销毁，需重新输入密码登录 | 第 5 次 `429 too_many_attempts`；之后 `401 mfa_challenge_invalid` |

- 锁定/封禁**全部自动过期**，不是永久封禁；单管理员场景下攻击者仍可能通过故意失败让管理员短暂无法登录
  （这是密码认证旁路的固有限制）。应急恢复：等待到期，或带 `DUNLIN_UNLOCK_ON_START=true` 重启（仅清账号锁定；
  IP 封禁是内存态，重启自然清空）。
- 账号锁定在 5 次失败后由第 5 次响应直接返回 `account_locked`；锁定期间不再校验密码、不再重复写审计。
- IP 失败计数成功登录后清零；被 IP 封禁拦截的请求不写审计（避免审计放大），导致锁定的那次失败会记录
  `account_locked: true`。
- 限速判定在密码校验之前；不存在的用户名同样消耗 IP 失败次数（dummy hash + 计数），但不会触发账号锁定。
- 所有限速参数可调；代价是管理员需要知道这些环境变量。默认值见上表。

### TOTP 与恢复码

- RFC 6238：HMAC-SHA1、6 位、30 秒周期、允许前后各 1 个时间窗；按用户记录最近使用的 step，
  新验证码的 step 必须严格大于旧 step（防重放；同一 30 秒窗口内的验证码只能使用一次）。
- 共享密钥首次绑定：`POST /auth/totp/setup` 返回一次 `secret` 与 `otpauth://` URI（需当前密码重认证）；
  数据库存的是 AES-256-GCM 密文（`secretbox`，AAD=`dunlin:totp:v1`），不是明文。
- 启用（`/auth/totp/enable`）要求当前密码 + 待启用 secret 生成的 TOTP 码；成功后一次性返回 10 个恢复码，
  并原子地置 `totp_enabled=1`、写入指南 step、替换恢复码表。
- 恢复码：16 位字母数字（字符集去掉 `I/O/0/1`，80 bit 熵），格式 `XXXX-XXXX-XXXX-XXXX`；输入不区分大小写，
  忽略空格与连字符。数据库只存 SHA-256 哈希；每个码只能使用一次。登录时可用恢复码代替 TOTP 码，
  返回剩余数量；关闭 TOTP 时也接受恢复码。
- 关闭 TOTP 需要当前密码 + TOTP 码或恢复码；关闭会删除 TOTP secret、last step、全部恢复码，并使未完成的
  MFA challenge 失效。`totp_enabled=0` 时密码登录不再要求第二步。
- challenge：密码正确且 TOTP 已启用时，`/auth/login` 返回 `mfa_required: true` 与一次性 `challenge_token`；
  该 token 仅存 SHA-256 哈希、5 分钟有效、最多 5 次尝试，成功后原子消费。challenge 不是登录会话，
  不设置 Cookie；`/auth/login/totp` 成功后才创建会话。

### 审计日志

- 表 `audit_logs` 只追加；写入服务在 `internal/audit`，查询 API 为 `GET /api/v1/audit-logs`（需登录）。
- 覆盖动作（`action`）：`auth.setup`、`auth.login`、`auth.logout`、`auth.password.change`、
  `auth.totp.setup`、`auth.totp.enable`、`auth.totp.disable`、`session.revoked`；
  主机相关：`host.created`、`host.updated`、`host.deleted`、`host.credential.updated`、
  `host.credential.removed`、`host.proxy_credential.updated`、`host.proxy_credential.removed`、
  `host_group.created`、`host_group.updated`、`host_group.deleted`、`known_host.trusted`、`known_host.removed`；
  SFTP 文件写操作：`sftp.mkdir`、`sftp.rename`、`sftp.copy`、`sftp.move`、`sftp.delete`、`sftp.chmod`、`sftp.upload`（均为成功时记录；
  列表/下载/预览不写审计，见“SFTP 文件管理”节）。
  `outcome` 为 `success` 或 `failure`；认证失败记录尽量带上无敏感信息的 `details.reason`
  （`invalid_credentials`、`invalid_code`、`invalid_current_password`、`invalid_password`、
  `setup_token_required`、`invalid_setup_token`）。
- 详情字段只有：原因、阶段、方法、恢复码剩余数、撤销会话数、是否当前会话、是否触发锁定、
  尝试次数耗尽标记；主机/分组名称、`auth_type` 与凭据存在布尔值、`proxy_type`、`host_key` 与
  `fingerprint_sha256`、是否新建等；SFTP 的 `host_id`/`host_name`/路径/来源/目标、`mode`、`size`、`recursive`、
  `overwritten`、`path_count` 等。**绝不写入**密码、TOTP secret、恢复码、会话令牌、CSRF token、
  主机密码/私钥/口令/代理密码、pending token 或文件内容。
- `actor_username` 在失败登录时记录尝试的用户名（截断到 128 字符）；`actor_user_id` 仅在用户存在时填写。
- 审计写入是“尽力而为”：写入失败会记录结构化错误日志，但不会回滚已完成的认证动作（登录、改密等）。
- 审计查询支持 `limit`、`before`、`action`、`outcome`、`since`/`until`（RFC 3339，since 含/until 不含）。
  尚未实现：审计日志保留期/清理、导出/SIEM（E21 不在本期范围）。
- `GET /api/v1/audit-logs` 的 `next_before`：当返回条数等于 `limit` 时给出最后一条的 id；
  客户端持续带 `before=<next_before>` 直到返回空数组。`next_before` 为 `null` 表示已是最后一页。

### 日志

- 使用 `log/slog` JSON handler；启动、请求访问日志（`msg: "http request"`）、错误与关闭日志都是结构化 JSON。
  默认写到**标准输出**；设置 `DUNLIN_LOG_FILE` 后同一份日志写入该文件（格式、字段与级别不变）。
- 访问日志只包含：`request_id`、`method`、`path`（不含查询串）、`status`、`duration_ms`、`bytes`、`ip`；
  **不记录**请求体、请求头、Cookie、Authorization、查询串或用户名。`/healthz` 不写访问日志以避免探针刷屏。
- 每个请求生成新的 `X-Request-ID`（忽略客户端传入值），同时写入响应头、日志与审计 `request_id`。
- 不记录密码、TOTP secret、恢复码、会话令牌、CSRF token、`DUNLIN_ENCRYPTION_KEY` 或 `DUNLIN_SETUP_TOKEN`；
  集成测试 `TestSecretsNotLoggedOrStoredInPlaintext` 会断言日志和数据库里都不出现这些值。

#### 文件日志与轮转（J13）

默认仍是 stdout。**Docker / systemd 部署继续推荐 stdout**，由容器运行时或 journald 负责收集与轮转；
`DUNLIN_LOG_FILE` 主要面向直接运行二进制的场景（没有外部日志收集时避免文件无限增长）。

- **启用**：设置 `DUNLIN_LOG_FILE=/path/to/dunlin.log`。父目录必须已存在且可写（Dunlin 不会自动创建日志目录）；
  文件以追加方式打开（已有日志保留），权限 `0600`。
- **失败处理**：明确配置了文件但无法打开（目录不存在、权限不足、路径是目录等）时**进程启动失败**，
  stderr 输出 `dunlin: open log output: ...` 并以非零状态退出（不降级到 stdout，避免静默丢日志）。
  通过 `DUNLIN_LOG_LEVEL` 的非法值等配置错误同样在启动时报错。
- **轮转**：按大小滚动，阈值为 `DUNLIN_LOG_MAX_SIZE`（默认 50 MiB）。每次写日志前检查，若本次写入会使文件超过阈值，
  先将当前文件重命名为 `.1`，旧的 `.1` → `.2`、`.2` → `.3` …，保留 `DUNLIN_LOG_MAX_BACKUPS`（默认 5）个旧文件，
  最旧的被删除；`DUNLIN_LOG_MAX_BACKUPS=0` 时不保留旧文件，滚动时直接删除旧内容。
  单条记录大于阈值时整条写入（当前文件可短暂超过阈值一条记录），下次写入时滚动。
- **命名**：活动文件 `dunlin.log`，最新旧文件 `dunlin.log.1`，依次 `.2`、`.3` …；数字越小越新。
  `DUNLIN_LOG_COMPRESS=true` 时旧文件以 gzip 保存为 `dunlin.log.1.gz` 等（压缩是尽力而为：压缩失败时保留未压缩的 `.N`
  文件，不影响后续轮转）。
- **不按时间删除**：没有“保留 N 天/按 mtime 删除”的配置（`DUNLIN_LOG_MAX_AGE` 本版未实现）；
  旧文件只按 `DUNLIN_LOG_MAX_BACKUPS` 的数量上限删除。需要按时间清理请使用外部工具。
- **并发与多进程**：写入在进程内用互斥锁串行化（slog 并发写安全）；**不支持多个进程写同一个日志文件**
  （多个 Dunlin 实例应各自使用不同文件，或改用 stdout 由运行时分发）。轮转仅在本进程内协调。
- **优雅退出**：收到 SIGINT/SIGTERM 后最后一条 `shutdown complete` 仍写入日志，随后对活动文件 `Sync` + `Close`；
  关闭失败会向 stderr 报告但不覆盖服务关闭结果。stdout 模式下不额外关闭标准输出。
- **实现**：`internal/logging` 的 `Writer`（`io.Writer`）实现了按大小轮转、备份上限、可选 gzip 与重开后继续追加；
  `NewLogger` 统一构建 JSON slog logger。落盘仍由 `slog.NewJSONHandler` 完成。
- **遗留文件**：轮转时扫描日志目录中同前缀的编号备份；会清理中断压缩留下的 `.gz.tmp`，
  同一编号同时存在 `.N` 与 `.N.gz` 时以未压缩的完整文件为准（重新压缩）。不影响其他文件。
- **测试**：`internal/logging` 单测覆盖默认 stdout、文件 JSON、按大小轮转、备份上限与删除最旧、`MAX_BACKUPS=0`、
  压缩与重开、超大单条记录、乱序/遗留备份清理、并发写入（`-race`）、关闭幂等与 flush、打开失败
  （目录不存在/路径为目录/只读目录）；`internal/config` 覆盖默认值、覆盖值、非法值与字节单位解析。

### 安全响应头

所有响应（包括错误与 404）都带：

- `Content-Security-Policy`：`default-src 'self'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; object-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; manifest-src 'self'`
- `X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy: no-referrer`
- `Permissions-Policy: camera=(), microphone=(), geolocation=(), payment=(), usb=()`
- `Cross-Origin-Opener-Policy: same-origin`、`Cross-Origin-Resource-Policy: same-origin`
- `Cache-Control: no-store`
- HTTPS 请求（或 `DUNLIN_PUBLIC_URL` 为 https）额外带 `Strict-Transport-Security: max-age=31536000`
- 每个响应带 `X-Request-ID`

静态资源例外：`/assets/*`、`/fonts/*`、`theme-init.js`、`mark.svg` 由前端处理器设置自己的缓存头
（见“前端嵌入与静态资源服务”）；`index.html` 与 API/错误响应仍为 `Cache-Control: no-store`。

CSP 较严格（无内联脚本/样式）。内嵌前端已按此构建：`index.html` 只有同源外部脚本/样式，主题初始化脚本是
外部文件 `theme-init.js`。后续若引入在运行时注入 `<style>` 或内联样式的库（如 xterm.js 的某些用法），需要
重新评估 `style-src`（不要在未评估的情况下直接加 `unsafe-inline`）。

### 反向代理

- 反向代理必须保留 `Host`（Nginx：`proxy_set_header Host $host;`），并设置 `X-Forwarded-Proto` 与
  `X-Forwarded-For`（追加，而不是覆盖）。Lucky/Caddy/Nginx 默认即如此。
- 把代理地址加入 `DUNLIN_TRUSTED_PROXIES`（例：`127.0.0.1` 或 Docker 网段 `172.16.0.0/12`）。
  只有直连对端命中该列表时才解析转发头；**不要**把 `0.0.0.0/0` 配进去。
- 建议同时设置 `DUNLIN_PUBLIC_URL` 为浏览器访问的 HTTPS 源，避免 Host 推导歧义。
- 客户端 IP 取 `X-Forwarded-For` 最右侧第一个不在受信代理列表中的地址（从右向左跳过受信代理）。
- 若代理不设置 `X-Forwarded-For`，所有客户端会显示为代理 IP，并共享同一个 IP 限速桶。
- 目前没有内置 TLS/ACME（J23 不做）；请由反向代理终止 TLS。
- 终端 WebSocket 已接入：反向代理必须允许 `Upgrade`/`Connection` 头、使用 HTTP/1.1 且不缓冲流式响应
  （示例见下方 Nginx 配置）；否则握手会失败或终端输出出现延迟。WebSocket 的 `Origin` 是浏览器访问的源，
  与 `DUNLIN_PUBLIC_URL`（或 `Host` + 协议推导）一致才允许。

Nginx 最小示例：

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    # 终端 WebSocket（必须；同时关闭代理缓冲）：
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_buffering off;
    proxy_read_timeout 3600s;
}
```

## 性能与内存（J14）

本节记录 2026-12 在参考测试机上的真实测量结果（不是估算），以及复现方法。**测量环境**：Ubuntu 24.04（KVM），
2 vCPU（Intel Xeon E3-1225 v5 @ 3.30GHz）、2.8 GiB 内存、Go 1.27.4 linux/amd64、`CGO_ENABLED=0` 单二进制、
`modernc.org/sqlite`（纯 Go）；未设置 `GOGC`/`GOMEMLIMIT`，使用默认生产参数（Argon2id 64 MiB / 3 / 2、监控 60s、
终端回放 2 MiB、回滚 1000 行）。

### 口径

- **RSS**：读取目标进程的 `/proc/<pid>/status` 的 `VmRSS`（另记录 `VmHWM` 峰值、`RssAnon`/`RssFile`）。包含 Go heap、
  `modernc` SQLite 的进程内页缓存、二进制代码与文件映射；不包含测试夹具进程、SSH 服务端（同机、独立进程）和内核页缓存。
- **空闲（idle）**：冷启动一个新进程、初始化管理员后等待约 1.5s，无终端会话、无 SFTP、监控 disabled、无在途请求时的读数。
- **增量**：同一进程在场景操作前后的 RSS 差值；每个场景使用独立的新进程，不叠加状态。
- 所有数字为单次运行（重复运行波动约 ±5%）；**不**作为承诺吞吐，只用于发现数量和量级上的回归。
- 测量工具：`bench/memprobe`（`go run ./bench/memprobe`）。它在临时目录启动真实的 `dunlin` 二进制、通过公开 HTTP API
  驱动，并在进程内用 `internal/sshtest` 提供 echo shell / exec / SFTP 目标，全程走回环地址，不访问外网。

### 进程 RSS

| 场景 | 操作 | RSS（VmRSS） | 增量 | 说明 |
| --- | --- | ---: | ---: | --- |
| 空闲 | 启动 + 初始化管理员，无会话 | 约 **15–18 MiB**（多次运行 14.9 / 15.2 / 17.8 MiB） | — | 监控 disabled；发起过一次 Argon2 哈希（见下）后已回落 |
| 1 个终端会话 | 120×40、回滚 1000 行、回放 2 MiB 配额、推入约 512 KiB 输出后断开 | ~29 MiB | **+12.6–12.9 MiB / 会话** | 会话挂起后仍保留 SSH shell、VT 与回放 |
| 5 个终端会话 | 同上 ×5 | ~69 MiB | **+10.6 MiB / 会话**（5 次共 +52.8 MiB） | 线性增长 |
| 10 个终端会话（按 1000 行线性外推） | 同上 ×10 | 约 120–125 MiB | **约 +10–13 MiB / 会话** | 线性增长；最大会话数默认 16 |
| 终端会话，回滚 500 行 | 同上，`DUNLIN_TERMINAL_SCROLLBACK_LINES=500` | ~25 MiB（1 会话） | **+9.3 MiB / 会话** | 回滚行是主要项 |
| 终端会话，回滚 5000 行（旧默认） | 同上，`DUNLIN_TERMINAL_SCROLLBACK_LINES=5000` | ~63 MiB（1 会话） | **+43.7 MiB / 会话** | 仅为对比保留；默认已改为 1000 |
| 终端会话，回滚 1 行 | 同上，回滚 1 | ~21.5 MiB（1 会话） | **+5.8 MiB / 会话** | 模拟器基础开销（屏幕、队列、回放） |
| SFTP 2 并发下载 | 各 8 MiB，32 KiB 流式缓冲 | ~20 MiB | **+3.9 MiB**（约 2 MiB/请求） | 16 MiB 总传输耗时 126 ms（回环，约 127 MiB/s，受本机内存拷贝与进程内 SFTP 服务端限制，**不代表真实网络的吞吐**） |
| 监控 1 台主机 | 采集 1 个样本 + 读 history/latest/processes 各 5 次 | ~18 MiB | **+1.0 MiB**（约 +956 KiB） | 增量主要是采样行、进程 JSON 与 SQLite 页 |

**结论（对照 J14 的 20–40 MB 目标）**：

- **空闲状态达标**：约 15–18 MiB，低于 20 MB 下界。启动和每次密码校验会做一次 Argon2id（64 MiB 工作区），Go 运行时在
  哈希结束后不会立即把页还给 OS，`VmHWM` 会短暂到 ~146 MiB；随后 RSS 回到 ~16 MiB（见“已修复的问题”）。
- **多会话取决于回滚行数**：默认 1000 行回滚 + 2 MiB 回放时每会话约 10.6–12.9 MiB；调为 500 行约 9.3 MiB/会话，
  5000 行则约 43.7 MiB/会话（这些是同一测量工具在 2026-12 实测的数字）。回滚只影响“向上翻看历史/窗口缩放重排”，
  不影响快照、回放与协议，低内存部署可再调小（README 终端章节有说明）。
- **SFTP 与监控增量很小**：流式传输确实不随文件大小增长（8 MiB × 2 仅 +3.9 MiB）；监控单主机 +1 MiB。多主机按行数线性
  增长，主要仍由 SQLite 页缓存与样本本身决定。
- 因此目标应理解为“**空闲** 20–40 MB”达标，而“典型会话数”由 `DUNLIN_TERMINAL_SCROLLBACK_LINES` /
  `DUNLIN_TERMINAL_REPLAY_BYTES` / `DUNLIN_TERMINAL_MAX_SESSIONS` 决定；不为了指标牺牲会话恢复能力。

### 已修复的问题：Argon2 工作内存长期驻留

实测发现原实现空闲 RSS 约 **80 MiB**、一次登录后约 **147 MiB**，远超上述数值。原因：`auth.New` 启动时用默认参数做一次
Argon2id 哈希（用于不存在的用户名的恒时校验），每次登录/改密/重认证再做一次；`golang.org/x/crypto/argon2` 申请 64 MiB
工作区，调用返回后该内存是垃圾但 Go 运行时不会立即 `madvise` 归还，而服务空闲时又几乎没有分配触发 GC，于是页一直驻留。
修复：`internal/auth/password.go` 在 Argon2 哈希/校验返回后调度一次 `debug.FreeOSMemory()`（200 ms 延迟 + 合并，多个并发
登录只触发一次，不占用请求本身；实测额外耗时约 4–8 ms，相对每次 80–180 ms 的 Argon2 计算可忽略）。修复后 RSS 在哈希后
约 1s 内回落到 ~15–18 MiB。**仅影响 Go 运行时内存回收时机，不改变任何接口、协议、哈希参数或结果**；`VmHWM` 仍会记录
峰值。复现：`go run ./bench/memprobe -only idle`，或在单个进程内多次登录后观察 `/proc/<pid>/status` 的 `VmRSS`。

### 热点基准（`go test -bench`，`-benchmem`）

命令（约 1 分钟，`-benchtime=200ms`；默认不随 `go test ./...` 运行，因为 `Benchmark*` 只在 `go test -bench` 时执行）：

```bash
cd backend
go test ./internal/... -run '^$' -bench . -benchtime=200ms -benchmem -count=1
```

代表性结果（`ns/op` 越小越好；吞吐列为 `MB/s`）：

| 基准 | 结果 | allocs/op | 说明 |
| --- | ---: | ---: | --- |
| `terminal/ReplayRingAppend`（1 KiB 追加） | 45.2 ns，22.6 GB/s | 0 | 回放环写入 |
| `terminal/ReplayRingBytes2MiB` | 742 µs，2.8 GB/s | 1 | 重连时复制完整 2 MiB 回放 |
| `terminal/VTEscapedOutputWrite`（4 KiB 彩色输出） | 227 µs，18.0 MB/s | 10 | 服务端 VT 解析 |
| `terminal/SessionFeedNoViewer`（4 KiB 写入 VT + 回放） | 226 µs，18.2 MB/s | 9 | SSH 输出读取路径（无浏览器） |
| `terminal/SessionSnapshot` | 242 µs，46 KB | 284 | 生成一屏 ANSI 快照 |
| `terminal/OutQueuePushPopSteady` | 90.6 ns | 1 | 有消费者的队列稳态 |
| `terminal/ServerEventEncode` / `ServerHelloEncode` | 485 ns / 2.7 µs | 2 / 2 | WS 控制帧 JSON |
| `sftp/CleanRemotePath` / `JoinRemote` / `ZipEntryName` | 210 / 209 / 459 ns | 0 / 2 / 4 | 路径校验与规范化 |
| `sftp/ParseRange` / `ParseOctalMode` / `DetectPreviewKind` | 48 / 6.9 / 39.7 ns | 0 / 0 / 1 | Range/权限/预览类型 |
| `sftp/StreamCopy32KiB`（4 MiB） | 90.1 µs，48.5 GB/s | 1 | 32 KiB 固定缓冲拷贝（纯内存，不含网络） |
| `monitoring/ParseOutput`（约 4.4 KB 脚本输出） | 39.3 µs，113 MB/s | 387 | 采集脚本输出解析 |
| `monitoring/BuildScript` | 4.2 µs | 2 | 内嵌脚本模板渲染 |
| `monitoring/ParseHistoryParamsAuto` | 138 ns | 0 | 历史查询参数校验 |
| `metricstore/RecordSuccess`（含 5 个进程） | 195 µs | 155 | 1 行样本 + 1 行进程 JSON |
| `metricstore/QueryBuckets`（24h / 1440 样本，60s 桶） | 10.2 ms | 86,447 | 分桶聚合查询 |
| `metricstore/QueryBuckets`（24h，5 分钟桶） | 4.9 ms | 17,324 | 降采样后 |
| `metricstore/LatestSample` | 80 µs | 126 | 最新样本读取 |
| `metricstore/Prune`（3 主机 × 1440 样本，500/批） | 97 µs | 35 | 保留清理 |
| `httpapi/WriteJSONHostList`（20 台主机） | 77.9 µs | 11 | JSON 响应热路径 |
| `httpapi/WriteJSONMonitoringHistory`（1440 点） | 2.25 ms，964 KB | 12 | 监控历史响应 |
| `httpapi/DecodeJSONHostInput` | 7.6 µs，41.4 MB/s | 31 | 主机请求体解析（未知字段拒绝） |
| `httpapi/NormalizeOrigin` / `SameOrigin` / `clientIP` / `WebSocketOriginAllowed` | 514 / 395 / 549 / 393 ns | 4 / 3 / 5 / 3 | 每请求中间件辅助 |
| `httpapi/NewRequestID` / `RequestIDMiddleware` | 1.38 µs / 2.3 µs | 1 / 14 | 每请求 ID 与中间件链路 |
| `apikeys/Authenticate`（节流窗口内，读多写少） | 34.7 µs | 53 | Bearer 认证：前缀查询 + SHA-256 + 恒时比较 |
| `apikeys/AuthenticateWithTouch`（每 60s 一次写） | 98.3 µs | 67 | 含 `last_used_at` 写入 |
| `apikeys/ParseKey` | 445 ns | 4 | 密钥格式前缀/哈希解析 |
| `apikeys/PermissionCheck` | 4.4 ns | 0 | 权限位检查 |

解读：终端 VT 解析与快照是每会话 CPU 的主要项（每 4 KiB 输出约 0.23 ms，单核约 18 MB/s；快照约 0.24 ms，仅在接入时生成）；
其余 API 路径（JSON、认证、监控读取）都在微秒到毫秒级，2 核下足以支撑单管理员的并发使用。`QueryBuckets` 的 10 ms
和 86k allocs 来自 1440 桶的 1440 次行扫描，属于低频（监控页轮询）；不做预聚合是当前简单性的取舍。

### 数据库体积

沿用 `internal/metricstore` 的 size probe（`DUNLIN_SIZE_PROBE=1 go test ./internal/metricstore -run TestSizeProbe -v`，
约 117 s，默认跳过）：按当前列宽、每 60s 一行、Top 5 进程，约 **210 MB / 主机 / 年**（基础样本与进程快照各约一半）。
5 台主机约 1 GB/年，10 台约 2.1 GB/年；尺寸随保留期、采集间隔与 `DUNLIN_MONITORING_TOP_N` 变化。本次没有重复跑满一年
（成本高且结论稳定）；该 probe 可用于复测。SQLite 文件不会因清理自动缩小，页可复用。

### 复现

```bash
cd backend

# 1. 内存场景：idle / sessions / sftp / monitoring；可单独指定
go run ./bench/memprobe
go run ./bench/memprobe -only sessions -sessions 5 -scrollback 500
go run ./bench/memprobe -only sftp -sftp 4
go run ./bench/memprobe -only idle -json

# 2. 热点基准（约 1 分钟）
go test ./internal/... -run '^$' -bench . -benchtime=200ms -benchmem -count=1

# 3. 按包的基准（示例）
go test ./internal/terminal -run '^$' -bench . -benchtime=200ms -benchmem

# 4. 一年数据体积（约 117 秒，默认跳过）
DUNLIN_SIZE_PROBE=1 go test ./internal/metricstore -run TestSizeProbe -v -timeout 5m
```

`bench/memprobe` 的具体场景：`idle`（无会话/监控关闭）、`sessions`（N 个 echo 会话，推入输出并断开后测量）、`sftp`
（N 个并发 8 MiB 下载）、`monitoring`（N 台主机的采集与读取）。它需要 `go.mod` 所在目录（或 `-bin` 指向已构建二进制），
在临时目录创建数据、监听回环随机端口，结束后清理；不会接触真实主机或外网。

### 已知限制

- 基准与内存测量是单机单次，**不是持续性能监控**；不代表 Docker 容器或高延迟网络下的表现。文件描述符、goroutine 数、
  长时间运行后的堆碎片未作为基准项。
- 终端每会话内存的主要项是可配置的回滚行；默认 1000 行是为兼顾“重连后能看到较多历史”与内存做的取舍，不是泄漏。调小回滚
  会减少重连后可回看的历史行（回放缓冲仍保留最近 2 MiB 原始输出）。
- 本机同时运行测试夹具（进程内 SSH 服务端 + 回环）会共享 CPU；测试中的吞吐数字（尤其 SFTP 回环 127 MiB/s）只作量级参考。
- 未覆盖：大并发的多会话压力（默认上限 16，probe 只测到 10）、WebSocket 高吞吐浏览器端、SQLite 压缩/归档、VACUUM。

## 测试

```bash
cd backend

go test ./...            # 全部单元 + HTTP 集成测试（无需 Node）
go vet ./...             # 静态检查
CGO_ENABLED=0 go build ./...   # 纯 Go 构建（干净 checkout 得到占位页二进制）
```

前端相关测试（不用 Node）：`go test ./internal/webui ./internal/app -run 'WebUI|Embedded'`。
要得到含真实前端的二进制，在仓库根目录 `make build`（先 `make frontend`）。

- 集成测试（`internal/app`）通过真实 HTTP + 真实 SQLite 临时库与 `httptest` 服务运行，注入假时钟
  （`app.Options.Now`）与低开销 Argon2 参数，覆盖：初始化/重复初始化、setup token、登录、错误密码、
  账号锁定与自动恢复、`DUNLIN_UNLOCK_ON_START`、IP 限速、CSRF/Origin、安全响应头、Cookie 属性、
  修改密码并撤销其它会话、会话列表/撤销、TOTP 绑定/启用/登录/重放拒绝/恢复码一次性/关闭、
  challenge 次数上限、审计查询与分页、可信代理 IP/Secure Cookie/HSTS/PublicURL、
  以及“日志与数据库不出现密码/secret/恢复码/令牌”的断言。
  API Key/Agent API 部分（`internal/app/agent_test.go`）通过真实 HTTP + 真实 WebSocket + 进程内 SSH（shell + exec 处理器）覆盖：
   管理 API 创建/列表/查看/更新/吊销、完整密钥只返回一次、列表与详情不含完整密钥、库中仅存 SHA-256、名称/权限/上限校验、
   活动名称唯一与吊销后释放、`last_used_at` 写入与 60 秒节流、吊销后 401 与不可更新；每个权限 Key 对每个端点组的允许/拒绝与
   `required_permissions`；Cookie 调 Agent API、Cookie+Bearer、Bearer 调管理 API、无/错/重复 Authorization、带 Origin、
   未知路径；Agent 主机 CRUD/凭据只写不读回/分组/known_hosts/跳板机冲突与 `host_in_use`；Agent 会话全生命周期；Agent WS
   `sessions`+`terminal_io` 边界（缺一不可、403 体列出缺失权限）、hello/快照/输入/输出/resize/ping/挂起/重连回放/结束；
   一次性命令的成功、非零退出、未知命令、输出截断、超时（及时关闭会话）、校验、连接错误码（未信任/认证失败/缺少凭据）、
   审计不含命令文本/输出；Agent 审计查询过滤/分页/since-until/校验；并发 12 个请求、日志/审计不含密钥。
   Agent SFTP/监控部分（`internal/app/agent_sftp_test.go`）覆盖 Agent SFTP 的 list/下载/Range（206/416）/HEAD/预览（文本/图片/HTML 安全）、
   上传/overwrite/mkdir/rename/copy/move/chmod/delete、zip 流式打包与校验、主机密钥未确认（含 pending_token + host_key）与指纹变化
   （含 expected、无 pending_token）、credential_missing/auth_failed、远端错误码映射、`sftp` 权限允许/拒绝（对其他权限 Key 403 并
   列出 required_permissions）、Cookie/Origin/撤销 Key 拒绝、Web/Agent 命名空间互斥、写审计 actor 为 API Key 且不含内容/密钥、
   读取不写审计；Agent 监控的 status/history/latest/processes、与 Web 读取结果一致、参数校验、样例缺失 404、
   `metrics` 权限允许/拒绝、Cookie/Origin/Bearer 边界、只读不写审计、并发读取。
  终端部分（`internal/app/terminal_test.go`）通过真实 HTTP + 真实 WebSocket + 进程内 SSH echo shell 覆盖：
   创建会话与参数校验、WebSocket 接入（`hello` + 快照 + 实时输出 + 输入回显 + resize + 应用层 ping/pong + 远程标题）、
   异常断开自动挂起、挂起期间输出保留、重连同 `session id` 接回并验证回放/快照恢复、手动挂起/恢复、
   `close action=suspend|end`、远端 shell 退出（`shell_exited`）、心跳超时（关闭码 `4002` 并挂起）、SSH keepalive
   计数、最大会话数上限、会话列表状态过滤/重命名/结束/删除与审计、CSRF/Origin/未认证/未升级请求、
   服务优雅退出（关闭码 `4004` + `server_shutdown`）、重启不恢复（旧会话 409、残留活动行启动时改为
   `ended/server_restart`）。`internal/app/terminal_quick_test.go` 用同样的真实 HTTP/WebSocket/进程内 SSH 覆盖快速连接：
   首次创建返回 `409 host_key_unverified` + `host_key` + `pending_token`（不创建会话、不写 DB、不建主机）→
   `POST /known-hosts/trust` → 重试成功；`host_key_mismatch`（带 `expected`、无 token、不可用 trust 覆盖）；
   创建后 `host_id` 为 null、`quick=true`、目标快照/默认 term 正确，列表/重命名/挂起/恢复/结束/删除与 WebSocket
   （回放/快照/实时输出/输入/resize/心跳）正常；缺凭据（`credential_missing`）、未知跳板机（404）、跳板机与代理互斥、
   非法端口/term/cols/title、未认证/CSRF/Origin、`too_many_sessions`、Agent API 仍只接受已保存主机；
   跳板机、仅请求的代理与带口令私钥路径；数据库行、审计、服务端日志与会话列表响应不含密码/私钥/口令/代理密码/pending
   token；服务优雅退出 + 重启不恢复快速连接会话并正常清理。`internal/terminal` 单测覆盖回放环、发送队列超时/关闭、
   初始帧顺序与标签、快照内容/光标/备用屏幕/标题、标题与尺寸校验、`quick` 在视图/记录间的传播。
  主机部分另外覆盖：主机与分组的增删改查/排序/整份替换、输入校验、跳板机环与 5 跳上限、在用跳板机禁止删除、
  凭据只写不读回与数据库密文、私钥格式/口令校验、凭据与代理密码在日志/审计/响应中不泄露、
  known_hosts 首次确认（未固定→pending token→trust→测试成功）、token 篡改与过期、密钥变化拒绝
  （`host_key_mismatch` + expected）、`trust` 不覆盖已固定密钥、忘记密钥后重新确认、错误密码
  `auth_failed`、测试结果与 `last_probe` 状态；连接路径覆盖密码、带口令私钥、跳板机（含跳板机密钥先确认）、
  HTTP 代理（含认证与错误口令）以及快速连接；`internal/hosts` 测试验证 `DialHost` 返回的客户端可直接用于 SFTP。
- 进程内测试 SSH 服务器与 SOCKS5/HTTP 代理在 `internal/sshtest`（仅测试使用）：支持密码/公钥认证、
  `direct-tcpip` 转发与 `sftp` 子系统请求、主机密钥指纹；`ShellHandler` 提供交互 shell，`ExecHandler` 提供一次性
  `exec`（命令字符串、stdout/stderr、退出码）、SFTP 子系统；不需要外网或真实 SSH 服务。
- 监控部分：`internal/monitoring` 单测与 `internal/app/monitoring_test.go` 集成测试覆盖 5D 的采集/解析/存储/降采样/
  退避/重置/重启/级联/关闭路径（详见上文“主机监控采集与保留”节的测试列表）；监控测试不等待真实的 60s 周期：
  使用假时钟、显式 `CollectMonitoringNow`/`SweepMonitoringNow` 与可配置短间隔（后台循环测试用 15–20ms），
  采集窗口由 `sshtest` 的 exec 处理器模拟，不启动真实远程主机。
- 单元测试覆盖配置解析与校验、迁移幂等/约束、AES-GCM 加解密、TOTP RFC 6238 向量与重放窗口、
  Argon2id 哈希/校验、恢复码生成与规范化、失败限速器、Origin/客户端 IP/WebSocket 同源与 Cookie/CSP 辅助逻辑、
  主机密钥 ID/pending token 签名与过期、sshconn 的认证/主机密钥/代理/跳板机/超时行为。
- 日志：`internal/logging` 单测覆盖默认 stdout 输出 JSON、文件追加写入、按大小轮转（`.1`/`.2`、备份上限与删除最旧、
  `MAX_BACKUPS=0`）、gzip 压缩与重开、超大单条记录、遗留/重复备份清理、并发写（`-race`）、关闭幂等与 flush、
  以及打开失败（目录不存在/路径为目录/只读目录）；`internal/config` 覆盖 `DUNLIN_LOG_*` 默认值、覆盖值、非法值
  与字节单位解析（`MB`/`MiB`/裸整数）。
- 测试不访问外网（仅回环地址上的进程内服务）；`go test ./...` 在数秒到十几秒内完成。生产默认 Argon2 参数
  （64 MiB）下登录约百毫秒级，测试通过注入参数降低开销，不改生产默认。
- `go test -race ./internal/terminal/ ./internal/app/ -run 'TestTerminal|TestSnap|TestReplay|TestOutQueue|TestBuildInitial|TestNormalize|TestViewFrom'`
  覆盖终端并发路径（会话锁、发送队列、心跳/keepalive、WebSocket 读写协程）；受 2 核测试机资源限制，`-race` 仅用于
  关键并发/协议路径，不默认全量运行。
- SFTP 测试（`internal/app/sftp_test.go`）通过真实 HTTP + 真实 SQLite + 进程内 SSH/SFTP 服务器（根为临时目录）覆盖：
  目录列表（名称/类型/大小/权限/时间）、上传（raw body、覆盖、临时文件清理、大小上限、审计）、单文件下载（全文、
  `Range` 206/后缀/越界/多范围 416、`Content-Range`、`ETag`/`Accept-Ranges`、目录拒绝）、流式 zip（多选、目录递归、
  相对条目名、无 `Content-Length`、文件数/总大小上限、根/重叠选择拒绝）、mkdir/rename/copy/move/delete/chmod（含
  `file_exists`/`recursive_required`/`no_such_file`/权限拒绝/根目录拒绝）、预览（文本内联与截断、HTML/SVG 仅文本、
  二进制不可预览、图片/PDF 的 sandbox CSP 与白名单 MIME、内容端点拒绝主动内容）、未认证/CSRF/跨源、主机不存在、
  `host_key_unverified`（含 pending token，可用 trust 完成）、`host_key_mismatch`（含 expected、无 token）、
  `credential_missing`、`auth_failed`、远端 `permission_denied`、大小/并发限制与 429 背压、取消上传后无残留文件且
  并发槽释放、日志不出现文件内容或主机密码。`internal/sftp` 单测覆盖路径规范化、名称/模式/zip 条目名校验、
  Range 解析、安全 `Content-Disposition`、并发限制器与 UTF-8 截断。`internal/sshtest` 增加进程内 SFTP 子系统
  （`ServerOptions.SFTPRoot`），复用现有 SSH 认证/主机密钥路径。
- SFTP 关键并发路径：`go test -race ./internal/sftp ./internal/app -run 'TestSFTP'`（已验证通过）。
- 并发/边界补充（M5 QA）：
  - `internal/app/terminal_test.go` 新增 `TestTerminalWSReplacedByNewAttachment`（同一会话的第二个接入以 `4001` 接管旧接入，
    旧接入的断开不会把会话置为挂起）与 `TestTerminalReplayTruncatedOnLargeOutput`（回放超限后 `replay_truncated=true`、保留新
    字节、丢弃旧字节）。
  - `internal/terminal/backpressure_unit_test.go` 覆盖队列满时 `feed` 在会话锁之外等待（不阻塞 attach/detach/rename），
    队列腾空后继续且输出不丢失。
  - `internal/app/e2e_test.go` 的 `TestEndToEndAdminAndAgentJourney` 用一条链路覆盖：未初始化 → 初始化/登录 → 添加主机 →
    known_hosts 首次确认 → 终端创建/输入输出/断线挂起/重接回放与快照 → SFTP 上传/下载 → 监控采集与读取 → API Key 与 Agent
    （主机/一次性命令/会话/SFTP/监控/审计）→ Shutdown 幂等与 Close 可重复调用；并断言审计/日志不含密钥、密码或文件内容。
  - 基准在 `internal/{terminal,sftp,monitoring,metricstore,httpapi,apikeys}/bench_test.go` 与 `bench/memprobe`；运行方式见
    「性能与内存」。基准默认不随 `go test ./...` 运行（只在 `-bench` 时执行）。
- 监控并发路径：`go test -race ./internal/monitoring/ ./internal/metricstore/` 与
  `go test -race ./internal/app/ -run TestMonitoring`（调度/退避状态锁、并发上限、取消与 SQLite 写入）；在 2 核测试机上
  单次约 10–20 秒。
  覆盖终端并发路径（会话锁、发送队列、心跳/keepalive、WebSocket 读写协程）；`go test -race ./internal/apikeys/
  ./internal/app/ -run 'TestAPIKey|TestAgent'` 覆盖 API Key 并发认证/节流与 Agent 端点；受 2 核测试机资源限制，
  `-race` 仅用于关键并发/协议路径，不默认全量运行。

## 关键决策记录

| 主题 | 决定 | 原因 |
| --- | --- | --- |
| 路由 | Go 1.22+ `http.ServeMux` 方法/路径模式 | 标准库足够，无第三方路由依赖 |
| SQLite 驱动 | `modernc.org/sqlite`，单连接池、WAL | 纯 Go、`CGO_ENABLED=0`、单二进制；单用户下串行化简单可靠 |
| 迁移 | `go:embed` SQL 文件 + `schema_migrations`，逐迁移事务 | 可审计、可回放、失败不留半套 schema |
| 加密主密钥 | `DUNLIN_ENCRYPTION_KEY` 必填，不落盘、不自动生成 | 符合“主密钥来自环境变量、不能与数据库放一起”的约束 |
| TOTP | 自行实现 RFC 6238（~120 行） | 无额外依赖、可对照 RFC 测试向量；逻辑小且可审计 |
| Argon2id | `golang.org/x/crypto/argon2`，PHC 编码 | 成熟实现；参数可调 |
| 恢复码 | 16 位、80 bit 熵、SHA-256 存储 | 高熵码无需慢哈希；便于原子消费与查询 |
| 会话令牌 | 32 字节随机、数据库存 SHA-256 | 数据库泄露不等于会话劫持；支持服务端撤销 |
| 登录限速 | 账号锁定持久化在 DB（自动过期），IP 封禁在内存 | 账号锁定跨重启可观察且可 `UNLOCK_ON_START` 清除；IP 封禁天然短命、重启即清 |
| CSRF | 每会话 token 经 JSON 下发 + Origin/Referer 同源校验；无 CORS | 不需要 CSRF Cookie；token 不能被子域/跨站直接读取；API 客户端与浏览器都简单 |
| 登录前请求 | Origin 校验；无会话时不要求 CSRF token | 登录/setup 尚无会话；同源 + SameSite 防护足够 |
| 凭据边界 | 凭据只写不读回：专用凭据端点 + 响应/列表/审计仅返回存在性布尔值；`secretbox` 加密，AAD 绑定主机 id 与字段 | E7：凭据明文不下发前端/API；DB 只存密文；密文不可跨主机/字段搬运 |
| 凭据模型 | 每主机内联凭据（不做独立凭据库/复用） | D4 明确不做凭据独立管理与多主机复用；实现简单、隔离清晰 |
| 主机更新 | `PUT /hosts/{id}` 整份替换；`sort_order` 显式字段；凭据/代理密码独立端点 | 避免 PATCH 的可空字段歧义；写只读边界清晰；排序由前端拖拽后提交 |
| known_hosts | 以 `host:port` 为键，保存算法/公钥/SHA256 指纹；首次必须显式确认；变化拒绝并需先删除旧记录 | 与 OpenSSH known_hosts 的信任直觉一致；保存主机与快速连接共享；不自动接受未知密钥，避免中间人静默生效 |
| pending token | 服务端看到密钥后签发 HMAC 短期 token（绑定 host:port/算法/公钥/指纹）；trust 需登录+CSRF | 客户端不能伪造密钥；确认动作绑定实际观测值；无状态、可跨重启、自动过期 |
| SSH 连接层 | `internal/sshconn` 统一实现连接；`hosts.DialHost/DialQuick` 为唯一入口（含 SFTP/监控/探测） | 满足“连接路径一致、指纹校验一致”；避免各子系统各写一套 |
| 跳板机 vs 代理 | 同一主机二选一；跳板机链最多 5 跳、只有保存的主机可作跳板机；跳板机自身可再配代理/跳板机 | 避免隐式路径改变；ProxyJump 语义清晰；限制递归深度 |
| 类型/时间 | DB Unix 秒；API RFC3339 UTC（秒精度） | SQLite 简单、可比较；API 对前端友好 |
| 错误响应 | 稳定 `error.code` + 英文 `message`；内部错误统一 500 不泄露细节 | 前端可按 code 做 i18n；不暴露内部状态 |
| 请求体 | 仅 JSON、1 MiB 上限、拒绝未知字段与尾随数据、要求 `Content-Type: application/json` | 减少解析歧义与 DoS 面；表单 CSRF 无法直接命中 JSON 接口 |
| 日志 | `slog` JSON 默认到 stdout（Docker/systemd 推荐）；可选 `DUNLIN_LOG_FILE` 按大小轮转（50 MiB / 5 个备份 / 可选 gzip）；不记录 body/headers/cookie/query | 结构化、可被采集；直接运行二进制时文件不会无限增长；隐私与秘密安全 |
| 依赖范围 | `modernc.org/sqlite`、`golang.org/x/crypto`、`charm.land/cvt`、`github.com/coder/websocket`、`github.com/pkg/sftp`（及其小体积传递依赖） | 最小可行依赖面；均为宽松许可（MIT/ISC/BSD/Apache 类，已复核） |
| SFTP 客户端/测试服务端 | `github.com/pkg/sftp v1.13.13`（BSD-2-Clause，间接依赖 `github.com/kr/fs` BSD-3-Clause） | 纯 Go 的标准 SFTP v3 实现，支持流式、Range `Seek`、`posix-rename`；不引入第二套 SSH/SFTP 协议栈。测试服务端复用同一库，生产只链接客户端 |
| SFTP 传输模型 | 客户端驱动：每个请求一条 SSH/SFTP 连接，流式 HTTP；无服务端任务队列 | 无状态、无跨重启恢复、无后台重试/调度（未批准）；取消=断开，重试=重新请求，进度由浏览器观察；服务端只提供并发背压与 Range/ETag |
| SFTP 上传原子性 | 临时文件 + 成功后 rename；覆盖需 `posix-rename@openssh.com` | 取消/失败不破坏已有文件、不留半成品；不支持原子覆盖的服务器明确拒绝而不是先删旧文件 |
| 终端 VT 模拟器 | `charm.land/cvt v1.1.0`（MIT） | 纯 Go；解析 ANSI/宽字符/备用屏幕/标题，可渲染带样式快照；是 deprecated 的 `charmbracelet/x/vt` 官方后继；不用 tmux（B12 不做） |
| 终端 WebSocket 库 | `github.com/coder/websocket v1.8.17`（ISC） | 轻量、活跃维护、支持 Hijack 与并发写/关闭码；配合现有 `statusWriter` 的 `Hijack`/`Unwrap` |
| 会话状态与持久化 | `running` / `suspended` / `ended` + `attached`；SQLite 只存元数据；启动时活动行改为 `ended/server_restart` | 浏览器只是窗口；输出/回放/VT 仅存在于内存；重启不恢复（B12），旧记录可查可清理（B11 不自动回收） |
| 快速连接终端（A15） | 独立端点 `POST /terminal/sessions/quick`；复用 `hosts.DialQuick` 与 `terminal.Manager`；会话行 `host_id=NULL` + `quick=true`，只存地址/端口/用户名/term 快照；凭据只用于本次连接 | 不保存主机/凭据，也不把快速目标写进 hosts；与 `/ssh/test` 的校验/错误码/trust 流程一致；复用现有会话生命周期与 WebSocket 协议，不产生第二套实现；`quick` 持久列避免与“已删主机”的会话混淆 |
| 画面恢复 | 回放环形缓冲（默认 2 MiB）+ 服务端 VT 快照；同一临界区生成 `hello`/回放/快照，随后才是实时输出 | 保证三者同一时刻、不丢不重；快照不依赖客户端已有状态 |
| 单接入与接管 | 同一会话仅一个浏览器接入；新接入接管旧接入（旧连接 `4001`），旧断开不改变会话状态 | B10 不做多标签同看；刷新/重连竞态下不误挂起 |
| 心跳 | 应用层 JSON `ping`/`pong` 15s + 看门狗 45s；SSH keepalive 15s/45s（含挂起会话） | 穿透中间层空闲超时；SSH 失联转为 `connection_lost` |
| 背压 | 每接入字节有界发送队列；写满时 SSH 读取阻塞（端到端背压）；持续满 5s 丢弃接入（`4002`）并挂起 | 不静默丢输出；慢浏览器不拖垮 SSH 会话与 VT 状态 |
| 关闭标签 | 浏览器 `close` 事件 `action=suspend|end`；关闭码 4000/4001/4002/4003/4004 表达可重连性 | 把“挂起/结束 SSH”的选择显式化（B8），客户端可据关闭码决定是否退避重连 |
| 会话清理 | 不自动回收；`DELETE` 只允许删除已结束记录，运行中/已挂起需先 `/end` | B11 明确不自动回收；避免误删仍在运行的 shell |
| 优雅退出 | 并行执行 `srv.Shutdown`、终端管理器结束全部会话（`server_shutdown`、`4004`、审计）与采集器停止（取消在途采集、等待写入），再关库 | 被 hijack 的 WebSocket 不受 `http.Server.Shutdown` 管理，必须显式关闭；终端与监控共享 `DUNLIN_SHUTDOWN_TIMEOUT` |
| 监控采集方式 | 服务端每台已保存主机定时通过 `hosts.DialHost` 跑一个只读 POSIX shell 脚本（`sh -s`，脚本走 stdin），只依赖 `/proc`、`/sys` 与基础 POSIX 工具，不装 agent | 需求明确“不用 agent”；复用统一连接路径与 known_hosts 校验；BusyBox/NAS 也能用 |
| 监控采样口径 | 脚本内两次快照 + `sleep` 采样窗口（默认 1s）取差值；CPU/磁盘 I/O/网络速率/Top 进程 CPU 同一窗口；负载/内存/容量/温度/uptime/进程数为采集时读数；缺失→`NULL` 不伪造 0 | 明确、可复现、无需跨周期状态；单指标缺失不影响整次采集；非 Linux 主机记 `unsupported_host` |
| 监控失败与退避 | 每主机独立指数退避 60s→15m 封顶；失败分类字符串持久化；配置/凭据/known_hosts 变更重置退避；重复失败降级日志 | 避免失败主机每 60s 打满日志；后台采集绝不触发交互式信任或自动 `trust` |
| 监控存储 | `monitor_samples` 每样本一行；`monitor_processes` 每样本一行紧凑 JSON `[pid,name,cpu_pct,memory_pct,rss_bytes]`；两表 `(host_id, ts)` 主键且无二级索引；`monitor_host_state` 保存最近成功/失败/连续失败 | 1 年 1 主机约 52.5 万样本 + 52.5 万进程行（而非 260 万进程行），控制行/索引/写入放大；读取时展开为进程数组；删除主机 `ON DELETE CASCADE`，known_hosts 不动 |
| 监控保留 | 基础样本与 Top 进程共用同一保留期（默认 8760h），启动时与每 30m 清理一次，按主机按批（默认 500 行/事务）删除 | 用户已确认 Top 进程同保留期；按批短事务控制 SQLite 写锁；重启不重置保留 |
| 监控读取 API | `GET /hosts/{id}/monitoring/{history,latest,processes}`、`GET /monitoring/status`；Cookie 会话鉴权，GET 无 CSRF；不写审计 | 供监控界面与后续 Agent API 使用；高频轮询不应产生审计噪声；沿用现有错误格式 |
| 监控历史降采样 | 服务端按 Unix 纪元对齐的整秒桶，`auto` 保证不超过 `max_points`（默认/最大 1440）；只返回有样本的桶；比率取平均、总量取最大 | 图表/面板友好；空桶不补 0；显式过小桶宽返回 `validation_error` 而非悄悄改宽 |

| API Key 格式/存储 | `dunlin_` + 32 字节随机数的 base64url；库中只存 SHA-256 + 公开前缀/后 4 位；创建响应只显示一次 | 高熵密钥无需慢哈希；SHA-256 支持前缀查找 + 常量时间比较；数据库泄露不等于 Key 泄露 |
| Agent API 鉴权 | 只认 `Authorization: Bearer`，与 Cookie 管理 API 互斥；拒绝带 `Origin` 的请求，不用 CSRF | 避免两种身份面混淆；API Key 不被浏览器自动附带，CSRF 不适用；拒绝 Origin 作纵深防御 |
| Agent 权限边界 | 每 Key 7 项布尔权限；会话管理=`sessions`；WS 接入=`sessions`+`terminal_io`；每个端点服务端校验并返回 `required_permissions` | 权限最小化；接入会恢复/标记会话，属于会话管理；避免只有 I/O 的 Key 盲接会话 |
| Agent 终端交互 | 复用浏览器 WS 协议与回放/快照/心跳/背压/单接入语义 | 不重复实现协议，天然不丢不重；脚本用支持自定义头的 WS 库即可 |
| Agent SFTP | 复用 `sftp.Service` 与 Web 处理器核心逻辑（抽取 `serveSFTP*` 共享函数），只替换身份与命名空间；预览 `content_url` 改写为 Agent 命名空间 | 避免两份难维护的 SFTP 实现；限制/错误码/审计语义天然一致；Agent 无 Cookie 所以内容 URL 必须在 Agent 命名空间 |
| Agent 监控 | 复用 `monitoring.Manager` 的只读接口与 Web 处理器核心（`serveMonitoring*`）；仅 GET、不写审计 | 与 5D 口径/结果码一致；读取不刷审计；采集/保留不通过 Agent API 暴露 |
| 一次性命令 | SSH `exec`（无 PTY）+ `hosts.DialHost`；非零退出/超时是 200 结果；每路输出上限；不记命令文本 | 复用统一连接层与结果码；避免把命令/输出里的秘密写进审计；CI/Agent 场景可预测 |
| API Key 吊销 | `revoked_at` 保留行（可查历史、审计可解析），立即失效、不可更新；活动名称唯一、吊销释放名称 | 满足“含增删日志”的可追溯性，同时让 Key 无法复活 |


## 尚未实现 / 已知限制（截至 BT6）

- 前端嵌入与静态资源服务已实现（`internal/webui`）；正式前端页面（终端、Files、Monitor 与各管理页）已全部实现，详见 `frontend/README.md`。CSP 保持严格；后续若引入需要内联样式的库需重新评估，不要直接放宽。
- 监控：只面向提供 Linux `/proc` 的主机（非 Linux → `unsupported_host`，无数据）；磁盘容量/磁盘 I/O/网络速率/温度是
  聚合后的单一标量（不按挂载点、块设备、网卡、传感器分行存储）；温度只识别常见 hwmon 名称（coretemp/k10temp/zenpower/
  cpu_thermal/soc_thermal/cpu-thermal/acpitz 与 nvme/drivetemp）；采样窗口最小 1s，因此每台主机的每次采集至少占用
  `采集时间 + 窗口`；CPU/进程 CPU 的差值是单次窗口值，可能比跨周期差值更抖。监控读取同时提供 Web（Cookie）与 Agent（Bearer `metrics` 权限）
  两种鉴权；监控数据不参与审计，读取也不写审计；无按主机开关监控
  （关闭采集是全局 `DUNLIN_MONITORING_ENABLED`）；无数据导出、无阈值告警、无 Prometheus 指标（不属于本期范围）。
  已存样本不做 `VACUUM`，清理后 SQLite 文件不会自动缩小（页会复用）。
- Agent API 已知限制：一次性命令不分配 PTY、不支持交互式输入与流式输出、不支持后台命令；命令文本原样发给远端，
  引号由调用方负责。命令超时/输出上限是代码常量（30s/300s、1 MiB/4 MiB 默认/最大），不是环境变量。
- API Key：不做过期、轮换、Rate limit、按主机/主机组限定作用域、按 IP 限制（未批准）；活动上限 50 与名称唯一是固定策略。
  已吊销 Key 保留记录，不提供删除已吊销 Key 的接口（当前无界面/API 需求）。Agent WS 需要能自定义 `Authorization` 头的
  WebSocket 客户端（浏览器 WebSocket API 不支持；浏览器端应使用 Cookie 终端 WS）。
- Agent 终端 WebSocket 的单接入语义与浏览器相同：Agent 接入会接管现有浏览器/Agent 接入（旧连接 `4001`），Agent 断开后会话
  自动挂起；Agent 需自行响应 JSON `ping` 保活。
- 审计查询：Agent API 与 Web 管理 API 都支持 `since`/`until`（RFC 3339）；保留期/清理仍未实现。Agent 纯读取不写审计，
  命令与 WS 接入/断开写审计；不记录命令文本、输出或终端数据。
- 终端两种形态都可用：已保存主机（`POST /terminal/sessions`，`host_id`）与快速连接（`POST /terminal/sessions/quick`，
  不保存主机/凭据）。已保存主机创建时若主机密钥未信任或指纹变化，仍返回 `409 host_key_unverified` /
  `409 host_key_mismatch` 且**不返回** pending token（需先走 `POST /hosts/{id}/test` + `trust`）；快速连接则返回
  `host_key` + `pending_token`（未信任）或 `host_key` + `expected`（指纹变化），以便没有已保存主机可测试时直接完成
  trust 流程。快速连接不支持主机 `env` 设置，`term` 默认 `xterm-256color`、可按请求覆盖；快速会话不写入 hosts 表。
- 同一终端会话只允许一个浏览器接入（B10 不做多标签同看）；新连接会接管旧连接（`4001`）。不支持只读分享（B15）、
  多人协作（B16）、广播输入（B17）、终端录制/回放文件（B14）。
- 终端会话不做空闲回收/最长生命周期（B11 不做），也不在服务重启后恢复（B12 不做，不依赖 tmux）；重启只把残留活动记录
  标记 `ended/server_restart`。已结束记录无自动过期，需 `DELETE` 手动清理。
- 会话列表只保存单一结束原因与时间（B19 的退出码/结束原因时间线、命令级审计 B18 不做）；无后台任务完成或响铃通知（B20）。
- 终端体验的前端部分（xterm.js 渲染、多标签、搜索、主题、移动端等）属于前端任务；后端只提供协议与数据。终端协议目前
  无子协议协商、无压缩；`snapshot` 只重现屏幕与光标/标题，不重现鼠标模式、括号粘贴等终端模式（新连接的客户端会以默认
  模式渲染，后续交互由用户操作触发）。
- VT 模拟器 `charm.land/cvt` 是第三方库：极端/私有 ANSI 序列的解析行为以其实现为准；服务端 VT 与浏览器 xterm.js 的
  细微渲染差异由快照 + 原始输出回放共同覆盖。
- `internal/terminal` 的背压宽限期（5s 慢消费者）与单帧写超时（10s）是内部常量，不是环境变量。
- 主机在线状态目前只来自按需 `POST /hosts/{id}/test` 并写入 `last_probe`，没有后台定时探测/并发探测；
  延迟是 SSH 连接建立耗时，不是 ICMP/HTTP 延迟。
- `POST /ssh/test` 只验证连通性与主机密钥，不保存目标/凭据，也不接受 TERM/环境变量；终端快速连接用
  `POST /terminal/sessions/quick`（可带 `term`，不支持 `env`）。
- 无主机搜索/收藏/最近使用（D3）、无 `~/.ssh/config` 导入/JSON 导出（D7）、无批量编辑/克隆（D8）、
  无凭据独立复用（D4）、无 SSH 证书/Agent 转发/端口转发（本期不做）。
- known_hosts 只保存一个密钥/地址（以主机当前协商到的算法为准）；没有“按算法多密钥”或 hashed known_hosts；
  更换地址不会迁移旧固定记录，需要手动清理。
- 修改代理地址/端口/用户名不会自动清除旧代理密码；关闭代理会清除。
- 审计日志保留期与清理、审计导出；日志文件的按时间清理（`DUNLIN_LOG_MAX_AGE` 未实现，旧文件只按数量保留）。
- 密钥轮换；管理员密码/恢复码丢失后的 CLI 重置（当前需恢复数据库或使用 `DUNLIN_UNLOCK_ON_START` 解除锁定；
  恢复码全部丢失且 TOTP 仍启用时无法重新绑定 TOTP）；主机凭据全部丢失时只能通过重新录入恢复。
- 代理头只支持 `X-Forwarded-For` / `X-Forwarded-Proto`；不读取 `X-Forwarded-Host`、`X-Real-IP`。
- 用户名为单管理员、区分大小写；无多用户/角色（E12 不做）。
- 登录前 setup 未限速（只有可选 setup token）；无限次错误 setup 尝试会持续写审计日志。
- `internal/sshtest` 为测试辅助包，会随 `go build ./...` 编译但不链接进二进制、不参与生产运行。
- 内存目标（J14）已测量（见「性能与内存」）：空闲 RSS 约 15–18 MiB 达标；每终端会话约 12 MiB（默认 1000 行 VT 回滚占
  约 40 MiB），1 个会话即可能超过 40 MB 目标，多会话按数量线性增长。可通过 `DUNLIN_TERMINAL_SCROLLBACK_LINES`
  （200–1000 行显著降低）、`DUNLIN_TERMINAL_REPLAY_BYTES`、`DUNLIN_TERMINAL_OUTPUT_BUFFER_BYTES`、
  `DUNLIN_TERMINAL_MAX_SESSIONS` 调小；流式 SFTP 与监控的内存增量很小。未做长时间运行/高并发压力测试，
  基准为单机单次；不承诺具体吞吐。
- 跨平台构建不做（J19）；Docker/GHCR 镜像与 GitHub Actions 流水线已提供（见仓库根 `docs/deployment.md`）。

### SFTP（BT4）已知限制

- **没有服务端传输队列/进度接口**：队列、进度、暂停/重试都在浏览器；服务端只提供字节流、取消、429 背压与 Range/ETag。
  不持久化传输、不跨重启恢复、无后台/定时重试（均未批准）。断线后单文件下载可 Range 续传，zip 不可续传（文档已写明），
  上传重试从头开始。
- **上传一次一个文件**：多文件/文件夹由前端递归枚举并逐个请求（文件夹先 mkdir）；不接收 multipart 批量上传。没有服务端
  断点续传或远程临时文件恢复；取消清理依赖重新连接（15s 内），若目标主机在取消瞬间不可达，极端情况下可能残留
  `.dunlin-upload-*.part` 隐藏文件（需手动清理）。
- **覆盖上传**需要服务器支持 `posix-rename@openssh.com` 才允许；否则返回 `422 not_supported`（不会先删旧文件再传）。
- **单文件下载与预览**受 `DUNLIN_SFTP_MAX_DOWNLOAD_BYTES` 限制（默认 1 GiB）；更大的文件目前无法通过 API 下载。
  zip 的总未压缩大小默认 1 GiB、条目 2000。列表最多返回 5000 项（`truncated`）。文本预览最多 256 KiB（截断）。
- **Range** 仅支持单个范围（多范围 416）；`If-Range` 只接受强 ETag 精确匹配（大小+秒级修改时间）。秒级 mtime 的文件在
  同一秒内变更且大小不变时 ETag 不会变化，属已知粒度限制。
- **响应头发出后的远端失败**无法转为 JSON 错误，客户端会看到截断的下载/zip/预览；需重试/续传。zip 中途失败无
  Content-Length，zip 读取器可检测损坏；图片/PDF 可能显示为不完整。
- **符号链接**在列表/下载/预览中跟随目标（目标服务器权限），rename/delete 作用于链接，copy/zip 保存链接文本而非目标内容。
  特殊文件（设备/套接字/FIFO）在 zip 中被跳过，在列表中显示为 `other`。
- **权限只支持 0000–0777**（chmod 拒绝 setuid/setgid/sticky）；列表的 `mode` 只展示权限位，不展示特殊位。
- **mutating 操作非原子**：多路径 delete、递归 copy、递归 delete 中途失败会留下部分结果（copy 会尽力回滚本次新建的目标）；
  SFTP 协议本身没有事务。`move` 依赖 SFTP rename，跨文件系统会失败，需要 copy+delete。
- **路径不做沙箱**（F13 不做）：任何 SSH 账号能访问的绝对路径都可读写，这是有意设计；根目录只能浏览，不能
  rename/move/copy/delete/chmod/zip/下载/上传。zip/上传等禁止根目录作为目标，防止误操作。
- **每个 SFTP 请求新建 SSH 连接**（无连接池）：延迟比复用高，但避免跨请求共享 SSH 状态；高并发受 `DUNLIN_SFTP_MAX_CONCURRENT`
  限制，服务端不排队，超限返回 429。
- **预览**只支持光栅图片白名单、PDF 与文本；其它类型 `not_previewable`。SVG 只作文本展示，不渲染为图片。PDF 内联依赖
  浏览器内置查看器（响应已带 sandbox CSP）；不做服务端渲染、缩略图或 Office 预览（F6 范围之外）。
- **审计**只记录写操作，不记录下载/预览/列表；因此无法从审计回溯读取行为（如需可见通过访问日志的路径与状态观察，
  但日志不含查询串，只含路径）。文件内容/哈希不写入审计或日志。
- **没有文件搜索/在线编辑/收藏/最近路径/服务端互传/分享/FTP/WebDAV/SMB/拖拽到终端/权限分级**（F5/F7/F9–F13 明确不做）。
- 测试用 `sshtest` SFTP 服务端直接以本地临时目录为根，**不是 chroot**（绝对路径会解析到真实文件系统）；测试只使用临时
  目录下路径。生产 SFTP 由目标主机提供，不受此影响。

## 相关文档

- [API.md](./API.md)：当前全部接口、错误码、限流与审计动作。
- 项目文档：`../docs/feature-decisions.md`、`../docs/delivery-plan.md`、`../docs/scope-review.md`、`../README.md`。
