# Dunlin 后端 API（当前实现）

> 适用范围：BT1「后端基础与认证」+ BT2「主机、凭据与 SSH 连接」+ BT3「终端会话保活与 WebSocket」+ BT4「SFTP 文件管理」+
> BT5「监控采集与保留」+ BT6「API Key 管理与 Agent API（主机/会话/终端交互/一次性命令/SFTP/监控读取/审计读取）」。
> 当前暴露认证、会话、TOTP、审计查询、主机/分组/凭据/known_hosts、SSH 连接测试与快速连接、终端会话 REST 接口与
> 终端 WebSocket（含不保存主机的终端快速连接，A15）、SFTP 文件浏览/上传/下载/操作/预览接口、主机监控读取接口（5D）、
> API Key 管理与 Agent API（5E，含 SFTP 与监控读取）、健康检查。实现与本文不一致时以实现为准并请提 issue/修正文档。
>
> API 路径全部为 `/api/v1/...`，另有 `/healthz` 与同源提供的前端页面及静态资源（见 5.0）。基地址即部署访问源
> （如 `https://dunlin.example.com`）。子路径部署（`BASE_PATH`）不支持。
> 本文档只描述 API；浏览器界面由内嵌在 Go 二进制中的 React 前端提供。

## 1. 通用约定

- **格式**：请求与响应均为 JSON（UTF-8）。请求体上限 1 MiB。
- **请求体**：除显式无请求体的接口（`/auth/logout`、`DELETE /auth/sessions/{id}`）外，必须带
  `Content-Type: application/json`（允许带 `charset` 参数），否则 `415 unsupported_media_type`。
  未知字段、尾随数据、非法 JSON 均返回 `400 invalid_request`。
- **时间**：RFC 3339，UTC，秒精度（如 `2027-01-07T04:08:25Z`）。有效期以服务端时钟为准。
- **ID**：管理员 `id` 恒为 `1`；会话 id 为 32 位十六进制随机串；审计条目 id 为自增整数。
- **错误格式**（除 `/healthz` 的 503 外，所有非 2xx 响应）：

  ```json
  {"error":{"code":"invalid_credentials","message":"Invalid username or password.","retry_after":900}}
  ```

  `code` 稳定、可供前端映射/多语言；`message` 为英文可读文本；`retry_after`（秒，整数）仅在限流/锁定类错误出现，
  同时响应头带 `Retry-After`。错误信息不会回显请求体或凭据。
- **例外**：连接测试/快速连接（`POST /hosts/{id}/test`、`POST /ssh/test`）把“连接本身的失败”表达为
  **HTTP 200 + `{"ok":false,"code":...}`**（不是 `error` 包装，见 5A.6）；`/healthz` 的 503 为
  `{"status":"unavailable"}`。其余所有非 2xx 响应都使用上面的错误格式。
- **SFTP 例外**：`GET .../download` 在响应头已发出后若 SFTP 读取失败，无法再改状态码或写 JSON；此时连接被中断，
  客户端会看到不完整的响应（`Content-Length` 不符或损坏的 zip），应直接重试/续传。zip 与预览内容没有 `Content-Length`，
  中途失败会截断 zip（`archive/zip` 可检测）或截断图片/PDF。
- **SFTP 主机密钥错误**：与终端不同，SFTP 的 `host_key_unverified` / `host_key_mismatch` 错误体中额外带
  `host_key`、`expected` 与 `pending_token`（结构同 5A.6 的测试结果），前端可直接展示指纹并调用
  `POST /api/v1/known-hosts/trust` 完成确认，无需先调用主机测试接口。
- **终端快速连接主机密钥错误**：`POST /api/v1/terminal/sessions/quick` 的 `host_key_unverified` / `host_key_mismatch`
  错误体与 SFTP 同形（`error.host_key`、`error.expected`、`error.pending_token`；未信任时带观测值 + token，指纹变化时带
  观测值与已固定值且**无** token）。已保存主机的 `POST /api/v1/terminal/sessions` 保持原契约：错误体只有
  `code`/`message`，不带主机密钥信息或 token，需先调用 `POST /hosts/{id}/test`。两组端点均保持 HTTP 409，见 5B.3。
- **安全响应头**：每个响应都带 `Content-Security-Policy`、`X-Content-Type-Options: nosniff`、
  `X-Frame-Options: DENY`、`Referrer-Policy: no-referrer`、`Permissions-Policy`、
  `Cross-Origin-Opener-Policy: same-origin`、`Cross-Origin-Resource-Policy: same-origin`、
  `Cache-Control: no-store`、`X-Request-ID`；HTTPS（或 `DUNLIN_PUBLIC_URL` 为 https）时还带
  `Strict-Transport-Security: max-age=31536000`。CSP 见 README「安全响应头」。
- **请求 ID**：每个响应带 `X-Request-ID`（服务端生成，忽略客户端传入值）；同一请求的访问日志与审计条目
  `request_id` 相同。
- **未知路径/方法**：返回 `404 {"error":{"code":"not_found",...}}`（包括已知路径上的错误方法；不返回 405）。
- **CORS**：未启用。只接受同源浏览器请求；跨源请求会在 CSRF/Origin 中间件被拒绝。
- **Agent API**：`/api/v1/agent/...` 使用 `Authorization: Bearer <api-key>`，不使用 Cookie/CSRF，也不接受带 `Origin` 的请求；
  与 Web 管理 API 的鉴权互斥，详见 5E 节。

## 2. 认证、Cookie 与 CSRF

### 会话 Cookie

登录或初始化成功后，服务端设置 Cookie：

| 属性 | 值 |
| --- | --- |
| 名称 | `dunlin_session` |
| 值 | 随机令牌（Base64URL，32 字节）；数据库只保存其 SHA-256 |
| `HttpOnly` | 是（JavaScript 不可读） |
| `SameSite` | `Lax` |
| `Path` | `/` |
| `Domain` | 不设置（host-only） |
| `Secure` | `DUNLIN_COOKIE_SECURE=auto` 且请求为 HTTPS 时设置（HTTPS 判定见 README）；`true`/`false` 强制 |
| `Max-Age` | 登录时 `DUNLIN_SESSION_TTL` 的秒数（默认 604800 = 7 天）；会话绝对过期，不滑动续期 |

登出或撤销当前会话时，服务端以 `Max-Age=0` 清除 Cookie；会话自然过期或被其它会话/管理员撤销时，服务端只返回
`401 unauthenticated`，由前端负责清除本地状态（服务端不会主动下发清除 Cookie）。

### CSRF

- 所有 `POST/PUT/PATCH/DELETE` 请求：
  1. 若带 `Origin`（无 `Origin` 时用 `Referer` 的源），必须等于部署源，否则
     `403 origin_not_allowed`。部署源 = `DUNLIN_PUBLIC_URL`；未设置时由请求 `Host` 与协议推导。
  2. 若请求携带**有效**会话 Cookie，还必须带 `X-CSRF-Token: <token>`，且与会话绑定的 token 一致，
     否则 `403 csrf_failed`。token 通过登录/setup 响应字段 `csrf_token` 或 `GET /auth/me` 获取，
     **不存放在 Cookie 中**，每个会话一个，登录新会话即更换。
- 无有效会话 Cookie 的请求（登录前的 `/auth/login`、`/auth/login/totp`、`/auth/setup`）
  不做 token 校验，但仍受 `Origin/Referer` 校验；两者都没有的非浏览器客户端（curl、脚本）可直接调用。
- 携带有效会话 Cookie 调用任何不安全接口（包括 `/auth/login`、`/auth/setup`）都需要 `X-CSRF-Token`。
- 安全方法（`GET`/`HEAD`/`OPTIONS`）不做上述校验。

### 会话生命周期

- 会话在服务端存储，可通过 `GET /auth/sessions` 查看、`DELETE /auth/sessions/{id}` 撤销。
- 修改密码会撤销除当前会话外的所有会话，并使未完成的 MFA challenge 失效。
- 会话过期/撤销后立即不可用（`/auth/me` 等返回 `401 unauthenticated`）；过期/已撤销行会在下一次登录、
  会话列表或启动时清理。
- 每次认证请求若距上次活跃 ≥60 秒会更新 `last_seen_at`。

### WebSocket 同源约定（终端 WebSocket 已实现，见 5B）

终端 WebSocket（`GET /api/v1/terminal/sessions/{id}/ws`）遵守以下约定，后续其它 WebSocket 接口也必须遵守：

- Cookie 鉴权的 WebSocket 握手必须带 `Origin`，且与部署源一致；缺失、`null` 或不匹配一律拒绝
  （实现位于 `internal/httpapi` 的 `(*Server).WebSocketOriginAllowed`，在 Upgrade 之前检查并返回 JSON `403 origin_not_allowed`）。
- 握手是安全方法 `GET`，不使用 CSRF token；同源 `Origin` 校验用于防止跨站 WebSocket 劫持。
- 不得用查询参数或 Cookie 传递除会话 Cookie 之外的凭据；非浏览器客户端（脚本/Agent）改用 API Key 的 Bearer 鉴权，
  见 5E 节（Agent 终端 WebSocket 不接受 Cookie，且拒绝带 `Origin` 的握手）。
- 反向代理需转发 `Upgrade`/`Connection` 并关闭缓冲（见 README 的 Nginx 示例）。

## 3. 错误码一览

| HTTP | `code` | 含义 / 典型触发 |
| --- | --- | --- |
| 400 | `invalid_request` | 缺少/非法 JSON、未知字段、尾随数据（`Content-Type` 错误时是 415） |
| 400 | `validation_error` | 字段校验失败（用户名/密码格式、limit 等） |
| 400 | `invalid_current_password` | 需要当前密码重认证的接口（改密、TOTP setup/enable/disable）密码不正确 |
| 401 | `unauthenticated` | 未登录，或会话 Cookie 无效/过期/已撤销 |
| 401 | `invalid_credentials` | 用户名或密码错误（不区分“用户不存在”和“密码错误”） |
| 401 | `invalid_code` | TOTP 码或恢复码错误、已使用或重放 |
| 401 | `mfa_challenge_invalid` | MFA challenge 不存在、过期、已使用或已被销毁 |
| 403 | `origin_not_allowed` | `Origin`/`Referer` 与部署源不一致 |
| 403 | `csrf_failed` | 缺少或错误的 `X-CSRF-Token` |
| 403 | `setup_token_required` | 已配置 `DUNLIN_SETUP_TOKEN`，但请求未带 `X-Setup-Token` |
| 403 | `invalid_setup_token` | `X-Setup-Token` 不正确 |
| 400 | `host_key_token_invalid` | 主机密钥确认 token 无效、被篡改或已过期；重新测试以获取新 token |
| 404 | `not_found` | 路径/方法不存在，或主机/分组/会话/known_hosts 记录不存在 |
| 409 | `already_initialized` | 管理员已初始化，不能再次 setup |
| 409 | `totp_already_enabled` | 已启用 TOTP 时再次 setup/enable |
| 409 | `totp_not_enabled` | 未启用 TOTP 时尝试关闭 |
| 409 | `totp_not_setup` | 尚未开始绑定 TOTP（无 pending secret）就调用 enable |
| 409 | `group_name_taken` | 主机分组名称已被占用 |
| 409 | `host_in_use` | 主机被其它主机用作跳板机，不能删除 |
| 409 | `host_key_mismatch` | 该 `host:port` 已固定不同指纹；`trust` 不会覆盖，需先删除固定记录 |
| 404 | `sample_not_found` | 监控：`GET .../monitoring/processes?at=<时间>` 指定的时间没有对应的采样（5D） |
| 503 | `monitoring_unavailable` | 监控读取接口不可用（服务未装配监控组件；正常运行时不会出现） |
| 413 | `request_too_large` | 请求体超过 1 MiB |
| 415 | `unsupported_media_type` | 请求体接口的 `Content-Type` 不是 `application/json` |
| 429 | `account_locked` | 账号因连续密码失败被临时锁定（带 `retry_after`/`Retry-After`） |
| 429 | `rate_limited` | 客户端 IP 因失败次数过多被临时封禁（带 `retry_after`/`Retry-After`） |
| 429 | `too_many_attempts` | 单个 MFA challenge 的错误次数耗尽；需重新登录（无 `retry_after`） |
| 409 | `session_ended` | 终端会话已结束（`POST /suspend`、`/resume` 或 WebSocket 握手） |
| 409 | `session_active` | 删除终端会话时该会话仍处于运行中/已挂起；需先结束 |
| 409 | `too_many_sessions` | 运行中 + 已挂起的终端会话达到 `DUNLIN_TERMINAL_MAX_SESSIONS` |
| 409 | `host_key_unverified` | 创建终端会话时目标（或跳板机）主机密钥尚未固定。已保存主机：先用 `POST /hosts/{id}/test` 取得 pending token 并确认；快速连接（`/terminal/sessions/quick`）：错误体直接带 `host_key` 与 `pending_token`，调用 `POST /known-hosts/trust` 后重试创建 |
| 409 | `host_key_mismatch` | 创建终端会话时目标（或跳板机）主机密钥与已固定指纹不一致；连接被拒绝。快速连接错误体带 `host_key` 与 `expected`（无 token），不能用 trust 覆盖，需先删除旧固定记录 |
| 409 | `credential_missing` | 创建终端会话时主机缺少所需 `auth_type` 的凭据（包括快速连接未提供 `password` / `private_key`） |
| 502 | `auth_failed` | 创建终端会话时 SSH 服务器拒绝凭据 |
| 502 | `connection_failed` | 创建终端会话时 TCP/代理/跳板机/握手失败、超时或无法启动 shell |
| 502 | `credential_unreadable` / `private_key_invalid` / `private_key_passphrase_required` | 创建终端会话时已存凭据无法解密或私钥异常 |
| 503 | `server_shutting_down` | 服务正在优雅退出：拒绝创建终端会话与 WebSocket 握手 |
| 400 | `validation_error` | SFTP：路径/名称/模式非法（含控制字符、非法 UTF-8、过长的路径或名称、非法 `overwrite`、非法范围参数组合等） |
| 403 | `permission_denied` | SFTP：远端 SFTP 服务器拒绝权限（读/写/列目录等） |
| 404 | `no_such_file` | SFTP：远端路径不存在（主机不存在仍是 `not_found`） |
| 409 | `file_exists` | SFTP：目标已存在（mkdir/rename/copy/move/upload 未允许覆盖） |
| 409 | `is_directory` | SFTP：对目录使用了仅支持文件的操作（单文件下载、预览、上传到目录） |
| 409 | `not_directory` | SFTP：路径或父路径不是目录（列目录、上传父路径等） |
| 409 | `directory_not_empty` | SFTP：删除非空目录但未启用递归 |
| 400 | `recursive_required` | SFTP：复制/删除目录需要 `recursive=true` |
| 400 | `path_not_allowed` | SFTP：拒绝的行为（删除/重命名/复制/移动/zip/下载根目录 `/`；zip 不安全的条目名） |
| 413 | `file_too_large` | SFTP：上传/下载/zip 总大小/预览超过 `DUNLIN_SFTP_*` 限制 |
| 422 | `too_many_files` | SFTP：zip 条目数超过 `DUNLIN_SFTP_ZIP_MAX_FILES` |
| 422 | `not_previewable` | SFTP：该类型不支持内联预览（HTML/SVG/二进制等） |
| 422 | `not_supported` | SFTP：远端服务器不支持该 SFTP 扩展（例如覆盖上传缺少 `posix-rename@openssh.com`） |
| 429 | `too_many_sftp_requests` | SFTP：并发 SFTP 请求达到 `DUNLIN_SFTP_MAX_CONCURRENT`；响应带 `Retry-After: 1`，客户端可重试 |
| 504 | `sftp_timeout` | SFTP：请求在 `DUNLIN_SFTP_OP_TIMEOUT`/`DUNLIN_SFTP_TRANSFER_TIMEOUT` 内未完成，或客户端取消 |
| 502 | SFTP 主机连接类错误 | `auth_failed`、`connection_failed`、`credential_unreadable`、`private_key_invalid`、`private_key_passphrase_required`、`remote_failure`、`remote_io_error`（映射与终端会话一致） |
| 409 | SFTP 主机密钥/凭据类错误 | `host_key_unverified`（含 `host_key` 与 `pending_token`）、`host_key_mismatch`（含 `host_key` 与 `expected`，无 `pending_token`）、`credential_missing` |
| 401 | `invalid_api_key` | Agent API：缺少/格式错误/未知/已吊销的 Bearer API Key（响应带 `WWW-Authenticate: Bearer`） |
| 403 | `permission_denied` | Agent API：Key 有效但缺少该端点所需权限；响应 `error.required_permissions` 列出缺失权限 |
| 403 | `cookie_not_allowed` | 用管理会话 Cookie（或 Cookie+Bearer 同时）调用 Agent API |
| 403 | `origin_not_allowed` | Agent API 请求带 `Origin`（浏览器发起）被拒绝 |
| 409 | `api_key_name_taken` | 活动 API Key 名称已存在 |
| 409 | `api_key_revoked` | 尝试修改已吊销的 API Key |
| 409 | `api_key_limit_reached` | 活动 API Key 达到上限（默认 50） |
| 502 | `command_failed` | Agent 一次性命令无法在主机上启动/等待（非连接层错误） |
| 408 | `command_canceled` | Agent 一次性命令因请求取消而中止（客户端断开） |
| 500 | `internal_error` | 未预期内部错误（不泄露细节；查日志 `request_id`） |

## 4. 限速与锁定语义

| 机制 | 默认阈值 | 解除 | 响应 |
| --- | --- | --- | --- |
| 账号锁定 | 管理员连续密码失败 5 次（`DUNLIN_LOGIN_MAX_ATTEMPTS`，统计窗口 = `DUNLIN_LOGIN_LOCK_DURATION`） | 到期自动解除（默认 15m）；或 `DUNLIN_UNLOCK_ON_START=true` 重启 | 触发锁定的那次失败与锁定期间都返回 `429 account_locked` |
| IP 封禁 | 同一 IP 在 `DUNLIN_LOGIN_IP_WINDOW`（默认 15m）内失败 20 次（`DUNLIN_LOGIN_IP_MAX_FAILURES`） | 到期自动解除（默认 15m）；重启清空 | `429 rate_limited` |
| MFA challenge | 5 分钟有效；同一 challenge 错误 5 次 | challenge 销毁；重新密码登录 | 第 5 次 `429 too_many_attempts`，之后 `401 mfa_challenge_invalid` |

- “失败”计入 IP 次数：密码错误、TOTP/恢复码错误、改密/TOTP 重认证的当前密码错误。成功登录（含 MFA 完成）
  后该 IP 的失败计数清零。
- 账号锁定只由管理员账号的**密码错误**触发，不由 TOTP/恢复码错误触发。
- 锁定期间即使密码正确也返回 `429 account_locked`，不设置 Cookie。
- 账号锁定后的再次请求、以及被 IP 封禁直接拦截的请求，**不再**写入审计（避免刷日志/审计表）；触发锁定的那次失败会
  在审计 `details` 中标记 `account_locked: true`。
- 达到 IP 上限的那次请求仍返回凭据错误（`401`），下一次请求开始返回 `429 rate_limited`。
- `Retry-After` 与 body 的 `retry_after` 为建议等待秒数（向上取整，最小 1）。
- 不存在的用户名同样消耗 IP 失败次数（并执行等时延的 Argon2id dummy 校验），但不会触发账号锁定。
- 所有阈值仅通过环境变量配置且全部自动过期，不存在永久封禁。

## 5. 接口

### 5.0 前端页面与静态资源（非 API，供参考）

Go 服务把构建后的 React 单页应用嵌入二进制并同源提供；行为如下（详见 `backend/README.md` 与
`docs/deployment.md`）：

| 请求 | 响应 |
| --- | --- |
| `GET /`、`GET /login`、`GET /setup`、`GET /hosts/1/terminal`、`GET /servers` 等前端路径（含尾斜杠） | `200 text/html; charset=utf-8`，返回 `index.html`；`Cache-Control: no-store` |
| `GET /assets/*`、`GET /fonts/*`、`GET /theme-init.js`、`GET /mark.svg` | 对应静态文件及正确 Content-Type（`text/javascript`、`text/css`、`font/woff2`、`image/svg+xml` 等） |
| 不存在的资产（`/assets/*`、`/fonts/*`、任何带扩展名的路径）或目录路径 | `404` JSON `{"error":{"code":"not_found",...}}`，**不会**回退到 `index.html` |
| 非 GET/HEAD 的前端路径 | `405` JSON `{"error":{"code":"method_not_allowed",...}}`，`Allow: GET, HEAD` |
| 未匹配的 `/api/...`（任意方法） | `404` JSON `not_found`（与既有约定一致） |
| 已知 API 路径的错误方法 | `404` JSON `not_found`（沿用既有约定，不是 405） |
| `/healthz` | 见 5.1；非 GET 仍为 JSON 404 |

静态缓存：`/assets/*` → `public, max-age=31536000, immutable`（内容哈希文件名）；`/fonts/*` →
`public, max-age=86400`；`theme-init.js`、`mark.svg` → `no-cache`；`index.html` 与全部 API/错误响应 →
`no-store`。所有响应（含静态与 404）保留 CSP、`X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、
`Referrer-Policy`、`Permissions-Policy`、CORP/COOP 与 HTTPS 下的 HSTS；CSP 不包含 `unsafe-inline`/`unsafe-eval`。

目录请求不会列出文件；`..` 路径段、点文件与反斜杠/NUL 一律拒绝。前端为客户端路由（history API），
服务端对未知的非资产前端路径统一返回 `index.html`，由前端路由显示页面或 404 视图。

### 5.1 `GET /healthz`

- 鉴权：无。不写访问日志。
- 200 `{"status":"ok"}`；数据库 `Ping` 失败（2 秒超时）时 503 `{"status":"unavailable"}`。

### 5.2 `GET /api/v1/auth/status`

- 鉴权：无。
- 200：

  ```json
  {"initialized": false, "setup_token_required": false}
  ```

  `initialized` 表示管理员是否已创建；`setup_token_required` 表示部署是否设置了 `DUNLIN_SETUP_TOKEN`。

### 5.3 `POST /api/v1/auth/setup` — 首次初始化管理员

- 鉴权：未初始化时无需登录；**只允许一次**。若请求带有效会话 Cookie，还需 CSRF token。
- 请求头：`Content-Type: application/json`；若配置了 `DUNLIN_SETUP_TOKEN`，必须带 `X-Setup-Token: <token>`。
- 请求体：

  ```json
  {"username":"admin","password":"replace-with-a-long-password"}
  ```

  - `username`：去除首尾空白后 3–32 个字符，仅 `A-Z a-z 0-9 . _ -`。
  - `password`：12–256 个字符（按 Unicode 码点计，且不超过 1024 字节）；不裁剪空格。
- 201（同时 `Set-Cookie: dunlin_session=...`）：

  ```json
  {
    "user":{"id":1,"username":"admin","totp_enabled":false,
            "created_at":"2026-03-01T12:00:00Z","password_changed_at":"2026-03-01T12:00:00Z"},
    "csrf_token":"<43-char base64url>",
    "session":{"id":"<32-hex>","created_at":"2026-03-01T12:00:00Z","expires_at":"2026-03-08T12:00:00Z"}
  }
  ```

- 成功后自动登录（后续不安全请求需带 `csrf_token`）。
- 错误：400 `validation_error` / `invalid_request`；403 `setup_token_required` / `invalid_setup_token`；
  409 `already_initialized`；413；415。
- 并发安全：两个并发 setup 只有一个成功，另一个得到 409。

### 5.4 `POST /api/v1/auth/login` — 密码登录

- 鉴权：无（若带有效会话 Cookie，仍需 CSRF token）。
- 请求体：`{"username":"admin","password":"..."}`。`username` 去除首尾空白；空值返回 400 `validation_error`。
- 响应（TOTP 未启用）：200 + `Set-Cookie`，并返回：

  ```json
  {
    "mfa_required": false,
    "user":{"id":1,"username":"admin","totp_enabled":false,"created_at":"...","password_changed_at":"..."},
    "csrf_token":"<43-char base64url>",
    "session":{"id":"<32-hex>","created_at":"...","expires_at":"..."}
  }
  ```

- 响应（TOTP 已启用）：200，**不设置 Cookie**，不返回 user/csrf/session：

  ```json
  {"mfa_required": true, "challenge_token":"<43-char base64url>", "challenge_expires_at":"2026-03-01T12:05:00Z"}
  ```

  需在 5 分钟内用 `POST /auth/login/totp` 完成第二步。
- 错误：400 `validation_error`；401 `invalid_credentials`；429 `account_locked`（第 5 次失败或锁定期间）；
  429 `rate_limited`（IP 封禁）；413/415。
- 失败响应不设置 Cookie；不存在的用户名与错误密码返回相同错误。

### 5.5 `POST /api/v1/auth/login/totp` — 完成 MFA

- 鉴权：凭 `challenge_token`。
- 请求体：

  ```json
  {"challenge_token":"<from /auth/login>","code":"123456"}
  ```

  `code` 可以是 6 位 TOTP 码，也可以是一个恢复码（16 位字母数字；不区分大小写，可带/不带 `-` 与空格，
  例如 `abcd-efgh-jklm-npqr` 或 `ABCDEFGHJKLMNPQR`）。
- 200（+ `Set-Cookie`）：与 5.4 的非 MFA 成功响应相同（`mfa_required:false`、`user`、`csrf_token`、`session`）。
- 错误：400 `validation_error`；401 `invalid_code`（码错误、已使用或重放；challenge 仍可继续尝试）；
  401 `mfa_challenge_invalid`（challenge 不存在/过期/已用/已销毁）；429 `too_many_attempts`
  （本次 challenge 第 5 次错误，challenge 已销毁）；429 `rate_limited`（IP 封禁）；413/415。
- challenge 为一次性：成功后立即失效。TOTP 码在对应时间步内只能使用一次（服务端记录最近使用的 step）。

### 5.6 `POST /api/v1/auth/logout`

- 鉴权：无需请求体。若带有效会话 Cookie，必须带 `X-CSRF-Token`。
- 成功：204，`Set-Cookie` 清除会话 Cookie；若有有效会话，则撤销当前会话并写一条 `auth.logout` 审计。
- 无有效会话（无 Cookie 或 Cookie 已失效）：同样返回 204 并清除 Cookie；不写审计；不需要 CSRF token。
- 需要 CSRF 但缺失/错误：403 `csrf_failed`，会话**不会**被撤销。

### 5.7 `GET /api/v1/auth/me`

- 鉴权：仅接受会话 Cookie（尚不支持 API Key 或 `Authorization` 头）。
- 200：

  ```json
  {
    "user":{"id":1,"username":"admin","totp_enabled":true,"created_at":"...","password_changed_at":"..."},
    "csrf_token":"<43-char base64url>",
    "session":{"id":"<32-hex>","created_at":"...","last_seen_at":"...","expires_at":"..."}
  }
  ```

- 401 `unauthenticated`（无/无效/过期/已撤销会话）。

### 5.8 `POST /api/v1/auth/password` — 修改密码

- 鉴权：会话 Cookie + `X-CSRF-Token`。
- 请求体：`{"current_password":"...","new_password":"..."}`；`new_password` 规则同 setup（12–256 字符）。
- 200：`{"sessions_revoked": 2}`（除当前会话外被撤销的会话数）。
- 成功后：当前会话保留；其它会话全部撤销；未完成的 MFA challenge 全部作废；密码失败计数清零。
- 错误：400 `validation_error`（含新密码不合规）；400 `invalid_current_password`；401 `unauthenticated`；
  403 `csrf_failed`；429 `rate_limited`；413/415。
- 当前密码错误会写 `auth.password.change` 失败审计（`reason: invalid_current_password`），但不会撤销任何会话；
  格式校验失败与 IP 限流拦截不写审计。

### 5.9 `GET /api/v1/auth/sessions` — 活跃会话列表

- 鉴权：会话 Cookie。
- 200：

  ```json
  {"sessions":[
    {"id":"<32-hex>","created_at":"...","last_seen_at":"...","expires_at":"...",
     "ip":"203.0.113.9","user_agent":"Mozilla/5.0 ...","current":true}
  ]}
  ```

  只返回未撤销且未过期的会话，按 `last_seen_at` 倒序（其次创建时间、id）。`current` 标记本次请求使用的会话。
  `ip` 为客户端 IP（受 `DUNLIN_TRUSTED_PROXIES` 影响）；`user_agent` 截断到 512 字符。

### 5.10 `DELETE /api/v1/auth/sessions/{id}` — 撤销会话

- 鉴权：会话 Cookie + `X-CSRF-Token`。
- 成功：204。撤销指定会话；若撤销的是当前会话，同时清除 Cookie（响应带 `Set-Cookie` 清除头），
  之后本客户端即未登录。写 `session.revoked` 审计（`details.current` 表示是否当前会话）。
- 404 `not_found`：id 不存在、不属于该用户或已撤销。
- 其它：401 `unauthenticated`；403 `csrf_failed`。

### 5.11 `POST /api/v1/auth/totp/setup` — 开始绑定 TOTP

- 鉴权：会话 Cookie + `X-CSRF-Token`；需要当前密码重认证。
- 请求体：`{"password":"..."}`。
- 200：

  ```json
  {
    "secret":"<base32, 32 chars, unpadded>",
    "otpauth_url":"otpauth://totp/Dunlin:admin?algorithm=SHA1&digits=6&issuer=Dunlin&period=30&secret=...",
    "issuer":"Dunlin",
    "account":"admin"
  }
  ```

  `secret` 仅在此响应中出现一次；请让用户录入验证器，不要记录到日志/持久化明文。数据库中存的是 AES-256-GCM 密文。
  此时 TOTP **尚未启用**；重复调用 setup 会生成新的 pending secret 并替换旧的（旧 secret 对应的码将无法用于 enable）。
- 错误：400 `validation_error`（缺 password）；400 `invalid_current_password`；409 `totp_already_enabled`；
  401 `unauthenticated`；403 `csrf_failed`；429 `rate_limited`；413/415。
- 审计：成功 `auth.totp.setup`；密码错误 `auth.totp.setup` failure（`reason: invalid_password`）。

### 5.12 `POST /api/v1/auth/totp/enable` — 验证并启用 TOTP

- 鉴权：会话 Cookie + `X-CSRF-Token`；需要当前密码。
- 请求体：`{"password":"...","code":"123456"}`；`code` 必须是由 pending secret 生成的当前 6 位 TOTP 码
  （不接受恢复码）。
- 200：

  ```json
  {"recovery_codes":["ABCD-EFGH-JKLM-NPQR","..."],"recovery_codes_remaining":10}
  ```

  恢复码只在此响应中返回一次；数据库仅存 SHA-256 哈希。成功时原子启用 TOTP、记录当前时间步、替换全部恢复码。
- 错误：400 `validation_error`；400 `invalid_current_password`；401 `invalid_code`；409 `totp_already_enabled` /
  `totp_not_setup`；429 `rate_limited`；413/415。
- 审计：成功 `auth.totp.enable`（`details.recovery_codes_generated: 10`）；失败 `reason: invalid_password` 或
  `invalid_code`。

### 5.13 `POST /api/v1/auth/totp/disable` — 关闭 TOTP

- 鉴权：会话 Cookie + `X-CSRF-Token`；需要当前密码。
- 请求体：`{"password":"...","code":"..."}`；`code` 可以是当前 TOTP 码，也可以是一个恢复码。
- 成功：204。删除 TOTP secret、最近 step、全部恢复码，并作废未完成的 MFA challenge；后续登录不再要求第二步。
- 错误：400 `validation_error`；400 `invalid_current_password`；401 `invalid_code`；409 `totp_not_enabled`；
  429 `rate_limited`；413/415。
- 审计：成功 `auth.totp.disable`（`details.method: totp|recovery_code`）；失败 `reason: invalid_password|invalid_code`。

### 5.14 `GET /api/v1/audit-logs` — 查询审计日志

- 鉴权：会话 Cookie。
- 查询参数（均可选）：
  - `limit`：1–200，默认 50；
  - `before`：正整数，只返回 `id < before` 的条目（翻页游标）；
  - `action`：精确匹配，如 `auth.login`（最长 128 字符）；
  - `outcome`：`success` 或 `failure`；
  - `since` / `until`：RFC 3339 时间戳（如 `2026-03-01T12:00:00Z`）；`since` 含、`until` 不含；`since` 必须早于 `until`。
- 200：

  ```json
  {
    "items":[
      {
        "id":42,
        "created_at":"2026-03-01T12:00:01Z",
        "actor_user_id":1,
        "actor_username":"admin",
        "action":"auth.login",
        "outcome":"success",
        "ip":"203.0.113.9",
        "user_agent":"Mozilla/5.0 ...",
        "target_type":"session",
        "target_id":"<32-hex>",
        "details":{"method":"password"},
        "request_id":"<32-hex>"
      }
    ],
    "next_before": 41
  }
  ```

  - 按 `id` 倒序（最新在前）。
  - `items` 总为数组（无结果时为 `[]`）。
  - `next_before`：当 `items` 数量等于 `limit` 时为最后一条的 `id`，否则为 `null`。持续以
    `before=<next_before>` 请求，直到返回空数组。
  - `actor_user_id` 可为 `null`（例如用户名不存在的失败登录）；失败登录的 `actor_username` 是尝试使用的用户名。
  - `details` 为对象；不同动作的字段见第 6 节。**审计详情不包含任何密码、TOTP secret、恢复码、会话令牌或 CSRF token。**
- 错误：400 `validation_error`（limit/before/outcome/since/until 非法，action 过长）；401 `unauthenticated`。

## 5A. 主机、凭据与 SSH 接口（BT2）

本组接口全部需要已登录会话；不安全方法还需要 `X-CSRF-Token`（见第 2 节）。请求体校验规则见第 1 节
（JSON-only、1 MiB、拒绝未知字段）。连接测试与快速连接是“结果型”接口：**连接本身的失败用 HTTP 200 与 `ok:false`
表达**（见 5A.6），请求层面的错误（未登录、校验失败、主机不存在等）仍用标准错误格式。

### 5A.1 主机对象与输入

主机响应对象（`Host`）：

```json
{
  "id": 1,
  "name": "NAS",
  "group_id": null,
  "sort_order": 0,
  "color": "#3b82f6",
  "icon": "server",
  "notes": "",
  "address": "192.168.1.10",
  "port": 22,
  "username": "admin",
  "term": "xterm-256color",
  "env": {"LANG": "en_US.UTF-8"},
  "auth_type": "password",
  "credential": {"password": true, "private_key": false, "passphrase": false},
  "jump_host_id": null,
  "proxy": {"type": "none", "host": "", "port": 0, "username": "", "has_password": false},
  "last_probe": {"ok": true, "latency_ms": 42, "checked_at": "2026-03-01T12:00:00Z"},
  "host_key": {
    "id": 3, "host_key": "192.168.1.10:22", "algorithm": "ssh-ed25519",
    "fingerprint_sha256": "SHA256:...", "public_key": "ssh-ed25519 AAAA...",
    "created_at": "2026-03-01T12:00:00Z", "updated_at": "2026-03-01T12:00:00Z"
  },
  "created_at": "2026-03-01T12:00:00Z",
  "updated_at": "2026-03-01T12:00:00Z"
}
```

- `credential` 只有三个布尔值（是否存在对应的只写凭据）；`proxy.has_password` 同理。**任何情况下都不返回凭据值。**
- `last_probe`：`null` 或 `{ok, latency_ms, error_code?, checked_at}`；`latency_ms` 仅在成功时为数字。
- `host_key`：`null` 或 `known_host` 对象（见 5A.5）；按该主机的 `address:port` 匹配。
- `env` 恒为对象（以明文存库，不要放密码/密钥）；`term` 默认 `xterm-256color`。

`POST /hosts` 与 `PUT /hosts/{id}` 使用同一份**完整**输入对象（字段省略时取默认值；`PUT` 是整份替换）：

| 字段 | 默认 / 约束 |
| --- | --- |
| `name` | 必填；1–100 字符；不允许控制字符；去首尾空白 |
| `address` | 必填；主机名或 IP（IPv6 可带/不带方括号）。主机名转小写并去掉末尾 `.`；IP 规范化（IPv6 压缩）；不允许内嵌端口、路径、空格 |
| `port` | 默认 22；1–65535 |
| `username` | 必填；1–64 字符；不允许空白/控制字符 |
| `term` | 默认 `xterm-256color`；1–64 字符；不允许空白/控制字符 |
| `env` | 默认 `{}`；键 `[A-Za-z_][A-Za-z0-9_]*`（≤64 字符），值 ≤1024 字符且不含 NUL；最多 64 项；编码后 ≤16 KiB |
| `group_id` | `null` 或已存在的分组 id；缺省为 `null` |
| `sort_order` | 整数，默认 0；列表按 `sort_order, id` 升序 |
| `color` | ≤32 字符；去首尾空白；不允许控制字符；由前端解释 |
| `icon` | ≤64 字符；去首尾空白；不允许控制字符；由前端解释 |
| `notes` | ≤4096 字符；不含 NUL；可含换行 |
| `auth_type` | `password`（默认）或 `private_key` |
| `jump_host_id` | `null` 或已存在的其它主机 id；链最多 5 跳且不能成环；与出站代理互斥 |
| `proxy_type` | `none`（默认）/ `socks5` / `http` |
| `proxy_host` / `proxy_port` | 代理类型非 `none` 时必填：主机名或 IP / 1–65535；类型为 `none` 时必须为空/0 |
| `proxy_username` | 可选；≤255 字节；不含控制字符 |

规则与语义：

- 设置 `jump_host_id` 时不能同时设置非 `none` 的代理；跳板机自身仍可配置自己的代理或跳板机（链）。
- 分组、跳板机 id 不存在 → `400 validation_error`；跳板机成环或超过 5 跳 → `400 validation_error`。
- 删除仍被其它主机用作跳板机的主机 → `409 host_in_use`；分组删除会将其主机置为未分组。
- `PUT` 会清空 `last_probe`；SSH 凭据不变（用凭据接口修改）。代理关闭（`proxy_type=none`）时会清除代理密码。
- 凭据与代理密码不能通过主机创建/更新接口设置。

### 5A.2 主机 CRUD

#### `GET /api/v1/hosts`
- 200 `{"hosts":[Host, ...]}`，按 `sort_order, id` 升序。空列表为 `[]`。
- 401 `unauthenticated`。

#### `POST /api/v1/hosts`
- 请求体：完整主机输入（5A.1）。成功 201 + `Host`（新主机尚无凭据，`credential` 全为 `false`，`last_probe`/`host_key` 为 `null`）。
- 错误：400 `validation_error` / `invalid_request`；401；403 `csrf_failed`；413；415。

#### `GET /api/v1/hosts/{id}`
- 200 `Host`；404 `not_found`（不存在或 id 非法）。

#### `PUT /api/v1/hosts/{id}` — 整份替换
- 请求体：完整主机输入；成功 200 + `Host`。保留已存 SSH 凭据；重置 `last_probe`；代理设为 `none` 时清除代理密码。
- 错误：400 `validation_error`；404 `not_found`；403；401。

#### `DELETE /api/v1/hosts/{id}`
- 成功 204。若该主机被其它主机用作跳板机：409 `host_in_use`（`message` 列出引用方）。
- 删除主机不会删除 `known_hosts` 中按其地址固定的密钥；也不会自动清理其它主机对它的引用（见上）。
- 错误：404 `not_found`；403。

### 5A.3 分组

分组对象：`{"id":1,"name":"Lab","sort_order":0,"created_at":"...","updated_at":"..."}`。

- `GET /api/v1/host-groups` → 200 `{"groups":[...]}`，按 `sort_order, id` 升序。
- `POST /api/v1/host-groups`，请求体 `{"name":"Lab","sort_order":0}`：`name` 去首尾空白后 1–64 字符、无控制字符；成功 201 + 分组对象；
  重名 → 409 `group_name_taken`；非法 → 400 `validation_error`。
- `PUT /api/v1/host-groups/{id}`：请求体同上，整份替换（改名/排序）；成功 200；重名 409；不存在 404。
- `DELETE /api/v1/host-groups/{id}`：成功 204；该分组下的主机变为未分组；不存在 404。

### 5A.4 凭据（只写）

#### `PUT /api/v1/hosts/{id}/credential`
- 请求体（按主机 `auth_type` 或显式 `auth_type` 二选一）：

  ```json
  {"auth_type":"password","password":"..."}
  ```
  或
  ```json
  {"auth_type":"private_key","private_key":"-----BEGIN OPENSSH PRIVATE KEY-----\n...","passphrase":"..."}
  ```

- `auth_type` 可选：省略时使用主机当前 `auth_type`；提供时与凭据一起原子生效。整份替换 SSH 凭据
  （另一类凭据会被清除）。
- `password`：1–1024 字节，不含 NUL。`private_key`：≤32 KiB；必须是 `golang.org/x/crypto/ssh` 可解析的
  PEM/OpenSSH RSA/ECDSA/Ed25519 私钥（DSA 不支持）；带口令私钥必须同时提供正确 `passphrase`；
  无口令私钥不能提供 `passphrase`。`passphrase`：≤1024 字节、不含 NUL。
- 不匹配的组合（`password` 与 `private_key`/`passphrase` 同时出现、类型与字段不一致）→ 400 `validation_error`；
  校验失败不会修改已存凭据。
- 成功 200 + 更新后的 `Host`（仅布尔标记变化；响应不含凭据）；设置凭据会重置 `last_probe`。
- 错误：400 `validation_error` / `invalid_request`；404 `not_found`；403；401。

#### `DELETE /api/v1/hosts/{id}/credential`
- 清除全部 SSH 凭据（`password`、`private_key`、`passphrase`）；`auth_type` 保持不变；成功 200 + 更新后的 `Host`；幂等。

#### `PUT /api/v1/hosts/{id}/proxy-credential`
- 请求体 `{"password":"..."}`；要求主机已配置代理（`proxy_type` 非 `none`），否则 400 `validation_error`；
  密码 1–1024 字节、不含 NUL。成功 200 + `Host`（`proxy.has_password:true`）；重置 `last_probe`。

#### `DELETE /api/v1/hosts/{id}/proxy-credential`
- 清除代理密码；成功 200 + `Host`（`proxy.has_password:false`）；幂等。

> 存储：AES-256-GCM，AAD 绑定 `dunlin:host:<id>:<field>:v1`；响应、审计与日志永远不会出现凭据明文。
> 修改代理地址/端口/用户名不会自动清除旧代理密码；关闭代理会自动清除。

### 5A.5 known_hosts

`known_hosts` 对象：

```json
{
  "id": 3,
  "host_key": "192.168.1.10:22",
  "algorithm": "ssh-ed25519",
  "fingerprint_sha256": "SHA256:...",
  "public_key": "ssh-ed25519 AAAA...",
  "created_at": "2026-03-01T12:00:00Z",
  "updated_at": "2026-03-01T12:00:00Z"
}
```

`host_key` 是规范化的 `host:port`（IPv6 加方括号，如 `[2001:db8::1]:22`）；`public_key` 为 authorized_keys
单行格式（无注释）；`fingerprint_sha256` 为 OpenSSH `SHA256:...` 指纹。所有响应均不含私密信息。

#### `GET /api/v1/known-hosts`
- 200 `{"known_hosts":[KnownHost, ...]}`，按 `host_key` 升序。

#### `POST /api/v1/known-hosts/trust` — 确认主机密钥
- 请求体：`{"token":"<pending_token>"}`（token 来自测试结果 5A.6）。
- token 由服务端在看到密钥时签发：HMAC-SHA256（密钥由主密钥派生），绑定 `host_key`、算法、公钥、指纹与
  过期时间（默认 10 分钟，`DUNLIN_HOST_KEY_PENDING_TTL`）；客户端不能伪造，且无需回传公钥。
- 成功 200：`{"known_host":KnownHost}`。若同 `host:port` 已固定相同指纹：幂等返回现有记录。
- 错误：400 `validation_error`（token 为空）；400 `host_key_token_invalid`（无效/过期）；
  409 `host_key_mismatch`（该 `host:port` 已固定了不同指纹；**不会覆盖**；需先 DELETE 再重新确认）；
  401；403；415。
- 需登录 + CSRF；不会触发网络连接。

#### `DELETE /api/v1/known-hosts/{id}`
- 忘记已固定的密钥；成功 204；不存在 404。之后该地址的连接/测试重新进入“未确认”状态。

### 5A.6 连接测试与快速连接

`TestResult`（`POST /hosts/{id}/test` 与 `POST /ssh/test` 的 200 响应）：

```json
{"ok": true, "latency_ms": 42, "server_version": "SSH-2.0-OpenSSH_9.6",
 "host_key": {"host_key":"192.168.1.10:22","algorithm":"ssh-ed25519",
              "fingerprint_sha256":"SHA256:...","public_key":"ssh-ed25519 AAAA...","trusted":true}}
```

失败时（仍为 HTTP 200）：

```json
{"ok": false, "code": "host_key_unverified",
 "message": "SSH host key for 192.168.1.10:22 is not trusted yet (fingerprint SHA256:...)",
 "host_key": {"host_key":"192.168.1.10:22","algorithm":"ssh-ed25519",
              "fingerprint_sha256":"SHA256:...","public_key":"ssh-ed25519 AAAA...","trusted":false},
 "pending_token": "<opaque token>"}
```

结果码（`code`）：

| `code` | 含义 | 附带字段 |
| --- | --- | --- |
| `host_key_unverified` | 该 `host:port` 尚无固定密钥；连接被拒绝，未发送凭据 | `host_key`（观测值，`trusted:false`）、`pending_token` |
| `host_key_mismatch` | 服务器密钥与已固定指纹不一致；连接被拒绝 | `host_key`（观测值，`trusted:false`）、`expected`（已固定值，`trusted:true`）；**无** `pending_token` |
| `credential_missing` | 主机所需 `auth_type` 没有对应凭据（或快速连接未提供） | — |
| `credential_unreadable` | 已存凭据无法解密（主密钥变更/数据损坏） | — |
| `private_key_invalid` | 已存私钥在连接时无法解析或口令错误（写入时已校验，通常仅数据异常时出现；快速连接的私钥错误在请求校验阶段返回 400 `validation_error`） | — |
| `private_key_passphrase_required` | 已存私钥已加密但未存口令（写入时已校验，通常仅数据异常时出现） | — |
| `auth_failed` | SSH 服务器拒绝凭据（密码/公钥/用户名），或跳板机认证失败 | — |
| `connection_failed` | TCP/代理/跳板机/握手失败、超时或已取消 | — |
| `internal_error` | 服务端内部错误（如 known_hosts 查询失败、无法签发 token） | — |

- 成功时 `ok:true`、`latency_ms`（建立 SSH 连接总耗时，整数毫秒，含代理/跳板机）、`server_version`、
  `host_key.trusted:true`；`code`/`message`/`pending_token`/`expected` 省略。
- 失败时的 `message` 是可读诊断（包含跳板机上下文、代理错误、超时等；可能包含主机地址/名称），不含任何凭据。
- 跳板机或目标的主机密钥未确认时，结果中的 `host_key.host_key` 指向**实际失败的那一跳**的 `host:port`，
  `pending_token` 也对应它；确认后重试即可。
- `trusted` 表示该 `host_key` 是否已固定（`host_key_mismatch` 时观测值必为 false，`expected` 必为 true）。

#### `POST /api/v1/hosts/{id}/test`
- 请求体：无（不需要 `Content-Type`）。需登录 + CSRF。
- 使用与终端/SFTP/监控相同的连接路径（凭据解密、代理、跳板机、known_hosts 校验）建立一次真实 SSH 连接，
  不打开会话，返回 `TestResult`。成功/失败都会把结果写入该主机的 `last_probe`
  （`ok`、`latency_ms`、`error_code`、`checked_at`）；失败时 `latency_ms` 为 `null`、`error_code` 为结果码。
- 404 `not_found`（主机不存在）；401；403。连接本身的任何失败都返回 200 + `ok:false`。
- 不写审计。

#### `POST /api/v1/ssh/test` — 快速连接（不保存）
- 请求体（`QuickInput`）：

  ```json
  {
    "address": "192.168.1.10", "port": 22, "username": "admin",
    "auth_type": "password", "password": "...",
    "jump_host_id": null,
    "proxy_type": "none", "proxy_host": "", "proxy_port": 0,
    "proxy_username": "", "proxy_password": ""
  }
  ```

  - 支持 `auth_type: "password"`（`password`）或 `"private_key"`（`private_key` + 可选 `passphrase`），规则同凭据写入。
  - `jump_host_id` 必须是**已保存**主机（其自身凭据/跳板机/代理从库中读取）；`proxy_*` 为本次连接的出站代理
    （可带 `proxy_password`，不保存）；`jump_host_id` 与代理互斥。
  - 目标地址、端口、用户名、认证信息的校验规则与主机输入一致。
- 200 + `TestResult`。不会创建或修改主机、凭据；`known_hosts` 的确认仍通过 `POST /known-hosts/trust` 完成。
- 错误：400 `validation_error` / `invalid_request`（地址/端口/用户名/凭据/代理/jump 不存在或组合非法）；
  401；403；413；415。连接失败同样以 200 + `ok:false` 返回。
- 本接口只验证连通性与主机密钥，不打开终端会话；需要不保存主机的真实终端时使用
  `POST /api/v1/terminal/sessions/quick`（5B.3），它使用同一 `QuickInput` 与同一 trust 流程。

### 5A.7 安全说明

- 所有主机、分组、凭据、known_hosts 接口都要求管理员会话；不安全方法还要求 CSRF token。
- 主机凭据/代理密码仅存在于请求体与服务端内存中的连接尝试期间；不写入响应、日志、审计或错误消息。
- 主机密钥**不会**自动信任：未固定 → `host_key_unverified` + pending token；指纹变化 → `host_key_mismatch`，
  即使持有旧的 pending token 也不能覆盖不同指纹。
- 连接测试/探测不写审计，避免探测噪声；主机、分组、凭据与 known_hosts 的变更写入审计（见第 6 节）。

## 5B. 终端会话与 WebSocket（BT3）

终端会话是**服务端持有的 SSH shell**：浏览器只是窗口，SSH 连接、PTY、VT 屏幕状态与回放缓冲都留在服务端。浏览器断开
自动挂起（SSH 不断），重连同一 `session id` 自动接回；也可通过会话列表手动挂起/恢复、重命名、结束与清理。

> 与第 2 节“登录会话（Cookie）”无关：本文中“终端会话/会话”指 `terminal_sessions`；登录会话用“登录会话”或 `session.id` 指代。

### 5B.1 生命周期与状态

| `state` | 含义 |
| --- | --- |
| `running` | SSH shell 存活且被持有；`attached` 表示当前是否有浏览器 WebSocket 接入（创建后、手动 `resume` 后可能暂时无接入） |
| `suspended` | SSH shell 仍存活但已挂起（浏览器断开自动挂起，或手动挂起）；仍可随时 attach 接回，attach 会自动恢复为 `running` |
| `ended` | SSH shell 已结束或服务已退出；记录保留在会话列表中，直到手动 `DELETE` 清理 |

- **同一终端会话同时只允许一个浏览器接入**（B10 不做）。新的 WebSocket 接入会接管旧连接：旧连接收到关闭码 `4001`，
  不改变会话状态。
- 已接入的浏览器连接**非服务端主动关闭**而断开（网络中断、关标签、心跳超时、慢消费者被丢弃）→ 会话自动挂起为
  `suspended`，`end_reason` 为空，SSH 保持不变；审计记录 `terminal.session.suspended` 与原因。
- 手动挂起（`POST /suspend`，原因 `manual`）或浏览器发送 `close action=suspend`（原因 `client_closed`）→ 断开当前接入并
  置为 `suspended`，SSH 保持不变。
- 新的 WebSocket 接入或 `POST /resume`（原因 `manual`）→ `suspended` 恢复为 `running`。
- 结束 SSH 的途径：`POST /end`、`DELETE` 之前的 `/end`、WebSocket `close action=end`、远端 shell 退出、SSH 连接断开/keepalive
  失败、服务优雅退出或服务重启清理。结束后 `state=ended`，`end_reason` 为：
  `user_requested`（API 或浏览器选择结束）、`shell_exited`（远端 shell 正常退出）、`connection_lost`（SSH 连接中断或
  keepalive 超时）、`server_shutdown`（优雅退出）、`server_restart`（上次进程异常退出后，启动时清理）。
- **不自动回收**：没有空闲超时或最长生命周期；运行中/已挂起的会话一直保留（受 `DUNLIN_TERMINAL_MAX_SESSIONS` 上限约束）。
  已结束记录同样保留，只能通过 `DELETE` 手动清理。
- **服务重启不恢复会话**：SSH 连接、VT 屏幕、回滚与回放都只在内存中。启动时任何仍为 `running`/`suspended` 的数据库记录会被
  改写为 `ended` + `end_reason=server_restart`；旧 `session id` 不会再出现在可接入列表中。
- 会话元数据（标题、主机快照、大小、状态、结束原因、时间戳）持久化在 SQLite（迁移 `0003_terminal_sessions.sql`）；
  迁移 `0006_terminal_quick_sessions.sql` 追加 `quick` 标记。**不持久化**终端输出、回放缓冲、VT 内容或任何凭据、
  私钥、口令、代理密码、pending token。

### 5B.2 会话对象（`Session`）

```json
{
  "id": "8f2a0c4b9d1e4f60a7b3c2d1e0f9a8b7",
  "title": "NAS",
  "host_id": 1,
  "host_name": "NAS",
  "address": "192.168.1.10",
  "port": 22,
  "username": "admin",
  "term": "xterm-256color",
  "cols": 80,
  "rows": 24,
  "state": "running",
  "end_reason": "",
  "attached": false,
  "ws_url": "/api/v1/terminal/sessions/8f2a0c4b9d1e4f60a7b3c2d1e0f9a8b7/ws",
  "created_at": "2026-03-01T12:00:00Z",
  "updated_at": "2026-03-01T12:00:05Z",
  "attached_at": null,
  "ended_at": null
}
```

- `id`：32 位十六进制随机串（16 随机字节）。
- `title`：默认取主机名，可通过 `PUT` 重命名（1–100 字符、去首尾空白、不允许控制字符）。
- `host_id`/`host_name`/`address`/`port`/`username`/`term`：创建时的主机快照；之后修改或删除主机**不会**影响已建立的会话
  （删除主机时 `host_id` 变为 `null`，其它字段保持）。`host_name`/`address` 不包含任何凭据。
- `quick`：可选布尔字段，仅在快速连接会话（`POST /terminal/sessions/quick`）的响应中为 `true`；已保存主机会话省略该字段
  （等价于 `false`），保持既有响应不变。快速连接会话同时满足 `host_id: null`；已保存主机的 `host_id` 因主机被删除而变为
  `null` 时 `quick` 仍省略。客户端可以直接用 `quick === true` 或 `host_id === null` 区分。
- 快速连接会话的 `host_name` 是 `user@address:port` 的可读标签（没有已保存主机名，不编造名称）；`title` 缺省取该标签，
  可重命名。
- `attached`：当前是否有浏览器 WebSocket 接入；`attached_at`：本次或最近一次接入的开始时间（未接入过为 `null`）。
- `end_reason` 仅在 `ended` 时非空；`ended_at` 仅在 `ended` 时非空。
- `ws_url` 恒为相对路径（不含凭据、不含查询串）；需配合会话 Cookie 与 `Origin` 使用。
- 响应、列表、审计与日志均不包含终端输出、回放内容、SSH 凭据或 WebSocket 帧内容。

### 5B.3 REST 接口

全部需要登录会话 Cookie；不安全方法还需要 `X-CSRF-Token`（见第 2 节）。错误使用统一错误格式。

#### `GET /api/v1/terminal/sessions`

- 可选查询参数 `state`：`running` / `suspended` / `ended`；其它值 → `400 validation_error`。省略返回全部。
- 200 `{"sessions":[Session, ...]}`：按状态排序（`running` → `suspended` → `ended`），同状态内 `created_at` 倒序，其次按 `id` 升序。
- 已结束记录会一直出现，直到被 `DELETE`。

#### `POST /api/v1/terminal/sessions` — 创建终端会话

- 请求体（`Content-Type: application/json`，拒绝未知字段）：

  ```json
  {"host_id": 1, "title": "NAS", "cols": 80, "rows": 24}
  ```

  - `host_id`：必填，已保存主机的 id。连接走统一 SSH 连接层 `hosts.DialHost`：解密凭据、代理、跳板机、逐跳 `known_hosts`
    校验；每个会话独立建立一条 SSH 连接。
  - `title`：可选；缺省/空取主机名；1–100 字符。
  - `cols` / `rows`：可选，默认 80 × 24，范围 1–1000；初始 PTY 大小。主机配置里的 `term` 与 `env` 会用于 PTY 与环境变量。
- 201 + `Session`（`state=running`、`attached=false`）。创建即分配 PTY 并启动 login shell；实际画面在 WebSocket 接入时
  通过回放 + 快照恢复。
- 错误：400 `validation_error` / `invalid_request` / `request_too_large` / `unsupported_media_type`；401 `unauthenticated`；
  403 `csrf_failed`；404 `not_found`（主机不存在）；409 `too_many_sessions`；409 `host_key_unverified` / `host_key_mismatch`
  / `credential_missing`（主机需要先测试并确认/修复——本接口不返回 `pending_token`，请用 `POST /hosts/{id}/test` 获取）；
  502 `auth_failed` / `connection_failed` / `credential_unreadable` / `private_key_invalid` / `private_key_passphrase_required`；
  503 `server_shutting_down`。
- 创建成功写审计 `terminal.session.created`；失败不写审计。
- 已保存主机会话不返回 pending token（见上）；终端快速连接见下一节。

#### `POST /api/v1/terminal/sessions/quick` — 创建快速连接终端会话（不保存主机）

- 请求体（`Content-Type: application/json`，拒绝未知字段；上限 1 MiB）。字段与 `POST /api/v1/ssh/test` 的 `QuickInput`
  相同，另加会话可选项：

  ```json
  {
    "address": "192.168.1.10", "port": 22, "username": "admin",
    "auth_type": "password", "password": "...",
    "jump_host_id": null,
    "proxy_type": "none", "proxy_host": "", "proxy_port": 0,
    "proxy_username": "", "proxy_password": "",
    "title": "", "term": "", "cols": 80, "rows": 24
  }
  ```

  - `address` / `port` / `username` / `auth_type` / 凭据 / `jump_host_id` / `proxy_*`：与 `/ssh/test` 使用同一套
    `hosts.QuickInput` 校验与统一连接层 `hosts.DialQuick`（目标、跳板链逐跳 `known_hosts` 校验、代理、凭据）；目标必须
    提供 `auth_type`（默认 `password`）所需凭据，否则 `credential_missing`。`jump_host_id` 必须引用已保存主机且与出站
    代理互斥，跳板链最多 5 跳，规则同主机输入。
  - `title`：可选，缺省/空为 `user@address:port` 标签；1–100 字符。
  - `term`：可选，缺省 `xterm-256color`；规则同主机 `term`（最多 64 字符、不含空白/控制字符）。
  - `cols` / `rows`：可选，默认 80 × 24，范围 1–1000。
  - **不保存**：不创建/修改 `hosts`、凭据或 `known_hosts`（除管理员显式 `trust` 外）；请求中的密码/私钥/口令/代理密码
    只用于本次连接，不写入会话行、审计、日志或任何响应；会话行 `host_id` 为 `null`、`quick=true`，只保存地址/端口/
    用户名/term 快照。快速连接没有已保存主机的 `env` 设置（不发送环境变量）。
- 成功 201 + `Session`（`state=running`、`attached=false`、`host_id=null`、`quick=true`）。与已保存主机一样立即分配 PTY
  并启动 login shell；实际画面在 WebSocket 接入时通过回放 + 快照恢复。之后所有会话操作（列表/详情/重命名/挂起/恢复/
  结束/删除、WebSocket 接入/回放/快照/心跳/keepalive/resize/背压/关闭码）与已保存主机会话完全相同。
- **主机密钥流程（首次确认 → 信任 → 重试）**：快速连接没有已保存主机可先测试，因此本接口在首次遇到未固定的
  `host:port`（目标或跳板机）时返回 `409 host_key_unverified`，错误体带观测到的 `host_key`（`host_key`、`algorithm`、
  `fingerprint_sha256`、`public_key`、`trusted:false`）与 `pending_token`，且**不创建会话/不写数据库**：

  ```json
  {"error":{"code":"host_key_unverified","message":"SSH host key for 192.168.1.10:22 is not trusted yet (fingerprint SHA256:...)",
   "host_key":{"host_key":"192.168.1.10:22","algorithm":"ssh-ed25519","fingerprint_sha256":"SHA256:...",
               "public_key":"ssh-ed25519 AAAA...","trusted":false},
   "pending_token":"<opaque token>"}}
  ```

  客户端展示指纹让管理员确认，调用 `POST /api/v1/known-hosts/trust`（`{"token":"<pending_token>"}`），然后**重试同一
  创建请求**即可成功。跳板机密钥未确认时 `host_key.host_key` 指向实际失败的那一跳，token 也对应它；逐跳确认后重试即可。
  指纹变化返回 `409 host_key_mismatch`，错误体带 `host_key`（观测值，`trusted:false`）与 `expected`（已固定值，
  `trusted:true`），**无** `pending_token`；不能用 trust 覆盖，需先 `DELETE /api/v1/known-hosts/{id}` 再重新确认。
  该流程与 `POST /api/v1/ssh/test` 完全一致：也可以先用 `/ssh/test` 走完 trust，再调用本接口创建。
- 错误：400 `validation_error`（地址/端口/用户名/term/标题/凭据/代理格式或组合非法）/ `invalid_request` /
  `request_too_large` / `unsupported_media_type`；401 `unauthenticated`；403 `csrf_failed` / `origin_not_allowed`；
  404 `not_found`（`jump_host_id` 不存在）；409 `too_many_sessions` / `host_key_unverified` / `host_key_mismatch` /
  `credential_missing`；502 `auth_failed` / `connection_failed` / `private_key_invalid` /
  `private_key_passphrase_required` / `credential_unreadable`；503 `server_shutting_down`。未认证、CSRF/Origin 与请求体
  限制与其他管理 API 一致。Agent API 不提供快速连接端点（仍只接受已保存主机的 `host_id`）。
- 创建成功写审计 `terminal.session.created`（与已保存主机同名动作），`details` 含 `host_id: null`、`quick: true`、
  `address`、`port`、`username`、`host_name`、`title` 等非秘密信息；**不记录**密码/私钥/口令/代理密码/pending token。
  失败（含主机密钥未确认/不匹配、校验失败、认证失败）不写审计。其余会话动作沿用既有审计动作与字段。
- 快速连接会话计入 `DUNLIN_TERMINAL_MAX_SESSIONS`；服务重启不恢复（沿用 `server_restart` 清理），已结束记录可删除。

#### `GET /api/v1/terminal/sessions/{id}`

- 200 + `Session`；404 `not_found`。

#### `PUT /api/v1/terminal/sessions/{id}` — 重命名

- 请求体 `{"title":"build logs"}`；`title` 去首尾空白后 1–100 字符、不允许控制字符，否则 400 `validation_error`。
- 200 + `Session`。运行中、已挂起与已结束的记录都可重命名；不影响 SSH 会话。成功写审计 `terminal.session.renamed`。
- 404 `not_found`；401；403。

#### `POST /api/v1/terminal/sessions/{id}/suspend` — 手动挂起

- 无请求体。断开会话当前的浏览器接入（若有；其 WebSocket 收到 `state` 事件与关闭码 `4000`），状态置为 `suspended`，
  SSH shell 保持运行。
- 200 + `Session`。已是 `suspended` 时幂等成功（仍为 200）；已结束 → 409 `session_ended`；不存在 → 404。
- 状态发生变化时写审计 `terminal.session.suspended`，`details.reason="manual"`。

#### `POST /api/v1/terminal/sessions/{id}/resume` — 手动恢复

- 无请求体。把 `suspended` 恢复为 `running`（无浏览器接入时 SSH 会话仍被持有，等待 attach；attach 时也会自动恢复）。
- 200 + `Session`；已是 `running` 时幂等成功；已结束 → 409 `session_ended`；不存在 → 404。
- 状态发生变化时写审计 `terminal.session.resumed`，`details.reason="manual"`。

#### `POST /api/v1/terminal/sessions/{id}/end` — 结束 SSH 会话

- 无请求体。结束 SSH shell（关闭 SSH 会话与连接，结束原因 `user_requested`）；已接入的浏览器收到 `ended` 事件与关闭码 `4003`。
- 200 + `Session`（`state=ended`、`end_reason=user_requested`）。已结束的会话幂等返回当前记录；不存在 → 404。
- 记录保留（列表仍可见），需用 `DELETE` 清理。结束写审计 `terminal.session.ended`。

#### `DELETE /api/v1/terminal/sessions/{id}` — 手动清理已结束记录

- 成功 204；仅允许删除 `ended` 记录。运行中/已挂起 → 409 `session_active`（请先 `POST /end`）；不存在 → 404。
- 成功写审计 `terminal.session.deleted`。

#### `GET /api/v1/terminal/sessions/{id}/ws` — 终端 WebSocket

升级前检查（失败时返回标准 JSON 错误，不升级）：

1. 登录会话 Cookie 有效，否则 401 `unauthenticated`（会话 Cookie 失效/被撤销时同样；不使用 query 参数或其它凭据）。
2. `Origin` 必须存在且等于部署源（`DUNLIN_PUBLIC_URL`，未设置时按 `Host` + 协议推导），否则 403 `origin_not_allowed`；
   与其它不安全接口不同，**缺失 `Origin` 也拒绝**（浏览器 WebSocket 握手总会发送 `Origin`）。不使用 CSRF token。
3. 请求必须是 WebSocket 升级请求（`Connection: Upgrade` + `Upgrade: websocket`），否则 400 `invalid_request`。
4. 会话必须存在（否则 404 `not_found`）且未结束（否则 409 `session_ended`）；服务正在退出时 503 `server_shutting_down`。

升级成功即建立连接（`attached=true`，会话变为 `running`；若原为 `suspended` 则自动恢复并写 `resumed` 审计）。若恰好在
升级与接入之间会话结束，连接会收到 `ended` 事件并以 `4003` 关闭。

### 5B.4 WebSocket 协议

- 无子协议（不协商 `Sec-WebSocket-Protocol`）；不使用压缩。
- **文本帧**：JSON 控制事件（UTF-8）。**二进制帧**：终端数据。服务端→客户端二进制帧首字节为标签：

  | 标签 | 含义 |
  | --- | --- |
  | `0x01` | 回放数据（`replay`）：来自会话回放环形缓冲的原始终端输出字节，按时间从旧到新，可能分成多帧 |
  | `0x02` | 快照（`snapshot`）：一帧 ANSI 重绘负载，用于在客户端复现服务端 VT 屏幕（屏幕模式、清屏、带样式的行、光标位置/可见性） |
  | `0x03` | 实时输出（`output`）：接管后新产生的原始终端输出字节 |

  客户端→服务端二进制帧就是原始终端输入（键盘、粘贴、鼠标转义序列等），直接转发到 SSH PTY（单帧上限 1 MiB）。
  服务端→客户端帧没有固定大小上限：回放按 64 KiB 分块，实时输出按一次 SSH 读取（通常 ≤32 KiB）成帧，快照为一整屏 ANSI
  文本。**客户端不要使用很小的 WebSocket 读取上限**：部分库默认 32 KiB（如 `github.com/coder/websocket` 的
  `SetReadLimit` 默认值），会拒绝合法的 32 KiB+1 实时输出帧；建议至少 1 MiB（终端输出内容本身无上限，但单帧有界）。

#### 服务端 → 客户端（文本事件）

连接建立后的第一帧总是 `hello`（文本），随后按顺序发送：0 个或多个 `0x01` 回放帧、恰好一个 `0x02` 快照帧，之后是
`0x03` 实时输出帧（实时输出排在回放/快照之后，不会插队）。`hello` 与回放/快照在同一临界区内生成，因此三者反映同一
时刻的会话状态；`hello` 之后的实时输出不会与快照重复。

```json
{
  "type": "hello",
  "protocol": 1,
  "session": { "id": "...", "state": "running", "attached": true, "cols": 80, "rows": 24, "...": "..." },
  "heartbeat_interval_ms": 15000,
  "heartbeat_timeout_ms": 45000,
  "replay_bytes": 2048,
  "replay_truncated": false,
  "snapshot": {
    "cols": 80, "rows": 24, "alternate_screen": false,
    "cursor_hidden": false, "cursor_x": 5, "cursor_y": 12,
    "title": "user@host: ~"
  }
}
```

- `protocol`：协议版本，当前为 `1`。
- `session`：接入瞬间的 `Session`（`state=running`、`attached=true`）。
- `heartbeat_interval_ms` / `heartbeat_timeout_ms`：本次连接使用的心跳参数。
- `replay_bytes`：随后 `0x01` 帧的字节总数；`replay_truncated=true` 表示更早的输出已因回放上限（`DUNLIN_TERMINAL_REPLAY_BYTES`）
  被丢弃。客户端应先消费回放字节，再应用 `0x02` 快照（快照以 `\x1b[2J` 清可见屏而不是清回滚，因此回放内容仍留在客户端
  回滚缓冲中）。
- `snapshot`：`0x02` 帧的元数据（尺寸、是否处于备用屏幕、光标位置/可见性、远程终端标题）；`title` 取远程 OSC 标题，
  没有时回落到会话标题。

其余文本事件：

| `type` | 字段 | 何时发送 |
| --- | --- | --- |
| `ping` | `ts`（毫秒时间戳） | 应用层心跳，每 `heartbeat_interval_ms` 发送一次 |
| `pong` | `ts` | 对客户端 `ping` 的回应（原样回显 `ts`） |
| `title` | `title` | 远端 shell 通过 OSC 设置/修改窗口标题时 |
| `state` | `state`、`reason` | 在服务端主动挂起前：`state=suspended`，`reason=manual` 或 `client_closed` |
| `ended` | `reason` | 会话结束前：`user_requested` / `shell_exited` / `connection_lost` / `server_shutdown` |
| `error` | `code`、`message` | 协议错误；`code` 为 `invalid_message` / `invalid_resize` / `invalid_action`。`invalid_message`/`invalid_action` 之后连接以 `1008` 关闭；`invalid_resize` 只报错不关闭 |

#### 客户端 → 服务端（文本事件）

| `type` | 字段 | 说明 |
| --- | --- | --- |
| `ping` | `ts`（可选数字） | 服务端回复 `pong`（回显 `ts`）；任何收到的事件都会重置心跳计时 |
| `pong` | `ts`（可选数字） | 回应服务端 `ping`；重置心跳计时 |
| `resize` | `cols`、`rows`（1–1000） | 调整 PTY（SSH `window-change`）与服务端 VT 尺寸；持久化到会话记录。越界返回 `error`（`invalid_resize`）且忽略 |
| `close` | `action`: `suspend` \| `end` | 关闭标签时的选择（B8）：`suspend` = 断开接入并挂起，SSH 保持，关闭码 `4000`、`state` 事件 `reason=client_closed`；`end` = 结束 SSH（`user_requested`），`ended` 事件，关闭码 `4003` |

未识别类型、未知字段、非法 JSON 都视为协议错误：发送 `error`（`invalid_message`）后以 `1008` 关闭；该连接断开按普通断开
处理，会话自动挂起。文本事件不使用二进制；终端输入必须用二进制帧发送。

#### 心跳与 keepalive

- **应用层心跳（WebSocket）**：服务端每 `DUNLIN_TERMINAL_HEARTBEAT_INTERVAL`（默认 15s）发送 JSON `ping`。客户端必须至少每
  `DUNLIN_TERMINAL_HEARTBEAT_TIMEOUT`（默认 45s）发送任意一条消息（通常回应 `pong`）；超时后服务端以关闭码 `4002`
  （`heartbeat_timeout`）断开并自动挂起会话。心跳用于穿透会切断空闲连接的中间层。
- **SSH keepalive**：每个存活会话（无论是否已接入、是否挂起）每 `DUNLIN_TERMINAL_SSH_KEEPALIVE_INTERVAL`（默认 15s）向 SSH
  服务器发送 `keepalive@openssh.com` 全局请求（`want_reply`）。收到任何回复即视为存活；`DUNLIN_TERMINAL_SSH_KEEPALIVE_TIMEOUT`
  （默认 45s）内无回复或请求出错 → 关闭 SSH 连接，会话以 `ended` + `end_reason=connection_lost` 结束，已接入的浏览器收到
  `ended` 与关闭码 `4003`。

#### 流控与背压

- 每个浏览器接入有一个按字节计的上限队列（`DUNLIN_TERMINAL_OUTPUT_BUFFER_BYTES`，默认 256 KiB）。SSH 输出先写入服务端
  VT 模拟器与回放环形缓冲，然后进入接入队列；**对已接入的浏览器不会静默丢弃输出**（`hello` 与回放阶段以及随后实时输出
  均按序入队）。
- 浏览器读取过慢 → 队列写满 → SSH 读取协程阻塞（SSH 通道窗口随之关闭，远端 shell 被内核/SSH 流控阻塞，形成端到端背压）。
  若队列持续写满超过宽限期（内部 5 秒），服务端丢弃该接入（关闭码 `4002`，`reason=slow_consumer`）并自动挂起会话；
  SSH 会话继续运行，输出继续进入回放缓冲与 VT 屏幕，重新接入时可恢复。
- 回放缓冲上限 `DUNLIN_TERMINAL_REPLAY_BYTES`（默认 2 MiB），VT 回滚行数上限 `DUNLIN_TERMINAL_SCROLLBACK_LINES`（默认 5000 行）。
  超出时丢弃最旧的输出/行；**快照始终反映当前可见屏幕**，不会因回放被截断而失真。
- 单帧写入有超时（内部 10 秒）；写入失败关闭连接并按普通断开挂起会话。

#### 关闭码

| 关闭码 | 含义 | 浏览器建议动作 |
| --- | --- | --- |
| `1000` | 正常关闭（库发起） | 按需重连 |
| `1008` | 协议错误（`error` 事件之后） | 不自动重连，提示用户 |
| `4000` | 已挂起（手动挂起或 `close action=suspend`） | 不自动重连；会话保留在列表中 |
| `4001` | 被同一会话的新连接接管（B10：不支持多标签同看） | 不自动重连 |
| `4002` | 心跳超时或慢消费者被丢弃 | 可指数退避重连并重新接回同一 `session id` |
| `4003` | 会话已结束（`ended` 事件含 `reason`） | 不自动重连；读取会话状态 |
| `4004` | 服务端优雅退出（关闭前有 `ended` + `reason=server_shutdown`） | 不自动重连；重启后旧会话不可恢复 |

#### 自动重连与状态提示建议（B7，客户端职责）

1. 保存 `session id` 与 `ws_url`；非正常关闭（网络错误、`1006`、`4002`）时按指数退避重连同一 `ws_url`。
2. 握手返回 409 `session_ended` / 404 → 会话已不可用，停止重连；503 `server_shutting_down` → 停止并提示服务重启。
3. 每次重连成功都重新收到 `hello` + 回放 + 快照，无需客户端自行缓存屏幕；`hello.session.state` 与 `attached` 可用于展示
   “已挂起/已接回”状态（例如 “Session rejoined / browser away … / scrollback restored” 条带）。
4. `4000`/`4001`/`4003`/`4004` 后不要自动重连；`ended` 事件的 `reason` 可用于提示结束原因。

### 5B.5 关闭标签、会话列表与清理

- **关闭标签**：浏览器应先发送 `{"type":"close","action":"suspend"}`（保留 SSH，适合长任务）或 `{"type":"close","action":"end"}`
  （结束 SSH）；随后收到 `4000` / `4003` 关闭码。直接关闭页面/断网则连接异常断开，服务端自动挂起，SSH 不变。
- **会话列表**：`GET /terminal/sessions` 返回全部记录；前端可按 `state` 分组（运行中 / 已挂起 / 已结束）并用
  `attached` 区分“运行中且已接入”的当前标签。重命名用 `PUT`，结束用 `POST /end`，清理用 `DELETE`。
- **手动清理**：`DELETE` 只接受已结束记录；运行中/已挂起需先 `/end`。不存在后台自动清理任务。
- **优雅退出**：收到 SIGINT/SIGTERM 后，HTTP 服务器停止接受新连接，终端管理器结束全部存活会话（`closed` + 关闭码 `4004`，
  SSH 连接关闭，数据库记录 `ended` + `server_shutdown`，写审计），随后关闭数据库。退出期间的新建/接入请求返回
  `503 server_shutting_down`。
- **服务重启**：新进程启动时把仍为 `running`/`suspended` 的旧记录改写为 `ended` + `server_restart`；不重连、不恢复任何
  SSH 会话（B12 不做，不依赖 tmux）。

### 5B.6 安全说明

- WebSocket 只接受登录会话 Cookie + 同源 `Origin`；不把会话令牌/CSRF token 放入 URL 或子协议；不支持跨源。
- 终端输入/输出、回放与快照只存在于内存与 WebSocket 帧中，不写入数据库、日志或审计；`slog` 访问日志只记录 WS 握手请求
  （路径、状态、耗时），不记录帧内容。
- 会话记录只保存主机名/地址/端口/用户名/term 等非敏感快照；不保存密码、私钥、口令或代理凭据。快速连接也没有
  任何凭据列：请求凭据只在内存中用于本次连接。
- 审计只记录会话生命周期事件与原因/标题/主机信息，不记录终端数据，也不记录快速连接的密码/私钥/口令/代理密码/pending
  token（`terminal.session.created` 只带地址/端口/用户名等非秘密信息）。
- 创建会话复用 `hosts.DialHost`（已保存主机）或 `hosts.DialQuick`（快速连接）的凭据解密、代理、跳板机与**逐跳
  known_hosts 校验**；未信任/指纹变化的目标在创建前被拒绝（与连接测试相同的稳定结果码）。快速连接首次信任流程由
  `pending_token` + `POST /known-hosts/trust` 完成，指纹变化不能通过 trust 覆盖。
- 快速连接不创建/修改 `hosts` 与凭据，`host_id` 为 `null`；`PUT/POST` 会话操作与 WebSocket 对快速连接同样
  完全复用（无独立实现）。
- 同一会话仅一个接入；新接入接管旧接入时旧连接收到 `4001`，不会出现两个浏览器同时观看（B10）。


## 5C. SFTP 文件管理（BT4）

SFTP 接口用于浏览、上传、下载、操作和预览已保存主机上的文件。**每个请求都会新建一条 SSH 连接**（`hosts.DialHost`：
解密凭据 → 代理/跳板机 → **逐跳 known_hosts 校验**），打开 `sftp` 子系统、执行一个操作后关闭。主机密钥与凭据错误
使用与 5A/5B 相同的结果码；`host_key_unverified` 同样带 `host_key` 与 `pending_token`，`host_key_mismatch` 带
`host_key` 与 `expected`，但**不会**返回 pending token。

### 5C.1 基本约定

- 所有路径都是**目标机器上的 SFTP 路径**（POSIX，相对目标账户的工作目录；省略、`""`、`.` 表示主目录）。`~` **不会**展开。
  响应里的 `path` 始终是目标服务器返回的绝对路径。Dunlin **不做沙箱**：可达范围就是该 SSH 账号在目标机上的权限。
- 路径中的控制字符、非法 UTF-8、超过 4096 字节的路径返回 `400 validation_error`，在连接前拒绝；这防止名称里的
  CR/LF 破坏响应头或日志。单个文件名用于 rename/upload/zip 时不能包含 `/` 或 `\`，长度不超过 255 字节。
- 所有接口需要登录会话 Cookie；写操作（POST）需要 `X-CSRF-Token`（与其它接口相同，见第 2 节）。`GET`/`HEAD` 不需要。
  同样的能力另提供 Agent API 版本（`/api/v1/agent/sftp/...`，Bearer + `sftp` 权限，见 5E.9），两者复用同一服务层与限制。
- 请求/响应均为 JSON（除上传 body 与下载/zip/预览内容流）。**上传是 `application/octet-stream` 原始 body**，不是 JSON、
  不是 multipart；JSON 接口仍拒绝未知字段与尾随数据。
- 目录 `Entry` 对象：

  ```json
  {
    "name": "notes.txt",
    "path": "/home/deploy/notes.txt",
    "type": "file",
    "size": 1234,
    "mode": "0644",
    "modified_at": "2026-03-01T12:00:00Z",
    "link_target": ""
  }
  ```

  `type`：`file` / `directory` / `symlink` / `other`。`mode` 是四位八进制权限字符串（仅 `0000`–`0777` 的权限位；
  setuid/setgid/sticky 不在 API 中展示，也无法通过 chmod 设置）。`link_target` 仅符号链接且远端允许 readlink 时出现。
  符号链接本身按 `symlink` 展示；下载/预览/操作会跟随链接（由目标服务器决定），rename/delete 作用于链接本身，
  复制会重建链接而不是复制目标内容。
- **远程错误映射**（SFTP 状态码 → API `code`）：`no such file` → `404 no_such_file`；`permission denied` →
  `403 permission_denied`；`file exists` → `409 file_exists`；路径是目录 → `409 is_directory`；路径不是目录 →
  `409 not_directory`；目录非空 → `409 directory_not_empty`；不支持的操作 → `422 not_supported`；其它远端失败 →
  `502 remote_failure`。连接层面的错误与终端一致：`409 host_key_unverified`/`host_key_mismatch`/`credential_missing`，
  `502 auth_failed`/`connection_failed`/`credential_unreadable`/`private_key_invalid`/`private_key_passphrase_required`。
  错误信息不回显目标文件内容、路径中的凭据或主机密码；路径本身属于管理性信息，会出现在 `details` 与消息中（与主机/终端一致的边界）。
- **并发与超时**：每个请求（含列表/预览）占用一个并发槽；同时进行的 SFTP 请求达到 `DUNLIN_SFTP_MAX_CONCURRENT`
  （默认 8）时立即返回 `429 too_many_sftp_requests`（带 `Retry-After: 1`），**不在服务端排队**。非传输操作受
  `DUNLIN_SFTP_OP_TIMEOUT`（默认 30s）约束；上传/下载/zip/复制/删除受 `DUNLIN_SFTP_TRANSFER_TIMEOUT`（默认 30m）约束。
  超时或客户端中途断开都会取消请求并关闭 SSH 连接（因此 SFTP 读/写不会永久挂起）。
- **审计**：只记录文件**写**操作（`sftp.mkdir/rename/copy/move/delete/chmod/upload`），成功时写；`details` 含
  `host_id`、`host_name`、路径/来源/目标、`overwrite`/`recursive` 等、上传字节数；**不包含文件内容**，也不记录列表、下载、
  预览（读取类操作与主机连接测试一样不写审计，避免噪声；下载/预览的响应内容只存在于该次 HTTP 流中）。
- **不持久化**：服务端不保存传输任务、进度、历史或断点；所有状态在连接与 HTTP 请求内。服务重启不会恢复任何传输。

### 5C.2 浏览：`GET /api/v1/sftp/hosts/{host}/list?path=/some/dir`

- 200：

  ```json
  {
    "path": "/home/deploy",
    "parent": "/home",
    "home": "/home/deploy",
    "entries": [Entry, ...],
    "truncated": false
  }
  ```

  `entries` 按 `name` 升序；`.entries` 最多 `DUNLIN_SFTP_LIST_MAX_ENTRIES`（默认 5000）项，超出时 `truncated=true`
  （只返回字典序前 N 项，前端可提示用户进入子目录）。名称含控制字符或非法 UTF-8 的条目会被跳过（API 无法安全寻址）。
  `parent` 在根目录时等于 `/`；`home` 是目标服务器的工作目录，用于“回到主目录”。目录不存在 → `404 no_such_file`；
  目标是文件 → `409 not_directory`；无权限 → `403 permission_denied`。需要登录；不写审计。
- **进入目录**就是再次调用本接口并传新的 `path`；没有单独的 cd/会话状态。

### 5C.3 文件操作

| 接口 | 请求体 | 成功响应 | 说明 |
| --- | --- | --- | --- |
| `POST /api/v1/sftp/hosts/{host}/mkdir` | `{"path":"/home/u/newdir"}` | `201` + Entry | 只创建一层；父目录必须存在（否则 `404 no_such_file` 或 `409 not_directory`）；目标已存在 → `409 file_exists`；根目录 → `409 file_exists` |
| `POST /api/v1/sftp/hosts/{host}/rename` | `{"path":"/home/u/a.txt","new_name":"b.txt"}` | `200` + Entry | 同目录内改名；`new_name` 是单个路径分量；目标已存在 → `409 file_exists`；根目录不能改名 → `400 path_not_allowed` |
| `POST .../copy` | `{"from":"/home/u/a","to":"/home/u/b","recursive":false}` | `200` + Entry | 文件/符号链接直接复制；目录必须 `recursive=true`（否则 `400 recursive_required`）；目标不得存在（`409 file_exists`）；不得把目录复制进自身子树（`400 validation_error`）；文件流式复制（32 KiB 缓冲），保留权限；失败时尽力删除未完成的目标，非原子 |
| `POST .../move` | `{"from":"/home/u/a","to":"/home/u/b"}` | `200` + Entry | 使用 SFTP rename；同一文件系统内有效，跨文件系统（EXDEV）失败后需自行 copy+delete；目标不得存在；不得移入自身子树；根目录不允许 |
| `POST .../delete` | `{"paths":["/home/u/a","/home/u/dir"],"recursive":false}` | `200` + `{"deleted":2}` | 路径按序删除，非原子；目录必须 `recursive=true` 且会递归删除（`RemoveAll`）；文件/符号链接无需 recursive；根目录拒绝（`400 path_not_allowed`）；同一次请求里不能同时含父路径与其子路径；一次最多 1000 个路径 |
| `POST .../chmod` | `{"path":"/home/u/a","mode":"755"}` | `200` + Entry | `mode` 为 3–4 位八进制，只接受 `0000`–`0777`（setuid/setgid/sticky 拒绝，`400 validation_error`）；根目录拒绝 |

所有操作成功后写对应审计；重命名/移动/复制返回新的 Entry；删除返回删除的数量。目标不存在 → `404 no_such_file`。
GET 类错误使用统一 error 格式；请求体规则同第 1 节。

### 5C.4 上传：`POST /api/v1/sftp/hosts/{host}/upload?path=/home/u/file.bin[&overwrite=true]`

- **请求**：原始文件字节作为 body（`Content-Type` 任意，推荐 `application/octet-stream`）；`path` 是目标文件路径。
  `overwrite` 可选，默认 `false`。无 JSON 包装。
- **流式**：Dunlin 把 body 直接写入目标目录下的隐藏临时文件（`.dunlin-upload-<随机>.part`），写完后再原子改名到目标。
  不会把整个文件读入内存（固定 32 KiB 缓冲）；临时文件最大写入 `DUNLIN_SFTP_MAX_UPLOAD_BYTES`（默认 1 GiB）后停止。
  声明的 `Content-Length` 超过上限时在连接前返回 `413 file_too_large`；未声称长度时边读边计数，超过后同样返回 `413`
  并清理临时文件。取消/超时/body 读取失败都会尽力删除临时文件，**不会留下半成品目标文件**，也不会破坏已有目标。
- 目标已存在且 `overwrite=false` → `409 file_exists`（在写入前拒绝）；`overwrite=true` 时用服务器的
  `posix-rename@openssh.com` 原子替换；服务器不支持该扩展时返回 `422 not_supported`（不会先删旧文件）。
  目标路径是目录 → `409 is_directory`；父目录不存在/不是目录 → `404 no_such_file`/`409 not_directory`。
- **成功**：`201` + `{"path":"/home/u/file.bin","entry":Entry,"overwritten":false}`。写审计 `sftp.upload`（含字节数）。
- **多文件 / 文件夹上传**：接口**一次一个文件**。前端队列对每个文件各发一个上传请求；文件夹由前端递归枚举目录、
  先调用 `mkdir` 建目录（或按层级创建）再逐文件上传。Dunlin 不接收多文件/multipart 请求，因此单个文件的进度、取消与
  重试天然独立；上传**不支持断点续传**（重试会从头传，因为 SFTP 写入不保留偏移状态）。服务端不保存队列。
- **进度/取消/重试（F8）**：进度由浏览器根据 `Content-Length`/已发送字节观察；取消 = 中止 HTTP 请求（服务端 context
  取消、关闭 SFTP/SSH、清理临时文件）；重试 = 重新发起请求。服务端不提供进度查询或可恢复的传输 ID。

### 5C.5 下载：`GET /api/v1/sftp/hosts/{host}/download?path=/home/u/file.bin`

- 单文件流式下载。响应头：`Content-Type: application/octet-stream`、`Content-Disposition: attachment; filename=...`
  （经 `mime.FormatMediaType` 转义，名称中的引号/分号/非 ASCII 安全编码，控制字符在路径校验阶段已拒绝）、
  `Accept-Ranges: bytes`、`Content-Length`、`ETag`（大小+修改时间）、`Last-Modified`、`X-Content-Type-Options: nosniff`。
- **Range 断点续传**：支持单个字节范围（`bytes=start-end`、`bytes=start-`、`bytes=-suffix`），满足时返回
  `206 Partial Content` + `Content-Range: bytes start-end/size`；不支持多范围（`bytes=0-1,3-4` 返回 `416 invalid_range`）。
  非法/越界范围返回 `416 invalid_range` 与 `Content-Range: bytes */size`。`If-Range` 仅与本次返回的 ETag 精确匹配时
  才应用范围，否则返回完整 200（文件在下载间被修改时避免拼出损坏内容）。Range 从 SFTP 内 `Seek` 到偏移后流式读取，
  不将文件读入内存。
- 目录 → `409 is_directory`；超过 `DUNLIN_SFTP_MAX_DOWNLOAD_BYTES`（默认 1 GiB）→ `413 file_too_large`；不存在 →
  `404 no_such_file`；无权限 → `403 permission_denied`。`HEAD` 可用（返回相同头，无 body）。
- 响应头发出后远端读取失败无法改为 JSON 错误；连接会中断，客户端按不完整响应处理并可用 `Range` 续传到已收到的字节。
  下载不写审计。

### 5C.6 多选打包：`POST /api/v1/sftp/hosts/{host}/download/zip`

- 请求体 `{"paths":["/home/u/a.txt","/home/u/dir"]}`（非空，最多由运行时限制约束）；所选目录递归包含。请求体是 JSON，
  需要 `Content-Type: application/json` 与 CSRF token（因为会读取多个远端路径且不是幂等 GET；取消/重试语义同其他 POST）。
- 200 响应是**流式 zip**（`Content-Type: application/zip`、`Content-Disposition: attachment; filename="dunlin-files.zip"`
  或单选目录/文件时 `<name>.zip`、`Accept-Ranges: none`、`Transfer-Encoding: chunked`、**无 `Content-Length`**）。
  额外响应头 `X-Dunlin-Zip-Files`（条目数）与 `X-Dunlin-Zip-Bytes`（未压缩总字节数）。zip 在写出的同时生成，
  **不落盘、不整包驻留内存**；每个文件流式读入 zip 的 deflate writer。
- **不支持续传**：压缩流没有可寻址的偏移，服务端不保存 zip；中断后只能重新发起整个打包请求。`Range` 请求头被忽略
  （`Accept-Ranges: none`）。
- **条目路径**：顶层条目使用所选路径的基名；目录内容相对其父目录（例如选择 `/a/dir` 得到 `dir/`、`dir/x`）；
  绝不生成绝对路径、`..`、空分量或反斜杠路径；重复条目/父路径与子路径同时选择会被拒绝（`400 validation_error`）；
  根目录 `/` 不可作为 zip 下载（`400 path_not_allowed`）。符号链接以其链接目标文本存入（不跟随），设备/套接字等特殊
  文件跳过。**zip slip** 防护：写入前对每个条目名做分量校验。
- 限制：条目数（含目录）≤ `DUNLIN_SFTP_ZIP_MAX_FILES`（默认 2000），总未压缩字节 ≤ `DUNLIN_SFTP_ZIP_MAX_BYTES`
  （默认 1 GiB），超过返回 `422 too_many_files` / `413 file_too_large`（在发送 zip 头之前检查）。
  扫描后文件若在传输中变大，最多读取扫描时大小的字节，避免绕过限制。不写审计。

### 5C.7 预览：`GET /api/v1/sftp/hosts/{host}/preview?path=...` 与 `GET .../preview/content?path=...`

`GET .../preview` 返回 JSON 清单（不返回原始二进制）：

```json
{
  "path": "/home/u/page.html",
  "name": "page.html",
  "type": "file",
  "kind": "text",
  "previewable": true,
  "mime": "text/plain; charset=utf-8",
  "size": 43,
  "modified_at": "2026-03-01T12:00:00Z",
  "text": "<html>...",
  "truncated": false
}
```

- `kind`：`text`、`image`、`pdf`、`binary`。
  - **文本**：扩展名已知为文本（txt/md/log/csv/json/yaml/xml/html/svg/js/css/源码等）或未知扩展经内容嗅探无 NUL 且是
    有效 UTF-8 时，`kind=text`，内容直接以 JSON 字符串返回在 `text` 中；最多读取 `DUNLIN_SFTP_PREVIEW_MAX_BYTES`
    （默认 256 KiB），超出时 `truncated=true`（截断在完整 UTF-8 字符边界）。**HTML/SVG/XML 也按 `text/plain` 处理，
    永不作为同源可执行文档**；`text` 字段是 JSON 字符串，前端不得用 `innerHTML` 注入。文本中的控制字符原样返回在 JSON
    字符串里（转义由 JSON 负责），不含 NUL（含 NUL 视为二进制）。
  - **图片**：仅安全光栅格式（png/jpg/jpeg/gif/webp/bmp/ico/avif）。`previewable=true` 且 `content_url` 指向
    `GET .../preview/content?path=...`。SVG **不在图片之列**（按文本处理）。超过 `DUNLIN_SFTP_MAX_DOWNLOAD_BYTES` 时
    `previewable=false, reason="too_large"`。
  - **PDF**：`kind=pdf`，`content_url` 指向同一内容端点。超过 `DUNLIN_SFTP_MAX_DOWNLOAD_BYTES` 时不可内联。
  - **二进制/未知且不可嗅探为文本**：`previewable=false, kind=binary, reason="binary"`（未知扩展但含 NUL）或
    `reason="not_text"`（已知文本扩展但内容含 NUL/非法 UTF-8）。
- `GET .../preview/content?path=...` 只提供**图片与 PDF**的原始字节：
  - 明确的 `Content-Type`（仅白名单，绝不按扩展名返回 `text/html`、`image/svg+xml` 等主动类型）；
  - `Content-Disposition: inline; filename=...`（安全转义）、`Content-Length`、`X-Content-Type-Options: nosniff`、
    `Accept-Ranges: none`；
  - 覆盖全局 CSP 为 `Content-Security-Policy: default-src 'none'; sandbox`：即使用户内容被浏览器当作文档，也不能执行脚本、
    加载资源或获得同源权限（图片/PDF 由浏览器内置查看器显示，不继承页面脚本上下文）；
  - HTML/SVG/文本/二进制请求该端点 → `422 not_previewable`。目录 → `409 is_directory`；不存在 → `404 no_such_file`；
    权限 → `403 permission_denied`。`HEAD` 可用。
- 预览属于只读操作，不写审计。预览读取同样为流式（文本按上限读取、图片/PDF 按固定缓冲流式写出），不整文件驻留内存。
- **前端安全提示**：文本预览用 `textContent` 渲染；图片用 `<img src=content_url>`（或 blob URL），PDF 用 `<iframe src=content_url>`
  时该响应已带 `sandbox` CSP；不要把任何用户内容作为 `srcdoc` 或同源 HTML 插入页面。

### 5C.8 传输队列（F8）的边界

服务端**没有**传输任务队列、没有持久化、没有后台重试/定时调度、没有跨重启恢复，也不提供 `transfer id`/进度轮询接口。
选择**客户端驱动**的原因：SFTP 传输本来就是字节流；把队列放在浏览器可以让进度、暂停/取消、并发数与重试策略由前端直接控制，
服务端保持无状态、无内存任务表、重启即清空（与终端的“不恢复会话”一致）。服务端只提供：
- 每个请求的流式连接与取消（HTTP 断开 → 取消上下文 → 关闭 SFTP/SSH → 上传清理临时文件）；
- `429 too_many_sftp_requests` + `Retry-After` 作为并发背压，前端队列据此排队重试；
- 单文件下载的 Range 续传与 `ETag`/`If-Range`；zip 明确不可续传；上传重试从头开始；
- 上传/下载/zip/预览的大小与超时限制（见 5C.1 与 README 环境变量表）。

### 5C.9 安全说明

- 所有 SFTP 操作只通过 `hosts.DialHost` 获取连接；不存在绕过 known_hosts 的拨号路径。主机密钥未确认/变化、凭据缺失、
  凭据不可解密、认证失败均返回与 5A/5B 一致的结果码；`host_key_unverified` 的 `pending_token` 由现有 hostkey signer 签发，
  仍需管理员调用 `/known-hosts/trust` 才生效，`host_key_mismatch` 不能用 trust 覆盖。
- 主机密码、私钥、口令、代理密码不会出现在 SFTP 响应、审计、日志或错误消息中；SFTP 错误消息不包含文件内容。
- 路径不做本地文件系统映射：所有路径只发给目标 SFTP 服务器。响应头由 `mime.FormatMediaType` 生成，路径控制字符在连接前
  拒绝；zip 条目名经过分量校验，杜绝 zip slip、绝对路径与 `..`。
- 主动内容（HTML/SVG/XML/JS）永不以可执行 MIME 返回；预览内容响应带 `sandbox` CSP 与 `nosniff`；全局安全响应头仍然生效
  （CSP、`Cache-Control: no-store` 等）。预览 JSON 不含原始 HTML 的未转义注入上下文（JSON 编码）。
- 不提供在线编辑、搜索、收藏/最近路径、服务端互传/分享、FTP/WebDAV/SMB、拖拽到终端、权限分级（F5/F7/F9–F13 明确不做）。

## 5D. 监控采集与读取 API（BT5）

主机监控由服务端**定时通过 SSH 采集**（不在目标机安装 agent），采集与保留都在后台进行；本节只描述读取接口与数据口径。
采集连接走统一路径 `hosts.DialHost`（加密凭据、出站代理、跳板机、known_hosts 校验全部沿用）；**后台采集不会触发交互式
主机密钥确认**——未固定或指纹变化时该次采集记为失败并按退避重试，管理员仍需通过 `POST /hosts/{id}/test` +
`POST /known-hosts/trust` 手动确认。

> 保留期：基础指标样本与 Top 进程快照**共用同一保留期**（`DUNLIN_MONITORING_RETENTION`，默认 8760h 即 1 年），
> 超期按批清理；Top 进程在存储中为**每样本一行紧凑 JSON**，读取时展开为进程对象数组（见 5D.6）。
> 删除主机时其监控数据一并删除（`monitor_*` 表 `ON DELETE CASCADE`）；**不删除 known_hosts**（沿用 5A.5 约定）。

### 5D.1 采集口径

每个采集周期（`DUNLIN_MONITORING_INTERVAL`，默认 60s）对每台已保存主机执行一次只读的 POSIX shell 采集脚本
（通过 SSH `exec`，脚本经 stdin 传入；只依赖 `/proc`、`/sys` 与 `awk`/`sort`/`df`/`sed`/`grep`/`wc` 等基础工具，
不依赖 bash、Python 或任何目标机安装物）。脚本内先取一次快照，`sleep` 一个**采样窗口**
（`DUNLIN_MONITORING_SAMPLE_WINDOW`，默认 1s），再取第二次快照，因此 CPU、磁盘 I/O、网络速率与 Top 进程 CPU
都是**同一窗口内两次采样的差值**，不是瞬时值或跨采集周期的差值。

| 指标 | JSON 字段（值均可能为 `null`） | 口径 |
| --- | --- | --- |
| CPU 使用率 | `cpu_pct` | 窗口内 `/proc/stat` 总 CPU 的 `(总增量 − idle − iowait) / 总增量 × 100`；`cpu_iowait_pct` 为 iowait 占比；`cpu_cores` 为逻辑 CPU 数 |
| 负载 | `load1` / `load5` / `load15` | 采集时的 `/proc/loadavg` |
| uptime | `uptime_seconds` | `/proc/uptime` 第一项取整 |
| 进程数 | `process_count` | 当前存在的 `/proc/[0-9]*` 目录数 |
| 内存 | `memory_total_bytes` / `memory_used_bytes` / `memory_available_bytes` | `/proc/meminfo`：`MemTotal`、`MemTotal − MemAvailable`（无 `MemAvailable` 时用 `MemFree+Buffers+Cached`）、`MemAvailable` |
| Swap | `swap_total_bytes` / `swap_used_bytes` | `SwapTotal`、`SwapTotal − SwapFree` |
| 磁盘容量 | `disk_total_bytes` / `disk_used_bytes` | 对 `df -P -k` 中文件系统名为 `/dev/*`（排除 `/dev/loop*`）的设备按设备去重后**求和**（容量与已用）|
| 磁盘 I/O | `disk_read_bytes_per_second` / `disk_write_bytes_per_second` / `disk_read_iops` / `disk_write_iops` | 窗口内 `/proc/diskstats` 的物理块设备（排除 `loop`/`ram`/`zram`/`fd`/`sr`/`dm-*` 及其从属分区）读写扇区数与 IO 次数增量 ÷ 窗口秒数，**求和**后换算字节 |
| 网络 | `net_rx_bytes_per_second` / `net_tx_bytes_per_second` | 窗口内 `/proc/net/dev` 的物理网卡（排除 `lo`、`docker*`、`veth*`、`br-*`、`virbr*`、`tun*`、`tap*`、`wg*`、`tailscale*`、`cni*`、`cali*`、`flannel*`、`kube*`、`dummy*`、`zt*`，以及作为 bond/bridge 从属的接口；仅计有 `device` 或 `bonding`/`bridge` 目录的接口）收发字节增量 ÷ 窗口秒数，**求和** |
| 温度 | `temp_cpu_celsius` / `temp_disk_celsius` | `/sys/class/hwmon/*`：`coretemp`/`k10temp`/`zenpower`/`cpu_thermal`/`soc_thermal`/`cpu-thermal`/`acpitz` 取最大值作 CPU 温度；`nvme`/`drivetemp` 取最大值作磁盘温度；无传感器则 `null` |
| Top 进程 | `processes[]`：`pid` / `name` / `cpu_pct` / `memory_pct` / `rss_bytes` | 窗口内 `/proc/[0-9]*/stat` 的 `utime+stime` 增量 ÷ 窗口 ÷ `CLK_TCK` × 100（可超过 100，多线程进程在单核上可 >100）；`memory_pct = RSS / MemTotal × 100`；按 CPU% 降序、内存% 降序取前 N（`DUNLIN_MONITORING_TOP_N`，默认 5；0 表示不采集进程）；同一采集周期取同一窗口的值 |

**缺失与降级**：目标机不是 Linux、缺 `/proc/stat` 时脚本输出 `unsupported` 区块，整次采集记为失败（`unsupported_host`，
不写入任何伪造样本）；单个指标不可用（缺少 `/proc/loadavg`、无传感器、无物理网卡等）只让**对应列**为 `NULL`，
其余指标照常入库；读取 API 中这些值为 JSON `null`，绝不伪造 0。系统调用失败、`/proc` 权限不足等按整次采集失败处理。

**失败与退避**：每台主机独立退避，第 n 次连续失败后等待 `min(interval × 2^(n−1), DUNLIN_MONITORING_MAX_BACKOFF)`
（默认 60s、2m、4m、8m、15m 封顶）再重试；成功后清零。失败分类 `last_error_code` 为稳定字符串：
`host_key_unverified`、`host_key_mismatch`、`credential_missing`、`credential_unreadable`、`private_key_invalid`、
`private_key_passphrase_required`、`auth_failed`、`connection_failed`、`timeout`、`exec_failed`、`parse_failed`、
`unsupported_host`、`canceled`、`internal_error`。**主机配置、凭据或 known_hosts 固定指纹变化时**（含修改主机、
重写凭据、删除/重新固定主机密钥）该主机的失败计数与退避立即重置并尽快重试。重复的同类失败只在第一次/分类变化时
写 warn 日志（之后 debug）。退避计时保存在内存中，服务重启后从零开始（持久化的历史状态仍在）。

**并发与超时**：同时进行的采集（也就同时占用 SSH 连接）最多 `DUNLIN_MONITORING_CONCURRENCY`（默认 4）个；
单次采集（拨号 + exec + 解析）受 `DUNLIN_MONITORING_TIMEOUT`（默认 20s）约束。到点仍未轮到的到期主机留到下一个调度
周期，不丢。**采集失败不会触发交互式主机密钥确认，也不会自动信任主机密钥。**

### 5D.2 历史查询

#### `GET /api/v1/hosts/{id}/monitoring/history`

需要登录会话 Cookie（GET，不需要 CSRF）。返回适合绘制图表的时间序列（降采样后的桶）。

查询参数（均可省略）：

| 参数 | 说明 |
| --- | --- |
| `from` / `to` | RFC 3339 时间（如 `2026-03-01T12:00:00Z`），闭区间。只给 `from` 时 `to` 取当前时间；只给 `to` 时 `from` 取 `to − 24h`；都不给时默认最近 24 小时 |
| `range` | 相对范围：Go duration（`90m`、`24h`）或 `Nd`/`Nw`（`7d`、`4w`）。**不能与 `from`/`to` 同时使用**。最大 366 天 |
| `bucket` | `auto`（默认）或桶宽（整数秒，1–31622400）。显式桶宽如果会让该范围产生超过 `max_points` 个桶，返回 `400 validation_error`（不会悄悄改宽） |
| `max_points` | 返回点数上限，1–1440，默认 1440。只在 `bucket=auto`（或省略）时影响桶宽 |

- `bucket=auto` 时服务端选一个**整秒**桶宽，使闭区间 `[from, to]` 内的桶数不超过 `max_points`。
- 桶为**按 Unix 纪元对齐的滚动窗口**（`ts / bucket × bucket`）。只返回**有样本**的桶；空桶不补齐、不补 0。
- 聚合口径：比率/读数类（CPU%、iowait%、负载、磁盘 I/O 速率/IOPS、网络速率、内存已用/可用、Swap 已用、磁盘已用、
  温度）在桶内取**平均**（`AVG`，忽略 `NULL`）；总量/计数类（`cpu_cores`、`uptime_seconds`、`process_count`、
  `memory_total_bytes`、`swap_total_bytes`、`disk_total_bytes`）取**最大值**（`MAX`）。整数字段平均值向下取整。
  某桶内所有样本的某字段均为 `NULL` 时，该字段返回 `null`。
- 主机不存在 → `404 not_found`；参数非法 → `400 validation_error`；主机存在但无数据 → `200` 且 `points: []`。

响应示例：

```json
{
  "host_id": 1,
  "host_name": "NAS",
  "from": "2026-03-01T11:00:00Z",
  "to": "2026-03-01T12:00:00Z",
  "bucket_seconds": 300,
  "points": [
    {
      "ts": "2026-03-01T11:00:00Z",
      "sample_count": 5,
      "cpu_pct": 18.4,
      "cpu_iowait_pct": 1.2,
      "cpu_cores": 4,
      "load1": 0.52,
      "load5": 0.4,
      "load15": 0.31,
      "uptime_seconds": 864321,
      "process_count": 120,
      "memory_total_bytes": 8000000000,
      "memory_used_bytes": 3000000000,
      "memory_available_bytes": 5000000000,
      "swap_total_bytes": 1000000000,
      "swap_used_bytes": 100000000,
      "disk_total_bytes": 200000000000,
      "disk_used_bytes": 50000000000,
      "disk_read_bytes_per_second": 1024.5,
      "disk_write_bytes_per_second": 2048.25,
      "disk_read_iops": 10.5,
      "disk_write_iops": 20.25,
      "net_rx_bytes_per_second": 4096,
      "net_tx_bytes_per_second": 8192,
      "temp_cpu_celsius": null,
      "temp_disk_celsius": 38.5
    }
  ]
}
```

- `sample_count` 是该桶内的原始样本数（`1` 表示未降采样）。
- 字段集合固定，缺失值显式为 `null`；不包含任何凭据或远程命令输出。

### 5D.3 最新快照

#### `GET /api/v1/hosts/{id}/monitoring/latest`

需要登录会话 Cookie。返回主机当前读数、采集状态与最近错误：

```json
{
  "host_id": 1,
  "host_name": "NAS",
  "enabled": true,
  "status": "ok",
  "last_error_code": "",
  "last_error": "",
  "last_success_at": "2026-03-01T12:00:00Z",
  "last_failure_at": null,
  "consecutive_failures": 0,
  "backoff": false,
  "backoff_until": null,
  "never_sampled": false,
  "sample": {
    "ts": "2026-03-01T12:00:00Z",
    "sample_count": 1,
    "cpu_pct": 25.0,
    "cpu_iowait_pct": 2.0,
    "cpu_cores": 4,
    "load1": 0.5,
    "load5": 0.4,
    "load15": 0.3,
    "uptime_seconds": 3600,
    "process_count": 120,
    "memory_total_bytes": 8000000000,
    "memory_used_bytes": 3000000000,
    "memory_available_bytes": 5000000000,
    "swap_total_bytes": 1000000000,
    "swap_used_bytes": 100000000,
    "disk_total_bytes": 200000000000,
    "disk_used_bytes": 50000000000,
    "disk_read_bytes_per_second": 1024,
    "disk_write_bytes_per_second": 2048,
    "disk_read_iops": 10,
    "disk_write_iops": 20,
    "net_rx_bytes_per_second": 4096,
    "net_tx_bytes_per_second": 8192,
    "temp_cpu_celsius": null,
    "temp_disk_celsius": null
  },
  "processes": [
    {"pid": 101, "name": "nginx", "cpu_pct": 35.5, "memory_pct": 12.25, "rss_bytes": 100000000},
    {"pid": 7, "name": "bash", "cpu_pct": 1.0, "memory_pct": 0.25, "rss_bytes": 4096}
  ]
}
```

- `status`：`ok`（最近一次采集成功）、`failing`（最近一次失败且当前可重试）、`backoff`（失败后处于退避等待）、
  `pending`（启用但尚未采集过且未失败）、`disabled`（`DUNLIN_MONITORING_ENABLED=false`）。
- `sample` 为最近一次**成功**样本（未降采样，`sample_count=1`）；从未成功采集过时为 `null`，此时 `processes` 也为 `null`。
  有样本但 Top N=0（`DUNLIN_MONITORING_TOP_N=0`）时 `processes` 为 `[]`。
- `last_error_code` 是最近一次失败的分类，成功之后仍保留作为历史；从未失败为空串。`last_error` 为同一值的别名。
- `backoff` / `backoff_until` 来自内存中的退避状态（重启后清空）。
- 主机不存在 → `404 not_found`。

### 5D.4 Top 进程

#### `GET /api/v1/hosts/{id}/monitoring/processes`

需要登录会话 Cookie。可选查询参数 `at`：省略或 `latest` 取**最近一次采样**的 Top N 快照；否则为 RFC 3339 时间，
必须**精确匹配**某次采样的时间戳（样本按秒存储，见 5D.6），没有该采样时返回 `404 sample_not_found`。

```json
{
  "at": "2026-03-01T12:00:00Z",
  "processes": [
    {"pid": 101, "name": "nginx", "cpu_pct": 35.5, "memory_pct": 12.25, "rss_bytes": 100000000},
    {"pid": 7, "name": "bash", "cpu_pct": 1.0, "memory_pct": 0.25, "rss_bytes": 4096}
  ]
}
```

- 主机存在但从未采样：`200`，`at: null`，`processes: []`（不是错误）。
- 主机不存在 → `404 not_found`；`at` 非法 → `400 validation_error`；没有该时间的采样 → `404 sample_not_found`。
- 进程数量最多为采集时的 Top N（`DUNLIN_MONITORING_TOP_N`，默认 5）；名称最长 128 字节，非 UTF-8 字节丢弃；
  数值字段在个别进程读取失败时可为 `null`。

### 5D.5 采集状态列表

#### `GET /api/v1/monitoring/status`

需要登录会话 Cookie。返回所有**已保存主机**（顺序同 `GET /hosts`）的采集状态：

```json
{
  "enabled": true,
  "interval_seconds": 60,
  "retention_seconds": 31536000,
  "top_n": 5,
  "hosts": [
    {
      "host_id": 1,
      "host_name": "NAS",
      "address": "192.168.1.10",
      "port": 22,
      "status": "backoff",
      "enabled": true,
      "last_success_at": "2026-03-01T11:00:00Z",
      "last_failure_at": "2026-03-01T11:05:00Z",
      "last_error_code": "connection_failed",
      "consecutive_failures": 2,
      "backoff": true,
      "backoff_until": "2026-03-01T11:07:00Z",
      "never_sampled": false
    }
  ]
}
```

- 已删除的主机不出现在列表中，其监控数据按级联删除一并清除。
- `never_sampled`：从未成功采集过（`last_success_at` 为空）。
- 主机存在但尚无任何采集状态记录时，`last_*` 为 `null`、`last_error_code` 为空串、`consecutive_failures=0`。

### 5D.6 存储、保留与限制

- **迁移**：`0004_monitoring.sql` 新增 `monitor_samples`（基础指标，`PRIMARY KEY (host_id, ts) WITHOUT ROWID`）、
  `monitor_processes`（Top 进程，**每样本一行**，`processes` 为紧凑 JSON 数组，元素是
  `[pid, name, cpu_pct, memory_pct, rss_bytes]` 五元组，可空成员为 `null`；同样 `(host_id, ts)` 主键）、
  `monitor_host_state`（每主机最近成功/失败时间、`last_error` 分类、`consecutive_failures`）。
  除主键外**没有额外二级索引**（时间范围查询与按主机清理都走主键）。时间戳为 **Unix 毫秒** UTC；读取 API 输出 RFC 3339。
  `monitor_host_state` 的 `last_error` 保存最近一次失败分类（成功不清除），`consecutive_failures` 在成功或配置/凭据/
  known_hosts 变化时清零。
- **保留清理**：采样器每 `DUNLIN_MONITORING_CLEANUP_INTERVAL`（默认 30m）以及启动时各清理一次；基础样本与 Top 进程
  使用**同一个截止时间**（`now − retention`），按主机、按批（`DUNLIN_MONITORING_PRUNE_BATCH=500` 行/事务）删除
  `ts < cutoff` 的两表行，每批一个短事务，避免长锁。清理不依赖采集成功，重启后继续；删除主机时两表通过外键级联删除。
- **数据量估算（估算值，随主机数与 `DUNLIN_MONITORING_TOP_N` 线性增长）**：默认 60s 间隔、Top 5、保留 1 年时，
  每主机每秒 1 条基础样本（每年 525,600 行）和 1 行进程快照（含 5 个进程元组）。本机实测（含 SQLite 4 KiB 页开销、
  进程元组较长的真实名称）约 **每主机每年 210 MB**（约 400 字节/样本，样本与进程快照各占约一半）；5 台主机约 1 GB/年，
  10 台约 2.1 GB/年。Top N 增大（如 20）会把进程快照部分放大到约 2–3 倍。首次启动后数据库会随采集线性增长；
  如需控制体积可调小 `DUNLIN_MONITORING_RETENTION` 或 `DUNLIN_MONITORING_TOP_N`（例如 Top N=0 只保留基础指标，
  约省 40–50%）。以上为估算，未在多种文件系统上逐一测量。
- **读写与并发**：SQLite 单连接池；每样本一个事务写两表 + 状态（一次提交），读取为聚合查询；清理按批短事务。
- **限制**：只面向提供 Linux `/proc` 的目标机；非 Linux 主机记为 `unsupported_host`；
  容量/网络/磁盘 I/O 为**求和后的单一标量**，不按挂载点/网卡/设备分行；温度只识别常见 hwmon 名称；
  采集脚本的采样窗口至少 1 秒；监控读取接口用 Cookie 会话鉴权，Agent API 另提供 `metrics` 权限的只读端点
  （路径与参数相同，位于 `/api/v1/agent/` 下，见 5E.10）；
  读取接口不写审计（避免监控页轮询产生噪声）；采集本身也不逐条写审计，仅写服务端日志。
- **变更与退避重置**：修改主机配置、重写/清除凭据或重新固定/删除 known_hosts 记录都会被视为宿主变化，
  采集器下一次调度即重置该主机的失败计数与退避并尽快重试。

### 5D.7 安全说明

- 采集只使用 `hosts.DialHost`：凭据解密、代理、跳板机与 known_hosts 校验与终端/SFTP 完全一致；
  后台采集**永不**调用 `trust`，未知/变化的密钥只产生失败状态，不会自动信任。
- 日志只包含主机 id/名称、失败分类、耗时等；不记录密码、私钥、口令、代理密码、会话令牌、完整的远程命令输出或
  `/proc` 内容。失败状态中的 `last_error_code` 为固定分类字符串，不含远程输出或错误文本。
- 读取接口返回的字段不包含凭据、SSH 地址以外的连接秘密或命令输出。
- 读取接口沿用现有 Cookie 会话鉴权与同源策略；GET 不需要 CSRF token；所有读取响应带 `Cache-Control: no-store`。

## 5E. Agent API 与 API Keys（BT6）

Agent API 供脚本与智能体调用。它与 Web 管理 API 是**两套互不通用**的鉴权面：

| | Web 管理 API（`/api/v1/hosts`、`/api/v1/api-keys` 等） | Agent API（`/api/v1/agent/...`） |
| --- | --- | --- |
| 鉴权 | 登录会话 Cookie（HttpOnly） | 仅 `Authorization: Bearer <api-key>` |
| CSRF | 不安全方法需要 `X-CSRF-Token` + 同源 | 不使用 CSRF；**拒绝任何带 `Origin` 的请求**（浏览器发起） |
| 身份 | 管理员（`actor_user_id=1`） | API Key（`actor_user_id=null`、`actor_username="api_key:<name>"`） |

- 用 Cookie 调 Agent API → `403 cookie_not_allowed`（即使同时带有效 Bearer 也拒绝，避免身份混淆）。
- 用 Bearer 调管理 API → `401 unauthenticated`（管理 API 只看会话 Cookie）。
- Agent API 不接受 Cookie/CSRF 或查询参数里的密钥；API Key 不落 Cookie、不出现在 URL。
- 因为 API Key 不在浏览器自动附带，Agent API 不做 CSRF/同源；但**任何带 `Origin` 头的请求一律拒绝**（`403 origin_not_allowed`），
  包括 WebSocket 握手——浏览器侧的跨站 WebSocket 劫持需要浏览器自动附带的凭据（Cookie），Bearer 不满足该条件；拒绝 Origin 是额外的
  纵深防御。脚本/Agent 发请求时不要带 `Origin`（不要伪造浏览器请求头）。

### 5E.1 API Key 管理（Web 管理 API，Cookie + CSRF）

实体字段（`GET /api/v1/api-keys`、`GET /api/v1/api-keys/{id}`、创建/更新/吊销响应中的 `api_key`）：

```json
{
  "id": 1,
  "name": "agent-runner",
  "prefix": "dunlin_AbCdEfGh",
  "last4": "xYz9",
  "permissions": {
    "hosts": true, "sessions": true, "terminal_io": true, "commands": true,
    "sftp": false, "metrics": false, "audit": false
  },
  "created_at": "2026-03-01T12:00:00Z",
  "last_used_at": "2026-03-01T12:05:00Z",
  "revoked_at": null,
  "revoked": false
}
```

- 完整密钥只在**创建响应**的 `key` 字段返回一次（形如 `dunlin_<43 位 base64url>`，总长 50，256 bit 随机熵）；之后任何接口都
  不再返回。列表/详情/审计/日志只有 `prefix`（`dunlin_` + 前 8 位）与 `last4`。
- 数据库只存完整密钥的 SHA-256 十六进制摘要；查找时先按 `prefix` 取候选，再对哈希做常量时间比较。密钥不加密存储（不需要还原）。

| 方法/路径 | 说明 |
| --- | --- |
| `GET /api/v1/api-keys` | 列出全部 Key（含已吊销，最新在前）：`{"api_keys":[ ... ]}` |
| `POST /api/v1/api-keys` | 创建。请求 `{"name":"...","permissions":{...}}`。201：`{"api_key":{...},"key":"dunlin_..."}`（`key` 仅此一次） |
| `GET /api/v1/api-keys/{id}` | 单个 Key 元数据 |
| `PUT /api/v1/api-keys/{id}` | 整份更新名称与权限（`{"name","permissions"}`）；已吊销的 Key 返回 `409 api_key_revoked` |
| `POST /api/v1/api-keys/{id}/revoke` | 吊销（幂等；重复吊销不再写审计）。响应为更新后的 Key 元数据 |

校验与限制：

- `name`：1–64 个字符（去首尾空白后），不得含控制字符；**活动 Key 名称唯一**（`409 api_key_name_taken`）；已吊销 Key 释放名称。
- `permissions`：必填对象，键只能是 `hosts` / `sessions` / `terminal_io` / `commands` / `sftp` / `metrics` / `audit`；未知键
  `400 validation_error`；至少一项为 `true`；`false` 值可省略。
- 活动 Key 数量上限默认 **50**（`409 api_key_limit_reached`）；已吊销不计。上限是代码常量（非环境变量）。
- 请求体规则沿用通用约定（JSON-only、1 MiB、未知字段拒绝、`400 invalid_request`）。
- 名称/权限修改立即生效（对后续请求），`last_used_at` 最多每 60 秒写库一次（内存节流，避免每请求写库）。
- 吊销立即生效：被吊销 Key 的后续请求返回 `401 invalid_api_key`；吊销不可撤销（需要新 Key）。

### 5E.2 权限模型（7 项）

| 权限（snake_case） | 能力 |
| --- | --- |
| `hosts` | 主机 CRUD/读取、凭据写入/清除、代理密码写入/清除、连接测试、主机分组、known_hosts 读取/确认/删除 |
| `sessions` | 终端会话列表/创建/获取/重命名/挂起/恢复/结束/清理已结束记录 |
| `terminal_io` | 终端交互：WebSocket 接入（读取回放/快照/实时输出、发送输入、resize、ping/pong） |
| `commands` | 一次性命令执行（`POST /api/v1/agent/commands`） |
| `sftp` | SFTP 文件操作：浏览、上传、下载（含单文件 Range/多文件 zip）、重命名/复制/移动/删除/chmod、预览（`/api/v1/agent/sftp/...`） |
| `metrics` | 读取监控数据：历史/最新快照/Top 进程/采集状态（`/api/v1/agent/monitoring/...`、`/api/v1/agent/hosts/{id}/monitoring/...`） |
| `audit` | 读取审计日志（`GET /api/v1/agent/audit-logs`） |

**`sessions` 与 `terminal_io` 的边界**：

- 会话管理（列表/创建/查看/重命名/挂起/恢复/结束/删除）只需 `sessions`。
- 终端交互（接入 WebSocket，读输出/快照、输入、resize）只需 `terminal_io` **且** 需要 `sessions`：接入一个会话会把它从
  挂起恢复为运行中并标记 attached，这是会话管理动作，因此 **Agent 终端 WebSocket 端点同时要求 `sessions` 与 `terminal_io`**。
  缺 `sessions` → 403 列出 `["sessions"]`；缺 `terminal_io` → 403 列出 `["terminal_io"]`；两者都缺 → 列出两项。
- 一个只有 `sessions` 的 Key 可以创建/结束/挂起/恢复会话，但不能 attach（不能读输出或输入）。只有 `terminal_io` 的 Key 不能列出、
  创建或接入任何会话（当前没有脱离 `sessions` 的终端交互入口）。这是有意为之：不允许“看不到会话列表却能盲接会话 id”。

权限矩阵（Agent 端点 × 权限；✔ = 需要该权限）：

| 端点 | `hosts` | `sessions` | `terminal_io` | `commands` | `sftp` | `metrics` | `audit` |
| --- | :-: | :-: | :-: | :-: | :-: | :-: | :-: |
| `GET/POST /agent/hosts`、`GET/PUT/DELETE /agent/hosts/{id}`、`POST /agent/hosts/{id}/test` | ✔ | | | | | | |
| `PUT/DELETE /agent/hosts/{id}/credential`、`PUT/DELETE /agent/hosts/{id}/proxy-credential` | ✔ | | | | | | |
| `GET/POST /agent/host-groups`、`PUT/DELETE /agent/host-groups/{id}` | ✔ | | | | | | |
| `GET /agent/known-hosts`、`POST /agent/known-hosts/trust`、`DELETE /agent/known-hosts/{id}` | ✔ | | | | | | |
| `GET/POST /agent/terminal/sessions`、`GET/PUT/DELETE /agent/terminal/sessions/{id}`、`POST .../suspend|resume|end` | | ✔ | | | | | |
| `GET /agent/terminal/sessions/{id}/ws` | | ✔ | ✔ | | | | |
| `POST /agent/commands` | | | | ✔ | | | |
| `GET /agent/sftp/hosts/{host}/list`、`GET .../preview`、`GET .../preview/content`、`HEAD .../preview/content` | | | | | ✔ | | |
| `GET/HEAD /agent/sftp/hosts/{host}/download`、`POST .../download/zip` | | | | | ✔ | | |
| `POST /agent/sftp/hosts/{host}/mkdir|rename|copy|move|delete|chmod|upload` | | | | | ✔ | | |
| `GET /agent/monitoring/status` | | | | | | ✔ | |
| `GET /agent/hosts/{id}/monitoring/history`、`.../latest`、`.../processes` | | | | | | ✔ | |
| `GET /agent/audit-logs` | | | | | | | ✔ |

所有 Agent 端点都同时要求有效 Bearer Key（否则 401 `invalid_api_key`）；表中的权限按端点检查，缺一个或多个时 403
`permission_denied` 并在 `required_permissions` 中列出。

### 5E.3 Agent API 通用约定

- 路径前缀 `/api/v1/agent/`；请求/响应 JSON 与错误格式沿用第 1 节（`{"error":{"code":...,"message":...}}`，`X-Request-ID`、
  安全响应头、`Cache-Control: no-store` 等照常返回）。
- 鉴权失败：无 `Authorization`、非 Bearer、格式错误、未知或已吊销 Key → `401 invalid_api_key`，响应带
  `WWW-Authenticate: Bearer realm="dunlin-agent-api"`。
- 权限不足 → `403`：
  ```json
  {"error":{"code":"permission_denied","message":"The API key does not have the required permission: terminal_io.","required_permissions":["terminal_io"]}}
  ```
- 权限检查先于任何业务处理/请求体解析；`401`（Key 无效）先于 `403`。
- 未知路径/错误方法 → `404 not_found`（与全站一致）；未知 Agent 子路径（例如拼错的 `/agent/sftp/...` 或
  `/agent/monitoring/...` 路径、或对只读监控端点使用 POST）返回 `404`。

### 5E.4 主机（权限 `hosts`）

语义、字段、凭据与错误码与 5A 节完全相同（同一 `hosts` 服务层，因此也共享唯一性、跳板机链/环、跳板机与代理互斥、
凭据校验、主机密钥流程与 `PUT` 整份替换）。路径只是在 `/agent` 下：

- `GET /api/v1/agent/hosts` → `{"hosts":[...]}`（`HostView` 同 5A.1；凭据永远只有存在性布尔值）
- `POST /api/v1/agent/hosts` → 201 `HostView`
- `GET /api/v1/agent/hosts/{id}` → `HostView`
- `PUT /api/v1/agent/hosts/{id}` → 200 `HostView`（整份替换；不触碰已存凭据）
- `DELETE /api/v1/agent/hosts/{id}` → 204（被跳板机引用时 `409 host_in_use`）
- `PUT /api/v1/agent/hosts/{id}/credential`（`{"auth_type","password","private_key","passphrase"}`，只写接口）→ 200 `HostView`
  （只有 `credential.password/private_key/passphrase` 布尔值；响应从不回显凭据）
- `DELETE /api/v1/agent/hosts/{id}/credential` → 200 `HostView`
- `PUT /api/v1/agent/hosts/{id}/proxy-credential`（`{"password"}`）→ 200 `HostView`；`DELETE .../proxy-credential` → 200 `HostView`
- `POST /api/v1/agent/hosts/{id}/test` → 200 `TestResult`（同 5A.6：HTTP 200 + `ok`；首次未信任返回
  `code=host_key_unverified` + `host_key` + `pending_token`；指纹变化 `code=host_key_mismatch`）
- 主机分组：`GET/POST /api/v1/agent/host-groups`、`PUT/DELETE /api/v1/agent/host-groups/{id}`（语义同 5A.3）
- known_hosts：`GET /api/v1/agent/known-hosts`、`POST /api/v1/agent/known-hosts/trust`（`{"token"}`）、`DELETE /api/v1/agent/known-hosts/{id}`

**凭据写入流程与错误码**（与 5A 一致）：`POST /hosts` 不带凭据 → `PUT .../credential` 写入 → `POST .../test` 首次返回
`host_key_unverified` + `pending_token` → `POST /agent/known-hosts/trust` → 再次 `test`。凭据校验失败 `400 validation_error`；
主机字段校验 `400 validation_error`；主机/分组不存在 `404 not_found`；重名分组 `409 group_name_taken`。详情与全部字段含义见 5A。

### 5E.5 终端会话（权限 `sessions`）

与 5B.3 的会话 REST 接口一一对应，语义/校验/错误映射相同（复用同一个 `terminal.Manager`）：

- `GET /api/v1/agent/terminal/sessions`（可选 `?state=running|suspended|ended`）→ `{"sessions":[...]}`（`SessionView` 同 5B.2）
- `POST /api/v1/agent/terminal/sessions`（`{"host_id","title","cols","rows"}`）→ 201 `SessionView`。只能使用已保存主机；
  首次未信任/指纹变化的主机返回 `409 host_key_unverified` / `409 host_key_mismatch`（同 5B，不返回 pending token）
- `GET /api/v1/agent/terminal/sessions/{id}` → `SessionView`
- `PUT /api/v1/agent/terminal/sessions/{id}`（`{"title"}`）→ 200 `SessionView`
- `POST /api/v1/agent/terminal/sessions/{id}/suspend` → 200 `SessionView`（已结束 → `409 session_ended`）
- `POST /api/v1/agent/terminal/sessions/{id}/resume` → 200 `SessionView`
- `POST /api/v1/agent/terminal/sessions/{id}/end` → 200 `SessionView`（幂等）
- `DELETE /api/v1/agent/terminal/sessions/{id}` → 204（只能删除已结束记录，否则 `409 session_active`）

### 5E.6 终端交互（WebSocket，权限 `sessions` + `terminal_io`）

`GET /api/v1/agent/terminal/sessions/{id}/ws`（WebSocket Upgrade，`Authorization: Bearer <api-key>`）

- **复用 5B.4 完全相同的 WebSocket 协议**（文本事件 `hello`/`ping`/`pong`/`resize`/`close`/`state`/`ended`/`title`/`error`；
  二进制帧 `[tag][payload]`：`1=replay`、`2=snapshot`、`3=output`；客户端二进制帧为原始输入；关闭码 `4000–4004`）。
  不丢不重的语义同样复用现有 `hello` + 回放 + VT 快照 + 实时输出 的同一临界区生成顺序。
- 鉴权：只认 Bearer，不认 Cookie；握手前已检查 `sessions` + `terminal_io`。**必须不带 `Origin`**（带 Origin → 403 JSON，
  即使 Key 有效）；不要求也不需要 CSRF token。
- 失败响应（握手前，JSON，非 101）：401 `invalid_api_key`、403 `permission_denied`（带 `required_permissions`）、
  403 `origin_not_allowed`、403 `cookie_not_allowed`、400 `invalid_request`（非 Upgrade 请求）、404 `not_found`、
  409 `session_ended`、409 `server_shutting_down`、503 `server_shutting_down`。
- 心跳/背压/单接入语义同浏览器协议：只允许一个接入，新接入接管旧接入（旧连接 `4001`）；Agent 断开后会话自动挂起（除非
  它通过 REST 显式挂起/结束），之后可再次接入。Agent 应响应服务器 JSON `ping`（发 `pong` 即可；也可靠 `resize`/其他消息保活），
  否则超过心跳超时被断开（`4002`）并挂起。
- 每次 Agent 接入写 `agent.terminal.attached`，断开写 `agent.terminal.detached`（`details` 含 `input_bytes`、`resizes`、
  `duration_ms` 与 `api_key_id`）；不记录输入/输出内容。
- 脚本/Agent 使用示例见第 7 节。客户端库需支持自定义 `Authorization` 头的 WebSocket（例如 Go 的 `coder/websocket`、
  浏览器外的若干库；浏览器 WebSocket API 无法设置请求头，因此浏览器端不支持用 API Key 连 Agent WS——这是设计意图）。

### 5E.7 一次性命令（权限 `commands`）

`POST /api/v1/agent/commands`

请求：

```json
{"host_id": 1, "command": "systemctl is-active nginx", "timeout_ms": 30000, "max_output_bytes": 1048576}
```

- `command`（必填）：原样发送给远端 SSH 服务器的命令字符串，长度 ≤ 32 KiB。**Dunlin 不在本地 shell 执行，也不解析/改写引号；
  远端 shell 所需的引号转义由调用方负责**，Dunlin 不做拼接。
- `timeout_ms`（可选）：1–300000，默认 30000（30 秒）。
- `max_output_bytes`（可选）：1–4194304，默认 1048576（1 MiB），**分别**限制 stdout 与 stderr。

响应（HTTP 200，命令已启动）：

```json
{
  "host_id": 1,
  "host_name": "NAS",
  "stdout": "active\n",
  "stderr": "",
  "exit_code": 0,
  "timed_out": false,
  "truncated": false,
  "stdout_truncated": false,
  "stderr_truncated": false,
  "stdout_bytes": 7,
  "stderr_bytes": 0,
  "duration_ms": 42
}
```

- **非零退出码是正常结果**（HTTP 200，`exit_code` 为远端退出码）；`exit_code` 在超时、或远端未发送退出状态时为 `null`。
- 超时：`timed_out=true`、`exit_code=null`，返回超时前捕获的输出（HTTP 200）；SSH 会话与连接已被关闭释放。
- 截断：`truncated=true`，`stdout_truncated`/`stderr_truncated` 标明哪路被截断；`stdout_bytes`/`stderr_bytes` 是远端产生的
  总字节数（可能大于返回文本长度）。
- 不分配 PTY，因此 stdout/stderr 分离；需要 TTY 或交互输入的命令请改用终端会话。命令不经过本地 shell。
- **连接/认证/主机密钥错误**沿用统一连接层结果码与既有 HTTP 映射：`404 not_found`（主机不存在）、`409 host_key_unverified`、
  `409 host_key_mismatch`、`409 credential_missing`、`502 auth_failed`、`502 connection_failed`、`502 credential_unreadable`/
  `private_key_invalid`/`private_key_passphrase_required`。无法在主机上打开/启动命令或等待中断 → `502 command_failed`；
  请求被取消 → `408 command_canceled`。
- 校验错误：`400 validation_error`（host_id/command/timeout/max_output_bytes）；未知字段 `400 invalid_request`。
- 审计：`agent.command.executed`（成功/非零/超时均记，`details` 含不同主机、退出码、耗时、是否超时/截断、字节数；**不记命令
  文本与输出**）与 `agent.command.failed`（连接层失败/取消，含 `reason`）。命令文本、stdout/stderr、凭据均不写审计/日志。
- 连接路径复用 `hosts.DialHost`：凭据解密、出站代理、跳板机链与逐跳 known_hosts 校验一致生效；不另写拨号逻辑。

### 5E.8 读取审计日志（权限 `audit`）

`GET /api/v1/agent/audit-logs` — 查询参数、响应与错误同 5.14（`limit` 1–200、`before`、`action`、`outcome`、`since`/`until`）。
条目字段与脱敏规则沿用第 6 节；Agent 操作产生的条目的 actor 为 `api_key:<name>`、`actor_user_id=null`、`details.api_key_id`。
不返回任何凭据、密钥或会话令牌。

### 5E.9 SFTP 文件操作（权限 `sftp`）

路径、请求/响应体、限制、结果码与 5C 完全相同，只是命名空间为 `/api/v1/agent/sftp/hosts/{host}/...`，鉴权为
`Authorization: Bearer`（不认 Cookie，拒绝带 `Origin`）；**不**使用 `X-CSRF-Token`。复用同一 `sftp.Service`，因此连接走
`hosts.DialHost`（凭据/代理/跳板机/逐跳 known_hosts 校验）、并发限制 `DUNLIN_SFTP_MAX_CONCURRENT`、超时、
`DUNLIN_SFTP_*` 大小/数量限制全部一致。

| 方法/路径（`/api/v1/agent` 下） | 说明 | 审计 |
| --- | --- | --- |
| `GET /sftp/hosts/{host}/list?path=...` | 列目录（`ListResult`，同 5C.2） | 否 |
| `GET/HEAD /sftp/hosts/{host}/download?path=...` | 单文件流式下载，支持单 Range、`ETag`/`If-Range`、206/416（同 5C.5） | 否 |
| `POST /sftp/hosts/{host}/download/zip`（JSON `{"paths":[...]}`） | 多选流式 zip（同 5C.6，`Accept-Ranges: none`、无 `Content-Length`） | 否 |
| `GET /sftp/hosts/{host}/preview?path=...` | 预览清单（同 5C.7）；**`content_url` 指向 Agent 命名空间**（`/api/v1/agent/sftp/hosts/{host}/preview/content?...`），因为 Agent 客户端无 Cookie | 否 |
| `GET/HEAD /sftp/hosts/{host}/preview/content?path=...` | 仅图片/PDF 原始字节（沙盒 CSP、`nosniff`），文本/HTML/SVG → `422 not_previewable` | 否 |
| `POST /sftp/hosts/{host}/mkdir`（`{"path"}`） | 创建一层目录 → 201 Entry | `sftp.mkdir` |
| `POST /sftp/hosts/{host}/rename`（`{"path","new_name"}`） | 同目录改名 → 200 Entry | `sftp.rename` |
| `POST /sftp/hosts/{host}/copy`（`{"from","to","recursive"}`） | 复制 → 200 Entry | `sftp.copy` |
| `POST /sftp/hosts/{host}/move`（`{"from","to"}`） | 移动/改名 → 200 Entry | `sftp.move` |
| `POST /sftp/hosts/{host}/delete`（`{"paths":[...],"recursive"}`） | 删除 → 200 `{"deleted":n}` | `sftp.delete` |
| `POST /sftp/hosts/{host}/chmod`（`{"path","mode"}`） | 修改权限（`0000`–`0777`） | `sftp.chmod` |
| `POST /sftp/hosts/{host}/upload?path=...[&overwrite=true]` | 原始文件字节流式上传（`application/octet-stream`，非 JSON）→ 201 `UploadResult` | `sftp.upload`（成功时，含字节数） |

- 权限：以上全部需要 `sftp`；缺权限 403 `permission_denied` + `required_permissions:["sftp"]`。
- **错误码与 5C 完全一致**：连接层 `409 host_key_unverified`（带 `host_key` + `pending_token`）、`409 host_key_mismatch`
  （带 `host_key` + `expected`，**无** pending token）、`409 credential_missing`、`502 auth_failed`/`connection_failed`/
  `credential_unreadable`/`private_key_invalid`/`private_key_passphrase_required`；远端 `404 no_such_file`、
  `403 permission_denied`（远端权限拒绝；注意与 Agent 的 `permission_denied` 同码但语义不同，后者只表示 Key 权限）、
  `409 file_exists`/`is_directory`/`not_directory`/`directory_not_empty`、`422 not_supported`/`not_previewable`/`too_many_files`、
  `502 remote_failure`/`remote_io_error`；本地 `400 validation_error`/`recursive_required`/`path_not_allowed`、`413 file_too_large`、
  `416 invalid_range`、`429 too_many_sftp_requests`（带 `Retry-After: 1`）、`504 sftp_timeout`；主机不存在 `404 not_found`。
  路径中的控制字符/非法 UTF-8/过长路径在连接前 `400 validation_error`；`~` 不展开；路径不做沙箱（范围即 SSH 账号权限）。
- 审计：仅写操作（上表）在成功时写 `sftp.mkdir/rename/copy/move/delete/chmod/upload`，**actor 为 API Key**
  （`actor_user_id=null`、`actor_username="api_key:<name>"`、`details.api_key_id`），`details` 其余字段、目标
  （`host` + 主机 id）与 5C.1 相同；**不包含文件内容**；列表/下载/zip/预览不写审计；失败不写审计。
- 上传的流式 body 上限与超时：`DUNLIN_SFTP_MAX_UPLOAD_BYTES`、`DUNLIN_SFTP_TRANSFER_TIMEOUT`；下载/zip/预览不落盘；
  断点续传只支持单文件 `Range`，zip 不支持续传（同 5C.8）。
- `content_url` 改写只影响预览清单中的 URL；直接把 Web 命名空间 URL 拿来用 Bearer 调用会得到 `401 unauthenticated`
  （Web SFTP 只认 Cookie）。

### 5E.10 监控读取（权限 `metrics`）

路径、查询参数、响应结构与结果码与 5D 完全相同，只是命名空间为 `/api/v1/agent/...`，鉴权为 `Authorization: Bearer`；
只提供 `GET`（监控写入/采集不通过 Agent API 暴露），读取不写审计。

| 方法/路径（`/api/v1/agent` 下） | 对应 5D | 说明 |
| --- | --- | --- |
| `GET /monitoring/status` | `GET /api/v1/monitoring/status` | 所有已保存主机的采集状态（`StatusList`） |
| `GET /hosts/{id}/monitoring/history` | `GET /api/v1/hosts/{id}/monitoring/history` | 历史时序；`range` 或 `from`/`to`、`bucket`（`auto` 或秒）、`max_points`（1–1440） |
| `GET /hosts/{id}/monitoring/latest` | `GET /api/v1/hosts/{id}/monitoring/latest` | 最新快照与采集状态（`Snapshot`） |
| `GET /hosts/{id}/monitoring/processes` | `GET /api/v1/hosts/{id}/monitoring/processes` | Top-N 进程；`?at=RFC3339` 精确匹配采样时间；无匹配 `404 sample_not_found` |

- 权限：以上全部需要 `metrics`；缺权限 403 `permission_denied` + `required_permissions:["metrics"]`。
- 错误码与 5D 一致：`400 validation_error`（range/bucket/from/to/max_points/at 非法；`bucket=1` 在范围内产生过多点等）、
  `404 not_found`（主机不存在/路径 id 非法）、`404 sample_not_found`（`at` 无匹配采样）、`503 monitoring_unavailable`
  （未配置监控服务）。监控未启用时 `status` 返回 `enabled:false`、主机状态 `disabled`；不存在的指标为 `null`（不伪造 0）。
- 只读：不写审计，不触发采集，不改变保留/退避状态；Agent API 不提供触发采集、修改保留或主机开关的入口。
- 监控口径（采样窗口、聚合、Top N、保留期）见 5D.1/5D.6；Agent API 直接读取同一 SQLite 数据。

### 5E.11 安全要点（SFTP/监控补充）

- Agent SFTP 复用 `sftp.Service` 与 `hosts.DialHost`，不存在绕过 known_hosts 的路径；`host_key_unverified` 的
  `pending_token` 仍需通过 `POST /api/v1/agent/known-hosts/trust`（`hosts` 权限）或 Web 管理 API 确认。
- Agent SFTP 预览的 `content_url` 已指向 Agent 命名空间；预览内容仍带 `Content-Security-Policy: default-src 'none'; sandbox`
  与 `nosniff`，主动内容（HTML/SVG/文本）不以可执行 MIME 返回。
- Agent 监控端点只读；不暴露采集脚本、主机凭据或连接细节。监控错误消息不包含 SSH 凭据。
- 审计/日志仍不含 API Key、文件内容、命令输出或凭据；SFTP 写审计以 `api_key:<name>` 归属。

### 5E.12 安全要点（通用）

- 完整 API Key 只在创建响应出现一次；数据库只存 SHA-256；日志只记录请求方法/路径/状态/耗时，不含 `Authorization` 头/请求体；
  审计/错误响应不回显 Key。测试覆盖“Key 不进入日志、数据库、审计、响应”。
- 哈希比较使用 `crypto/subtle` 常量时间比较；前缀只是索引，不是认证依据。
- `last_used_at` 最多每 60 秒写库一次（内存节流），不因每次请求写库。
- Agent API 与 Web 管理 API 鉴权互斥（Cookie vs Bearer），不能互相越权；Agent API 拒绝带 `Origin` 的请求。
- Agent SFTP/监控端点复用 Web 的服务层与错误映射（见 5E.10、5E.11）；幂等读不写审计，写操作写审计并归属 API Key。
- 不实现（未批准）：多用户/ACL、Key 过期/轮换、Rate limit、IP 白名单、Key 作用域到具体主机。

## 6. 审计动作与字段

| `action` | 何时记录 | `outcome` | `details` 可能字段 | 目标 |
| --- | --- | --- | --- | --- |
| `auth.setup` | 初始化尝试 | `success`；令牌缺失/错误时 `failure` | 失败：`reason: setup_token_required` 或 `invalid_setup_token` | 成功：`target_type=user, target_id=1` |
| `auth.login` | 成功：完整登录（含 MFA 完成）时；失败：密码错误，或 MFA 码错误 | `success` / `failure` | 成功：`method: password｜totp｜recovery_code`，恢复码登录附 `recovery_codes_remaining`；失败：`stage: password｜mfa`，`reason: invalid_credentials｜invalid_code`，触发账号锁定时 `account_locked: true`，MFA 5 次耗尽时 `attempts_exhausted: true` | 成功：`target_type=session, target_id=<会话 id>` |
| `auth.logout` | 已登录会话主动登出 | `success` | — | `session` + 会话 id |
| `auth.password.change` | 修改密码 | `success` / `failure` | 成功：`sessions_revoked`；失败：`reason: invalid_current_password` | `user` + `1` |
| `auth.totp.setup` | 开始绑定 TOTP | `success` / `failure` | 失败：`reason: invalid_password` | `user` + `1` |
| `auth.totp.enable` | 启用 TOTP | `success` / `failure` | 成功：`recovery_codes_generated`；失败：`reason: invalid_password｜invalid_code` | `user` + `1` |
| `auth.totp.disable` | 关闭 TOTP | `success` / `failure` | 成功：`method: totp｜recovery_code`；失败：`reason: invalid_password｜invalid_code` | `user` + `1` |
| `session.revoked` | 通过 `DELETE /auth/sessions/{id}` 撤销会话 | `success` | `current: true｜false` | `session` + 被撤销的会话 id |
| `host.created` | 创建主机 | `success` | `name` | `host` + 主机 id |
| `host.updated` | `PUT /hosts/{id}` 更新主机 | `success` | `name` | `host` + 主机 id |
| `host.deleted` | 删除主机 | `success` | `name` | `host` + 主机 id |
| `host.credential.updated` | 写入 SSH 凭据 | `success` | `auth_type`、`password`/`private_key`/`passphrase`（布尔） | `host` + 主机 id |
| `host.credential.removed` | 清除 SSH 凭据 | `success` | `auth_type` | `host` + 主机 id |
| `host.proxy_credential.updated` | 写入代理密码 | `success` | `proxy_type` | `host` + 主机 id |
| `host.proxy_credential.removed` | 清除代理密码 | `success` | `proxy_type` | `host` + 主机 id |
| `host_group.created` | 创建分组 | `success` | `name` | `host_group` + 分组 id |
| `host_group.updated` | 更新分组 | `success` | `name` | `host_group` + 分组 id |
| `host_group.deleted` | 删除分组 | `success` | `name` | `host_group` + 分组 id |
| `known_host.trusted` | 通过 pending token 确认主机密钥 | `success` | `host_key`、`fingerprint_sha256`、`created`（是否新建） | `known_host` + 记录 id |
| `known_host.removed` | 删除已固定的主机密钥 | `success` | `host_key`、`fingerprint_sha256` | `known_host` + 记录 id |
| `terminal.session.created` | 创建终端会话（SSH 连接与 shell 已启动；含快速连接） | `success` | `host_id`（快速连接为 `null`）、`host_name`、`title`；快速连接另带 `address`、`port`、`username`、`quick: true`；**不含**任何凭据、私钥、口令、代理密码或 pending token | `terminal_session` + 会话 id |
| `terminal.session.renamed` | 重命名终端会话（运行中/挂起/已结束均可） | `success` | `title` | `terminal_session` + 会话 id |
| `terminal.session.suspended` | 终端会话挂起（状态发生变化时） | `success` | `reason`: `manual` \| `client_closed` \| `client_disconnected` \| `heartbeat_timeout` \| `slow_consumer` | `terminal_session` + 会话 id |
| `terminal.session.resumed` | 终端会话恢复（状态发生变化时） | `success` | `reason`: `attach` \| `manual` | `terminal_session` + 会话 id |
| `terminal.session.ended` | 终端会话结束（SSH shell 关闭或连接丢失） | `success` | `reason`: `user_requested` \| `shell_exited` \| `connection_lost` \| `server_shutdown` \| `server_restart` | `terminal_session` + 会话 id |
| `terminal.session.deleted` | 删除已结束的终端会话记录（手动清理） | `success` | `title`、`host_name`、`state` | `terminal_session` + 会话 id |
| `sftp.mkdir` | SFTP 新建目录 | `success` | `host_id`、`host_name`、`path` | `host` + 主机 id |
| `sftp.rename` | SFTP 重命名 | `success` | `host_id`、`host_name`、`path`、`to` | `host` + 主机 id |
| `sftp.copy` | SFTP 复制（文件或递归目录） | `success` | `host_id`、`host_name`、`from`、`to`、`recursive` | `host` + 主机 id |
| `sftp.move` | SFTP 移动/改名 | `success` | `host_id`、`host_name`、`from`、`to` | `host` + 主机 id |
| `sftp.delete` | SFTP 删除（文件或递归目录） | `success` | `host_id`、`host_name`、`paths`（最多 20 个，超出以 `…` 标记）、`path_count`、`recursive` | `host` + 主机 id |
| `sftp.chmod` | SFTP 修改权限 | `success` | `host_id`、`host_name`、`path`、`mode` | `host` + 主机 id |
| `sftp.upload` | SFTP 上传完成（临时文件已改名到目标） | `success` | `host_id`、`host_name`、`path`、`size`、`overwritten` | `host` + 主机 id |
| `api_key.created` | 通过管理 API 创建 API Key | `success` | `name`、`prefix`、`last4`、`permissions`（7 项权限名数组）；**不含完整密钥或其哈希** | `api_key` + Key id |
| `api_key.updated` | 修改 Key 名称/权限（`PUT /api-keys/{id}`） | `success` | `name`、`permissions`；改名为 `previous_name` | `api_key` + Key id |
| `api_key.revoked` | 吊销 Key（`POST /api-keys/{id}/revoke`） | `success` | `name`、`prefix` | `api_key` + Key id |
| `agent.terminal.attached` | Agent 通过 Bearer WebSocket 接入终端会话 | `success` | `api_key_id`、`host_id`、`host_name`、`cols`、`rows` | `terminal_session` + 会话 id |
| `agent.terminal.detached` | Agent WebSocket 接入结束 | `success` | `api_key_id`、`input_bytes`、`resizes`、`duration_ms` | `terminal_session` + 会话 id |
| `agent.command.executed` | Agent 一次性命令已执行（含非零退出/超时） | `success` | `api_key_id`、`host_name`、`exit_code`（超时为 `null`）、`duration_ms`、`timed_out`、`truncated`、`stdout_bytes`、`stderr_bytes`；**不含命令文本与输出** | `host` + 主机 id |
| `agent.command.failed` | Agent 一次性命令未能执行（连接/主机密钥/认证/取消等） | `failure` | `api_key_id`、`host_name`、`reason`（连接层结果码如 `host_key_unverified`、`auth_failed`） | `host` + 主机 id |

**Agent API 审计的 actor**：Agent 发起的写操作（主机 CRUD/凭据/分组/known_hosts、终端会话生命周期、SFTP 写操作、命令、
WS 接入/断开）复用各自已有的 `host.*` / `host_group.*` / `known_host.*` / `terminal.session.*` / `sftp.*` 动作名，但 actor
不是管理员：`actor_user_id` 为 `null`、`actor_username` 为 `api_key:<Key 名称>`，并在 `details` 中带 `api_key_id`。
完整 API Key 永不进入审计、日志或错误响应。读操作（主机/会话列表、审计查询、SFTP 列表/下载/zip/预览、监控读取）不写审计；
写审计的仅终端 WebSocket 接入/断开与命令执行，避免刷屏。

补充：

- 需要 MFA 的登录：密码步骤成功只返回 challenge，**不**写成功审计；第二步成功才写 `auth.login success`，
  第二步失败写 `auth.login failure`（`stage: mfa`）。仅密码成功但未完成 MFA 不会产生成功记录。
- 停留在“账号已锁定 / IP 已封禁”的重复请求不写审计；触发账号锁定的那次密码失败写 `failure` 并带
  `account_locked: true`。
- 不存在的用户名登录失败：`actor_user_id` 为 `null`，`actor_username` 为尝试值（截断 128 字符）。
- 审计写入失败只记录服务端错误日志，不回滚认证操作。
- 主机相关审计的 actor 为当前登录管理员（`actor_user_id`/`actor_username`）；只记录操作成功后的结果，
  失败的凭据校验、连接测试、快速连接与在线探测**不写审计**（避免噪声）。
- 主机审计的 `details` 只包含名称、类型、存在性布尔值、主机密钥标识与指纹等非敏感信息；**不包含**任何凭据值、
  私钥、口令、代理密码或 pending token。
- SFTP 审计只记录成功的文件写操作（`sftp.mkdir/rename/copy/move/delete/chmod/upload`），`actor` 为当前登录管理员，
  `details` 只含主机 id/名称、路径、模式、大小、布尔标志等，**不含文件内容、文件哈希或凭据**。列表、下载、zip、预览以及
  失败的写操作不写审计（避免噪声；文件读取记录在访问日志的路径与状态中）。
- 监控：自动采集不逐条写审计（失败/成功只写服务端日志，避免每 60 秒每主机产生噪声）；监控读取接口
  （5D，`GET /hosts/{id}/monitoring/*`、`GET /monitoring/status`）**不写审计**（监控页会频繁轮询）。
  本次阶段不新增监控相关 `action`。
- 终端会话审计的 `actor` 为触发动作的登录管理员（WebSocket 自动挂起/结束使用该连接握手时的管理员；`server_shutdown`/
  `server_restart` 为系统动作，`actor_user_id` 为 `null`、`actor_username` 为空）。审计**不包含**终端输出、回放内容、
  VT 快照、输入字节或任何凭据；`created`/`ended` 失败不写审计。`server_restart` 的清理只改数据库记录，不逐条写审计。

## 7. 典型流程

以下为 curl 示意（`jq` 仅用于取字段）：

```bash
BASE=http://127.0.0.1:8080
JAR=/tmp/dunlin.cookies

# 1) 初始化管理员（返回 csrf_token）
curl -s -c "$JAR" -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"replace-with-a-long-password"}' \
  "$BASE/api/v1/auth/setup"

# 2) 查询自己（也可随时重新取 csrf_token）
curl -s -b "$JAR" "$BASE/api/v1/auth/me"

# 3) 绑定 TOTP（需要当前密码 + CSRF）
CSRF=$(curl -s -b "$JAR" "$BASE/api/v1/auth/me" | jq -r .csrf_token)
curl -s -b "$JAR" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"password":"replace-with-a-long-password"}' \
  "$BASE/api/v1/auth/totp/setup"

# 4) 用验证器当前 6 位码启用；响应里拿到 10 个恢复码（只显示一次）
curl -s -b "$JAR" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"password":"replace-with-a-long-password","code":"123456"}' \
  "$BASE/api/v1/auth/totp/enable"

# 5) 退出后重新登录
curl -s -b "$JAR" -c "$JAR" -X POST -H "X-CSRF-Token: $CSRF" "$BASE/api/v1/auth/logout"
curl -s -c "$JAR" -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"replace-with-a-long-password"}' \
  "$BASE/api/v1/auth/login"
# → {"mfa_required":true,"challenge_token":"...","challenge_expires_at":"..."}

# 6) 第二步（TOTP 码或恢复码）
curl -s -b "$JAR" -c "$JAR" -H 'Content-Type: application/json' \
  -d '{"challenge_token":"...","code":"123456"}' \
  "$BASE/api/v1/auth/login/totp"

# 7) 查看活跃会话、审计
curl -s -b "$JAR" "$BASE/api/v1/auth/sessions"
curl -s -b "$JAR" "$BASE/api/v1/audit-logs?limit=20"
```

> 提示：TOTP 码每 30 秒变化且一次性；自动化测试/脚本中若复用同一码会被 `401 invalid_code` 拒绝（重放保护）。

### SFTP 典型流程（BT4）

```bash
# 13) 列主目录（path 省略即主目录）；主机密钥需已确认
curl -s -b "$JAR" "$BASE/api/v1/sftp/hosts/$HOST/list"

# 14) 上传一个文件（原始 body）；进度由客户端按已发送字节观察，取消=中止请求
printf 'hello' | curl -s -b "$JAR" -X POST -H "X-CSRF-Token: $CSRF" \
  -H 'Content-Type: application/octet-stream' --data-binary @- \
  "$BASE/api/v1/sftp/hosts/$HOST/upload?path=hello.txt"

# 15) 下载（支持 Range：bytes=start-end）；-C 可续传到本地已有文件
curl -s -b "$JAR" -OJ "$BASE/api/v1/sftp/hosts/$HOST/download?path=hello.txt"
curl -s -b "$JAR" -H 'Range: bytes=10-' -o part.bin \
  "$BASE/api/v1/sftp/hosts/$HOST/download?path=hello.txt"

# 16) 多选打包（流式 zip，不可续传；需 CSRF）
curl -s -b "$JAR" -X POST -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"paths":["hello.txt","docs"]}' -OJ \
  "$BASE/api/v1/sftp/hosts/$HOST/download/zip"

# 17) 文件操作与预览
curl -s -b "$JAR" -X POST -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"path":"newdir"}' "$BASE/api/v1/sftp/hosts/$HOST/mkdir"
curl -s -b "$JAR" "$BASE/api/v1/sftp/hosts/$HOST/preview?path=hello.txt"
```

### 主机与主机密钥流程（BT2）

```bash
# 8) 创建主机（不包含凭据）
HOST=$(curl -s -b "$JAR" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"name":"NAS","address":"192.168.1.10","port":22,"username":"admin"}' \
  "$BASE/api/v1/hosts" | jq -r .id)

# 9) 写入只写凭据（响应只返回 credential 布尔值）
curl -s -b "$JAR" -X PUT -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"password":"replace-with-the-ssh-password"}' \
  "$BASE/api/v1/hosts/$HOST/credential"

# 10) 首次测试：ok=false、code=host_key_unverified、host_key 指纹 + pending_token
curl -s -b "$JAR" -X POST -H "X-CSRF-Token: $CSRF" "$BASE/api/v1/hosts/$HOST/test"

# 11) 用户核对指纹后确认（token 来自上一步响应）
curl -s -b "$JAR" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"token":"<pending_token>"}' "$BASE/api/v1/known-hosts/trust"

# 12) 再次测试：ok=true、latency_ms、host_key.trusted=true；last_probe 写入主机
curl -s -b "$JAR" -X POST -H "X-CSRF-Token: $CSRF" "$BASE/api/v1/hosts/$HOST/test"
```

> 如果第 10/12 步返回 `ok:false, code:"host_key_mismatch"`：说明服务器密钥变化，连接被拒绝；请先确认变更是否合法，
> 再通过 `DELETE /api/v1/known-hosts/{id}` 移除旧记录并重新测试、重新确认。`trust` 不会覆盖已固定指纹。

### 终端快速连接典型流程（A15，不保存主机/凭据）

```bash
# a) 直接尝试创建快速连接终端：目标主机密钥未固定时返回 409 host_key_unverified，
#    错误体带 host_key（观测值）与 pending_token；此时不会创建会话、不写数据库。
#    密码只用于本次连接，不落库/不进审计/日志/响应。
curl -s -b "$JAR" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"address":"192.168.1.10","port":22,"username":"admin",
       "auth_type":"password","password":"<ssh-password>","title":"quick-nas"}' \
  "$BASE/api/v1/terminal/sessions/quick"

# b) 管理员核对指纹后确认；token 来自上一步错误体的 error.pending_token
curl -s -b "$JAR" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"token":"<pending_token>"}' "$BASE/api/v1/known-hosts/trust"

# c) 重试同一请求：201 Session（host_id:null、quick:true），之后用 ws_url 接入即可
curl -s -b "$JAR" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"address":"192.168.1.10","port":22,"username":"admin",
       "auth_type":"password","password":"<ssh-password>","title":"quick-nas"}' \
  "$BASE/api/v1/terminal/sessions/quick"
```

> 也可以先调用 `POST /api/v1/ssh/test` 走完同样的 trust 流程，再调用 `POST /terminal/sessions/quick` 创建；两者共享
> `known_hosts` 与 `hosts.QuickInput` 校验。若返回 `409 host_key_mismatch`（带 `host_key` 与 `expected`、无 token），
> 说明服务器密钥与已固定指纹不一致，必须先用 `DELETE /api/v1/known-hosts/{id}` 移除旧记录后再确认，不能用 trust 覆盖。

### Agent API 与 API Key 流程（BT6）

```bash
# 13) 在 Web 端创建一个只读审计 Key（完整 key 只在此时返回一次）
KEY=$(curl -s -b "$JAR" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"name":"audit-reader","permissions":{"audit":true}}' \
  "$BASE/api/v1/api-keys" | jq -r .key)

# 14) 用 Bearer 查询审计（不带 Origin、不带 Cookie）
curl -s -H "Authorization: Bearer $KEY" "$BASE/api/v1/agent/audit-logs?limit=20"

# 15) 给具备 hosts 权限的 Key：通过 Agent API 创建主机并写入凭据
AGENT_KEY=$(curl -s -b "$JAR" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"name":"agent-runner","permissions":{"hosts":true,"sessions":true,"terminal_io":true,"commands":true}}' \
  "$BASE/api/v1/api-keys" | jq -r .key)
curl -s -H "Authorization: Bearer $AGENT_KEY" -H 'Content-Type: application/json' \
  -d '{"name":"NAS","address":"192.168.1.10","port":22,"username":"admin"}' \
  "$BASE/api/v1/agent/hosts"
curl -s -X PUT -H "Authorization: Bearer $AGENT_KEY" -H 'Content-Type: application/json' \
  -d '{"password":"replace-with-the-ssh-password"}' \
  "$BASE/api/v1/agent/hosts/$HOST/credential"
curl -s -X POST -H "Authorization: Bearer $AGENT_KEY" "$BASE/api/v1/agent/hosts/$HOST/test" | jq .code
# 首次 host_key_unverified → 用 pending_token 确认
curl -s -H "Authorization: Bearer $AGENT_KEY" -H 'Content-Type: application/json' \
  -d '{"token":"<pending_token>"}' "$BASE/api/v1/agent/known-hosts/trust"

# 16) 一次性命令
curl -s -H "Authorization: Bearer $AGENT_KEY" -H 'Content-Type: application/json' \
  -d '{"host_id":1,"command":"uptime","timeout_ms":10000}' \
  "$BASE/api/v1/agent/commands"

# 17) 创建终端会话并（用支持自定义请求头的 WS 客户端）接入；
#     注意 Agent WS 同时需要 sessions + terminal_io，且不要发送 Origin 头。
curl -s -H "Authorization: Bearer $AGENT_KEY" -H 'Content-Type: application/json' \
  -d '{"host_id":1,"title":"agent-shell","cols":100,"rows":30}' \
  "$BASE/api/v1/agent/terminal/sessions"
# WebSocket URL（脚本/库）：
#   ws://$BASE/api/v1/agent/terminal/sessions/<id>/ws
#   Header: Authorization: Bearer $AGENT_KEY

# 18) 吊销 Key；之后任何请求返回 401 invalid_api_key
curl -s -b "$JAR" -H "X-CSRF-Token: $CSRF" -X POST "$BASE/api/v1/api-keys/2/revoke"

# 19) 错误示例：权限不足（403，带 required_permissions）；Cookie 调 Agent API（403 cookie_not_allowed）
curl -s -H "Authorization: Bearer $KEY" "$BASE/api/v1/agent/hosts"

# 20) SFTP（需要 sftp 权限；不发送 Origin/Cookie，Bearer 在请求头）
SFTP_KEY=$(curl -s -b "$JAR" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"name":"sftp-agent","permissions":{"sftp":true}}' "$BASE/api/v1/api-keys" | jq -r .key)
curl -s -H "Authorization: Bearer $SFTP_KEY" \
  "$BASE/api/v1/agent/sftp/hosts/$HOST/list?path=/etc"
curl -s -H "Authorization: Bearer $SFTP_KEY" -H 'Range: bytes=0-99' \
  -o part.bin "$BASE/api/v1/agent/sftp/hosts/$HOST/download?path=/var/log/syslog"
curl -s -X POST -H "Authorization: Bearer $SFTP_KEY" -H 'Content-Type: application/json' \
  -d '{"paths":["/etc/hosts","/etc/ssh"]}' -o files.zip \
  "$BASE/api/v1/agent/sftp/hosts/$HOST/download/zip"
curl -s -X POST -H "Authorization: Bearer $SFTP_KEY" \
  --data-binary @local.txt "$BASE/api/v1/agent/sftp/hosts/$HOST/upload?path=/tmp/local.txt"

# 21) 监控读取（需要 metrics 权限；只读）
METRICS_KEY=$(curl -s -b "$JAR" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"name":"metrics-agent","permissions":{"metrics":true}}' "$BASE/api/v1/api-keys" | jq -r .key)
curl -s -H "Authorization: Bearer $METRICS_KEY" "$BASE/api/v1/agent/monitoring/status"
curl -s -H "Authorization: Bearer $METRICS_KEY" \
  "$BASE/api/v1/agent/hosts/$HOST/monitoring/history?range=6h&bucket=auto"
curl -s -H "Authorization: Bearer $METRICS_KEY" "$BASE/api/v1/agent/hosts/$HOST/monitoring/latest"
curl -s -H "Authorization: Bearer $METRICS_KEY" "$BASE/api/v1/agent/hosts/$HOST/monitoring/processes"
```

## 8. 尚未实现的接口（规划中，勿依赖）

- 前端静态资源嵌入已实现（见 5.0 与 `backend/README.md`）；前端页面的后续阶段（终端、SFTP 传输队列、监控图表、
  主机/API Key/审计管理等视图）仍在并行交付，**不属于 API 范围**；本文档仅覆盖 HTTP 接口。
- SFTP 文件接口与主机监控采集/查询已实现（Web API 5C/5D 与 Agent API 5E.9/5E.10）；SFTP 传输队列的 UI/前端部分、
  监控采集的 UI 属于前端任务；
- API Key 过期/轮换、Rate limit、按主机限定作用域（未批准）；
- 审计导出/保留清理、日志轮转；
- 后台定时主机状态探测（当前仅按需 `POST /hosts/{id}/test`）；
- 版本信息、Prometheus 指标、CLI 等（需求中明确不做或属于后续阶段）。

后续新增接口会补充到本文档，并保持 `/api/v1` 前缀与错误格式一致。
