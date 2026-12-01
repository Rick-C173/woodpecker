# Woodpecker 前端 UI/UX 评审报告

> 日期：2026-11-30 · 评审对象：`web/` 当前 dev 分支 · 性质：**评审与改进建议，未改动产品代码**
> 方法：源码走查 + 本地实际运行截图（1440×900 / 390×844、明暗主题）+ WCAG 对比度计算
> 截图数据由本地临时库播种（6 个知识库、5 个用户、8 个文档、4 个会话），不涉及真实业务数据

---

## 1. 结论摘要

**一句话结论**：桌面端已经形成统一、克制、可辨识的「冷静工具风」，设计系统底子很好；但**移动端完全不可用**，**色彩对比度系统性不达标**，**部分高频操作依赖 hover**，管理端仍有较多技术字段裸露。

| 维度 | 评分 | 说明 |
|---|---|---|
| 视觉风格与品牌一致性 | 8.0 / 10 | 强调色派生链、明暗双主题、双密度模式执行到位；留白与层级克制 |
| 信息架构与导航 | 7.0 / 10 | 分组清晰，但「最近访问」名不符实，个人入口重复 |
| 核心任务易用性（找库 / 检索 / 问答） | 7.0 / 10 | 主路径顺畅，引用与流式体验好；列表规模化和会话管理有短板 |
| 无障碍（对比度 / 焦点 / 触控） | 4.0 / 10 | 多处对比度低于 WCAG AA，焦点提示微弱，触控目标偏小 |
| 响应式 | 2.0 / 10 | 390px 下主内容区仅 158px，问答页正文完全不可见 |
| 一致性 | 7.0 / 10 | 设计 token 统一，但页面标题、空态、技术文案仍有分叉 |
| 管理端操作效率 | 7.5 / 10 | 列表 + 弹窗模式统一；筛选与审计可读性可提升 |

---

## 2. 做得好的地方（建议保持）

1. **三层 token 派生链**：中性阶 × 明暗 → 强调色 HSL → 双密度，组件不写死颜色，切换主题/配色零改组件（[tokens.css](file:///d:/Work/Go/woodpecker/web/src/styles/tokens.css#L36-L63)）。
2. **双密度模式**：普通用户 cozy、管理端 compact 的局部覆盖思路正确，管理端信息密度明显更高（[admin-shell.tsx](file:///d:/Work/Go/woodpecker/web/src/components/layout/admin-shell.tsx#L67-L74)）。
3. **克制的视觉语言**：1px 边框、两级阴影、极低饱和背景，没有浮夸渐变和光斑，符合内部工具的长期使用场景（[app.css](file:///d:/Work/Go/woodpecker/web/src/styles/app.css#L279-L331)）。
4. **三态设计规范落地**：QueryBoundary 统一加载/错误/空态，空态带图标 + 说明 + 主 CTA，比裸 spinner 好很多（[query-boundary.tsx](file:///d:/Work/Go/woodpecker/web/src/components/states/query-boundary.tsx#L40-L66)、[empty-state.tsx](file:///d:/Work/Go/woodpecker/web/src/components/states/empty-state.tsx#L20-L43)）。
5. **问答体验细节完整**：流式光标、停止生成、引用 chips、来源抽屉、点踩原因、重新生成、中断标记都有对应 UI，且状态机与视觉状态一致。
6. **命令面板与快捷键**：Ctrl+K 全局跳转、键盘上下选择、分组计数，是内部工具提效的正确方向（[command-palette.tsx](file:///d:/Work/Go/woodpecker/web/src/components/layout/command-palette.tsx#L31-L40)）。
7. **可访问性基础存在**：reduced-motion 全局降级、图标 `aria-hidden`、多数自定义按钮有 `aria-label`，说明团队有意识，只是执行不彻底。

---

## 3. 问题清单（按优先级）

### P0-1 移动端不可用（阻断级）

**现象**：390×844 视口下，侧栏固定 232px，主内容区只剩 **158px**；知识库卡片被压成一条竖缝，问答页第三个栏（会话 240px）加入后正文完全被挤出屏幕。

| 度量 | 实测值 |
|---|---|
| 视口宽度 | 390px |
| 侧栏宽度 | 232px（固定） |
| `<main>` 宽度 | **158px** |
| 问答页会话侧栏 | 240px（固定，未随视口降级） |

**证据**：[app-shell.tsx](file:///d:/Work/Go/woodpecker/web/src/components/layout/app-shell.tsx#L218-L226) 侧栏宽度只有 `w-14` / `w-[var(--side-w)]` 两态，没有断点；[kb-chat.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/kb-chat.tsx#L309) 会话栏固定 `w-60`；全项目仅 28 处响应式类，核心布局与表格均未适配。

**影响**：手机/平板无法完成「找库 → 上传 → 提问」任一任务；这对「企业内部知识库问答」场景是实际阻断，而不是体验瑕疵。

**建议**：
- `≥1280px`：保持现状（侧栏展开）。
- `1024–1279px`：侧栏默认折叠为 56px 图标栏，可手动展开覆盖式抽屉。
- `<1024px`：侧栏改为 off-canvas 抽屉，顶栏左侧出现菜单按钮；主内容 `padding` 降到 16px。
- `<768px`：知识库卡片单列；问答页会话列表改为抽屉/分段视图，正文优先；所有表格外层 `overflow-x-auto`，首列 `sticky`。
- 验收指标：390px 下 `<main>` 宽度 ≥ 358px，页面无横向滚动。

### P0-2 色彩对比度系统性不达标

**现象**：品牌琥珀色作为主按钮底色时，白色文字对比度只有 **2.53:1**；辅助文字 `--faint` 仅 **2.54:1**；暗色主题下按钮文字进一步降到 **2.08:1**。这些不满足 WCAG AA（正文 4.5:1，大字与 UI 组件 3:1）。

| 组合 | 当前对比度 | AA 要求 | 结果 |
|---|---|---|---|
| 白字 / 琥珀主按钮 `hsl(28,82%,57%)` | 2.53:1 | 4.5:1 | 不通过 |
| 强调色文字 / 12% 强调色浅底（激活导航、引用 chip） | 2.28:1 | 4.5:1 | 不通过 |
| `--faint #9ca3af` / 白底（时间、计数、提示） | 2.54:1 | 4.5:1 | 不通过 |
| `--success #16a34a` / 白底 | 3.30:1 | 4.5:1 | 小字不通过 |
| `--warning #d97706` / 白底 | 3.19:1 | 4.5:1 | 小字不通过 |
| `--info #0284c7` / 白底 | 4.10:1 | 4.5:1 | 小字不通过 |
| 暗色 `--on-accent` / 琥珀底 | 2.08:1 | 4.5:1 | 不通过 |
| 输入框边框 `#e4e7eb` / 白底 | 1.24:1 | 3:1（非文本） | 不通过 |

**证据**：[tokens.css](file:///d:/Work/Go/woodpecker/web/src/styles/tokens.css#L40-L54) 定义强调色与语义色；[tokens.css](file:///d:/Work/Go/woodpecker/web/src/styles/tokens.css#L104-L107) 暗色派生；[input.tsx](file:///d:/Work/Go/woodpecker/web/src/components/ui/input.tsx#L11) 使用 12% 强调色作为焦点环。

**建议**（两选一，推荐 A）：
- **A. 保留品牌琥珀作为装饰色，按钮改用深色文字**：`--on-accent: #241305`，对比度约 **7.0:1**；按钮仍为琥珀底，观感更「实体」，且不改品牌。
- **B. 主按钮加深**：`--accent-action: hsl(28,82%,38%)`，白字对比度 **4.79:1**；`hover` 用 L=34%。强调色仍可用于图标、图表、装饰。
- 文字类强调色单独设 `--accent-text: hsl(28,82%,34%)`（白底约 5.6:1，浅底约 4.9:1），用于激活导航文字、链接、chip 文字。
- `--faint` 提到 `#6b7280`（4.83:1）；暗色对应 `#8b93a1`。
- 语义文字色：success `#15803d`（5.02:1）、warning `#b45309`（5.02:1）、info `#0369a1`（5.93:1）；填充色保持不变。
- 输入框边框提高到约 `#8b94a1`（≥3:1），焦点态改为 2px 实色 `--accent-text` + 2px offset，而不是 12% 阴影。

### P1-1 高频操作依赖 hover，且触控目标偏小

- 知识库卡片的「编辑 / 删除」默认 `opacity-0`，仅 `group-hover` / `focus-within` 显示（[kbs.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/kbs.tsx#L271-L299)）。触屏用户看不到入口。
- 会话重命名/删除按钮使用 `hidden group-hover:flex`（[kb-chat.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/kb-chat.tsx#L155-L175)），**键盘用户也无法到达**（`display:none` 不参与 Tab）。
- 会话重命名/删除按钮 24×24px，侧栏折叠按钮 28×28px，低于移动端 44×44px、桌面端 32×32px 的建议下限。
- 文档表格一列并排 5 个 icon button（[document-table.tsx](file:///d:/Work/Go/woodpecker/web/src/components/documents/document-table.tsx#L243-L324)），同步/重试/重建索引/删除只有 `title`，没有 `aria-label`，且在窄屏更拥挤。

**建议**：管理操作改为「始终可见的低调图标 + 移动端收纳到 `⋯` 菜单」；会话项操作改为 32px 图标或右键/长按菜单；icon-only 统一补 `aria-label`；文档表格操作列改为「查看 + `⋯`」两枚按钮。

### P1-2 问答页用户消息与背景区分过弱

用户消息气泡使用 12% 琥珀底（[message-bubble.tsx](file:///d:/Work/Go/woodpecker/web/src/components/chat/message-bubble.tsx#L131-L138)），实测填充与白底对比仅 **1.11:1**；截图中几乎等同于无气泡的普通文本，只能靠右对齐判断「这是我说的话」。暗色主题下更弱。

**建议**：新增 `--user-bubble` 语义 token（亮色约 8–10% 琥珀 + 1px 琥珀边框；暗色约 18% 琥珀），或改用中性深色气泡；在气泡上方加「我」小标签/头像；确保气泡内文字对比度 ≥ 4.5:1。

### P1-3 侧栏信息架构与命名不准确

- 「最近访问」实际渲染的是**全部可访问知识库**的前 8 个，按创建时间倒序，没有访问行为依据（[app-shell.tsx](file:///d:/Work/Go/woodpecker/web/src/components/layout/app-shell.tsx#L204-L205)、[app-shell.tsx](file:///d:/Work/Go/woodpecker/web/src/components/layout/app-shell.tsx#L271-L288)、`SIDEBAR_KB_LIMIT = 8`）。
- 超过 8 个知识库时没有任何「查看全部」提示，用户会误以为只有 8 个库。
- 「个人」分组（个人资料 / API Token / 修改密码）与底部用户菜单重复（[app-shell.tsx](file:///d:/Work/Go/woodpecker/web/src/components/layout/app-shell.tsx#L289-L292)、[app-shell.tsx](file:///d:/Work/Go/woodpecker/web/src/components/layout/app-shell.tsx#L329-L349)），增加导航噪音。

**建议**：要么实现真正的「最近访问」（localStorage 记录最近 5–8 个库，空时回退常用库），要么改名为「我的知识库」，并在第 8 项后加「查看全部（N）→」；个人入口二选一，建议保留用户菜单，移除侧栏重复项。

### P1-4 管理端技术字段裸露

- 邀请状态筛选用自由文本输入，占位符直接暴露英文枚举 `pending / accepted / revoked`（[invitations.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/admin/invitations.tsx#L243-L252)）。
- 审计日志「动作」「对象」列直接显示 `kb.create`、`user#1`，附加信息是单行截断 JSON（[audit-logs.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/admin/audit-logs.tsx#L186-L208)）。
- 检索结果直接显示 `score 0.0328` 与「RRF，越小越相关」（[kb-search.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/kb-search.tsx#L149-L156)），对普通用户是内部指标泄漏。

**建议**：邀请状态改为中文下拉（全部 / 待接受 / 已接受 / 已撤销）；审计动作建立 `action → 中文名` 映射（原始码放 tooltip/复制按钮），附加信息改为可展开的键值对；检索页隐藏 score，或转成「相关度 高/中/低」并保留 tooltip 给高级用户。

### P1-5 管理端开关与保存反馈偏弱

- 自助注册、SSO 启用都是原生 checkbox + 右侧「已开启/已关闭」文字（[settings.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/admin/settings.tsx#L142-L151)、[oidc-settings.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/admin/oidc-settings.tsx#L165-L177)），点击热区小，视觉上不像可操作控件。
- 长表单（OIDC、邮件配置）保存按钮在页面底部，无「未保存更改」提示、无 sticky 操作栏，用户容易滚动后忘记保存。

**建议**：统一封装 `Switch` 组件（44×24 轨道 + 文字状态 + 整行可点）；表单底部改为 sticky 操作栏，包含「未保存更改」圆点、取消、保存；保存成功用页面内联状态而非仅 toast。

### P1-6 知识库列表缺少规模化能力

当前 6 个库时卡片三列观感很好，但没有搜索、筛选、排序（[kbs.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/kbs.tsx#L192-L213)）；卡片永远「1 分钟前」也无法区分「创建时间」与「最近更新」。管理员有几十个库时只能靠肉眼扫。

**建议**：标题区右侧加入搜索框（名称/描述）、可见性筛选（全部/私有/全员）、排序（最近更新/名称）；卡片 meta 明确写成「更新于 2 小时前」；保留三列网格，但 `lg` 以下自动降列。

### P1-7 可访问性细节缺口

- 焦点环使用 `--accent-weak`（12% 透明强调色），与白底对比约 1.1:1，键盘焦点几乎不可见（[tokens.css](file:///d:/Work/Go/woodpecker/web/src/styles/tokens.css#L84)、[input.tsx](file:///d:/Work/Go/woodpecker/web/src/components/ui/input.tsx#L11)）。
- 会话列表项用 `<div role="button" tabIndex={0}>` 包裹，但焦点样式写在内层非聚焦元素上，外层聚焦时没有可见轮廓（[kb-chat.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/kb-chat.tsx#L375-L395)）。
- 知识库卡片是 `<Link>` 内嵌 `<Button>`（[kbs.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/kbs.tsx#L240-L300)），属于嵌套交互元素，屏幕阅读器语义混乱。
- 多个 24–28px 的图标按钮不满足触控尺寸建议。

**建议**：焦点环统一为 `outline: 2px solid var(--accent-text); outline-offset: 2px`；会话项改为真正的 `<button>` 或 `<Link>`；知识库卡片改为「外层容器 + 标题链接 + 绝对定位覆盖层」，操作按钮 `z-index` 高于覆盖层；所有交互目标至少 32×32（移动端 44×44）。

### P2 级打磨项

| # | 问题 | 证据 | 建议 |
|---|---|---|---|
| P2-1 | 页面标题规格不统一：PageHeader 18px，知识库详情 H1 20px，登录页 20px | [page-header.tsx](file:///d:/Work/Go/woodpecker/web/src/components/shared/page-header.tsx#L25)、[kb-detail.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/kb-detail.tsx#L582) | 统一标题阶梯（页面 20px / 区块 15px / 正文 14px），全部走 PageHeader |
| P2-2 | 面包屑「知识库 › 知识库详情」无信息量 | [app-shell.tsx](file:///d:/Work/Go/woodpecker/web/src/components/layout/app-shell.tsx#L136-L153) | 末级改为知识库名称或「文档」名 |
| P2-3 | 空态 CTA 与页头 CTA 重复（知识库、Token、模型服务） | 截图 02 / 08 / 12 | 保留页头主 CTA，空态只保留说明文字或次级链接 |
| P2-4 | 页面留白策略不一致：用户侧 `px-8 py-7`，管理端 `px-7 py-6`，检索页手写标题 | [admin-shell.tsx](file:///d:/Work/Go/woodpecker/web/src/components/layout/admin-shell.tsx#L70)、[kbs.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/kbs.tsx#L193)、[kb-search.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/kb-search.tsx#L69-L73) | 统一页面容器组件（最大宽度 + 内距） |
| P2-5 | 暗色主题卡片与背景层级过弱（卡片/背景对比约 1.08:1） | 截图 knowledge-bases-dark | 暗色卡片背景再提亮一档或加内高光，保证「卡片可点」的层次 |
| P2-6 | 中英混用：`API Token`、`score`、`kb_id`、`user_id` 直接出现在界面 | 截图 08 / 06 / 13 / 15 | 界面用中文，技术标识放 tooltip/次要行 |
| P2-7 | 设计演示页支持自定义强调色，但产品内外观菜单只有 5 个预设 | [app-shell.tsx](file:///d:/Work/Go/woodpecker/web/src/components/layout/app-shell.tsx#L176-L179)、[design.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/design.tsx#L143-L162) | 要么把「自定义」入口开放给用户，要么从演示页移除，避免能力认知不一致 |
| P2-8 | 登录页缺少密码可见性切换与 Caps Lock 提示 | [login.tsx](file:///d:/Work/Go/woodpecker/web/src/pages/login.tsx#L291-L305) | 增加眼睛图标按钮；弱化密码强度提示但保留 |

---

## 4. 设计规范修订建议

### 4.1 色彩 token

```css
/* 亮色：品牌色保留，派生「可读文字色」与「可点击主色」 */
--accent:        hsl(28 82% 57%);   /* 装饰/图标/品牌 */
--accent-text:   hsl(28 82% 34%);   /* 链接、激活导航、chip 文字 */
--accent-action: hsl(28 82% 38%);   /* 主按钮底色（白字 4.79:1） */
--on-accent:     #ffffff;
--faint:         #6b7280;           /* 4.83:1 */
--border-input:  #8b94a1;           /* 3:1 非文本边界 */
--success-text:  #15803d;
--warning-text:  #b45309;
--info-text:     #0369a1;
```

> 若选择「深色文字 + 亮琥珀底」方案，则 `--on-accent: #241305`，`--accent-action` 可继续使用 `--accent`，对比度约 7:1。

```css
/* 暗色：文字/边框同样需要单独提升，不要直接反转 */
html[data-theme='dark'] {
  --faint:        #8b93a1;
  --accent-text:  hsl(28 85% 68%);
  --border-input: #556070;
}
```

### 4.2 字号与间距阶梯

| 层级 | 建议值 | 当前情况 |
|---|---|---|
| 页面标题 | 20px / 600 / 行高 1.3 | 18–20px 混用 |
| 区块标题 | 15px / 600 | 14px（text-sm） |
| 正文 | 14px / 400 / 1.6 | 一致 |
| 辅助文字 | 12px / 400，颜色 ≥ 4.5:1 | 11–12px + `--faint` 不达标 |
| 表格字号 | 13px（compact）/ 14px（cozy） | 基本一致 |
| 页面内距 | 用户侧 32×28，管理端 28×24，统一封装 | 手写在每个页面 |

### 4.3 响应式断点建议

| 断点 | 布局行为 |
|---|---|
| ≥1280px | 侧栏 232px + 内容自适应，表格完整列 |
| 1024–1279px | 侧栏 56px 图标栏，悬停/点击展开覆盖；卡片 2–3 列 |
| 768–1023px | 侧栏抽屉；卡片 2 列；表格横向滚动；问答页会话列表抽屉 |
| <768px | 单列；顶栏菜单按钮；底部输入框吸底；隐藏非必要表格列 |

### 4.4 交互状态规范

- **hover**：背景变化 ≥ 1 级中性阶；不要只依赖透明度。
- **focus-visible**：2px 实色轮廓 + 2px 偏移，颜色用 `--accent-text`；禁止仅用 12% 阴影。
- **disabled**：保留可读文字（对比度 ≥ 3:1），不要整块 50% 透明度。
- **危险操作**：默认中性，hover 才变红；确认弹窗保持红色实按钮（当前做得对）。
- **触控**：最小 32×32，移动端 44×44；相邻目标间距 ≥ 8px。

### 4.5 文案规范

| 场景 | 现状 | 建议 |
|---|---|---|
| 状态筛选 | `pending / accepted / revoked` | 待接受 / 已接受 / 已撤销 |
| 审计动作 | `kb.create` | 创建知识库（原始码放 tooltip） |
| 检索得分 | `score 0.0328` | 相关度：高（内部得分仅开发模式可见） |
| 技术标识 | `kb_id`、`user_id` 作为占位符 | 知识库 ID / 用户 ID |
| 知识库时间 | 「1 分钟前」 | 「更新于 1 分钟前」 |

---

## 5. 页面级改进清单

| 页面 | 主要问题 | 优先动作 |
|---|---|---|
| 登录 | 无密码可见性切换；没有品牌背景，纯卡片略空 | 加眼睛按钮；可加极淡的品牌纹理/说明区（不要抢表单） |
| 知识库列表 | 无搜索/筛选/排序；hover-only 操作；嵌套交互 | 加工具条；卡片操作始终可见/收纳；修正链接语义 |
| 知识库详情 | 面包屑无信息；5 个图标并排；移动端表格挤压 | 面包屑带库名；操作收纳为「查看 + ⋯」；表格横向滚动 |
| 问答 | 移动端不可用；用户气泡弱；会话操作 hover-only | 响应式三栏降级；用户气泡 token；会话操作常驻 |
| 检索 | 暴露内部 score；技术术语多 | 隐藏得分/转相关度；说明文案口语化 |
| 个人资料 | 卡片标题与字段标签重复（「昵称」出现两次）；表单只占左侧 | 去掉重复小标题；表单限宽或双列；底部统一保存栏 |
| API Token | 顶部接入说明过于密集 | 折叠为「接入方式」可展开区，默认只显示一行摘要 |
| 管理-用户 | 用户单元格无头像；操作文字按钮多 | 加头像；低风险操作收进菜单 |
| 管理-邀请 | 英文枚举筛选；空表提示过弱；配置邮件链接不显眼 | 中文下拉；EmptyState；链接改按钮 |
| 管理-审计 | 英文动作、JSON 截断、无展开 | 中文映射 + 可展开键值对 + 复制 |
| 管理-设置 | 开关是原生 checkbox；无未保存提示 | Switch 组件 + sticky 保存栏 |
| 管理-SSO/邮件 | 单列长表单，右侧大片空白 | 分组卡片 + 双列（宽屏）+ 粘性保存 |
| 管理-反馈 | 0 数据时图表是几条空线，信息量为零 | 空态文案替代空图表；有数据时显示百分比 |
| 设计系统页 | 与产品内能力不一致（自定义配色） | 统一能力边界，保留为开发走查页 |

---

## 6. 改进路线图（建议）

### 第一批：止血（1 个迭代内）

1. 响应式骨架：侧栏抽屉 + 断点折叠 + 页面容器统一，优先覆盖知识库列表、详情、问答三页。
2. 对比度修复：按 §4.1 替换 `--accent-text`、`--faint`、`--on-accent`、输入边框与焦点环。
3. 触控/键盘可达：会话操作常驻、卡片操作常驻、补 `aria-label`、焦点轮廓。

**验收**：390px 主内容 ≥358px；Lighthouse Accessibility ≥ 90；所有主流程可纯键盘完成。

### 第二批：主流程体验

4. 知识库列表搜索/筛选/排序 + 卡片语义修正。
5. 问答页用户气泡与消息操作重构（含移动端会话抽屉）。
6. 侧栏「最近访问」名实相符 + 个人入口去重。

### 第三批：管理端与打磨

7. 邀请筛选中文化、审计动作映射与详情展开。
8. Switch 组件、sticky 保存栏、未保存提示。
9. 页面标题/面包屑/空态/文案统一，暗色层级微调。

---

## 7. 验收清单（可量化）

- [ ] 390 / 768 / 1024 / 1440 四档无横向滚动，主内容宽度符合断点定义。
- [ ] 所有正文文字对比度 ≥ 4.5:1，UI 边框/图标 ≥ 3:1，暗色主题同样达标。
- [ ] 所有交互元素可用 Tab 到达且焦点可见；无 `display:none` 的 hover-only 操作。
- [ ] 所有 icon-only 按钮具备可读 `aria-label`；无嵌套交互元素。
- [ ] 触控目标 ≥ 32×32（移动端 ≥ 44×44）。
- [ ] 知识库列表在 50 个库时可通过搜索/排序在 10 秒内定位目标。
- [ ] 审计日志动作、对象、详情三列均为人类可读中文。
- [ ] 管理端长表单有未保存提示与粘性保存操作。

---

## 附录：评审截图

| 页面 | 截图 |
|---|---|
| 知识库列表（亮色） | ![知识库列表](assets/ui-review/knowledge-bases-light.jpg) |
| 知识库详情 | ![知识库详情](assets/ui-review/kb-detail.jpg) |
| 问答页 | ![问答页](assets/ui-review/chat.jpg) |
| 知识库列表（暗色） | ![暗色主题](assets/ui-review/knowledge-bases-dark.jpg) |
| 390px 移动端 | ![移动端](assets/ui-review/mobile-390.jpg) |
| 管理端用户列表 | ![用户管理](assets/ui-review/admin-users.jpg) |
| 审计日志 | ![审计日志](assets/ui-review/admin-audit.jpg) |