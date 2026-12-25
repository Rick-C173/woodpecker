// Package config 从环境变量加载配置，内部工具不引配置库。
// 密钥类配置仅在**非生产**环境给出占位默认值并打警告；生产（APP_ENV=production）
// 缺失或过弱时由 Validate 返回错误，由 cmd/server/main.go 拒绝启动。
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"

	"woodpecker/internal/netguard"
)

// 环境名（APP_ENV）取值。
const (
	EnvDevelopment = "development"
	EnvProduction  = "production"
	EnvProdAlias   = "prod"
)

// MinEncryptionKeyLen ENCRYPTION_KEY 最小长度（字节）：
// AES-256-GCM 密钥派生不允许弱密钥，过短等同可穷举。
const MinEncryptionKeyLen = 16

// RecommendedJWTSecretLen 生产 JWT_SECRET 推荐长度（字节）；不足 32 字节时告警，
// 低于 MinJWTSecretLen 则拒绝启动。
const RecommendedJWTSecretLen = 32

// MinJWTSecretLen 生产 JWT_SECRET 最小长度（字节）：低于它视为弱密钥，拒绝启动。
const MinJWTSecretLen = 16

// placeholderMarker 生产模板（deploy/.env.production.example）里占位值的标记。带它的值是
// 「请替换」的提示而不是真实密钥：生产环境带着它启动，等于把密钥公开在仓库里。
// service.BootstrapService 拦截占位密码时使用同一标记（service 不依赖本包）。
const placeholderMarker = "CHANGE_ME"

// hasPlaceholder 值是否仍是模板占位值（不区分大小写）。
func hasPlaceholder(v string) bool {
	return strings.Contains(strings.ToUpper(v), placeholderMarker)
}

// DefaultWorkerZombieTimeoutMinutes 僵尸任务心跳超时阈值缺省值（分钟，验收回归 8-1）。
// worker 心跳间隔为 30s（worker 包常量），5 分钟 = 心跳间隔的 10 倍，留足两次以上容错。
const DefaultWorkerZombieTimeoutMinutes = 5

// DefaultWorkerZombieSweepMinutes 周期性僵尸回收间隔缺省值（分钟）。
// <=0 关闭 sweeper；2 分钟 = 4 个心跳周期（心跳 30s），用于覆盖「Pod 秒级重建」时
// 启动恢复看不到陈旧心跳的场景。
const DefaultWorkerZombieSweepMinutes = 2

// DefaultWorkerQueuedTimeoutMinutes queued 任务排队超时阈值（分钟，默认 2 小时）。
// 正常失败重试延迟最长 10 分钟；超过 2 小时未开始通常意味着队列消息丢失或入队补偿失败。
// <=0 关闭排队超时清扫。
const DefaultWorkerQueuedTimeoutMinutes = 120

// DefaultChatContinuingTimeoutMinutes 续写占位超时（分钟）。生成期间按 1/3 间隔心跳；
// <=0 关闭超时抢占与周期清扫（进程崩溃后该回答需人工处理）。
const DefaultChatContinuingTimeoutMinutes = 30

// DefaultGitAutoSyncMinutes Git 定时同步扫描间隔缺省值（分钟，M14）。
const DefaultGitAutoSyncMinutes = 30

// 开发环境占位密钥（仅非生产可回落，生产缺失直接拒绝启动）。
const (
	devJWTSecret     = "dev-only-jwt-secret"
	devEncryptionKey = "dev-only-encryption-key-32bytes!!"
)

type Config struct {
	// Env 运行环境（APP_ENV）：development（默认）/ production（别名 prod）
	Env           string
	Port          int
	DatabaseURL   string
	RedisAddr     string
	JWTSecret     string
	EncryptionKey string // AES-256-GCM 密钥（模型凭证加密用）
	LogLevel      string
	CORSOrigins   string
	JWTTLHours    int

	// 启动展示
	BannerEnabled bool // 启动 banner 开关（BANNER_ENABLED，缺省开）

	// 日志输出
	LogToFile   bool   // 日志写文件开关（LOG_TO_FILE，缺省关=仅控制台）
	LogFilePath string // 日志文件路径（LOG_FILE_PATH，append 追加；开=true 时与控制台双写）

	// 限流（API设计.md）：登录态全局窗口限流，req/min/用户，<=0 关闭
	RateLimitPerMin int
	// PublicRateLimitPerMin 公开认证端点 IP 限流（P1-A：登录/注册/邀请校验/OIDC），
	// req/min/IP，<=0 关闭。默认 60，避免正常登录与邀请流程被误伤。
	PublicRateLimitPerMin int
	// RateLimitBackend 限流后端（阶段三）：memory=进程内（默认，单实例）；redis=分布式固定窗口
	// （多实例共享计数，Redis 故障 fail-open）。由 middleware.NewRateLimiterFromConfig 消费。
	RateLimitBackend string
	// MetricsAllowCIDRs Prometheus 指标端点的来源 IP 白名单（P1-C）：逗号分隔的 IP/CIDR。
	// 空=不限制（向后兼容；公网部署建议配置）。非空但无有效条目时拒绝所有来源（fail-closed）。
	MetricsAllowCIDRs string
	// TrustedProxies 可信反向代理清单：逗号分隔的 IP/CIDR。只有清单内的对端带来的
	// X-Forwarded-For / X-Real-IP 才被采信为客户端 IP，其余请求取 TCP 对端地址。
	// 空=不信任任何代理；反代部署必须配置，否则按 IP 的限流与审计 IP 都取到代理地址。
	TrustedProxies string
	// CookieSecure 强制为认证类 Cookie（如 OIDC oidc_flow）设置 Secure 属性（COOKIE_SECURE=true）。
	// 默认 false=自动判定：直连 TLS 或可信代理传来的 X-Forwarded-Proto=https 时启用 Secure（P2-3）。
	CookieSecure bool

	// 密码策略
	PasswordMinLen        int // 密码最小长度
	PasswordLockThreshold int // 连续失败 N 次锁定
	PasswordLockMinutes   int // 锁定时长（分钟）
	InitialPasswordLen    int // 管理员创建/重置密码的随机长度

	// 启动引导（双管理员）：env=启动时按环境变量创建；web=首次访问 /setup 创建；disabled=关闭。
	BootstrapMode                string
	BootstrapToken               string
	BootstrapSysAdminUsername    string
	BootstrapSysAdminEmail       string
	BootstrapSysAdminPassword    string
	BootstrapTenantAdminUsername string
	BootstrapTenantAdminEmail    string
	BootstrapTenantAdminPassword string
	BootstrapForcePasswordChange bool

	// MigrationsTrustUncheckedsummed 允许"没有校验和的旧迁移记录"继续使用并回填
	// （MIGRATIONS_TRUST_UNCHECKSUMMED=true）。旧 runner 只按文件名去重，基线被改过也不会重跑，
	// 这类库的结构可能与当前迁移文件不一致：默认拒绝启动并提示重建，仅在确认一致时显式开启。
	MigrationsTrustUncheckedsummed bool

	// FetchAllowCIDRs 网页 URL / Git 仓库拉取的出站放行清单（逗号分隔 IP/CIDR）。拉取默认只允许公网地址，
	// 回环、内网与云元数据地址一律拒绝（防 SSRF）；需要摄取内网页面或内网仓库时在此显式放行。
	FetchAllowCIDRs string

	// 连接池（数据库设计 §6）
	DBMaxOpenConns           int
	DBMaxIdleConns           int
	DBConnMaxLifetimeMinutes int

	// Redis 认证（REDIS_PASSWORD / REDIS_DB）：不用时留空或不设即可（无密码、库 0）。
	// API 与 Worker 两个进程必须指向同一库——入队与消费、默认模型配置缓存的读写分属两进程，
	// 库不一致时表现为任务入队后永远不被消费。
	RedisPassword string // 访问密码，空=不认证
	RedisDB       int    // 逻辑库编号，缺省 0

	// 摄取（M4）：上传文件落地目录
	UploadDir string

	// 上传暂存 BlobStore（阶段三-8）：上传文档内容的存储后端。
	// local=默认（本地目录 UPLOAD_DIR，多实例部署需共享卷或改 s3）；
	// s3=minio 兼容对象存储（BlobS3* 配置）。
	BlobBackend string
	// BlobS3Endpoint S3 端点（host:port，不含 scheme）；backend=s3 时必填。
	BlobS3Endpoint string
	// BlobS3Bucket 存储桶名；backend=s3 时必填。
	BlobS3Bucket string
	// BlobS3AccessKey / BlobS3SecretKey 静态凭证；backend=s3 时必填。
	BlobS3AccessKey string
	BlobS3SecretKey string
	// BlobS3UseSSL 是否走 HTTPS（缺省 false，即内网 HTTP）。
	BlobS3UseSSL bool

	// InviteBaseURL 站点外部访问地址（FR-16 邀请链接前缀，如 https://wp.corp.com）。
	// 部署属性，独立于 SMTP 配置；为空时邀请降级链接为空（仅邮件路径可用）。
	InviteBaseURL string

	// WorkerID 摄取 worker 标识。任务开始处理时写入 ingest_tasks.worker_id，
	// 重启恢复只清理「本标识」的残留任务。多实例部署（含同主机多容器）**必须各自配置唯一值**，
	// 缺省取主机名：同主机多容器会得到相同的值，退化为互相清理对方任务。
	WorkerID string

	// WorkerZombieTimeoutMinutes 僵尸任务的心跳超时阈值（分钟）。
	// 运行中任务超过该时长未刷新 heartbeat_at 即被视为孤儿任务并置失败，
	// 用于覆盖「WORKER_ID 跨重启变化 → 按归属匹配不到」的场景（k8s 重建 Pod 是常态）。
	// 必须显著大于 worker 心跳间隔（默认 30s，建议 ≥5 倍），否则正常任务会被误杀。
	WorkerZombieTimeoutMinutes int

	// WorkerZombieSweepMinutes 周期性僵尸回收间隔（分钟）。
	// 心跳超时的运行中任务由后台循环定期置失败，覆盖「Pod 秒级重建 → 启动恢复时心跳还没过期」
	// 的场景（否则文档只能等下一次重启才被回收）。<=0 关闭 sweeper。
	WorkerZombieSweepMinutes int

	// WorkerQueuedTimeoutMinutes queued 任务排队超时阈值（分钟，默认 120）。
	// 超时后任务与对应 pending/processing 文档同事务置失败，用户可手动重试；<=0 关闭。
	WorkerQueuedTimeoutMinutes int

	// ChatContinuingTimeoutMinutes 会话续写占位超时（分钟，默认 30；<=0 关闭）。
	ChatContinuingTimeoutMinutes int

	// GitAutoSyncMinutes Git 定时同步扫描间隔（分钟，M14）。
	// worker 周期扫描 auto_sync=true 的 git 文档并入队增量 sync（内容变化由 last_commit diff 判定）。
	// <=0 关闭定时同步（webhook 触发不受影响）。默认 30。
	GitAutoSyncMinutes int

	// QueryRewriteEnabled 查询改写开关（P1-E）：对中文长问句用 LLM 改写检索词。
	// 默认关闭，避免默认增加每问一次 LLM 调用与 TTFT；启用后失败/超时自动回退原查询。
	QueryRewriteEnabled bool
	// QueryRewriteTimeoutMS 单次改写超时（毫秒，默认 800）。
	QueryRewriteTimeoutMS int
	// QueryRewriteMinRunes 触发改写的最小查询长度（rune，默认 10）。
	QueryRewriteMinRunes int
	// QueryRewriteCacheTTLMinutes 改写结果缓存 TTL（分钟，默认 10；<=0 不缓存）。
	QueryRewriteCacheTTLMinutes int

	// MCPSelfURL Streamable HTTP MCP 端点（/api/v1/mcp，M17）回环调用本进程 REST API 的
	// 自访问地址。工具层回环调用 /api/v1 走完整鉴权链，权限 = 调用者本人；
	// 缺省由 APP_PORT 推导（http://127.0.0.1:{Port}）。仅当 server 监听地址与
	// 缺省不一致（如容器内服务名访问）时需要显式配置。
	MCPSelfURL string
	// MCPDisableLocalhostProtection 关闭 MCP 端点的 DNS rebinding 防护（SDK 缺省开启：
	// 请求经 loopback 地址进来但 Host 头为非 loopback 时返回 403）。
	// 仅「同机 Nginx 反代 proxy_pass http://127.0.0.1:8080 + proxy_set_header Host $host」
	// 这一种部署形态需要设 true；其余场景保持 false（MCP_DISABLE_LOCALHOST_PROTECTION）。
	MCPDisableLocalhostProtection bool
}

// Load 读取配置，按环境分文件（生产和开发各一套，见 .env.example）。优先级从高到低：
//  1. 进程环境变量（容器/ systemd / 显式 shell 注入）；
//  2. `.env.{APP_ENV}`（环境专属值，覆盖公共文件）；
//  3. `.env`（公共兜底，可含 APP_ENV 本身）。
//
// 实现上先读文件到 map，再按优先级仅填充进程中不存在的变量，避免 godotenv.Load
// 先把公共值写进进程后，无法区分「真实进程变量」与「刚从 .env 读入的值」。
func Load() *Config {
	fileValues := map[string]string{}
	loadFile := func(path string, override bool) {
		values, err := godotenv.Read(path)
		if err != nil {
			if !os.IsNotExist(err) {
				slog.Debug("未加载环境配置文件", "file", path, "err", err)
			}
			return
		}
		for k, v := range values {
			if override {
				fileValues[k] = v
			} else if _, exists := fileValues[k]; !exists {
				fileValues[k] = v
			}
		}
	}
	loadFile(".env", false)

	// APP_ENV 自身遵循：进程 > .env；环境专属文件由它选中，因此其中的 APP_ENV
	// 既不重新选择文件，也不覆盖本次运行环境（避免加载 development 却按 production 校验）。
	env := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	if env == "" {
		env = strings.ToLower(strings.TrimSpace(fileValues["APP_ENV"]))
	}
	if env == "" {
		env = EnvDevelopment
	}
	if env == EnvProdAlias {
		env = EnvProduction
	}
	loadFile(".env."+env, true)
	for k, v := range fileValues {
		// APP_ENV 已在加载环境专属文件前解析完成；专属文件中的同名值不得反向切换环境。
		if k == "APP_ENV" {
			continue
		}
		// LookupEnv 能区分「未设置」与「显式空值」；显式空进程变量同样优先。
		if _, exists := os.LookupEnv(k); !exists {
			_ = os.Setenv(k, v)
		}
	}
	if current := strings.TrimSpace(os.Getenv("APP_ENV")); current == "" {
		// 进程未提供非空 APP_ENV 时，回填本次实际选中的环境；不覆盖任何显式进程值。
		_ = os.Setenv("APP_ENV", env)
	}
	cfg := &Config{
		Env:           env,
		Port:          envInt("APP_PORT", 8080),
		DatabaseURL:   envStr("DATABASE_URL", "postgres://woodpecker:woodpecker@127.0.0.1:5432/woodpecker?sslmode=disable"),
		RedisAddr:     envStr("REDIS_ADDR", "127.0.0.1:6379"),
		JWTSecret:     envStr("JWT_SECRET", ""),
		EncryptionKey: envStr("ENCRYPTION_KEY", ""),
		LogLevel:      envStr("LOG_LEVEL", "info"),
		CORSOrigins:   envStr("CORS_ORIGINS", defaultCORSOrigins(env)),
		JWTTLHours:    envInt("JWT_TTL_HOURS", 24),

		BannerEnabled: envBool("BANNER_ENABLED", true),
		LogToFile:     envBool("LOG_TO_FILE", false),
		LogFilePath:   envStr("LOG_FILE_PATH", "logs/app.log"),

		RateLimitPerMin:       envInt("RATE_LIMIT_PER_MIN", 100),
		PublicRateLimitPerMin: envInt("PUBLIC_RATE_LIMIT_PER_MIN", 60),
		RateLimitBackend:      envStr("RATE_LIMIT_BACKEND", "memory"),
		MetricsAllowCIDRs:     envStr("METRICS_ALLOW_CIDRS", defaultMetricsAllowCIDRs(env)),
		TrustedProxies:        envStr("TRUSTED_PROXIES", ""),
		CookieSecure:          envBool("COOKIE_SECURE", false),

		PasswordMinLen:        envInt("PASSWORD_MIN_LEN", 8),
		PasswordLockThreshold: envInt("PASSWORD_LOCK_THRESHOLD", 5),
		PasswordLockMinutes:   envInt("PASSWORD_LOCK_MINUTES", 10),
		InitialPasswordLen:    envInt("INITIAL_PASSWORD_LEN", 12),

		BootstrapMode:                  envStr("BOOTSTRAP_MODE", "env"),
		BootstrapToken:                 envStr("BOOTSTRAP_TOKEN", ""),
		BootstrapSysAdminUsername:      envStr("BOOTSTRAP_SYSADMIN_USERNAME", ""),
		BootstrapSysAdminEmail:         envStr("BOOTSTRAP_SYSADMIN_EMAIL", ""),
		BootstrapSysAdminPassword:      envStr("BOOTSTRAP_SYSADMIN_PASSWORD", ""),
		BootstrapTenantAdminUsername:   envStr("BOOTSTRAP_TENANT_ADMIN_USERNAME", ""),
		BootstrapTenantAdminEmail:      envStr("BOOTSTRAP_TENANT_ADMIN_EMAIL", ""),
		BootstrapTenantAdminPassword:   envStr("BOOTSTRAP_TENANT_ADMIN_PASSWORD", ""),
		BootstrapForcePasswordChange:   envBool("BOOTSTRAP_FORCE_PASSWORD_CHANGE", true),
		MigrationsTrustUncheckedsummed: envBool("MIGRATIONS_TRUST_UNCHECKSUMMED", false),
		FetchAllowCIDRs:                envStr("FETCH_ALLOW_CIDRS", ""),

		DBMaxOpenConns:           envInt("DB_MAX_OPEN_CONNS", 20),
		DBMaxIdleConns:           envInt("DB_MAX_IDLE_CONNS", 5),
		DBConnMaxLifetimeMinutes: envInt("DB_CONN_MAX_LIFETIME_MINUTES", 30),

		RedisPassword: envStr("REDIS_PASSWORD", ""),
		RedisDB:       envInt("REDIS_DB", 0),

		UploadDir:     envStr("UPLOAD_DIR", "data/uploads"),
		InviteBaseURL: envStr("APP_BASE_URL", ""),

		BlobBackend:     envStr("BLOB_BACKEND", "local"),
		BlobS3Endpoint:  envStr("BLOB_S3_ENDPOINT", ""),
		BlobS3Bucket:    envStr("BLOB_S3_BUCKET", ""),
		BlobS3AccessKey: envStr("BLOB_S3_ACCESS_KEY", ""),
		BlobS3SecretKey: envStr("BLOB_S3_SECRET_KEY", ""),
		BlobS3UseSSL:    envBool("BLOB_S3_USE_SSL", false),

		WorkerID: envStr("WORKER_ID", DefaultWorkerID()),

		WorkerZombieTimeoutMinutes:   envInt("WORKER_ZOMBIE_TIMEOUT_MINUTES", DefaultWorkerZombieTimeoutMinutes),
		WorkerZombieSweepMinutes:     envInt("WORKER_ZOMBIE_SWEEP_MINUTES", DefaultWorkerZombieSweepMinutes),
		WorkerQueuedTimeoutMinutes:   envInt("WORKER_QUEUED_TIMEOUT_MINUTES", DefaultWorkerQueuedTimeoutMinutes),
		ChatContinuingTimeoutMinutes: envInt("CHAT_CONTINUING_TIMEOUT_MINUTES", DefaultChatContinuingTimeoutMinutes),
		GitAutoSyncMinutes:           envInt("GIT_AUTO_SYNC_MINUTES", DefaultGitAutoSyncMinutes),

		QueryRewriteEnabled:         envBool("QUERY_REWRITE_ENABLED", false),
		QueryRewriteTimeoutMS:       envInt("QUERY_REWRITE_TIMEOUT_MS", 800),
		QueryRewriteMinRunes:        envInt("QUERY_REWRITE_MIN_RUNES", 10),
		QueryRewriteCacheTTLMinutes: envInt("QUERY_REWRITE_CACHE_TTL_MINUTES", 10),

		MCPDisableLocalhostProtection: envBool("MCP_DISABLE_LOCALHOST_PROTECTION", false),
	}
	// MCP 回环地址缺省由端口推导（env 显式值优先，故不能放进结构体字面量）。
	cfg.MCPSelfURL = envStr("MCP_SELF_URL", fmt.Sprintf("http://127.0.0.1:%d", cfg.Port))
	// REDIS_DB 为负对 Redis 非法（合法范围 0 ~ databases-1，服务端缺省 16 个库）：回退缺省 0 并告警。
	if cfg.RedisDB < 0 {
		slog.Warn("REDIS_DB 不能为负数，使用默认值 0", "value", cfg.RedisDB)
		cfg.RedisDB = 0
	}
	if cfg.JWTSecret == "" {
		if cfg.IsProduction() {
			// 生产缺失：不回落占位密钥，留空交由 Validate 拒绝启动。
			slog.Error("生产环境未设置 JWT_SECRET，启动将被拒绝")
		} else {
			cfg.JWTSecret = devJWTSecret
			slog.Warn("JWT_SECRET 未设置，使用开发占位密钥；生产环境必须显式注入")
		}
	} else if cfg.IsProduction() && len(cfg.JWTSecret) < RecommendedJWTSecretLen {
		slog.Warn("JWT_SECRET 长度偏短，建议至少 32 字节", "len", len(cfg.JWTSecret))
	}
	if cfg.EncryptionKey == "" {
		if cfg.IsProduction() {
			// 同上：生产缺失不回落占位密钥（否则库泄露即等同明文）。
			slog.Error("生产环境未设置 ENCRYPTION_KEY，启动将被拒绝")
		} else {
			cfg.EncryptionKey = devEncryptionKey
			slog.Warn("ENCRYPTION_KEY 未设置，使用开发占位密钥；生产环境必须显式注入")
		}
	}
	return cfg
}

// 生产默认收敛跨域与指标来源：同源 SPA/反代不需要 CORS；指标仅允许本机抓取。
// 显式配置 CORS_ORIGINS / METRICS_ALLOW_CIDRS 时优先使用环境变量；
// METRICS_ALLOW_CIDRS=* 可显式表示不限制（仅建议在受控内网/反代后使用）。
func defaultCORSOrigins(env string) string {
	switch strings.ToLower(strings.TrimSpace(env)) {
	case EnvProduction, EnvProdAlias:
		return ""
	default:
		return "*"
	}
}

func defaultMetricsAllowCIDRs(env string) string {
	switch strings.ToLower(strings.TrimSpace(env)) {
	case EnvProduction, EnvProdAlias:
		return "127.0.0.1/32,::1/128"
	default:
		return ""
	}
}

// FetchPolicy 网页 / Git 拉取的出站策略（防 SSRF）。Validate 已保证放行清单合法；
// 未经 Validate 的调用路径（种子脚本等）解析失败时按不放行处理。
func (c *Config) FetchPolicy() *netguard.Policy {
	if strings.TrimSpace(c.FetchAllowCIDRs) == "" {
		return netguard.DefaultPolicy()
	}
	policy, err := netguard.NewPolicy(c.FetchAllowCIDRs)
	if err != nil {
		return netguard.DefaultPolicy()
	}
	return policy
}

// IsProduction 生产环境判定（APP_ENV=production，别名 prod；大小写不敏感）。
func (c *Config) IsProduction() bool {
	switch strings.ToLower(strings.TrimSpace(c.Env)) {
	case EnvProduction, EnvProdAlias:
		return true
	}
	return false
}

// Validate 启动前安全校验：生产缺密钥或密钥过弱必须拒绝启动，
// 不做「打条 Warn 继续跑」。开发环境不做任何限制（保留占位密钥，便于本地起服务）。
//
// 由 cmd/server/main.go 调用后 os.Exit(1)，保持本函数可测（不在此处退出进程）。
func (c *Config) Validate() error {
	// BlobStore 配置校验（阶段三-8）：backend=s3 时连接参数必填。
	// 各环境均校验（配了 s3 却缺参数属于启动期配置错误，开发期也应暴露）；
	// 校验不改变 backend 本身——blobstore.FromConfig 对未知值另行报错。
	switch strings.ToLower(strings.TrimSpace(c.BlobBackend)) {
	case "", "local":
	case "s3":
		missing := []string{}
		if strings.TrimSpace(c.BlobS3Endpoint) == "" {
			missing = append(missing, "BLOB_S3_ENDPOINT")
		}
		if strings.TrimSpace(c.BlobS3Bucket) == "" {
			missing = append(missing, "BLOB_S3_BUCKET")
		}
		if strings.TrimSpace(c.BlobS3AccessKey) == "" {
			missing = append(missing, "BLOB_S3_ACCESS_KEY")
		}
		if strings.TrimSpace(c.BlobS3SecretKey) == "" {
			missing = append(missing, "BLOB_S3_SECRET_KEY")
		}
		if len(missing) > 0 {
			return fmt.Errorf("BLOB_BACKEND=s3 时缺少必填配置: %s", strings.Join(missing, ", "))
		}
	}
	// 启动引导模式：只允许 env/web/disabled；web 必须配置一次性 token。
	switch strings.ToLower(strings.TrimSpace(c.BootstrapMode)) {
	case "env", "disabled":
	case "web":
		if len(strings.TrimSpace(c.BootstrapToken)) < 16 {
			return errors.New("BOOTSTRAP_MODE=web 时必须配置长度 ≥16 的 BOOTSTRAP_TOKEN")
		}
	default:
		return fmt.Errorf("BOOTSTRAP_MODE 取值非法: %q（可选 env|web|disabled）", c.BootstrapMode)
	}
	// 拉取放行清单是安全边界：写错必须在启动期暴露，不能静默忽略或放开。
	if _, err := netguard.NewPolicy(c.FetchAllowCIDRs); err != nil {
		return fmt.Errorf("FETCH_ALLOW_CIDRS 无效: %w", err)
	}
	// 可信代理清单同理：写错时若被静默忽略，反代后的所有客户端都会被识别成同一个代理地址。
	if _, err := netguard.ParseCIDRList(c.TrustedProxies); err != nil {
		return fmt.Errorf("TRUSTED_PROXIES 无效: %w", err)
	}

	if !c.IsProduction() {
		return nil
	}
	if strings.TrimSpace(c.JWTSecret) == "" {
		return errors.New("APP_ENV=production 时必须显式注入 JWT_SECRET")
	}
	if strings.TrimSpace(c.EncryptionKey) == "" {
		return errors.New("APP_ENV=production 时必须显式注入 ENCRYPTION_KEY")
	}
	// 模板占位值必须替换：只看非空和长度的话，CHANGE_ME_openssl_rand_base64_48 这类占位值能通过校验。
	for _, s := range []struct{ key, value string }{
		{"JWT_SECRET", c.JWTSecret},
		{"ENCRYPTION_KEY", c.EncryptionKey},
		{"BOOTSTRAP_TOKEN", c.BootstrapToken},
		{"BOOTSTRAP_SYSADMIN_PASSWORD", c.BootstrapSysAdminPassword},
		{"BOOTSTRAP_TENANT_ADMIN_PASSWORD", c.BootstrapTenantAdminPassword},
	} {
		if hasPlaceholder(s.value) {
			return fmt.Errorf("%s 仍是模板占位值（含 %s）：请替换为真实值后再启动", s.key, placeholderMarker)
		}
	}
	if len(c.EncryptionKey) < MinEncryptionKeyLen {
		return fmt.Errorf("ENCRYPTION_KEY 长度为 %d 字节，生产环境不得短于 %d 字节（弱密钥）",
			len(c.EncryptionKey), MinEncryptionKeyLen)
	}
	if len(c.JWTSecret) < MinJWTSecretLen {
		return fmt.Errorf("JWT_SECRET 长度为 %d 字节，生产环境不得短于 %d 字节（弱密钥）",
			len(c.JWTSecret), MinJWTSecretLen)
	}
	return nil
}

func envStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// DefaultWorkerID 缺省 worker 标识：主机名。worker 包组装 Pipeline 时复用本函数，
// 保证「缺省值」只有一处定义。
// 取不到主机名时回落固定值并告警——不可留空，否则重启恢复会退化为清理 worker_id IS NULL 的分支，
// 把所有「刚入队尚未被消费」的任务一并置失败。
func DefaultWorkerID() string {
	if h, err := os.Hostname(); err == nil {
		if h = strings.TrimSpace(h); h != "" {
			return h
		}
	}
	slog.Warn("无法获取主机名，WORKER_ID 回落为 worker-unknown；多实例部署必须显式配置 WORKER_ID")
	return "worker-unknown"
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
		slog.Warn("环境变量非整数，使用默认值", "key", key, "value", v, "default", def)
	}
	return def
}

func envBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
		slog.Warn("环境变量非布尔值，使用默认值", "key", key, "value", v, "default", def)
	}
	return def
}
