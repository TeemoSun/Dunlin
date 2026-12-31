# Dunlin 后端 API（当前实现）

> 适用范围：BT1「后端基础与认证」+ BT2「主机、凭据与 SSH 连接」。当前暴露认证、会话、TOTP、审计查询、
> 主机/分组/凭据/known_hosts、SSH 连接测试与快速连接、健康检查；终端 WebSocket、SFTP、监控采集、
> API Key/Agent API 等尚未实现。实现与本文不一致时以实现为准并请提 issue/修正文档。
>
> 接口路径全部为 `/api/v1/...`，仅 `/healthz` 例外。基地址即部署访问源（如 `https://dunlin.example.com`）。
> 子路径部署（`BASE_PATH`）不支持。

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
- **安全响应头**：每个响应都带 `Content-Security-Policy`、`X-Content-Type-Options: nosniff`、
  `X-Frame-Options: DENY`、`Referrer-Policy: no-referrer`、`Permissions-Policy`、
  `Cross-Origin-Opener-Policy: same-origin`、`Cross-Origin-Resource-Policy: same-origin`、
  `Cache-Control: no-store`、`X-Request-ID`；HTTPS（或 `DUNLIN_PUBLIC_URL` 为 https）时还带
  `Strict-Transport-Security: max-age=31536000`。CSP 见 README「安全响应头」。
- **请求 ID**：每个响应带 `X-Request-ID`（服务端生成，忽略客户端传入值）；同一请求的访问日志与审计条目
  `request_id` 相同。
- **未知路径/方法**：返回 `404 {"error":{"code":"not_found",...}}`（包括已知路径上的错误方法；不返回 405）。
- **CORS**：未启用。只接受同源浏览器请求；跨源请求会在 CSRF/Origin 中间件被拒绝。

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

### WebSocket 同源约定（预留）

本期没有 WebSocket 接口；终端等后续接口必须遵守：

- Cookie 鉴权的 WebSocket 握手必须带 `Origin`，且与部署源一致；缺失、`null` 或不匹配一律拒绝
  （实现位于 `internal/httpapi` 的 `(*Server).WebSocketOriginAllowed`）。
- 不得用查询参数或 Cookie 传递除会话 Cookie 之外的凭据；后续非浏览器客户端改用 API Key 鉴权（另行设计）。
- 反向代理需转发 `Upgrade`/`Connection` 并关闭缓冲。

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
| 413 | `request_too_large` | 请求体超过 1 MiB |
| 415 | `unsupported_media_type` | 请求体接口的 `Content-Type` 不是 `application/json` |
| 429 | `account_locked` | 账号因连续密码失败被临时锁定（带 `retry_after`/`Retry-After`） |
| 429 | `rate_limited` | 客户端 IP 因失败次数过多被临时封禁（带 `retry_after`/`Retry-After`） |
| 429 | `too_many_attempts` | 单个 MFA challenge 的错误次数耗尽；需重新登录（无 `retry_after`） |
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
  - `outcome`：`success` 或 `failure`。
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
- 错误：400 `validation_error`（limit/before/outcome 非法，action 过长）；401 `unauthenticated`。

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

### 5A.7 安全说明

- 所有主机、分组、凭据、known_hosts 接口都要求管理员会话；不安全方法还要求 CSRF token。
- 主机凭据/代理密码仅存在于请求体与服务端内存中的连接尝试期间；不写入响应、日志、审计或错误消息。
- 主机密钥**不会**自动信任：未固定 → `host_key_unverified` + pending token；指纹变化 → `host_key_mismatch`，
  即使持有旧的 pending token 也不能覆盖不同指纹。
- 连接测试/探测不写审计，避免探测噪声；主机、分组、凭据与 known_hosts 的变更写入审计（见第 6 节）。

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

## 8. 尚未实现的接口（规划中，勿依赖）

- 终端 WebSocket、SFTP 文件接口、主机监控采集与查询（SSH 统一连接层 `hosts.DialHost`/`DialQuick` 已就绪，后续复用）；
- API Key 管理与 Agent API（`Authorization` 头等尚未定义）；
- 审计导出/保留清理、日志轮转；
- 后台定时主机状态探测（当前仅按需 `POST /hosts/{id}/test`）；快速连接不接受的终端设置；
- 版本信息、Prometheus 指标、CLI 等（需求中明确不做或属于后续阶段）。

后续新增接口会补充到本文档，并保持 `/api/v1` 前缀与错误格式一致。
