---
name: Dunlin
description: 轻量、稳定、会话可接回的自托管 Web 终端
colors:
  accent: "#80D5C6"
  accent-strong: "#A0E7DA"
  accent-ink: "#06201C"
  accent-tint: "rgba(128, 213, 198, 0.10)"
  accent-tint-strong: "rgba(128, 213, 198, 0.18)"
  bg: "#091316"
  surface: "#0D1A1E"
  panel: "#0E1D21"
  panel-2: "#14292E"
  line: "#1B3237"
  line-soft: "#172B30"
  line-strong: "#28474D"
  text: "#E8F0EC"
  text-2: "#B6C8C4"
  text-3: "#8BA29F"
  text-4: "#6C827F"
  rail: "#0B1B1F"
  rail-2: "#10262B"
  rail-active: "#173A3F"
  rail-text: "#E7F0EC"
  rail-muted: "#90A8A4"
  rail-faint: "#7B9390"
  rail-accent: "#8FE0D2"
  rail-line: "rgba(214, 235, 230, 0.10)"
  terminal-bg: "#061012"
  terminal-bar: "#0B2023"
  terminal-line: "#18353A"
  terminal-text: "#D6E5E0"
  terminal-strong: "#F2FAF7"
  terminal-muted: "#819894"
  terminal-faint: "#728C88"
  terminal-accent: "#8FE0D2"
  terminal-blue: "#8AB7E4"
  terminal-green: "#8FD2A6"
  terminal-yellow: "#D9BC85"
  terminal-red: "#E28674"
  warn: "#D8B477"
  danger: "#E68772"
  success: "#8BD1A4"
  warn-tint: "rgba(216, 180, 119, 0.14)"
  danger-tint: "rgba(230, 135, 114, 0.14)"
  success-tint: "rgba(139, 209, 164, 0.14)"
  chart-memory: "#8AB7E4"
  chart-network: "#D9BC85"
  light-accent: "#0F766E"
  light-accent-strong: "#0B625B"
  light-accent-ink: "#F1FBF8"
  light-accent-tint: "rgba(15, 118, 110, 0.10)"
  light-accent-tint-strong: "rgba(15, 118, 110, 0.16)"
  light-bg: "#E8EDE7"
  light-surface: "#EFF4EF"
  light-panel: "#F6F9F5"
  light-panel-2: "#E7EEE8"
  light-line: "#D0DDD4"
  light-line-soft: "#DFE8E1"
  light-line-strong: "#B4C8BE"
  light-text: "#142A2C"
  light-text-2: "#3A5453"
  light-text-3: "#536B69"
  light-text-4: "#6F8582"
  light-warn: "#96631A"
  light-danger: "#A94B37"
  light-success: "#2E7B55"
  light-warn-tint: "rgba(150, 99, 26, 0.10)"
  light-danger-tint: "rgba(169, 75, 55, 0.10)"
  light-success-tint: "rgba(46, 123, 85, 0.10)"
  light-chart-memory: "#3F6E9E"
  light-chart-network: "#936B1E"
typography:
  display:
    fontFamily: "Archivo, PingFang SC, Noto Sans SC, Microsoft YaHei, ui-sans-serif, system-ui, sans-serif"
    fontSize: "22px"
    fontWeight: 600
    lineHeight: 1.1
    letterSpacing: "-0.03em"
  brand:
    fontFamily: "Archivo, PingFang SC, Noto Sans SC, Microsoft YaHei, ui-sans-serif, system-ui, sans-serif"
    fontSize: "21px"
    fontWeight: 600
    lineHeight: 1
    letterSpacing: "-0.035em"
  title:
    fontFamily: "Archivo, PingFang SC, Noto Sans SC, Microsoft YaHei, ui-sans-serif, system-ui, sans-serif"
    fontSize: "14px"
    fontWeight: 600
    lineHeight: 1.3
    letterSpacing: "-0.01em"
  panel-title:
    fontFamily: "Archivo, PingFang SC, Noto Sans SC, Microsoft YaHei, ui-sans-serif, system-ui, sans-serif"
    fontSize: "12.5px"
    fontWeight: 600
    lineHeight: 1.2
  body:
    fontFamily: "Archivo, PingFang SC, Noto Sans SC, Microsoft YaHei, ui-sans-serif, system-ui, sans-serif"
    fontSize: "13px"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "Archivo, PingFang SC, Noto Sans SC, Microsoft YaHei, ui-sans-serif, system-ui, sans-serif"
    fontSize: "11px"
    fontWeight: 500
    lineHeight: 1.2
  mono:
    fontFamily: "JetBrains Mono, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace"
    fontSize: "11px"
    fontWeight: 400
    lineHeight: 1.4
  terminal:
    fontFamily: "JetBrains Mono, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace"
    fontSize: "13px"
    fontWeight: 400
    lineHeight: 1.65
rounded:
  sm: "7px"
  md: "8px"
  lg: "9px"
  xl: "12px"
  pill: "999px"
spacing:
  "2": "2px"
  "4": "4px"
  "6": "6px"
  "8": "8px"
  "10": "10px"
  "12": "12px"
  "14": "14px"
  "16": "16px"
  "22": "22px"
  "28": "28px"
components:
  button:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.text-2}"
    rounded: "{rounded.md}"
    height: "32px"
    padding: "0 11px"
  button-primary:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.accent-ink}"
    rounded: "{rounded.md}"
    height: "32px"
    padding: "0 11px"
  button-primary-hover:
    backgroundColor: "{colors.accent-strong}"
    textColor: "{colors.accent-ink}"
  button-danger:
    backgroundColor: "transparent"
    textColor: "{colors.danger}"
    rounded: "{rounded.md}"
    height: "32px"
    padding: "0 11px"
  input:
    backgroundColor: "{colors.bg}"
    textColor: "{colors.text}"
    rounded: "{rounded.md}"
    height: "34px"
    padding: "0 10px"
  panel:
    backgroundColor: "{colors.panel}"
    rounded: "{rounded.xl}"
    padding: "12px 16px 14px"
  badge-neutral:
    backgroundColor: "{colors.panel-2}"
    textColor: "{colors.text-3}"
    rounded: "{rounded.pill}"
    padding: "2px 7px"
    typography: "{typography.mono}"
  badge-success:
    backgroundColor: "{colors.success-tint}"
    textColor: "{colors.success}"
    rounded: "{rounded.pill}"
    padding: "2px 7px"
    typography: "{typography.mono}"
  badge-warn:
    backgroundColor: "{colors.warn-tint}"
    textColor: "{colors.warn}"
    rounded: "{rounded.pill}"
    padding: "2px 7px"
    typography: "{typography.mono}"
  badge-danger:
    backgroundColor: "{colors.danger-tint}"
    textColor: "{colors.danger}"
    rounded: "{rounded.pill}"
    padding: "2px 7px"
    typography: "{typography.mono}"
---

# Design System: Dunlin

## Overview

**Creative North Star: "Tideline"（潮位站 / 现场记录）**

Dunlin 的界面是一间安静的海岸观测站：深色的主机侧栏像夜航时贴着海面的窗，主机与终端视图是摊开的海图纸，监控页是记录仪上共用一条时间轴的潮位曲线。产品面向个人与小团队的自托管场景，屏幕前的人往往正在处理一件具体的事——接回一个断过线的会话、确认一台新主机的指纹、找到一份备份。界面不表演，只把状态、连接和证据清楚地摆出来。

视觉语言的核心是**克制的工具感**：深海松石作为唯一的强调色，仅用于当前状态、主操作、选中行和实时读数；其余层次交给同一组青灰底色从 `bg → panel → panel-2` 逐级抬升，以及细而清楚的 1px 边线。字体只用两种：Archivo 负责界面与标题，JetBrains Mono 负责地址、端口、时间、计数、终端内容与一切"被测量"的东西。窗口框架和终端区域共同使用最深的墨色，让会话内容成为视觉重心；扫描性的面板一律安静，不再用装饰性的阴影、渐变或发光抢戏。

品牌标记是一个带缺口的圆环：一圈 76% 的环弧，加中心的圆点。缺口像潮位表上被标出的一处空档，也像一条会话在浏览器离开后留下的那段空白——因此它被复用在接回提示条、会话标签、状态说明这些"会话曾经断开又被接回"的时刻。

**Key Characteristics:**
- 深海松石单点缀，仅表状态、主操作与选中
- 青灰底色按 `bg → panel → panel-2` 三级抬升，1px 细边线承担分隔
- Archivo + JetBrains Mono 双字体分工，数据永远等宽
- 深色为默认主题，浅色是"海图纸"而不是简单反色
- 缺口圆环标记（notched ring + dot），只在品牌与状态处出现
- 终端显示面积优先，面板密度高但不拥挤

## Colors

这是一套以青灰为骨、松石为心跳的深色优先系统。深色主题（默认）用带绿调的近黑作海面，浅色主题像被日光照过的海图纸；两种主题共用同一套语义变量名，由 `:root[data-theme="light"]` 整组覆盖，不出现"暗色单独调圆角/间距"的例外。

### Primary
- **Sea Glass** (`#80D5C6`): 唯一强调色。主按钮、当前会话标签下划线、选中的表格行、信号图 CPU 曲线、焦点环的外圈。
- **Sea Glass Bright** (`#A0E7DA`): 强调色在 hover 时的提亮；深色主题下也用于侧栏品牌标记与当前导航项图标。
- **Sea Glass Ink** (`#06201C`): 强调色块上的文字（仅深色主题）。
- **Sea Glass Tint** (`rgba(128, 213, 198, 0.10)`): 选中行、选中标签页与轻量强调底；强度约 10%，绝不叠在强调文字下造成对比不足。
- **Sea Glass Tint Strong** (`rgba(128, 213, 198, 0.18)`): 悬停或需要再强一档的选中底。

### Secondary（数据与辅助表达）
- **Tide Blue** (`#8AB7E4`): 内存信号曲线、终端中的路径/信息/单元名、连接延迟等可测量信息。
- **Buoy Yellow** (`#D9BC85`): 网络信号曲线、糖黄色提示与注意力状态。
- **Kelp Green** (`#8FD2A6`): 终端里的成功输出、在线状态点、成功徽标；`--success` 与其同值。
- **Signal Red** (`#E68774`): 终端错误输出、危险操作文字、危险徽标；`--danger` 与其同值。
- **Warn Amber** (`#D8B477`): 警告语义（状态徽标、弱化提示），不与 Buoy Yellow 混用。
- 强调色是"状态"而不是"装饰"：一屏里出现强调色的地方应当能对应到一个当前状态或下一步动作。

### Neutral
- **Abyss** (`#091316`): 页面与主工作区底色。
- **Hull** (`#0E1D21`): 面板、表格、按钮、输入框外框内的标准底。
- **Deep Water** (`#14292E`): 面板内抬升层、分段控件的底、选中/悬停行底。
- **Line** (`#1B3237`) / **Line Soft** (`#172B30`) / **Line Strong** (`#28474D`): 分隔线、表格行线、控件边框；悬停与选中边框用 Strong。
- **Foam** (`#E8F0EC`): 主文字与标题。
- **Mist** (`#B6C8C4`): 次级文字、正文默认色。
- **Slate** (`#8BA29F`): 元信息、字段标签、表头。
- **Fog** (`#6C827F`): 更弱的提示与占位，低于此不再作为正文文字（仅图形/分隔用途）。

### Sidebar（夜航层）
- **Night Harbor** (`#0B1B1F`): 主机侧栏底，独立于主区域的更深一层。
- **Harbor Shelf** (`#10262B`): 侧栏内的悬停与次级区块。
- **Harbor Active** (`#173A3F`): 当前主机/导航项底，配 1px `rgba(143,224,210,0.16)` 描边。
- **Harbor Text / Muted / Faint** (`#E7F0EC` / `#90A8A4` / `#7B9390`): 侧栏内的三级文字。
- **Harbor Accent** (`#8FE0D2`): 侧栏品牌标记与当前图标。

### Terminal（墨色层）
- **Ink** (`#061012`): 终端与文件表格的区域底，全系统最深。
- **Terminal Bar** (`#0B2023`): 接回提示条、终端顶栏底。
- **Terminal Line** (`#18353A`): 终端外框与条带分隔线。
- **Terminal Text** (`#D6E5E0`): 终端正文；**Strong** (`#F2FAF7`) 用于输出中的重点。
- **Muted / Faint** (`#819894` / `#728C88`): 终端内时间戳、分隔符、命令提示符的暗部。
- **Accent** (`#8FE0D2`): 提示符用户/主机名、光标。

### Light Theme（海图纸）
- 浅色主题整套覆盖为：底 `#E8EDE7`、面板 `#F6F9F5`、抬升 `#E7EEE8`、文字 `#142A2C`，强调换成更深的**Shoal Teal** (`#0F766E`) 以保证白底上的对比，状态色换成深一档（`#96631A` / `#A94B37` / `#2E7B55`）。侧栏仍是 Night Harbor 深色——像一张浅色海图上压着的深色装订边，这是 Tideline 身份的一部分，不要把它改成浅色。
- 浅色下的终端仍为深墨色（Ink）——终端是钉在纸上的另一块屏幕，不是纸。

### Named Rules
**The One Accent Rule.** 强调色只表达"当前/选中/主操作/存活状态"，一屏不超过约 10% 面积；其余按钮一律是面板底 + 1px 边线的次级样式。

**The Readable Rail Rule.** 侧栏在两种主题下都保持深色，浅色主题只改变主工作区；不要给浅色主题的侧栏换白底。

**The Contrast Floor Rule.** 正文与提示文字对底色至少 4.5:1；`text-3`/`text-4` 不得再用于小于 11px 的信息文字。

## Typography

**Display Font:** Archivo（回退 PingFang SC / Noto Sans SC / Microsoft YaHei / system-ui）
**Body Font:** Archivo（同上）
**Mono Font:** JetBrains Mono（回退 ui-monospace / SFMono-Regular / Menlo / Consolas）

**Character:** Archivo 的窄而略方的字形带的是一种"仪表盘铭牌"的平静，标题用 600 字重和 -0.01em～-0.035em 的负字距收紧；JetBrains Mono 则把主机名、地址、端口、时间、字节数、百分比和终端内容统一成可对齐的读数。二者都是自托管 WOFF2（许可证见 `design/demo/assets/fonts/`），不依赖 CDN。

### Hierarchy
- **Display** (Archivo 600, 22px / 1.1 / -0.03em): 主机工作台的当前主机名（host-title）。全系统唯一的最大字号。
- **Brand** (Archivo 600, 21px / 1 / -0.035em): 侧栏 "Dunlin" 字标。
- **Title** (Archivo 600, 14px / 1.3 / -0.01em): 控制页（Servers、API keys、Audit log、Settings）的页标题。
- **Panel Title** (Archivo 600, 12.5px / 1.2): 面板内的小标题（Security、Appearance、Top processes 等）。
- **Body** (Archivo 400, 13px / 1.5): 界面正文、表格单元、表单输入；说明文字上限 72ch（`.form-note`）。
- **Label** (Archivo 500, 11px / 1.2): 字段标签、表头、列名；表头用 600 字重与 0.02em 字距并转全大写语境（现有 Demo 中为英文），保持安静。
- **Mono / Meta** (JetBrains Mono 400, 11px / 1.4): 主机地址、时间、计数、徽标、表头中的数值列；数值一律 `font-variant-numeric: tabular-nums`。
- **Terminal** (JetBrains Mono 400, 13px / 1.65): 终端输出；移动端降到 12px 以换取更多列。必要时 `white-space: pre-wrap` + `overflow-wrap: anywhere`。

### Named Rules
**The Numbers Are Mono Rule.** 一切可能被比较或对齐的读数（地址、端口、延迟、百分比、字节、时间、进程名之外的数值列）必须使用等宽字体与 tabular numerals；界面自然语言、标题、按钮不使用等宽字体。

**The Quiet Heading Rule.** 标题层级只靠字号、字重与 1–2 级颜色差区分，不加分割装饰、不加斜体、不加渐变。

## Layout

- **App shell**：`display: grid`，左栏固定 `272px`，右侧 `minmax(0, 1fr)`；高度 `100dvh`，最小 `620px`，整页 `overflow: hidden`。主区域 `padding: 22px 28px 24px`，纵向 flex，顶部 topbar 后跟随视图区。
- **主机侧栏**：常驻显示分组后的主机列表（分组标题 + 主机项 + 延迟），底部是控制入口（Quick connect / Servers / API keys / Audit log）与账号区（头像、用户名、角色、设置齿轮）。侧栏自身可滚动，账号区固定。
- **Topbar**：左侧返回按钮（仅控制页）、状态点、主机名与 `user@host · ed25519` 元信息；右侧视图切换（Terminal / Files / Monitor 分段控件）、连接延迟、主题切换。控制页（`?page=...`）隐藏视图切换与连接延迟，显示 `Back to atlas`。
- **快速连接（/quick，A15）**：与控制页相同的顶栏（隐藏视图切换），下方是终端工作台：空状态是唯一入口时提供 Connect，工具栏的“新建连接”打开一次性连接对话框（host/port/用户名/认证/凭据/可选标签/跳板机/代理）。表单只存在于内存中，关闭即丢弃；首次主机密钥确认与 mismatch 复用 HostKeyDialog 叠层，mismatch 可在此 Forget host key 后再连接。快速会话与已保存主机会话共用标签栏、xterm 面板、Sessions 抽屉与接回提示条。
- **终端工作台**：顶端一行会话标签 + 新建按钮；下方 `.terminal-frame` 是带 12px 圆角与 1px 边框的墨色容器，内含接回提示条与终端输出，占满剩余高度；移动端在底部追加 Esc/Ctrl/Tab/方向键的按键条。
- **内容页**：`view-toolbar`（标题 + 计数或筛选）在上，其下是两栏或单栏面板：Servers 为表格 + 右侧编辑表单（或上下堆叠），API keys 同样为列表 + 表单，Audit log 为筛选工具条 + 事件表 + 详情，Settings 为两列面板。
- **Monitor**：`monitor-layout` 纵向排列：信号图面板（三条等宽行，共用底部时间轴，右侧为当前读数）— 底部 `monitor-bottom` 两栏（Top processes / Now 事实表）。
- **认证流程（整屏）**：登录、首次初始化、TOTP、绑定、恢复码与主机指纹确认使用全屏布局，不显示应用侧栏与顶栏。桌面为 `minmax(280px, 340px) + minmax(0, 1fr)` 两栏：左侧 30/28/26 内边距的 Night Harbor 品牌栏（品牌标记、产品陈述、部署速览），右侧为安静的表单列；表单统一 `max-width: 480px`、垂直居中，`.flow-title` 22px、`.flow-lede` 13px（最多 56ch）。`820px` 以下品牌栏折叠为顶部横条（仅保留标记与字标）。
- **会话面板与对话框**：会话列表为右侧抽屉（`min(440px, 94vw)`，面板底，左侧 1px 边线，头部 + 可滚动列表 + 底部说明）；关闭标签确认与破坏性确认为居中对话框（`min(500px, calc(100vw - 28px))`，12px 圆角，`--line-strong` 细边，`--panel` 底，头部标题 14px、说明 12px、底部右对齐操作）。两者都使用半透明墨色遮罩（约 52%），不加模糊或投影；后续正式实现需补焦点陷阱与 Escape 关闭。关闭标签对话框的两项选择是带单选按钮的 9px 圆角选项卡（选中用 `--accent` 边框 + `--accent-tint` 底），默认选中挂起。
- **Density**：面板内 `padding: 12px 16px 14px`；表格单元格 `10px 16px`；控件高度 28–34px（分段控件 28px、按钮 32px、输入 34px）。间距以 2/4/6/8/10/12/14/16/22/28 为主，不出现随机值。
- **Breakpoints**：`980px` 以下侧栏变为离屏抽屉（宽 `min(292px, 86vw)`，带遮罩，Escape/遮罩点击关闭），主区域单列；`820px` 以下认证流程品牌栏折叠为顶部横条；`720px` 以下顶部操作换行、监控面板取消固定高度、终端字号降到 12px；`640px` 以下表单网格变单列、筛选控件纵向堆叠、权限网格单列；`420px` 以下恢复码列表变单列。移动端底部按键条在 `720px` 以下出现。
- **Content measure**：长说明文字 `max-width: 72ch`；终端按 `pre` 排版不折行（移动端可折行），不设阅读栏宽。

## Elevation & Depth

**无投影系统。** 深度完全由**同一色相的三级底色抬升**（`bg → panel → panel-2`）和 **1px 边线**表达：面板浮在 bg 上、抬升层浮在面板内、悬停与选中用 tint 或 panel-2。整个 Demo 没有外阴影；唯一的 `box-shadow` 是状态点的内描边（`inset 0 0 0 1px`）与当前分段控件的内描边（`inset 0 0 0 1px var(--line-strong)`），它们是"选中标记"而不是高度。焦点环用 2px 实色 outline（`--accent`）加 2px 偏移，替代阴影。

**The Flat-By-Default Rule.** 控件在静止状态不投影；状态变化优先改变底色、边框或文字颜色，而不是加阴影或发光。需要在重叠内容上区分层次时，用墨色底的终端/表格区域与 1px 边框，不用模糊或半透明玻璃。

## Shapes

- **圆角阶梯**：面板与终端容器 `12px`；主机项、导航项、分段控件外框 `9px`；按钮、输入、提示条、徽标外的控件 `8px`；分段控件内的选项、导航图标按钮 `7px`；状态徽标与计数胶囊 `999px`。
- **1px 是唯一的线宽**，用于边框与分隔；危险/选中态不靠加粗边框，而靠颜色与底色 tint。
- **活动标签**：下边框 2px、颜色 `--accent`，文字转亮；会话标签本身高 35px，圆角为 0（用下划线而不是胶囊）。
- **缺口圆环（Notched Ring）**：Dunlin 的标志性形状——一个以 `stroke-dasharray` 留出约 24% 缺口的圆环加中心圆点。品牌字标前 28px、接回提示条中 15px、会话标签与"已接回"标签 13px。它只出现在品牌与"会话/连接状态"处，不用于普通装饰、图标或分隔。
- **状态点**：6–7px 实心圆，在线用 `--success`，离线是空心描边；不叠加勾选符或数字。
- **分段控件**：外框 3px 内边距 + 内层选中项用面板底色与 1px 内描边，构成"凹槽里嵌着小牌"的形态。
- **空状态与错误状态**：使用虚线 1px `--line-strong` 边框 + 12px 圆角的容器（`min-height: 280px`），居中放置 42px 圆形图标底（`--accent-tint` 底 + `--accent` 图标）、14px 标题与 13px 说明（最多 56ch）、可选操作按钮；不使用插画填充。提醒条（`.notice`/`.flow-alert`）是 9px 圆角 + 1px 边框 + 对应语义色 10–14% tint，危险用 `--danger`，警告用 `--warn`。

## Components

### Buttons
- **Shape:** 圆角 8px（`rounded.md`），高 32px，水平内边距 11px；图标 14px，图标与文字间距 6px。
- **Primary:** 仅用于每个视图唯一的主操作（`Add server`、`Save`、`Upload`、`Enable two-factor`）：底色 `--accent`、文字 `--accent-ink`、边框同色；hover 转 `--accent-strong`。
- **Secondary:** 默认按钮（Cancel、Test connection、New folder 等）为面板底 + 1px `--line` 边框 + `--text-2` 文字，hover 抬升到 `--panel-2` 文字转 `--text`。
- **Danger:** 文字与图标用 `--danger`，无边框无底色；hover 才出现 `--danger-tint` 底。删除/结束/吊销等破坏性动作使用它，并保持与主按钮的间距。
- **Focus / Disabled:** 焦点用 2px `--accent` outline 偏移 2px；禁用态整体降低对比（不改变布局）。按钮不做位移动画，仅 transition 颜色与边框，时长 160ms、缓动 `cubic-bezier(0.2, 0, 0, 1)`。

### Inputs / Fields
- **Style:** 高 34px（紧凑筛选 30px），圆角 8px，底色 `--bg`，1px `--line` 边框；文字 12px Archivo，等宽输入（地址、端口、密钥、TOTP）用 JetBrains Mono 11–12px；placeholder 用 `--text-3`（不低于 4.5:1）。
- **Field label:** 11px、`--text-3`、500 字重，位于输入框上方 6px。
- **Focus:** 边框转 `--accent` 并加 2px `--accent` outline（偏移 2px）；立即给键盘用户可见反馈，不靠投影。
- **Select / Secret:** 下拉用自绘 caret 图标（不依赖浏览器箭头）；凭据字段（私钥、口令、代理密码）只显示掩码/占位与"Replace"按钮，永不回显已存值。
- **Disabled / Error:** 错误输入沿用危险色描边与下方说明文字（说明原因与恢复动作）；禁用字段降低对比但不隐藏标签。

### Badges & Status
- **Style:** 胶囊（`rounded.pill`），高约 20px，padding 2px 7px，JetBrains Mono 11px 500，底色为对应语义色的 10–14% tint，文字为语义色本身。
- **Variants:** `neutral`（panel-2 + text-3，用于 "This device"、"Disabled" 等非状态标签）；`success`（"Enabled"、在线）；`warn`（"Suspended"、需要注意）；`danger`/`failure`（失败、危险结果）。
- **Status dot:** 6px 实心圆；在线 success、离线空心描边、运行中的会话可用缺口圆环的旋转/静态版本代替点（见会话标签）。
- **空状态 / 错误标记：** 42px 圆形底（`--accent-tint`）内放 `--accent` 图标，用于无服务器、无 Key、筛选无结果、无会话、重连中等状态；危险/失败用 `--danger-tint` 与 `--danger`。状态文案必须给出恢复动作（例如 "Add server"、"Clear filters"、"Reconnect"）。

### Panels
- **Shape:** 圆角 12px（`rounded.xl`），面板底 `--panel`，1px `--line` 边框，内边距 12px 16px 14px；无阴影。表格型主面板内嵌 `.table-scroll` 占据剩余高度，表头 sticky 且与面板同底。
- **Panel head:** 标题在左（Panel Title），元信息或计数在右（Mono 11px `--text-3`），基线对齐，间距 10px。

### Navigation
- **Rail:** 侧栏底 `--rail`（两种主题不变），深度 272px；主机项 8px 10px 内边距、9px 圆角，网格为"状态点 / 名称+地址 / 延迟"三列；当前项用 `--rail-active` 底 + 1px 浅描边。分组标题 11px `--rail-muted`。控制入口（Quick connect / Servers / API keys / Audit log）是与主机列表分隔的次级导航，激活时用同一强调底；Quick connect 使用自绘插头图标（与图标集同一 1.7px 描边）。
- **Mode switch:** 分段控件（9px 外框、28px 高按钮、7px 内圆角），当前项用面板底 + 内描边；用于 Terminal / Files / Monitor 的主视图切换。
- **Tabs（会话标签）:** 13px 500，非活动 `--text-3`，hover `--text-2`，活动 `--text` + 2px 下边框 `--accent`；关闭图标仅在活动或 hover/focus 时显现（透明度 0→0.65/1）。
- **Mobile:** 980px 以下侧栏变抽屉，带 60% 墨色遮罩与 `prefers-reduced-motion` 兼容；顶部菜单按钮展开并管理焦点。

### [Signature] Rejoin Bar（会话接回提示条）
- 位于终端框架内部顶端、输出之前的横条，底色 `--term-bar`，底边 1px `--term-line`；左侧 15px 缺口圆环 + 12px 中等字重的 "Session rejoined" + 等宽 11px 的 "browser away 2m 14s · scrollback restored"；右侧时间戳用 mono 11px `--term-muted`，移动端隐藏时间。
- 语气是陈述事实（离开了多久、恢复了什么），不使用"成功！"式欢呼；如会话是自动接回而非手动恢复，也不加额外提示音或彩带。

### [Signature] Monitor Signal Chart（潮汐记录）
- 三条信号（CPU / 内存 / 网络）垂直堆叠，共用底部一条时间轴；每行右侧是当前读数（大号 mono 14px）与峰值/补充说明（mono 11px）；图表用 1px 网格线（`--line-soft`）与 1.6px 平滑曲线（Catmull-Rom 生成 path），曲线下方用 10% 同色面积填充。
- 1h / 24h / 7d 分段切换只改变数据与轴标签，不改变面板结构；下方两张面板分别是 Top processes（名称 + 占比条 + CPU% + MEM）与 Now（Load、Disk、Disk I/O、Swap、Temp、Processes、Uptime、Last sample）的 2 列事实表。

### [Signature] Auth Flow Screens（认证与主机指纹确认）
- **布局：** 两栏整屏；左侧 Night Harbor 品牌栏含缺口圆环 + "dunlin" 字标、产品陈述、部署/访问/主机密钥三条速览与 "Synthetic demo" 标注；右侧表单列宽最多 480px，标题 22px、说明 13px、字段间距 14px。
- **状态提示：** 输入错误、账号锁定、IP 限流、TOTP 尝试耗尽等使用 `--danger` 语义的内联提醒（`flow-alert`），文案必须包含原因与恢复指引（例如锁定后 15 分钟自动解除、需重新用密码登录获取新挑战）；TOTP 拒绝后保留表单可重试，尝试耗尽才隐藏表单并给 "Sign in again"。
- **TOTP 绑定：** 左侧二维码（`qr-enroll.svg`，真实生成的静态图，来自合成 `otpauth://` URI）+ Setup key（等宽 12px、空格分组、复制按钮）+ otpauth URI 文本框 + 手动录入说明；下方是当前密码与 6 位确认码。恢复码页面把 10 个恢复码放进 2 列等宽列表（`< 420px` 时单列），明确标注"仅展示一次、Dunlin 只存哈希"，并给出 Copy all / Download 占位与确认按钮。
- **主机指纹确认：** 首次连接页面显示 `host:port`、算法、SHA-256 指纹（等宽、分组）、公钥与 10 分钟有效期，行动是 `Trust key and connect` / `Cancel`，并说明信任前不会发送凭据。指纹不匹配页面（`hostkey-mismatch`）用 `--danger` 标题与提醒，不接受任何"信任"操作，固定值与观测值并列对照（左侧 trusted、右侧 untrusted，后者用 `--danger` 描边），并给出恢复路径（核对 → 在 Servers 中 Forget host key → 重新连接并确认新指纹）。

### Overlays（抽屉与对话框）
- **Drawer（会话列表）：** 右侧滑入；头部标题 + host 元信息 + 关闭按钮；会话卡片为 `--bg` 底 + 1px 边线的 9px 圆角块，含会话名（12.5px 500）、状态徽标（Running / Suspended / Ended）、元信息（等宽 11px）与操作行（Rename / Suspend / Restore / End / Remove，破坏性动作用危险色文字）；底部固定 "Clear ended" 与说明（不自动回收、重启不恢复）。
- **Dialog（关闭标签确认）：** 标题 14px，正文说明选项对 SSH 会话的影响；选项卡 9px 圆角，选中态 `--accent` 边框 + `--accent-tint`；底部操作右对齐，Cancel 为次按钮、确认按钮用主按钮或危险样式；失败与危险说明放在正文或 `notice` 中。浮层不使用投影，只用 52% 墨色遮罩 + 1px 边框。
- **Placement：** 需要中断或确认不可逆动作时才用对话框；简单状态切换与浏览详情用行内面板或抽屉。桌面抽屉宽最多 440px，不遮挡终端标签与主操作；移动端以遮罩 + Escape/遮罩点击关闭为基线。

### Tables（主机 / 主机密钥 / API keys / 审计 / 文件）
- 表头 sticky、11px `--text-3` 600 字重；单元格 12.5px、行线 `--line-soft`、表头线 `--line`；行 hover 用 `--panel-2`；选中行整行 `--accent-tint`。
- 数字/时间/地址列用 mono 11–12px 与 tabular numerals；操作列右对齐，图标按钮 26px、圆角 7px，仅 hover 时出现底或提升对比。
- 文件名前 15px 图标：文件夹用 `--accent`，普通文件用 `--text-4`。
- 文件浏览支持行复选框多选：选中行与表头复选框用 `--accent`，多选状态在工具栏显示计数与"下载为 zip"说明（多文件 zip 不可续传）。Files 视图中文件详情与 Transfers 作为右侧 440px 抽屉/面板切换；传输项显示名称、目标路径、进度条、状态徽标（Uploading / Paused / Failed / Interrupted）、字节/百分比与原因说明，操作按钮按状态给出（Pause / Cancel / Resume / Start again / Open folder / Remove）。

### Form / Edit Panels（Servers、API keys）
- 面板标题 + 说明（`form-note`，最多 72ch）；字段网格 3 列（名称/分组/地址/端口/用户等），长字段跨 2 列；底部 `form-actions` 左右分区：左侧危险动作（Delete / Revoke），右侧 Cancel 与主操作。
- 权限集（API key）用两列 checkbox 网格，名称为 12px `--text` 500，说明 11px `--text-3`；复选框用 `accent-color: var(--accent)`，行间 14px。
- 密码/私钥/口令字段始终不显示已存值，只显示 "Replace" 入口与状态文字。
- **主机密钥管理：** Servers 编辑表单中包含已固定主机密钥行（算法、SHA-256 指纹）与 `Forget host key` 危险动作；删除固定记录不会信任新密钥，用户仍需重新连接并确认。该入口是指纹不匹配时的正式恢复路径。

### React 实现补充组件（正式前端）
- **Dialog**：居中模态对话框沿用 12px 圆角 + 1px `--line-strong` 边框 + `--panel` 底与约 52% 墨色遮罩；打开时焦点移入并为 Tab 循环，Escape 与遮罩点击关闭（实现位于 `frontend/src/components/Dialog.tsx`），关闭后焦点回到触发元素；锁定后台滚动。用于一次性密钥/恢复码展示、主机指纹确认、删除/吊销确认等需要中断或保护焦点的动作。
- **Checkbox / Permission grid**：7 项权限用两列 checkbox 网格（窄屏单列），`accent-color: var(--accent)`；选中态只改勾选本身，不整块填色。`Toggle`/`ThemeOptions` 与语言选择复用既有控件。
- **Textarea field**：与 `.field`/`.input` 同款标签、说明与错误关联（`aria-describedby`）；用于备注、命令文本等多行输入；等宽输入仅在内容本身是代码/数据时使用。
- **一次性信息对话框**：API Key 与 TOTP 恢复码只在创建/启用后的对话框里显示一次；使用等宽字体、分组展示与显式 Copy/Download 动作，并写明"仅显示一次，关闭后无法再查看"。不持久化、不重新请求 secret；关闭即丢弃。
- **审计事件行**：表格行可展开 details（`<dl>` 键值），动作显示可读标签与原始动作名双行，未知动作保留原始字符串；结果用既有徽标；详情按纯文本渲染，不使用 `dangerouslySetInnerHTML`。
- **主机密钥确认**：作为 Servers 页内的 Dialog 承载（host:port、算法、SHA-256、公钥、10 分钟有效期、Trust key and connect / Cancel），与 `hostkey-mismatch` 的并排对照布局一致；mismatch 不提供信任按钮，恢复路径为 Servers 里 Forget host key 后重测。
- **设置分区**：Security 以改密、TOTP（setup → QR + setup key/URI → 6 位确认 → 恢复码一次展示 → 完成；关闭需密码 + 验证码/恢复码）、活跃会话（当前设备标记 + Revoke 确认）为顺序区块；Appearance/Language 复用既有组件；Account 只读展示用户名/角色/改密时间与登出。
- **表单草稿**：保存失败保留用户输入并就地展示 `ApiError`（常见 code 映射为可读文案，未知 code 显示服务端 message）；凭据字段只显示存在性与掩码 + Replace/Remove，绝不回填已存值。

### 终端工作台（正式前端实现补充）
- **渲染与主题**：xterm.js（`@xterm/xterm` + fit/search/web-links，不用 WebGL），终端区域沿用墨色底 `--term-bg`、`--term-*` 文本色与 JetBrains Mono 13px（≤720px 12px、行高 1.65）；亮色主题下终端仍为深墨色。额外终端颜色在主题对象内定义：magenta `#c79bd6` / bright magenta `#d9b3e4`，selection `rgba(143,224,210,0.28)`（失焦 `0.16`）。不要把终端配色换成浅底。
- **CSP 与 xterm 的桥接**：xterm 6 运行时会注入 `<style>` 并设置 `style` 属性，而生产 CSP 为 `style-src 'self'`（无 unsafe-inline）。正式前端使用 `xtermBridge.ts`：用单个 `MutationObserver` 把 xterm 注入的 `<style>` 文本镜像到构造式样式表（`replaceSync` + `adoptedStyleSheets`），不放松 CSP。终端页加载时 Chrome 控制台可能仍出现 xterm 自身的 "Applying inline style violates style-src" 提示，这是已知且不影响渲染的限制；不要为此添加 `style-src-attr`、`unsafe-inline` 或 nonce 体系。
- **会话标签**：沿用 DESIGN.md 的活动标签（下边框 2px `--accent`、关闭图标在活动/悬停时显现）与状态点；未读输出用标签上的小标记；已挂起/已结束状态用徽标文案（Suspended / Ended）而非仅颜色区分。会话列表为右侧抽屉，关闭标签对话框默认选中挂起（Suspend）、备选结束 SSH（End），与 DESIGN.md 的 Overlays 一节一致。
- **Session rejoined 条带**：仅在确实发生恢复（重连/刷新后接回）时出现；文案陈述实测出的事实（browser away 时长只在客户端实测或服务端能给出下界时才显示，否则使用中性的 "scrollback restored"），不回放或编造；`replay_truncated` 时追加 "earlier output trimmed"。移动端隐藏时间戳，与 demo 一致。
- **搜索与快捷键**：搜索条遵循 `.field`/`.input` 词汇，置于终端框架内部但不遮挡主要输出；快捷键帮助面板只列真实生效的组合（Ctrl/Cmd+Shift+C/V 复制粘贴、Ctrl/Cmd+F 搜索、Alt+T 新建、Alt+W 关闭标签、Alt+↑/↓ 切换标签、Alt+? 帮助）。不要登记浏览器保留的快捷键。
- **移动端按键条**：Esc / Ctrl（一次性修饰）/ Tab / ↑ ↓ ← → / Home / End，位于终端下方、遵循安全区 padding；只发送输入字节，不改变终端协议。
- **错误与恢复**：主机密钥未确认/指纹变化/凭据缺失等创建失败使用同一错误文案体系（可读原因 + "Open Servers" / "Try again" 恢复动作），不在此流程展示 pending token 或信任按钮；被接管（4001）与挂起（4000）给出 Reattach / Restore，协议错误（1008）停止重试。
- **分包提示**：终端加入后单 JS 包约 0.9 MB（gzip ~248 KB）；暂未按需拆分 xterm，作为后续优化项，不影响当前视觉与协议。

### Files（SFTP 工作台）实现补充
- **布局**：沿用 demo 的 Files 两栏：左侧文件表（sticky 表头、文件/文件夹图标、大小与修改时间等宽列）、右侧 440px Details / Transfers 面板；窄屏（≤980px）改为垂直堆叠，390px 下不横向溢出（表格容器内部滚动）。
- **传输队列（客户端驱动）**：队列状态只存在于组件内存，不持久化、不上传服务器（刷新/离开视图中止在途传输）。并发上限 2；429 按 `Retry-After`（1–60s）自动重排最多 2 次；上传每个文件一次原始 octet-stream 请求（不使用 multipart），文件夹先逐级 `mkdir`；单文件下载支持 Range/If-Range 续传，但仅在 128 MiB 内存缓冲上限内可用，超出或浏览器不支持流式时降级为浏览器原生下载（无进度/暂停/续传，卡片上明确标注）；多文件/文件夹 zip 为流式打包，**不可续传**，中断后只能 Start again 重新请求。卡片沿用 demo 的进度条、状态徽标（Uploading / Paused / Failed / Interrupted / Done）与按状态操作。
- **文件操作与对话框**：每行有操作菜单与 Details 面板两条路径；新建文件夹、重命名、复制/移动、删除（递归需确认）、chmod（0000–0777）用 Dialog 承载，错误就地显示并保留输入；多选显示已选计数、Download selection（zip）与批量删除。
- **预览**：文本/HTML/SVG 一律以 React 文本节点渲染（不解析、不 innerHTML）；图片用 `<img>`、PDF 用同源沙箱 `<iframe>`（服务端响应自带 `default-src 'none'; sandbox`）；二进制显示原因 + Download；截断提示保留。预览/下载不写 localStorage。
- **错误**：主机密钥未确认/变化显示专用说明并链接到 Servers（不在此流程提供信任按钮）；其余 SFTP 错误码映射为可读中英文文案，统一采用现有空/错误状态组件。
- **样式**：`src/styles/files.css`（`files-`/`file-`/`sftp-`/`transfer-` 前缀），不改共享 `components.css` 既有规则。

### Monitor（Host signals）实现补充
- **数据与状态**：只读取 `GET /hosts/{id}/monitoring/latest`（含 sample/processes/status）与 `history?range=&bucket=&max_points=`；范围对应 1h→60s 桶、24h→300s 桶、7d→1800s 桶（保持点数在 `max_points` 内），桶聚合由服务端完成。30s 轮询，标签页隐藏时暂停并在恢复时刷新；手动 Refresh；AbortController + 序号防旧响应覆盖。
- **图表**：三行信号（CPU / 内存 / 网络）共用时间轴，x 按真实时间戳映射（不拉伸），null 或超过 1.5 个桶间隔处**断线**、不补 0；单桶点显示短横；整行无数据时显示 "No data in range" 而不是假曲线。SVG 用 `role="img"` + 含范围/当前值/峰值的 aria-label，轴标签 `aria-hidden`，范围按钮 `aria-pressed`。
- **读数与单位**：当前值优先取 `latest.sample`，否则取范围内最后一个非空桶并标注 "last in range"；峰值由界面按真实数据计算。字节/速率/百分比/温度/负载/uptime 统一格式化；缺失字段显示 "—"；`processes: null`（无样本）与 `[]`（Top N=0 或不可读）使用不同空态文案。
- **Top processes**：名称（pid 作为 title 提示）、按相对最大 CPU 的比例条（SVG rect，不用内联 style，满足 CSP）、CPU% 与 RSS。
- **状态提示**：`ok`/`pending`/`failing`/`backoff`/`disabled` 分别以状态点 + notice 呈现；`failing`/`backoff` 显示最近失败时间、失败分类（可读标签 + 提示，未知 code 原样显示）与 `backoff_until`/自动重试说明；密钥/凭据/连接/不支持类失败给出 Open Servers 入口；不提供伪造的“立即采集”按钮（采集由服务端调度），Refresh 只重新读取。历史在 `disabled` 时仍可读。
- **错误与空态**：首次 `latest` 失败显示完整错误态（重试 / 返回主机列表）；刷新失败保留旧数据并在顶部显示可重试提示；仅 history 失败时在信号面板内联错误；`monitoring_unavailable`/`not_found`/`validation_error` 使用专用文案。
- **样式**：`src/styles/monitor.css` 全部 `monitor-*` 前缀，复用 `--chart-*` 信号色、等宽读数与既有圆角/边线；无投影、无渐变；980px 断点堆叠、720px 收窄；亮色主题下信号色使用浅色主题的 chart token。
- **限制（真实）**：无图表 tooltip/缩放/十字线、无进程历史或跳转、无 UI 触发采集；时间按浏览器本地时区显示；header 中的 60s 采样/1 年保留为文档默认值说明而非读取运行配置。

### 收尾阶段（C3 / C27 / I5 / I6 / I23）实现补充
- **侧栏折叠与宽度**：≥981px 时顶栏提供 rail-toggle 折叠/展开侧栏（`dunlin.rail` 持久化）；侧栏右缘为 `role="separator"` 拖拽把手（220–420px、默认 272px、双击复位、←/→/Home/End/Enter 键盘可调，`dunlin.railWidth` 持久化）。宽度通过 CSSOM 变量 `--rail-width` 下发（不使用内联静态样式，不改 CSP）。<980px 的抽屉行为与焦点管理保持不变；折叠只用顶栏按钮恢复（不做图标 rail）。
- **标签分组与拖拽**：标签栏在分组时显示轻量的组标题（可折叠、可重命名、可删除；组为客户端视图状态，**不持久化**），标签可拖拽到组内/组间，落点为 `--accent` 的 2px 细线（class 表达，不注入内联样式）；Alt+Shift+←/→ 可作为键盘重排队；标签重命名支持双击/F2/右键菜单（`PUT /terminal/sessions/{id}`），重命名后清除该标签的远程 OSC 标题覆盖；右键菜单为自定义 `role="menu"`（ContextMenu/Shift+F10 打开，方向键/Home/End 导航，Escape/外点/滚动关闭，焦点回原处）。排序与分组同样不持久化，刷新回到服务端顺序。
- **移动端底部标签栏（<720px）**：显示 Terminal / Files / Monitor（有主机时）与 Servers、API keys；没有打开主机时增加 Quick connect；`aria-current` 标记当前页；底部使用 `env(safe-area-inset-bottom)`；此时隐藏顶栏的分段切换；不与终端按键条重叠（按键条在终端框内、底部栏之下）。安全区适配包含顶栏 `viewport-fit=cover` + 顶/底安全区 padding。
- **触摸手势（终端区）**：双指缩放调整终端字号 9–20px（`pointerType` 过滤，鼠标不触发），显示短暂字号提示，不持久化；长按 500ms 选中词（xterm 公开 buffer API + `term.select`），弹出小操作条（Copy / Select all / Paste / Cancel），≥721px 设备不渲染；终端区 `touch-action: pan-y` 保持原生单指滚动、禁止浏览器双指缩放页面。
- **加载骨架**：共享 `Skeleton`（`role="status"` + `aria-busy`，bars aria-hidden，加载文案作为可访问名）用于 Servers / API keys / Audit / 终端首载 / Files 首载 / Monitor 首载以及主区域；条块用 `--panel-2`，仅 160ms label 淡入，`prefers-reduced-motion` 下关闭；不引入布局跳动；未对 Settings 会话/账号与侧栏主机列表加骨架。
- **样式归属**：本阶段新增 `src/styles/polish.css`（`polish-`/`rail-`/`skeleton-`/`mobile-` 等前缀）；其中对 `.term-tab-list { gap: 0 }` 与 `.term-tab-section` 的覆盖用于让分组标题作为标签行内元素，只在有分组时生效；不修改 components.css 既有规则。

## Do's and Don'ts

### Do:
- **Do** 用 `bg → panel → panel-2` 的底色抬升和 1px 边线表达层次；控件悬停/选中优先改底色、边框与文字颜色。
- **Do** 把强调色留给当前、选中、主操作和在线状态；主按钮每个视图最多一个。
- **Do** 用等宽字体与 tabular numerals 呈现所有可比较的读数、时间、地址、端口与终端内容。
- **Do** 在深色与浅色主题都检查：浅色主题保持深色侧栏与深色终端；两套主题共用同一组语义变量名。
- **Do** 用缺口圆环表达品牌与"会话/连接状态"（接回提示条、会话标签），别的装饰不用它。
- **Do** 状态文案陈述事实与可做的下一步（"browser away 2m 14s · scrollback restored"、"Back to atlas"），错误文案写出原因与恢复方式。
- **Do** 保持最小可点击尺寸：按钮 32px 高、图标按钮 30px、输入 34px；移动端不小于此基线。
- **Do** 终端显示面积优先：面板和边距不挤压终端；新增控件放在终端框架之外的工具栏或顶部条。

### Don't:
- **Don't** 加投影、发光、渐变文字或玻璃模糊来"提升层级"；选中态的 1px 内描边不是阴影的替代品，是选中标记。
- **Don't** 使用强调色做大面积背景或装饰色块（除主按钮与选中态 tint）；强调色不做品牌外的第二种强调色。
- **Don't** 把浅色主题做成"所有颜色反转"：侧栏和终端保持深色，浅色只改变主工作区。
- **Don't** 用小于 11px 的正文；11px 只用于等宽元信息与标签，移动端相应文字提升到 11px 以上。
- **Don't** 用等宽字体写界面自然语言、按钮或标题；也不要为了"技术感"给普通段落套 mono。
- **Don't** 在缺口圆环之外再添加徽章、贴纸式圆形/多边形标记来代表会话状态；也不要用 Unicode 字符或 emoji 代替图标。
- **Don't** 在 Demo 或界面中把合成数据伪装成真实测量值；示例数据必须标明来源。
- **Don't** 为移动端另起一套设计：沿用同一组件、同一 token，只改变布局与密度（抽屉、底部按键条、单列表单）。
