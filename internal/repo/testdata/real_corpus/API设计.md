# Woodpecker API 设计

> REST + SSE。上游文档：[PRD.md](./PRD.md) · [数据库设计.md](./数据库设计.md)
> 后端 Gin。全部端点统一在 `/api/v1` 下（含探针与 MCP），下文路径均写完整路径；`docs/swagger.json` 的 paths 同样自带前缀（不使用 basePath）。

## 1. 全局约定

| 项 | 约定 |
|---|---|
| 认证 | 双凭证（M15 / FR-20）：`Authorization: Bearer <JWT>` 服务交互式会话，claims 含 `sub`(user_id)、`adm`(is_admin)、`ver`(token_version)。`ver` 与 `users.token_version` 不一致 → 401（禁用/改密/**设撤管理员**立即失效；权限变更即失效旧 token）。`Bearer wpk_<64hex>` 为个人 API Token（机器凭证，脚本/CI/CLI/MCP）：按哈希查表校验 → 401 TOK_002（无效/吊销/过期）；**跳过 token_version 比对**（改密不使机器凭证失效），用户禁用仍即时失效（AUTH_003），`is_admin` 取 DB 实时值；权限=所属用户本人权限，MVP 无细粒度 scope（二期扩展） |
| 内容类型 | 请求/响应 `application/json`（除上传 multipart 与 SSE） |
| 命名 | 字段 snake_case；时间 RFC3339 UTC；ID 用 JSON number（bigint，内部规模无精度风险） |
| 成功响应 | 直接返回数据对象或 `{items, total, page, page_size}`（分页） |
| 错误响应 | `{"code": "KB_001", "message": "知识库名称已存在", "request_id": "..."}`，HTTP 状态码见 §2 |
| 分页 | `?page=1&page_size=20`（默认 20，最大 100） |
| 限流 | 全局 100 req/min/用户；问答接口 10 req/min/用户 → 429（M2 为进程内固定窗口实现，多实例部署时替换 Redis） |
| 探针与指标 | `GET /api/v1/healthz`（liveness，仅进程）/ `GET /api/v1/readyz`（DB+Redis）/ `GET /api/v1/metrics`（Prometheus 文本格式：HTTP 计数/时延、LLM 耗时与失败、检索降级、asynq 队列深度；均无需鉴权，公网暴露时在反代层拦截 /metrics） |

**权限 → HTTP 状态码映射**（落实 PRD R6 不可见原则）：

| 场景 | 状态码 |
|---|---|
| 未登录 / token 失效 | 401 |
| 非成员访问知识库内任何资源 | **404**（按"不存在"返回，不泄露库名） |
| 执行超出自身角色的操作（如成员调管理者接口） | 403 `FORBIDDEN` |
| 普通用户访问管理端点 | 403 |
| 管理员执行被保护规则拦截（如禁用自己） | 422，业务码见 §6 |

## 2. 业务错误码

| code | HTTP | 含义 |
|---|---|---|
| AUTH_001 | 401 | 用户名或密码错误 |
| AUTH_002 | 401 | 账号已锁定（5 次失败锁 10 分钟） |
| AUTH_003 | 401 | 账号被禁用 |
| AUTH_004 | 401 | token 失效（版本号不符） |
| AUTH_005 | 403 | 自助注册未开放 |
| AUTH_006 | 422 | 密码不符合规则（≥ 8 位） |
| AUTH_007 | 403 | 需先修改初始密码（`must_change_password=true` 时除改密端点外一律 403） |
| AUTH_008 | 410 | 邀请无效或已过期（token 不存在/已过期/已撤销） |
| AUTH_009 | 409 | 邀请已被使用（该邮箱已完成注册） |
| AUTH_010 | 401 | SSO 登录失败（FR-19：一次性 code 过期/已消费、IdP 回调非法） |
| AUTH_011 | 422 | 邮箱验证码错误（连续 5 次后需重新获取） |
| AUTH_012 | 410 | 邮箱验证码已过期或未申请 |
| AUTH_013 | 422 | 当前密码错误（修改手机号等敏感操作的二次确认；非 401，避免前端全局登出） |
| TOK_001 | 422 | API Token 数量超出上限（每人最多 20 个有效 token，FR-20） |
| TOK_002 | 401 | API Token 无效或已吊销/过期（仅机器凭证路径产生，浏览器端不触达） |
| EMAIL_001 | 422 | 邮件发送失败（SMTP 不可达/认证失败/被拒收；邀请已创建，可配置后重发） |
| NOT_FOUND | 404 | 资源不存在（如目标用户/文档已删除） |
| VALIDATION_FAILED | 422 | 参数校验失败 |
| USER_001 | 409 | 用户名已存在 |
| USER_002 | 422 | 不能禁用自己 |
| USER_003 | 422 | 最后一个管理员保护 |
| USER_004 | 409 | 手机号已被其他账号占用（登录身份全局唯一） |
| USER_005 | 409 | 邮箱已被其他账号占用（登录身份全局唯一） |
| KB_001 | 409 | 知识库名称重复 |
| DOC_001 | 422 | 仓库超过大小/文件数限制 |
| DOC_002 | 422 | 文件格式不支持 |
| DOC_003 | 422 | 仓库凭证无效或地址不可达 |
| DOC_004 | 422 | 同步失败（远端不可达），旧内容保持可用 |
| DOC_005 | 401 | webhook 验签 token 无效（M14） |
| MODEL_001 | 422 | 该用途缺少默认条目 |
| MODEL_002 | 422 | 默认条目不可删除（须先切换默认） |
| MODEL_003 | 409 | 模型服务下存在条目，不可删除 |
| MODEL_004 | 422 | 服务下存在默认条目，不可停用（须先把默认切到其他条目） |
| LLM_001 | 502 | 模型服务不可用 |
| LLM_002 | 502 | 模型服务无有效响应（测试连接失败详情） |
| RETRIEVAL_001 | 502 | 检索服务不可用（问答链路检索失败显式报错；业务错误如 MODEL_001 原样透传，仅非业务错误归入此码） |
| SYS_001 | 503 | 数据库不可用（/api/v1/readyz 探针） |
| DOC_TASK_RUNNING | 409 | 该文档已有运行中的摄取/同步任务 |
| RATE_LIMITED | 429 | 请求过于频繁 |

## 3. 端点目录

权限列含义：公开 / 登录 / 管理员 / 管理者 / 编辑者 / 成员（均含管理员越权；定义见 PRD R6：管理者可删改内容，编辑者可补充内容，成员只读）。

### 3.1 认证

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | /api/v1/auth/register | 公开（设置开启时） | 自助注册（默认关闭，FR-01） |
| GET | /api/v1/auth/invitations/{token} | 公开 | 邀请校验（FR-16）：返回邮箱（小写）与过期时间；无效/过期/已用分别 410 AUTH_008 / 409 AUTH_009 |
| GET | /api/v1/auth/oidc/status | 公开 | SSO 状态（FR-19）：`{enabled}`，登录页据此显隐「企业账号登录」 |
| GET | /api/v1/auth/oidc/login | 公开 | 发起 SSO：302 至 IdP 授权端点（state+nonce+PKCE 存 HttpOnly cookie）；未启用 404 |
| GET | /api/v1/auth/oidc/callback | 公开 | IdP 回调：换 token、JIT 建号、组自动同步（FR-19）→ 302 前端 `/?oidc=<一次性code>`（失败 302 `/?oidc_error=<原因>`） |
| POST | /api/v1/auth/oidc/token | 公开 | `{code}` 换系统 JWT（一次性、60s 有效）；响应与密码登录同构 AuthResult |
| POST | /api/v1/auth/register/invited | 公开 | 持邀注册（FR-16）：`{token, username, password}`，注册成功即作废邀请；首次注册（系统零用户）走此端点自动成为管理员 |
| POST | /api/v1/auth/login | 公开 | 登录，返回 token 与 `must_change_password`。**登录身份三选一**：登录名（精确匹配，优先级最高）→ 含 `@` 按邮箱（统一小写）→ 符合手机号格式按手机号；响应含 `display_name` |
| GET | /api/v1/auth/bootstrap | 公开 | 系统初始化状态（P0-3）：`{needs_bootstrap}`（零用户 true），登录页据此显隐「初始化管理员」表单——首个注册用户自动成为管理员（FR-01） |
| POST | /api/v1/auth/password | 登录 | 修改自己密码（含首登强制改密），成功后 token_version+1 需重新登录。**首登未改密（`must_change_password=true`）时，除本端点、`/api/v1/auth/me` 与 `/api/v1/healthz` 外所有接口返回 403 `AUTH_007`** |
| GET | /api/v1/auth/me | 登录 | 当前用户资料：登录名（只读）/ 昵称 / 邮箱（含待验证邮箱与验证码过期时间）/ 手机号 / `has_avatar` / `auth_source`。首登未改密期间亦可访问 |
| PATCH | /api/v1/auth/me | 登录 | 修改昵称 `{display_name}`（≤32 字符，允许重名；空串=清除并回退登录名）。**登录名不可修改** |
| PUT | /api/v1/auth/me/phone | 登录 | 设置/更换手机号 `{phone, password}`：中国大陆 11 位（可带 +86 与分隔符），全局唯一 → 409 USER_004；需当前密码 → 422 AUTH_013（SSO 账号免密）；不得等于现有登录名 → 422 |
| DELETE | /api/v1/auth/me/phone | 登录 | 清除手机号（清除后该号可被他人绑定） |
| POST | /api/v1/auth/email/change-requests | 登录 | 发起邮箱改绑：向新邮箱发送 6 位验证码（10 分钟有效、60 秒冷却 → 429、最多试 5 次）。验证通过前旧邮箱照常生效；SSO 账号 422 拒绝；SMTP 未配置 422 EMAIL_001；邮箱被占用 409 USER_005 |
| POST | /api/v1/auth/email/confirm | 登录 | 校验验证码并使新邮箱生效 `{code}`：错误 422 AUTH_011、过期/未申请 410 AUTH_012、并发被占用 409 USER_005 |
| DELETE | /api/v1/auth/email/change-requests | 登录 | 放弃进行中的邮箱改绑（幂等） |
| PUT | /api/v1/auth/me/avatar | 登录 | 上传头像（multipart `file`）：JPEG/PNG/GIF/WebP，≤2MB（超限 413），服务端居中裁剪缩放为 256×256 PNG；非图片/超 4096px → 422。单路由限流 10 req/min |
| DELETE | /api/v1/auth/me/avatar | 登录 | 移除头像，恢复首字母头像 |
| GET | /api/v1/users/{id}/avatar | 登录 | 取任意用户头像（PNG）：带 ETag 与 `Cache-Control: private`，命中返回 304；未上传显式 404（`<img>` 带不了 Bearer，前端经 fetch 取 blob 渲染） |
| GET | /api/v1/tokens | 登录 | 我的 API Token 列表（M15 / FR-20）：含已吊销，`prefix` 展示时拼 `wpk_` 前缀；哈希与明文永不回显 |
| POST | /api/v1/tokens | 登录 | 创建 API Token：`{name, expires_in_days?}`（可空=永久，1~3650）；**明文 `wpk_<64hex>` 仅本次响应返回**；上限 20 → 422 TOK_001。首登未改密的会话不可创建（403 AUTH_07） |
| DELETE | /api/v1/tokens/{id} | 登录 | 吊销自己的 token（软吊销）；他人/不存在统一 404（不泄露存在性） |

### 3.2 用户管理（管理员）

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | /api/v1/admin/platform/users | 管理员 | 用户列表（`?q=&status=&page=`）：`q` 匹配登录名/昵称/邮箱/手机号；项含 `display_name`、`email`、`phone` |
| POST | /api/v1/admin/platform/users | 管理员 | 创建用户，响应含一次性初始密码 |
| PATCH | /api/v1/admin/platform/users/{id} | 管理员 | 禁用/启用、设/撤管理员（触发 USER_002/003 校验） |
| POST | /api/v1/admin/platform/users/{id}/reset-password | 管理员 | 重置密码，响应含一次性初始密码 |

### 3.3 模型服务配置（管理员，FR-12）

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | /api/v1/admin/platform/model-services | 管理员 | 服务列表（API Key 不回显，仅返回 `has_key: true`） |
| POST | /api/v1/admin/platform/model-services | 管理员 | 创建服务 |
| PATCH | /api/v1/admin/platform/model-services/{id} | 管理员 | 更新/启停（key 字段缺省=不修改；`enabled:false` 且服务持有默认条目 → 422 MODEL_004） |
| DELETE | /api/v1/admin/platform/model-services/{id} | 管理员 | 删除（存在条目时 409） |
| POST | /api/v1/admin/platform/model-services/{id}/test | 管理员 | 测试连接，响应 `{chat: ok/err, embedding: ok/err, rerank: ok/err}` |
| GET | /api/v1/admin/platform/model-entries | 管理员 | 条目列表（`?service_id=&purpose=`） |
| POST | /api/v1/admin/platform/model-entries | 管理员 | 创建条目 |
| PATCH | /api/v1/admin/platform/model-entries/{id} | 管理员 | 更新 / `is_default: true` 设默认（每用途唯一默认） |
| DELETE | /api/v1/admin/platform/model-entries/{id} | 管理员 | 删除（默认条目 → MODEL_002） |

### 3.4 系统设置与审计（管理员）

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | /api/v1/admin/system/settings | 管理员 | 排除规则、自助注册开关等 |
| PATCH | /api/v1/admin/system/settings | 管理员 | 更新设置（记审计） |
| GET | /api/v1/admin/platform/email-settings | 管理员 | SMTP 发件配置（FR-16，密码不回显；`configured` 标识是否可用） |
| PATCH | /api/v1/admin/platform/email-settings | 管理员 | 保存 SMTP 配置（`password` 空=不修改；加密落库，记审计） |
| POST | /api/v1/admin/platform/email-settings/test | 管理员 | 测试邮件发送（向指定邮箱发一封测试邮件，验证 SMTP 连通性） |
| GET | /api/v1/admin/system/oidc-settings | 管理员 | OIDC 配置（FR-19，secret 不回显；`enabled` 标识是否启用） |
| PATCH | /api/v1/admin/system/oidc-settings | 管理员 | 保存 OIDC 配置（client_secret 空=不修改，加密落库；记审计） |
| POST | /api/v1/admin/system/oidc-settings/test | 管理员 | 连接测试：拉取 IdP 发现文档（.well-known/openid-configuration）并报告可达性与关键端点 |
| GET | /api/v1/admin/system/audit-logs | 管理员 | `?user_id=&action=&object_type=&from=&to=&page=` |
| GET | /api/v1/admin/platform/feedbacks | 管理员 | 反馈列表（FR-14）：`?kb_id=&reason=&from=&to=&page=` |
| GET | /api/v1/admin/platform/feedbacks/stats | 管理员 | 反馈统计（G5）：`{total, last_7_days, last_30_days, by_reason[4], by_kb[top10]}` |
| POST | /api/v1/admin/platform/invitations | 管理员 | 发起邀请（FR-16）：`{emails: [...]}` 单个或批量（去重/小写化/已注册拒绝）；响应 `results[]` 逐条含 `ok/sent/link`，SMTP 未配置或发送失败时邀请仍创建且 `link` 为可复制的邀请链接（EMAIL_001） |
| GET | /api/v1/admin/platform/invitations | 管理员 | 邀请列表：`?status=pending\|accepted\|revoked&page=&page_size=` |
| POST | /api/v1/admin/platform/invitations/{id}/resend | 管理员 | 重发：覆盖 token、重置 7 天有效期、重置发送状态（响应含 `link`） |
| DELETE | /api/v1/admin/platform/invitations/{id} | 管理员 | 撤销未接受邀请（已接受 409 AUTH_009） |
| GET | /api/v1/admin/platform/groups | 管理员 | 用户组列表（FR-18，含 member_count/kb_count） |
| POST | /api/v1/admin/platform/groups | 管理员 | 建组 `{name, description?}`（name 全局唯一 ≤50，重名 409 GROUP_001） |
| PATCH | /api/v1/admin/platform/groups/{id} | 管理员 | 改名/描述 |
| DELETE | /api/v1/admin/platform/groups/{id} | 管理员 | 删组（级联解除组员与授权，审计 group.delete） |
| GET | /api/v1/admin/platform/groups/{id}/members | 管理员 | 组成员列表（user_id/username/加入时间） |
| POST | /api/v1/admin/platform/groups/{id}/members | 管理员 | 加人 `{user_id}`（409 已在组内） |
| DELETE | /api/v1/admin/platform/groups/{id}/members/{user} | 管理员 | 移出组（即时失访其组授库） |

### 3.5 知识库（FR-02 / FR-17 可见性）

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | /api/v1/kbs | 登录 | 我可见的库（管理员=全部；普通用户=成员库 ∪ 全员可见库），含 `my_role`（owner\|editor\|member\|org\|admin）与 `visibility`（1=私有 2=全员可见） |
| POST | /api/v1/kbs | 管理员 | 建库 `{name, description?, visibility?}`（缺省=私有） |
| GET | /api/v1/kbs/{kb} | 成员/管理员/org 访客 | 详情（org=全员可见库的只读访客） |
| PATCH | /api/v1/kbs/{kb} | 管理员 | 改名/描述/`visibility`（切换记审计，立即生效） |
| DELETE | /api/v1/kbs/{kb} | 管理员 | 删库（二次确认由前端承担） |
| GET | /api/v1/kbs/{kb}/members | 管理员/管理者 | 成员列表 |
| POST | /api/v1/kbs/{kb}/members | 管理员/管理者 | `{user_id, role: owner\|editor\|member}` |
| PATCH | /api/v1/kbs/{kb}/members/{user} | 管理员/管理者 | 角色变更（管理者不能变更自己的角色 → 403） |
| DELETE | /api/v1/kbs/{kb}/members/{user} | 管理员/管理者 | 移除成员（管理者不能移除自己 → 403；其历史会话保留但失访） |
| GET | /api/v1/kbs/{kb}/group-roles | 管理员/管理者 | 组授权列表（FR-18：group_id/name/role） |
| POST | /api/v1/kbs/{kb}/group-roles | 管理员/管理者 | `{group_id, role: owner\|editor\|member}`（409 组已授权） |
| PATCH | /api/v1/kbs/{kb}/group-roles/{group} | 管理员/管理者 | 变更组角色 |
| DELETE | /api/v1/kbs/{kb}/group-roles/{group} | 管理员/管理者 | 撤销组授权（组员即时失访） |

可见性规则（FR-17）：全员可见库对未授权登录用户放开只读（浏览/检索/问答/点踩），写操作 403；私有库非成员仍 404（不可见原则）。

### 3.6 文档与摄取（FR-03/04/05/11）

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | /api/v1/kbs/{kb}/documents | 成员 | 文档列表（`?type=&status=&page=`）；操作类字段按权限返回 |
| POST | /api/v1/kbs/{kb}/documents/git | 编辑者 | 接入仓库 `{repo_url, git_ref?, credential?, ignore_rules?}`；`credential` 为 `{"kind":"token|ssh","secret":"..."}`（`token`→HTTPS BasicAuth 密码位，用户名取 `GIT_TOKEN_USERNAME`，默认 `oauth2`；`ssh`→PEM 私钥走 PublicKeys + known_hosts 校验）。**兼容**：传裸字符串按 `kind=token` 处理 |
| POST | /api/v1/kbs/{kb}/documents/upload | 编辑者 | multipart `files[]`，≤50 个/单文件 ≤5MB，不支持格式逐个报 DOC_002 |
| POST | /api/v1/kbs/{kb}/documents/url | 编辑者 | `{url}` |
| GET | /api/v1/kbs/{kb}/documents/{doc} | 成员 | 详情：状态、错误、文件清单（含"已排除"标记）、任务历史 |
| DELETE | /api/v1/kbs/{kb}/documents/{doc} | 管理者 | 删除文档 |
| POST | /api/v1/kbs/{kb}/documents/{doc}/retry | 编辑者 | 重试（仅失败态，产生新任务） |
| POST | /api/v1/kbs/{kb}/documents/{doc}/reindex | 管理者 | 重建索引（仅已就绪态） |
| POST | /api/v1/kbs/{kb}/documents/{doc}/sync | 编辑者 | 手动同步（仅 git 类型） |
| PATCH | /api/v1/kbs/{kb}/documents/{doc}/auto-sync | 编辑者 | 开关定时同步（M14，仅 git 类型；worker 周期扫描） |
| PATCH | /api/v1/kbs/{kb}/documents/{doc}/pinned | 管理者+ | 置顶/取消「必读」文档（G1 入门清单）：`{pinned}`；列表 pinned 优先（其余按创建时间倒序）；幂等；审计 `document.pin` |
| POST | /api/v1/kbs/{kb}/documents/{doc}/webhook-secret | 编辑者 | 生成/轮换 webhook 验签 token（M14，明文仅本次返回） |
| POST | /api/v1/kbs/{kb}/documents/{doc}/webhook | 公开 | Git 平台 push 回调（M14）：X-Woodpecker-Token 验签，未配置/不存在统一 404，错 token 401 DOC_005 |

### 3.7 检索与会话（FR-07~10, 14）

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| GET | /api/v1/kbs/{kb}/search | 成员 | `?q=&page=` 纯检索，返回分块片段（含快照字段） |
| GET | /api/v1/kbs/{kb}/conversations | 成员 | 我的会话列表 |
| POST | /api/v1/kbs/{kb}/conversations | 成员 | 新建会话 |
| GET | /api/v1/conversations/{c} | 所属用户/管理员 | 消息历史（含引用） |
| PATCH | /api/v1/conversations/{c} | 所属用户 | 重命名 `{title}` |
| DELETE | /api/v1/conversations/{c} | 所属用户 | 删除会话（反馈级联删） |
| POST | /api/v1/conversations/{c}/messages | 所属用户 | **提问，SSE 响应**（见 §4） |
| POST | /api/v1/messages/{m}/regenerate | 所属用户 | 重新生成，SSE；替换该回答内容 |
| POST | /api/v1/messages/{m}/feedback | 所属用户 | 点踩 `{reason: 1-4, comment?}`（重复覆盖） |
| DELETE | /api/v1/messages/{m}/feedback | 所属用户 | 撤销点踩 |

会话访问规则：`/api/v1/conversations/{c}` 与 `/api/v1/messages/*` 不在 `/api/v1/kbs/{kb}` 分组下，中间件须先解析会话所属知识库并**校验成员资格（R6：非成员 → 404）**——被移除的成员立即失去历史会话访问；再校验会话所属用户（他人 → 404），管理员可访问任意会话。

## 4. SSE 问答协议

`POST /api/v1/conversations/{c}/messages`，请求体 `{"content": "..."}`，响应 `Content-Type: text/event-stream`：

```text
event: delta       ← 回答增量（多次）
data: {"content": "该接口在 "}

event: delta
data: {"content": "internal/handler 中实现"}

event: citations   ← 引用列表（生成完成后、done 之前一次）
data: {"items": [
  {"seq": 1, "document_id": 12, "file_path": "internal/handler/auth.go",
   "line_start": 45, "line_end": 62, "heading_path": null,
   "source_url": null, "snippet": "func Login(c *gin.Context)..."}
]}

event: done        ← 结束
data: {"message_id": 8821, "prompt_tokens": 1820, "completion_tokens": 431}

event: error       ← 异常终止
data: {"code": "LLM_001", "message": "模型服务不可用"}
```

规则：

- **引用只包含回答里真正标注过的资料**：服务端解析回答正文中的 `[n]`，按首次出现顺序去重，
  只发被引用且在资料范围内的条目，`seq` 按「回答中首次出现顺序」从 1 重新编号；
  检索命中但回答未引用的一律不发、不落库（审计 P1-16）。
- **引用条目含 `source_index`**（阶段二）：正文 `[n]` 的原始资料编号（1 基，与【资料】块
  编号一致）——前端据此直建「正文编号 → seq」映射；历史落库引用该字段为 0（未知），
  前端降级为正文启发式推断。
- 依据不足时：正常输出说明文字，**不发 citations 事件**，直接 `done`（PRD FR-07）；
  检索有命中但回答一个 `[n]` 都没用时同样不发 citations 帧。
- 检索基础设施失败（embedding 未配置 / 模型不可达 / DB 错误）→ 发 `error` 事件终止本次回答
  （code 透传业务码如 `MODEL_001`，非业务错误统一 `RETRIEVAL_001`），不再静默无引用直答；
  空命中（库内无相关内容）不属于失败，仍走「依据不足」回答路径。
- 检索页响应含 `reranked` 字段：`false` = rerank 未配置或失败，结果为 RRF 融合序（降级显式化）。
- 停止生成 = 客户端断开连接；服务端监听 `r.Context().Done()`，已生成的部分照常落库（role=assistant，无 citations）。
- 心跳：每 15s 发 `event: ping`，防止代理断连。
- 流式期间消息不落库，`done` 时才写库（含 tokens 与 citations）；断开也落库，标记 `interrupted`（detail 字段）。

## 5. 关键请求/响应示例

**登录**

```json
// POST /api/v1/auth/login
{"username": "rick", "password": "***"}
// 200
{"token": "eyJ...", "must_change_password": true, "is_admin": false}
// 401
{"code": "AUTH_002", "message": "账号已锁定，请 10 分钟后重试", "request_id": "req_01H..."}
```

**接入 Git 仓库**

```json
// POST /api/v1/kbs/1/documents/git
{
  "repo_url": "https://git.internal.com/team/order-service.git",
  "credential": {"kind": "token", "secret": "ghp_xxx"},
  "ignore_rules": ["docs/drafts/**"]
}
// 202
{"id": 12, "type": 1, "name": "order-service", "status": 1}

// SSH 私有仓库：credential 换成私钥（PEM）；repo_url 用 git@ / ssh:// 形式
{"repo_url": "git@git.internal.com:team/order-service.git",
 "credential": {"kind": "ssh", "secret": "-----BEGIN OPENSSH PRIVATE KEY-----..."}}
```

**搜索**

```json
// GET /api/v1/kbs/1/search?q=限流实现&page=1
{
  "items": [
    {"chunk_id": 3091, "document_id": 12, "file_path": "internal/middleware/ratelimit.go",
     "line_start": 20, "line_end": 48, "content": "...", "score": 0.0317}
  ],
  "total": 7, "page": 1, "page_size": 20
}
```

## 6. 实现备注

- 路由分组即权限中间件挂载点：`/admin/*` 挂管理员中间件；`/kbs/{kb}/*` 挂"库成员资格"中间件（解析 kb → 非成员 404），其内按 R6 分级挂中间件：接入/上传/重试/同步挂"编辑者"，删除/重建挂"管理者"。
- 所有写操作（含越权尝试）写审计（数据库设计 §5 动作枚举）。
- 上传接口先整体校验数量/大小/格式再落盘，失败不留残留文件（PRD FR-04）。
- 重试/重建/同步接口均为 202 + 任务幂等：同文档存在运行中任务时返回 409（`{"code": "DOC_TASK_RUNNING"}`）。
- OpenAPI 规范：开发期用 swaggo 从注解生成 `/swagger`，作为前后端联调契约。
