# Dunlin 开发约定

本文件是给参与本仓库的开发者与 AI 智能体阅读的项目级约定。功能范围以 `docs/feature-decisions.md` 为准，进度与入口见 `README.md`，产品上下文见 `PRODUCT.md`。

## 项目概览

- **Dunlin**：Go 后端 + React 前端的自托管 Web 终端。核心是"浏览器只是窗口，SSH 会话由服务端持有"。
- 技术约束：单管理员、SQLite、全部配置走 `DUNLIN_*` 环境变量、单二进制并内嵌前端、Docker（仅 linux/amd64）、MIT 许可证。
- 后端位于 `backend/`；正式 React 前端位于 `frontend/`；Tideline 静态界面 Demo 位于 `design/demo/`；需求与交付文档位于 `docs/`。

## 目录与写作用域

| 路径 | 内容 | 谁可以写 |
| --- | --- | --- |
| `backend/` | Go 后端、迁移、测试、`backend/README.md`、`backend/API.md` | 后端子智能体 / lead |
| `frontend/` | 正式 React 前端（Vite + TypeScript）：组件、页面、样式、测试与说明 | 前端实现子智能体 / lead |
| `design/demo/` | Tideline 静态 HTML Demo、字体、预览图与说明（视觉参考，非正式实现） | 前端设计任务 / lead |
| `backend/internal/webui/`、`Makefile`、`scripts/` | 前端嵌入（go:embed）与构建入口 | lead / 构建任务 |
| `docs/` | 功能候选、范围决策、审查、交付分期、部署 | lead；改变已确认范围需用户同意 |
| `PRODUCT.md`、`README.md`、`AGENTS.md` | 产品上下文、项目说明、本文件 | lead / 用户确认 |

规则：

- 每个智能体只能写分配任务上标注的写作用域；不要顺手改别人的文件。
- 后端子智能体不写 `docs/`、`design/`、`PRODUCT.md`、根 `README.md`、`LICENSE`、根 `.gitignore`。
- `.impeccable/` 是本地设计工作区，被忽略，不提交；`design/demo/preview/` 下的截图可以提交。
- 不要提交密钥、`.env`、数据库文件、运行数据或真实主机地址/凭据。

## 任务与子智能体

- 任务以共享任务板为准；先读取任务完整描述并 claim，再动手；完成后标记 complete 并向 lead 汇报。
- 子智能体**不运行 git commit / push / checkout / reset**；由 lead 验证测试与 diff 后提交。
- 每个后端子智能体完成当前阶段后停下，不要自行开始下一阶段。lead 验证、提交后再分配下一阶段任务。
- 当前后端阶段、负责人与进度以任务板及 `README.md` 的进度表为准；写作用域相同的不同阶段任务不应同时进行。
- 后端实现者只负责 `backend/`；前端设计/实现者只负责 `design/demo/` 或 `frontend/`；lead 负责验收、提交与整合。
- 正式前端在 `frontend/`（Vite + React + TypeScript），以 `DESIGN.md` 为准、`design/demo/` 为已确认的视觉稿；一个阶段可有一个前端子智能体，不同阶段可并行于独立 git worktree，由 lead 合并。未经用户确认，不改已定视觉方向。
- `frontend/` 构建产物不提交：用 `make build`（或 `make frontend && make sync-web && make build`）把 `frontend/dist` 同步到 `backend/internal/webui/dist` 后嵌入 Go 二进制；Docker 在 Node 阶段构建前端。干净 checkout 未构建时后端返回“前端未构建”占位页，这是预期行为。CSP 保持 `script-src 'self'; style-src 'self'`，不要引入内联脚本/样式或 CDN。
- 讨论状态、阻塞与验证结果写入任务说明或汇报；不要只口头完成而不留证据。

## 提交与推送（git）

- 主分支：`main`。提交信息使用 Conventional Commit 风格，例如：
  - `feat(backend): add terminal session reattach and websocket protocol`
  - `design: add servers, API keys, audit and settings screens`
  - `docs: update README and add development conventions`
- **按模块、阶段分别提交**：某个验证过的一部分完成后就单独提交并推送，不要等全部完成再一次性提交。验证失败或半成品不要提交；不要把仍在进行的后端改动混进前端/文档提交。
- 提交前检查 `git status` / `git diff --cached --name-only`，确保暂存区只有本模块文件。
- 如直连 GitHub 超时，可对单条命令临时指定可用代理：
  `HTTPS_PROXY=http://<proxy-host>:<port> HTTP_PROXY=http://<proxy-host>:<port> git push origin main`
  不要把代理地址写入仓库配置、全局 git 配置或提交信息。
- 推送后用 `git ls-remote origin refs/heads/main` 或 `git status -sb` 确认远端已更新；推送失败要说清楚，不要假装成功。

## 后端约定

- 模块路径：`github.com/teemosun/dunlin/backend`；Go 1.26+（本机 1.27）；`CGO_ENABLED=0`，SQLite 用 `modernc.org/sqlite`。
- 代码在 `backend/cmd/dunlin` 与 `backend/internal/...`；所有配置为 `DUNLIN_*` 环境变量，不读配置文件。
- 必填密钥：`DUNLIN_ENCRYPTION_KEY`（32 字节 Base64 或 64 位 hex）。不自动生成、不落盘、不写日志。
- 迁移：放 `backend/internal/database/migrations/`，新增迁移文件，不要修改已应用的迁移。SQLite WAL；当前 schema 版本在 `schema_migrations`。
- 统一 SSH 连接层：`internal/sshconn` 与 `hosts.DialHost` / `hosts.DialQuick`。终端、SFTP、监控与状态探测必须复用，不能另写拨号逻辑；每一跳都要做 known_hosts 校验。
- 主机密钥流程：首次连接返回 `host_key_unverified` + pending token，管理员确认后调用 `/api/v1/known-hosts/trust`；指纹变化必须返回 `host_key_mismatch` 并拒绝，不能用 trust 覆盖。
- 凭据只写不下发：密码、私钥、口令、代理密码仅通过专用接口写入，响应/列表只有存在性布尔值；使用 `internal/secretbox`（AES-GCM，AAD 绑定主机与字段）。
- API 约定：路径前缀 `/api/v1`，CSRF 用 `X-CSRF-Token` 请求头 + 同源校验，认证走 HttpOnly Cookie；错误用统一 JSON 格式。连接测试/快速连接返回 `HTTP 200 + {"ok":false,"code":...}` 的例外见 `backend/API.md`。
- 新增环境变量同步写入 `backend/README.md`；接口、结果码、审计动作同步写入 `backend/API.md`。
- 审计不含凭据、token、恢复码、会话令牌或密钥；日志同理。测试需覆盖"不泄露"。
- 新依赖需在汇报中说明理由、许可证与内存影响；优先零新增依赖。不得复制 Sshwifty（AGPL-3.0）或 Nexus Terminal（GPL-3.0）的代码与素材；本项目采用 MIT。
- 完成后必须真实运行并报告：`go test -count=1 ./...`、`go vet ./...`、`CGO_ENABLED=0 go build ./...`；可为关键并发/协议路径加 `-race`。不要报告未运行的测试。

## 前端与设计约定

- 已确认的视觉方向是 **Tideline**（潮位站 / 现场记录）：深海松石色侧栏、海图纸浅色与夜航深色主题、Archivo + JetBrains Mono、缺口圆环品牌标记与 `Session rejoined` 条带。参考 `design/demo/`。
- 颜色、字体、间距等 token 在 `DESIGN.md`（并以 `design/demo/styles.css` 为已确认的视觉稿参考）；正式 React 实现已完成（`frontend/`），修改 UI 时沿用其中 token 与组件，不把 demo 的 CSS 直接整段搬成组件样式。
- 字体为自托管 WOFF2，许可证文件在 `design/demo/assets/fonts/`；不要删除 OFL 文件。不要依赖未验证的 CDN。
- Demo 中所有数据必须标记为合成示例；不要把演示值当作真实指标或业绩。未接后端的表单/按钮需要在 README 或汇报中指明。
- 已设计页面：终端工作台、Files（含文件详情与传输队列）、Monitor、Servers CRUD、API Keys、Audit log、Settings；认证流程（登录 / 首次初始化 / TOTP 绑定与验证 / 恢复码 / 主机指纹确认与指纹变化）、会话列表与关闭标签确认、SFTP 文件操作与传输队列、空状态与错误状态。设计规范见 `DESIGN.md`。
- 新页面须沿用 `DESIGN.md` 的 token 与组件约定，并同步更新该文件与 `frontend/README.md`；构建产物不提交。
- 修改 UI 后做渲染检查：桌面 1440×900 与手机 390×844 至少各看一次，检查亮/暗主题；运行
  `~/.agents/skills/impeccable/scripts/impeccable detect --json design/demo/index.html design/demo/styles.css design/demo/app.js`
  目标为 0 条可修复发现；新增/修改的状态要截图确认。
- 修改前端后必须实际运行并报告：`cd frontend && npx tsc --noEmit`、`npx vitest run`、`npm run build`；需要验证内嵌界面时再运行 `make build` 并用临时数据目录启动二进制做真实页面检查。不要报告未运行的测试。
- 新界面必须沿用既有组件词汇（按钮、输入框、表格、面板、`button-primary` 等）与最低可访问性基线；不要为了视觉牺牲终端显示面积或重新引入 WebGL/xterm 之外的渲染依赖。

## 范围提醒

- 不做（本期）：多用户与角色、RDP/VNC/Telnet、端口转发、SSH Agent Forwarding、SSH 证书、keyboard-interactive、命令片段、分屏、在线文件编辑、主机搜索/收藏、通知中心、PWA、原生 App、插件系统、AI 助手、自动化编排、无障碍专项。
- 不确定或需要新增范围时，先问用户；不要把候选清单里的"以后"当作已批准。
- 监控数据默认保留 1 年（可配置），Top 进程同保留期；采集为 SSH 定时拉取，不用 agent；监控界面与读取 API 已实现（见 `frontend/` 与 `backend/API.md` 5D）。
- API Key 权限必须每个 Key 独立配置；Agent API 具备主机、会话、终端交互、一次性命令、SFTP、监控读取、审计读取能力。
- 主机 CRUD 使用 `PUT` 整份替换；跳板机只可引用已保存主机；跳板机与出站代理互斥；跳板链最多 5 跳；删除主机不删除 known_hosts。

## 开发环境

- 目标运行环境为 Linux / Docker（linux/amd64）；开发使用 Go 1.26+（当前本机 1.27）与 Node 24。
- 机器资源有限时避免并行跑重型构建或大范围 `-race`；测试以可重复、可验证为先。
- Docker 分发目标：`ghcr.io/teemosun/dunlin`，GitHub Actions 构建 `linux/amd64`，配置全部注入环境变量。
