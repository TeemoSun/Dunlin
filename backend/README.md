# Dunlin 后端

Dunlin 的 Go 后端：自托管、单管理员的 Web 终端服务端。本目录当前完成 **BT1（后端基础与认证）**、
**BT2（主机、凭据与 SSH 连接）**、**BT3（终端会话保活与 WebSocket）** 与 **BT6 Phase 1（API Key 管理与 Agent API：
主机/会话/终端交互/一次性命令/审计读取）**：SQLite 持久化与迁移、环境变量配置、
HTTP 安全基线、单管理员账号与安全、TOTP + 恢复码、登录限流/临时锁定、活跃会话管理、审计日志；主机/分组/排序/
颜色/图标/备注、每主机默认终端设置、AES-256-GCM 加密且只写不读回的凭据、known_hosts 首次确认与变更拒绝、
在线状态/延迟探测；支持密码、私钥（含口令）、跳板机/ProxyJump、SOCKS5/HTTP 出站的统一 SSH 连接服务层；
以及服务端持有的 SSH 终端会话（断开自动挂起、重连自动接回、手动挂起/恢复、回放 + VT 快照恢复画面、
应用层心跳与 SSH keepalive、终端 resize、大输出背压、会话列表/重命名/结束/清理、优雅退出处理）与终端 WebSocket 协议；
以及每个 Key 独立 7 项权限的 API Key 管理（完整密钥只在创建时显示一次、库中仅存 SHA-256、可吊销）与 Agent API
（`Authorization: Bearer` 鉴权，含主机 CRUD/凭据、会话管理、终端交互 WebSocket、一次性命令、审计读取）。

> 当前阶段尚未包含：前端静态资源嵌入、SFTP 接口、监控采集（Agent API 的 `sftp`/`metrics` 权限与端点在 Phase 2 接入）、
> Docker/GHCR。接口与 WebSocket 协议清单见 [API.md](./API.md)（终端协议在 5B 节，Agent API 在 5E 节），未实现项见本文末尾。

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
│   ├── secretbox/              # AES-256-GCM 加密封装（TOTP secret、主机凭据）
│   ├── sshconn/                # 统一 SSH 连接层：代理/跳板机/认证/主机密钥校验
│   ├── sshtest/                # 仅供测试的进程内 SSH 服务器（shell/exec 处理器）与 SOCKS5/HTTP 代理
│   ├── store/                  # users/sessions/mfa_challenges/recovery_codes 数据访问
│   ├── terminal/               # 服务端终端会话：SSH shell、VT 模拟器、回放、心跳/keepalive、WebSocket 协议
│   ├── termstore/              # terminal_sessions 数据访问（只存元数据，不存输出/凭据）
│   └── totp/                   # RFC 6238 TOTP（HMAC-SHA1、6 位、30 秒）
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

## 环境变量

所有配置都来自环境变量，前缀 `DUNLIN_`；程序**不读取** `.env` 或任何配置文件（请用 systemd/docker/compose 注入）。
空值一律视为未设置。时长使用 Go duration 格式（`30s`、`15m`、`168h`；不支持 `7d`）。

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `DUNLIN_LISTEN_ADDR` | `127.0.0.1:8080` | HTTP 监听地址。Docker 中设为 `0.0.0.0:$PORT`；本地默认只监听回环。 |
| `DUNLIN_DATA_DIR` | `./data` | 数据目录；启动时创建（0700）。当前仅用于存放默认数据库文件。 |
| `DUNLIN_DB_PATH` | `$DUNLIN_DATA_DIR/dunlin.db` | SQLite 文件路径；父目录会自动创建（0700），数据库文件权限设为 0600（尽力而为）。 |
| `DUNLIN_LOG_LEVEL` | `info` | `debug` / `info` / `warn` / `error`。 |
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
| `DUNLIN_TERMINAL_SCROLLBACK_LINES` | `5000` | 服务端 VT 模拟器回滚行数上限（1–100000）。 |
| `DUNLIN_TERMINAL_MAX_SESSIONS` | `16` | 同时存活的终端会话数上限（运行中 + 已挂起，1–1000）；达到上限时创建返回 `409 too_many_sessions`。已结束记录不计入。 |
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
- **迁移**：`internal/database/migrations/*.sql`，通过 `go:embed` 打包，按文件名数字前缀升序执行；
  已执行版本记录在 `schema_migrations(version, name, applied_at)`。每个迁移与其记录在同一事务中提交，
  失败不会留下半套 schema。**迁移文件只增不改**：已发布的文件不可编辑，只能追加新版本。
- **迁移内容（0001）**：`users`（单管理员，`id=1` 由 CHECK 约束强制）、`sessions`、
  `mfa_challenges`、`recovery_codes`、`audit_logs`。
- **迁移内容（0002）**：`host_groups`、`hosts`（配置、凭据密文列、最近探测结果）、`known_hosts`。

新增迁移示例：新建 `internal/database/migrations/0003_xxx.sql`，重启（或运行测试）即可自动应用。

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
  **不保存**目标与凭据；同样先完成 known_hosts 校验与确认。该接口目前只做连通性与主机密钥验证；
  终端快速连接所需的 TERM/环境变量等留给后续阶段。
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
  （名称/地址/端口/用户名/term）、大小、状态、结束原因与时间戳。**不持久化** SSH 连接、VT 屏幕、回滚、回放或任何输出，
  也不持久化凭据。
- 服务重启不恢复会话（B12 不做，不依赖 tmux）：启动时把仍为 `running`/`suspended` 的旧记录改写为
  `ended` + `end_reason=server_restart`；旧 id 不可再接回，只能从列表清理。

### 建立与画面恢复（回放 + VT 快照）

- 创建会话：`hosts.GetHost` 取主机配置（`term`、`env` 等），再用唯一连接路径 `hosts.DialHost` 建立 SSH 连接
  （凭据解密、代理、跳板机、逐跳 known_hosts 校验与连接测试完全一致）。随后 `RequestPty(term, rows, cols)`、
  应用主机 `env`、`Shell()` 启动 login shell。创建失败返回稳定错误码（未信任主机密钥 `host_key_unverified`、
  指纹变化 `host_key_mismatch`、认证失败 `auth_failed` 等，映射见 API.md 错误码表），不会创建记录。
  终端快速连接（不保存主机）尚未接入；当前只接受已保存主机的 `host_id`。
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

- 每会话常驻开销：一个 VT 屏幕（`cols × rows` 单元）+ 回滚行（默认 5000 行，仅实际写入的行占用）+ 最多 2 MiB 回放缓冲 +
  每个接入最多约 256 KiB 发送队列（外加接入瞬间的回放/快照副本，接入完成后释放）。会话元数据入库，与终端输出无关。
- 回放/队列/回滚均可通过 `DUNLIN_TERMINAL_*` 调小以适配低内存环境；未做 J14 基准测量（见尚未实现）。

## API Key 与 Agent API（BT6 Phase 1）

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
| `sftp` | SFTP（**Phase 2 接入**，当前无端点） |
| `metrics` | 监控历史读取（**Phase 2 接入**，当前无端点） |
| `audit` | 读取审计日志 |

**`sessions` 与 `terminal_io` 的边界**：会话管理只需 `sessions`；Agent 终端 WebSocket 接入会恢复/标记 attached 会话，
因此同时要求 `sessions` + `terminal_io`（缺哪个，403 的 `required_permissions` 就列出哪个）。只有 `terminal_io` 的 Key 无法
列出或接入会话（避免“看不到列表却能盲接 id”）。完整端点×权限矩阵见 API.md 5E.2。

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
  `host_group.created`、`host_group.updated`、`host_group.deleted`、`known_host.trusted`、`known_host.removed`。
  `outcome` 为 `success` 或 `failure`；认证失败记录尽量带上无敏感信息的 `details.reason`
  （`invalid_credentials`、`invalid_code`、`invalid_current_password`、`invalid_password`、
  `setup_token_required`、`invalid_setup_token`）。
- 详情字段只有：原因、阶段、方法、恢复码剩余数、撤销会话数、是否当前会话、是否触发锁定、
  尝试次数耗尽标记；主机/分组名称、`auth_type` 与凭据存在布尔值、`proxy_type`、`host_key` 与
  `fingerprint_sha256`、是否新建等。**绝不写入**密码、TOTP secret、恢复码、会话令牌、CSRF token、
  主机密码/私钥/口令/代理密码或 pending token。
- `actor_username` 在失败登录时记录尝试的用户名（截断到 128 字符）；`actor_user_id` 仅在用户存在时填写。
- 审计写入是“尽力而为”：写入失败会记录结构化错误日志，但不会回滚已完成的认证动作（登录、改密等）。
- 尚未实现：审计日志保留期/清理、导出/SIEM（E21 不在本期范围）、按时间范围查询（当前支持 `limit`、
  `before`、`action`、`outcome`）。
- `GET /api/v1/audit-logs` 的 `next_before`：当返回条数等于 `limit` 时给出最后一条的 id；
  客户端持续带 `before=<next_before>` 直到返回空数组。`next_before` 为 `null` 表示已是最后一页。

### 日志

- 使用 `log/slog` JSON handler 写到标准输出；启动、请求访问日志（`msg: "http request"`）、错误与关闭日志都是结构化 JSON。
- 访问日志只包含：`request_id`、`method`、`path`（不含查询串）、`status`、`duration_ms`、`bytes`、`ip`；
  **不记录**请求体、请求头、Cookie、Authorization、查询串或用户名。`/healthz` 不写访问日志以避免探针刷屏。
- 每个请求生成新的 `X-Request-ID`（忽略客户端传入值），同时写入响应头、日志与审计 `request_id`。
- 不记录密码、TOTP secret、恢复码、会话令牌、CSRF token、`DUNLIN_ENCRYPTION_KEY` 或 `DUNLIN_SETUP_TOKEN`；
  集成测试 `TestSecretsNotLoggedOrStoredInPlaintext` 会断言日志和数据库里都不出现这些值。
- 日志轮转（J13）尚未实现：当前写 stdout，请由容器运行时/进程管理器负责轮转。

### 安全响应头

所有响应（包括错误与 404）都带：

- `Content-Security-Policy`：`default-src 'self'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; object-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; manifest-src 'self'`
- `X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy: no-referrer`
- `Permissions-Policy: camera=(), microphone=(), geolocation=(), payment=(), usb=()`
- `Cross-Origin-Opener-Policy: same-origin`、`Cross-Origin-Resource-Policy: same-origin`
- `Cache-Control: no-store`
- HTTPS 请求（或 `DUNLIN_PUBLIC_URL` 为 https）额外带 `Strict-Transport-Security: max-age=31536000`
- 每个响应带 `X-Request-ID`

CSP 目前较严格（无内联脚本/样式）。未来嵌入前端时需保证脚本/样式为同源外部文件；xterm.js 等库若在运行时注入
`<style>` 或内联样式，需要届时重新评估 `style-src`（不要在未评估的情况下直接加 `unsafe-inline`）。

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

## 测试

```bash
cd backend

go test ./...            # 全部单元 + HTTP 集成测试
go vet ./...             # 静态检查
CGO_ENABLED=0 go build ./...   # 纯 Go 构建
```

- 集成测试（`internal/app`）通过真实 HTTP + 真实 SQLite 临时库与 `httptest` 服务运行，注入假时钟
  （`app.Options.Now`）与低开销 Argon2 参数，覆盖：初始化/重复初始化、setup token、登录、错误密码、
  账号锁定与自动恢复、`DUNLIN_UNLOCK_ON_START`、IP 限速、CSRF/Origin、安全响应头、Cookie 属性、
  修改密码并撤销其它会话、会话列表/撤销、TOTP 绑定/启用/登录/重放拒绝/恢复码一次性/关闭、
  challenge 次数上限、审计查询与分页、可信代理 IP/Secure Cookie/HSTS/PublicURL、
  以及“日志与数据库不出现密码/secret/恢复码/令牌”的断言。
  API Key/Agent API 部分（`internal/app/agent_test.go`）通过真实 HTTP + 真实 WebSocket + 进程内 SSH（shell + exec 处理器）覆盖：
   管理 API 创建/列表/查看/更新/吊销、完整密钥只返回一次、列表与详情不含完整密钥、库中仅存 SHA-256、名称/权限/上限校验、
   活动名称唯一与吊销后释放、`last_used_at` 写入与 60 秒节流、吊销后 401 与不可更新；4 个权限 Key 对每个端点组的允许/拒绝与
   `required_permissions`；Cookie 调 Agent API、Cookie+Bearer、Bearer 调管理 API、无/错/重复 Authorization、带 Origin、
   未知路径；Agent 主机 CRUD/凭据只写不读回/分组/known_hosts/跳板机冲突与 `host_in_use`；Agent 会话全生命周期；Agent WS
   `sessions`+`terminal_io` 边界（缺一不可、403 体列出缺失权限）、hello/快照/输入/输出/resize/ping/挂起/重连回放/结束；
   一次性命令的成功、非零退出、未知命令、输出截断、超时（及时关闭会话）、校验、连接错误码（未信任/认证失败/缺少凭据）、
   审计不含命令文本/输出；Agent 审计查询过滤/分页/since-until/校验；并发 12 个请求、日志/审计不含密钥。
  终端部分（`internal/app/terminal_test.go`）通过真实 HTTP + 真实 WebSocket + 进程内 SSH echo shell 覆盖：
   创建会话与参数校验、WebSocket 接入（`hello` + 快照 + 实时输出 + 输入回显 + resize + 应用层 ping/pong + 远程标题）、
   异常断开自动挂起、挂起期间输出保留、重连同 `session id` 接回并验证回放/快照恢复、手动挂起/恢复、
   `close action=suspend|end`、远端 shell 退出（`shell_exited`）、心跳超时（关闭码 `4002` 并挂起）、SSH keepalive
   计数、最大会话数上限、会话列表状态过滤/重命名/结束/删除与审计、CSRF/Origin/未认证/未升级请求、
   服务优雅退出（关闭码 `4004` + `server_shutdown`）、重启不恢复（旧会话 409、残留活动行启动时改为
   `ended/server_restart`）。`internal/terminal` 单测覆盖回放环、发送队列超时/关闭、初始帧顺序与标签、
   快照内容/光标/备用屏幕/标题、标题与尺寸校验。
  主机部分另外覆盖：主机与分组的增删改查/排序/整份替换、输入校验、跳板机环与 5 跳上限、在用跳板机禁止删除、
  凭据只写不读回与数据库密文、私钥格式/口令校验、凭据与代理密码在日志/审计/响应中不泄露、
  known_hosts 首次确认（未固定→pending token→trust→测试成功）、token 篡改与过期、密钥变化拒绝
  （`host_key_mismatch` + expected）、`trust` 不覆盖已固定密钥、忘记密钥后重新确认、错误密码
  `auth_failed`、测试结果与 `last_probe` 状态；连接路径覆盖密码、带口令私钥、跳板机（含跳板机密钥先确认）、
  HTTP 代理（含认证与错误口令）以及快速连接；`internal/hosts` 测试验证 `DialHost` 返回的客户端可直接用于 SFTP。
- 进程内测试 SSH 服务器与 SOCKS5/HTTP 代理在 `internal/sshtest`（仅测试使用）：支持密码/公钥认证、
  `direct-tcpip` 转发与 `sftp` 子系统请求、主机密钥指纹；`ShellHandler` 提供交互 shell，`ExecHandler` 提供一次性
  `exec`（命令字符串、stdout/stderr、退出码）；不需要外网或真实 SSH 服务。
- 单元测试覆盖配置解析与校验、迁移幂等/约束、AES-GCM 加解密、TOTP RFC 6238 向量与重放窗口、
  Argon2id 哈希/校验、恢复码生成与规范化、失败限速器、Origin/客户端 IP/WebSocket 同源与 Cookie/CSP 辅助逻辑、
  主机密钥 ID/pending token 签名与过期、sshconn 的认证/主机密钥/代理/跳板机/超时行为。
- 测试不访问外网（仅回环地址上的进程内服务）；`go test ./...` 在数秒到十几秒内完成。生产默认 Argon2 参数
  （64 MiB）下登录约百毫秒级，测试通过注入参数降低开销，不改生产默认。
- `go test -race ./internal/terminal/ ./internal/app/ -run 'TestTerminal|TestSnap|TestReplay|TestOutQueue|TestBuildInitial|TestNormalize|TestViewFrom'`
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
| 日志 | `slog` JSON 到 stdout；不记录 body/headers/cookie/query | 结构化、可被采集；隐私与秘密安全 |
| 依赖范围 | `modernc.org/sqlite`、`golang.org/x/crypto`、`charm.land/cvt`、`github.com/coder/websocket`（及其小体积传递依赖） | 最小可行依赖面；均为宽松许可（MIT/ISC/BSD/Apache 类，待 M5 复核） |
| 终端 VT 模拟器 | `charm.land/cvt v1.1.0`（MIT） | 纯 Go；解析 ANSI/宽字符/备用屏幕/标题，可渲染带样式快照；是 deprecated 的 `charmbracelet/x/vt` 官方后继；不用 tmux（B12 不做） |
| 终端 WebSocket 库 | `github.com/coder/websocket v1.8.17`（ISC） | 轻量、活跃维护、支持 Hijack 与并发写/关闭码；配合现有 `statusWriter` 的 `Hijack`/`Unwrap` |
| 会话状态与持久化 | `running` / `suspended` / `ended` + `attached`；SQLite 只存元数据；启动时活动行改为 `ended/server_restart` | 浏览器只是窗口；输出/回放/VT 仅存在于内存；重启不恢复（B12），旧记录可查可清理（B11 不自动回收） |
| 画面恢复 | 回放环形缓冲（默认 2 MiB）+ 服务端 VT 快照；同一临界区生成 `hello`/回放/快照，随后才是实时输出 | 保证三者同一时刻、不丢不重；快照不依赖客户端已有状态 |
| 单接入与接管 | 同一会话仅一个浏览器接入；新接入接管旧接入（旧连接 `4001`），旧断开不改变会话状态 | B10 不做多标签同看；刷新/重连竞态下不误挂起 |
| 心跳 | 应用层 JSON `ping`/`pong` 15s + 看门狗 45s；SSH keepalive 15s/45s（含挂起会话） | 穿透中间层空闲超时；SSH 失联转为 `connection_lost` |
| 背压 | 每接入字节有界发送队列；写满时 SSH 读取阻塞（端到端背压）；持续满 5s 丢弃接入（`4002`）并挂起 | 不静默丢输出；慢浏览器不拖垮 SSH 会话与 VT 状态 |
| 关闭标签 | 浏览器 `close` 事件 `action=suspend|end`；关闭码 4000/4001/4002/4003/4004 表达可重连性 | 把“挂起/结束 SSH”的选择显式化（B8），客户端可据关闭码决定是否退避重连 |
| 会话清理 | 不自动回收；`DELETE` 只允许删除已结束记录，运行中/已挂起需先 `/end` | B11 明确不自动回收；避免误删仍在运行的 shell |
| 优雅退出 | 并行执行 `srv.Shutdown` 与终端管理器结束全部会话（`server_shutdown`、`4004`、审计），再关库 | 被 hijack 的 WebSocket 不受 `http.Server.Shutdown` 管理，必须显式关闭；共享 `DUNLIN_SHUTDOWN_TIMEOUT` |
| API Key 格式/存储 | `dunlin_` + 32 字节随机数的 base64url；库中只存 SHA-256 + 公开前缀/后 4 位；创建响应只显示一次 | 高熵密钥无需慢哈希；SHA-256 支持前缀查找 + 常量时间比较；数据库泄露不等于 Key 泄露 |
| Agent API 鉴权 | 只认 `Authorization: Bearer`，与 Cookie 管理 API 互斥；拒绝带 `Origin` 的请求，不用 CSRF | 避免两种身份面混淆；API Key 不被浏览器自动附带，CSRF 不适用；拒绝 Origin 作纵深防御 |
| Agent 权限边界 | 每 Key 7 项布尔权限；会话管理=`sessions`；WS 接入=`sessions`+`terminal_io`；每个端点服务端校验并返回 `required_permissions` | 权限最小化；接入会恢复/标记会话，属于会话管理；避免只有 I/O 的 Key 盲接会话 |
| Agent 终端交互 | 复用浏览器 WS 协议与回放/快照/心跳/背压/单接入语义 | 不重复实现协议，天然不丢不重；脚本用支持自定义头的 WS 库即可 |
| 一次性命令 | SSH `exec`（无 PTY）+ `hosts.DialHost`；非零退出/超时是 200 结果；每路输出上限；不记命令文本 | 复用统一连接层与结果码；避免把命令/输出里的秘密写进审计；CI/Agent 场景可预测 |
| API Key 吊销 | `revoked_at` 保留行（可查历史、审计可解析），立即失效、不可更新；活动名称唯一、吊销释放名称 | 满足“含增删日志”的可追溯性，同时让 Key 无法复活 |

## 尚未实现 / 已知限制（截至 BT6 Phase 1）

- 前端嵌入与静态资源服务：`/` 目前返回 JSON `404 not_found`；`CSP` 已为新前端预留，但 `style-src` 可能需要复核。
- SFTP、监控采集：尚未实现；后续模块必须复用 SSH 连接层（`DialHost`/`DialQuick`）。Agent API 的 `sftp`/`metrics`
  权限位已可配置，但对应端点在 Phase 2 接入（目前没有可调用入口）。
- Agent API 已知限制：一次性命令不分配 PTY、不支持交互式输入与流式输出、不支持后台命令；命令文本原样发给远端，
  引号由调用方负责。命令超时/输出上限是代码常量（30s/300s、1 MiB/4 MiB 默认/最大），不是环境变量。
- API Key：不做过期、轮换、Rate limit、按主机/主机组限定作用域、按 IP 限制（未批准）；活动上限 50 与名称唯一是固定策略。
  已吊销 Key 保留记录，不提供删除已吊销 Key 的接口（当前无界面/API 需求）。Agent WS 需要能自定义 `Authorization` 头的
  WebSocket 客户端（浏览器 WebSocket API 不支持；浏览器端应使用 Cookie 终端 WS）。
- Agent 终端 WebSocket 的单接入语义与浏览器相同：Agent 接入会接管现有浏览器/Agent 接入（旧连接 `4001`），Agent 断开后会话
  自动挂起；Agent 需自行响应 JSON `ping` 保活。
- 审计查询：Agent API 与 Web 管理 API 都支持 `since`/`until`（RFC 3339）；保留期/清理仍未实现。Agent 纯读取不写审计，
  命令与 WS 接入/断开写审计；不记录命令文本、输出或终端数据。
- 终端目前只支持**已保存主机**（`host_id`）；终端快速连接（不保存主机，A15 的终端形态）尚未接入。创建会话时若主机密钥
  未信任或指纹变化，返回 `409 host_key_unverified` / `409 host_key_mismatch`（不返回 pending token，需先走
  `POST /hosts/{id}/test` + `trust` 流程）。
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
- 快速连接接口（`POST /ssh/test`）只验证连通性与主机密钥，不保存目标/凭据，也不接受 TERM/环境变量。
- 无主机搜索/收藏/最近使用（D3）、无 `~/.ssh/config` 导入/JSON 导出（D7）、无批量编辑/克隆（D8）、
  无凭据独立复用（D4）、无 SSH 证书/Agent 转发/端口转发（本期不做）。
- known_hosts 只保存一个密钥/地址（以主机当前协商到的算法为准）；没有“按算法多密钥”或 hashed known_hosts；
  更换地址不会迁移旧固定记录，需要手动清理。
- 修改代理地址/端口/用户名不会自动清除旧代理密码；关闭代理会清除。
- 审计日志保留期与清理、审计导出、按时间范围查询；日志轮转。
- 密钥轮换；管理员密码/恢复码丢失后的 CLI 重置（当前需恢复数据库或使用 `DUNLIN_UNLOCK_ON_START` 解除锁定；
  恢复码全部丢失且 TOTP 仍启用时无法重新绑定 TOTP）；主机凭据全部丢失时只能通过重新录入恢复。
- 代理头只支持 `X-Forwarded-For` / `X-Forwarded-Proto`；不读取 `X-Forwarded-Host`、`X-Real-IP`。
- 用户名为单管理员、区分大小写；无多用户/角色（E12 不做）。
- 登录前 setup 未限速（只有可选 setup token）；无限次错误 setup 尝试会持续写审计日志。
- `internal/sshtest` 为测试辅助包，会随 `go build ./...` 编译但不链接进二进制、不参与生产运行。
- 内存目标（J14）与基准测试尚未做；终端会话的每会话内存（VT + 回滚 + 回放 + 发送队列）与多会话并发待 M5 测量；
  回放/队列/回滚/最大会话数可通过 `DUNLIN_TERMINAL_*` 调小。
- 跨平台构建不做（J19）；Docker/GHCR 流水线留给后续任务。

## 相关文档

- [API.md](./API.md)：当前全部接口、错误码、限流与审计动作。
- 项目文档：`../docs/feature-decisions.md`、`../docs/delivery-plan.md`、`../docs/scope-review.md`、`../README.md`。
