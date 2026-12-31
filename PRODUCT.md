# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

Go 后端 + React 前端（用户已确定）；SQLite；单二进制运行，前端静态资源通过 `go:embed` 嵌入；Docker 分发（仅 linux/amd64，镜像发布到 GHCR）；所有配置走环境变量；许可证 MIT。

## Users

主要使用者是作者本人：在 NAS（FnOS、Docker）上自托管，通过桌面浏览器管理并连接 Linux 主机，手机浏览器只作应急使用。项目同时开源给其他自托管用户，但每个部署仍然只有一个管理员，不做多用户。

## Product Purpose

Dunlin 是一个轻量、稳定、会话可接回的自托管 Web 终端。它解决的核心问题是：浏览器刷新、切换网络、关闭标签页或短暂断网时，SSH 会话不要被中断。成功标准是：重新打开后仍能接回同一个 SSH 会话并恢复终端画面；交互流畅；常驻内存低；主机、终端、SFTP、监控与 Agent API 在一个界面内够用即可，不发展成运维平台。

## Positioning

浏览器只是窗口，SSH 会话与终端状态由服务端持有；不依赖目标机安装 tmux。与 ttyd / Lucky 相比，它保留断线后的会话与画面；与 Nexus Terminal / Termix 相比，它刻意保持单管理员、单二进制、低占用和有限功能范围。

## Operating Context

- 部署在 NAS 的 Docker 中，本地设置反向代理（Lucky）暴露 HTTPS，也可能通过 Tailscale 直连。
- 通过 SSH 管理 Linux 主机：密码或私钥、跳板机、SOCKS5/HTTP 出站代理；SFTP 文件管理与主机监控采集复用同一条连接路径。
- 每 60 秒采集主机指标写入 SQLite，默认保留 1 年；监控界面需要，已有 Demo 设计方向，最终形态待定。
- 单管理员登录，TOTP 二次验证，审计日志，活跃登录会话管理；Agent 通过 API Key 调用 Agent API，每个 Key 单独配置权限。
- 界面需要中文与英文，桌面浏览器为主，移动端适配为应急使用。

## Capabilities and Constraints

- 本期已确认的完整范围以 `docs/feature-decisions.md` 为准；当前已进入实现阶段：后端基础在实现中，前端已有风格 Demo，正式 React 前端尚未开始。
- 明确不做：多用户与角色、RDP/VNC/Telnet、端口转发、SSH Agent Forwarding、SSH 证书、键盘交互式认证、远端同步/导入导出、命令片段、分屏、全局命令面板、在线文件编辑、主机搜索/收藏、通知中心、PWA、桌面/手机原生 App、插件系统、AI 助手、自动化编排、无障碍专项（屏幕阅读器/高对比度）。
- 技术约束：SQLite；全部配置为环境变量；单二进制；Docker 仅 linux/amd64；不做子路径部署；默认跟随系统主题；不使用 WebGL 渲染器。
- 会话行为：不自动回收会话，只通过会话列表手动清理；关闭标签时由用户选择挂起或结束 SSH；服务重启后不恢复会话。
- 安全约束：加密主密钥来自环境变量，不能随 SQLite 文件一起泄露；凭据明文不下发前端或 API；登录失败锁定与自动封禁必须可恢复。
- 文件传输：仅单文件下载支持断点续传；多文件打包为流式 zip，不支持续传。
- 依赖与许可证：项目采用 MIT；不得复制 Sshwifty（AGPL-3.0）或 Nexus Terminal（GPL-3.0）的代码与素材。
- 尚未决定：正式品牌资产与 Logo、监控页面的最终稿、监控指标的分维度口径与 Top 进程 N 值（建议 5）、API Key 权限矩阵细节、加密主密钥备份/轮换流程。

## Brand Commitments

- 项目名：Dunlin。
- 许可证：MIT。
- 视觉方向已确认为 **Tideline**（潮位站 / 现场记录，见 `design/demo`）；目前没有正式 Logo、口号或品牌素材，Demo 中的标记与字体仍属方向草案。
- 用户明确认为 Nexus Terminal 的页面审美不佳；新设计不沿用它的界面观感。

## Evidence on Hand

- 需求与决策文档：`docs/feature-candidates.md`、`docs/feature-decisions.md`、`docs/scope-review.md`、`docs/delivery-plan.md`。
- 前端风格 Demo：`design/demo`（含暗 / 亮主题、终端 / 文件 / 监控视图与 `preview/` 截图）；尚无正式 React 前端实现。
- 后端基础实现：`backend/`（认证、TOTP、审计、SQLite 等第一阶段已完成；主机 / SSH 等后续阶段进行中）。
- 尚无生产运行数据、正式 Logo 或品牌素材。
- 没有可引用的客户、业绩、基准数据或外部证言；界面演示中的数据必须标为合成示例。

## Product Principles

1. **会话优先**：恢复连接与保留工作状态高于一切装饰；界面先让人看清会话处于连接、挂起、重连还是已结束。
2. **轻量克制**：内存、响应速度和清晰度优先于功能数量；不把可用单机工具做成运维平台。
3. **单用户安心**：自托管、单管理员、安全默认；所有凭据与密钥处理可解释、可备份、可恢复。
4. **状态可读**：连接状态、动作结果和错误原因明确可见，用户永远知道当前能做什么。
5. **路径一致**：终端、SFTP、监控和 Agent API 使用同一套连接路径与安全校验，避免“一个地方能连、另一个地方不能连”。

## Accessibility & Inclusion

没有已确认的专项无障碍承诺；当前规划不做屏幕阅读器和高对比度专项（决策 C29 / I16）。键盘焦点、基本对比度和表单语义仍应作为界面质量基线，不作为新增功能范围。
