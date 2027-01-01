<div align="center">

# Dunlin

**轻量、稳定、会话可接回的自托管 Web 终端**

[![License: MIT](https://img.shields.io/badge/License-MIT-3fb950)](./LICENSE)
![Status](https://img.shields.io/badge/status-early%20development-6b7280)

</div>

---

> **项目状态**：v1 功能已全部实现并通过自动化测试与本地构建：后端（认证、主机与 SSH、终端、SFTP、监控、Agent API）、正式 React 前端（含 `/quick` 快速连接）与 Docker/GHCR 分发均已交付；真机长时间验收（真实 NAS 与多主机连续采集）尚未执行。范围决策见 [`docs/feature-decisions.md`](./docs/feature-decisions.md)，v1 实现进度见下表与 [`docs/delivery-plan.md`](./docs/delivery-plan.md)。

Dunlin 是一个面向个人 / 小型自托管场景的 Web 终端。核心理念是：**浏览器只是终端窗口，SSH 会话由服务端持有**。刷新页面、切换网络、关闭标签页或短暂断网后，重新打开仍可接回原来的会话与终端画面。

## 当前进度

| 部分 | 状态 |
| --- | --- |
| 需求规划、范围审查、交付分期 | 已完成，见 [`docs/`](./docs/)；v1 功能已实现，真机长时间验收待执行 |
| 后端：认证、SQLite、TOTP、审计、主机 / 凭据 / SSH 连接 | 已完成，见 [`backend/`](./backend/) |
| 后端：终端会话保活 / WebSocket | 已完成，见 [`backend/API.md`](./backend/API.md) 的 5B 节 |
| 后端：SFTP、监控采集、Agent API / API Key | 已完成（SFTP、监控采集与保留、API Key 管理与 7 项权限、Agent API 含 SFTP / 监控读取端点） |
| 后端：测试、E2E 与性能基准 | 已完成：空闲 RSS 约 15–18 MiB（达标），每终端会话约 12 MiB（默认 1000 行回滚），基准与复现命令见 [`backend/README.md`](./backend/README.md) 的“性能与内存” |
| 前端：Tideline 界面 Demo 与设计系统 | 已完成：静态 HTML 视觉稿在 [`design/demo/`](./design/demo/)，设计规范在 [`DESIGN.md`](./DESIGN.md)；正式 React 实现已按此落地 |
| 前端：正式 React 实现 | 已完成：应用壳、认证流程、主题与双语、设计系统、Servers CRUD（含颜色/图标）、API keys、Audit log、Settings、终端工作台（xterm.js + 会话保活/接回/多标签/搜索/移动按键/标签分组拖拽与右键菜单/双指缩放与长按选择/快捷键帮助）、快速连接 `/quick` 页面（不保存主机、一次性凭据、跳板机/代理、主机密钥确认与重试、快速会话工作区）、Files（SFTP 浏览/操作/上传下载/Range 续传/流式 zip/预览/客户端传输队列）、Monitor（真实数据：CPU / 内存 / 网络信号图、1h/24h/7d、Top 进程、Now 读数、采集状态与失败提示）、侧栏折叠与宽度调节、移动端底部标签栏、加载骨架；337 项前端测试通过 |
| 前端嵌入与单二进制 | 已完成：`backend/internal/webui` 用 `go:embed` 提供 SPA 与静态资源；`make build` 或 Docker 镜像会自动构建前端并嵌入（干净 checkout 未构建时显示占位页） |
| Docker 镜像、Compose 与 GHCR 工作流 | 已启用：GitHub Actions 在推送到 `main` 时构建并推送 `ghcr.io/teemosun/dunlin`（镜像内由 Node 阶段构建并内嵌前端） |

## 界面 Demo

前端目前有一个纯静态的 HTML/CSS/JS 风格 Demo，覆盖终端、文件、监控、服务器管理、API Key、审计日志、设置，以及登录 / 初始化 / TOTP / 恢复码 / 主机指纹确认、会话列表与关闭确认、SFTP 文件详情与传输队列、空状态与错误状态。设计规范见 [`DESIGN.md`](./DESIGN.md)。所有主机、指标和文件数据都是合成示例；表单不真实提交，部分按钮仍是视觉占位。

```bash
cd design/demo
python3 -m http.server 4173
# http://localhost:4173/
# http://localhost:4173/?page=servers   （服务器管理）
# http://localhost:4173/?view=monitor   （监控页）
```

Demo 的视觉方向是 **Tideline（潮位站 / 现场记录）**。入口与参数说明见 [`design/demo/README.md`](./design/demo/README.md)。

![Dunlin terminal demo](design/demo/preview/terminal-dark.png)

## 目标

- **会话不丢**：服务端保持 SSH 连接；浏览器断开后自动挂起，重连自动接回；通过历史回放 + 服务端终端快照恢复画面。
- **轻量流畅**：Go 后端 + React 前端，单二进制、内嵌前端静态资源；SQLite 存储；Docker 分发。
- **功能够用**：主机与凭据管理、多标签终端、SFTP 文件管理、主机监控采集，以及供 Agent 使用的 API。
- **自托管**：个人使用、单管理员登录，支持 TOTP、审计日志与反向代理部署。

## v1 目标范围

- SSH：密码 / 私钥认证、主机指纹校验、跳板机、SOCKS5/HTTP 代理、快速连接
- 终端：服务端会话保活、断线重连与画面恢复、多标签、搜索、复制粘贴、主题、移动端支持
- 主机：分组、加密凭据、在线状态、按主机设置
- 文件：SFTP 浏览 / 上传 / 下载 / 常用文件操作 / 预览 / 传输队列
- 监控：每 60 秒通过 SSH 采集主机指标并存入 SQLite（默认保留 1 年），配套监控界面
- 安全：单管理员、TOTP、审计日志、活跃会话管理、登录限流
- 自动化：Agent API + API Key（每个 Key 独立配置权限）
- 部署：Docker（linux/amd64）、GHCR 自动构建、反向代理兼容

## 文档

- [功能候选清单](./docs/feature-candidates.md)
- [功能范围决策记录](./docs/feature-decisions.md)
- [需求范围审查](./docs/scope-review.md)
- [v1 交付分期](./docs/delivery-plan.md)
- [产品上下文](./PRODUCT.md)
- [开发约定](./AGENTS.md)
- [后端说明](./backend/README.md) · [后端 API](./backend/API.md)
- [设计系统](./DESIGN.md)
- [界面 Demo 说明](./design/demo/README.md)
- [部署指南](./docs/deployment.md)
- [使用说明与快捷键](./docs/usage.md)

## 仓库结构

```text
backend/          Go 后端：认证、主机、SSH 连接层、终端会话、SFTP、监控、Agent API
design/demo/      Tideline 静态界面 Demo、字体与预览图
DESIGN.md         设计系统（token、组件、规范）
docs/             需求、决策、审查、交付分期与部署指南
Dockerfile        镜像构建（Node 构建前端 → Go 构建 → 运行阶段）；docker/ 为入口与健康检查脚本；docker-compose.yml 为部署示例
Makefile          常用构建入口（frontend / build / test / bench / docker）
scripts/          sync-web.sh：把前端产物同步到 Go 的 go:embed 目录
frontend/         React 应用（Vite + TypeScript），构建产物经 make 同步后嵌入二进制
.github/workflows/ Docker 镜像构建与 GHCR 推送
PRODUCT.md        产品上下文
AGENTS.md         项目开发约定
README.md         本文件
```

## 本地开发

```bash
cd backend
export DUNLIN_ENCRYPTION_KEY="$(openssl rand -base64 32)"
go test -count=1 ./...
go run ./cmd/dunlin
```

后端默认监听 `127.0.0.1:8080`，全部配置通过 `DUNLIN_*` 环境变量注入，详见 [`backend/README.md`](./backend/README.md)。含真实界面的二进制用 `make build`（会先构建 `frontend/` 并同步嵌入）；只跑后端时，干净 checkout 下前端路径会显示“前端未构建”占位页。前端开发与测试见 [`frontend/README.md`](./frontend/README.md)。协作与提交约定见 [`AGENTS.md`](./AGENTS.md)。

## 验证现状与待办（v1）

- 已完成：`go test -count=1 ./...` 全部通过；`frontend` 的 `tsc --noEmit`、337 项 Vitest 与 `npm run build` 通过；`make build` 产出含真实前端的单二进制；GHCR 镜像由 `.github/workflows/docker.yml` 在 `main` 推送后构建。
- 尚未执行（需要真实环境）：在真实 NAS 与多台测试主机上完成 M1 出口的“5 分钟以上空闲、断网重连、刷新后接回原会话”人工验收，以及 M3 出口的“多台主机连续采集一周无异常、SQLite 体积与保留清理符合预期”的长时间运行验收。
- 文档层面的细节写入位置：[`docs/delivery-plan.md`](./docs/delivery-plan.md)（分期出口与当前状态）、[`frontend/README.md`](./frontend/README.md)（前端各页面的限制）、[`backend/README.md`](./backend/README.md)（后端限制）。


## 部署

镜像发布在 `ghcr.io/teemosun/dunlin`（仅 `linux/amd64`），由 GitHub Actions 构建，镜像内已包含由当前前端源码构建的 React UI。本地构建前端并嵌入二进制可用 `make frontend && make build`（或直接 `make build`，缺产物时会先构建前端）。先按 [部署指南](./docs/deployment.md) 生成并保管 `DUNLIN_ENCRYPTION_KEY`（必填；丢失后已加密的主机凭据与 TOTP secret 无法恢复），然后：

```bash
export DUNLIN_ENCRYPTION_KEY="$(cat /path/to/dunlin-key)"
docker compose up -d
curl -fsS http://127.0.0.1:8080/healthz
```

Compose 只发布到 `127.0.0.1:8080`；对外访问请用 Nginx / Caddy 等反向代理终止 TLS。镜像标签、GHCR 可见性、反向代理、健康检查与备份/恢复见 [部署指南](./docs/deployment.md)。

## 许可证

[MIT](./LICENSE)
