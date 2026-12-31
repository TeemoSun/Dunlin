<div align="center">

# Dunlin

**轻量、稳定、会话可接回的自托管 Web 终端**

[![License: MIT](https://img.shields.io/badge/License-MIT-3fb950)](./LICENSE)
![Status](https://img.shields.io/badge/status-requirements%20planning-6b7280)

</div>

---

> **项目状态**：需求规划阶段，尚未开始实现。功能范围与交付分期见 `docs/`。

Dunlin 是一个面向个人 / 小型自托管场景的 Web 终端。核心理念是：**浏览器只是终端窗口，SSH 会话由服务端持有**。刷新页面、切换网络、关闭标签页或短暂断网后，重新打开仍可接回原来的会话与终端画面。

## 目标

- **会话不丢**：服务端保持 SSH 连接；浏览器断开后自动挂起，重连自动接回；通过历史回放 + 服务端终端快照恢复画面。
- **轻量流畅**：Go 后端 + React 前端，单二进制、内嵌前端静态资源；SQLite 存储；Docker 分发。
- **功能够用**：主机与凭据管理、多标签终端、SFTP 文件管理、主机监控采集，以及供 Agent 使用的 API。
- **自托管**：个人使用、单管理员登录，支持 TOTP、审计日志与反向代理部署。

## 计划中的 v1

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

## 许可证

[MIT](./LICENSE)
