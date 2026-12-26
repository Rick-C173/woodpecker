// Woodpecker 服务入口。
// 三种运行模式：--mode=api（HTTP）、worker（摄取管道，接入 asynq）、all（默认，同进程两者皆跑）。
//
//	@Title			Woodpecker API
//	@Version		1.0
//	@Description	AI 驱动的代码/技术文档知识库（RAG）。响应约定：成功直接返回数据对象或分页信封 {items,total,page,page_size}；失败返回 {code,message,request_id}（HTTP 状态码由错误码决定，见 internal/httpx/errcode.go）。
//
// swag 约定：不使用 @BasePath，各 handler 的 @Router 直接写完整路径（含 /api/v1 前缀）——
// docs/swagger.json 的 paths 即最终 URL，Apifox 导入与前端类型生成无需再拼接前缀；
// 新增接口照此书写（internal/handler/api_prefix_test.go 守卫注解与路由一致）。
//
//	@securityDefinitions.apikey	BearerAuth
//	@in header
//	@name Authorization
//	@description 登录后获取的 JWT：`Authorization: Bearer <token>`
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"woodpecker/internal/blobstore"
	"woodpecker/internal/cache"
	"woodpecker/internal/config"
	"woodpecker/internal/crypto"
	"woodpecker/internal/database"
	"woodpecker/internal/handler"
	"woodpecker/internal/jwt"
	"woodpecker/internal/llm"
	"woodpecker/internal/mail"
	"woodpecker/internal/middleware"
	"woodpecker/internal/oidc"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
	"woodpecker/internal/web"
	"woodpecker/internal/wiring"
	"woodpecker/internal/worker"
)

func main() {
	// TODO(方向待办-4): 形态扩展——CLI / 桌面端（独立二进制 cmd/woodpecker-cli 等），
	// 等 MCP Server 验证价值后再评估优先级。见 md/形态扩展可行性-MCP-CLI-桌面.md。（2026-11-26 规划）
	mode := flag.String("mode", "all", "运行模式：api | worker | all")
	// Windows 服务模式：sc.exe 注册后由 SCM 启动（binPath 携带 --svc）；仅 Windows 有实现。
	svcFlag := flag.Bool("svc", false, "以 Windows 服务方式运行（sc.exe 注册，仅 Windows）")
	flag.Parse()

	if *svcFlag {
		if err := runAsWindowsService(*mode); err != nil {
			fmt.Fprintf(os.Stderr, "Windows 服务模式启动失败: %v\n", err)
			os.Exit(1)
		}
		return
	}

	cfg := config.Load()
	// 生产环境缺密钥/弱密钥直接拒绝启动，不做「Warn 后继续」。
	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "配置校验失败，拒绝启动: %v\n", err)
		os.Exit(1)
	}

	logLevel := slog.LevelInfo
	switch cfg.LogLevel {
	case "debug":
		logLevel = slog.LevelDebug
	case "warn":
		logLevel = slog.LevelWarn
	case "error":
		logLevel = slog.LevelError
	}
	logWriter := setupLogWriter(cfg)
	slog.SetDefault(slog.New(slog.NewTextHandler(logWriter, &slog.HandlerOptions{Level: logLevel})))

	printBanner(cfg)

	switch *mode {
	case "api", "worker", "all":
	default:
		fmt.Fprintf(os.Stderr, "无效的 --mode=%q，可选值：api | worker | all\n", *mode)
		os.Exit(2)
	}

	os.Exit(run(*mode, cfg))
}

// setupLogWriter 组装日志输出：LOG_TO_FILE=true 时控制台与文件双写（目录自动创建）；
// 文件打开失败降级为仅控制台并告警。
func setupLogWriter(cfg *config.Config) io.Writer {
	out := io.Writer(os.Stdout)
	if !cfg.LogToFile {
		return out
	}
	if err := os.MkdirAll(filepath.Dir(cfg.LogFilePath), 0o750); err != nil {
		fmt.Fprintf(os.Stderr, "创建日志目录失败（降级为仅控制台）: %v\n", err)
		return out
	}
	f, err := os.OpenFile(cfg.LogFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		fmt.Fprintf(os.Stderr, "打开日志文件失败（降级为仅控制台）: %v\n", err)
		return out
	}
	// 进程退出前冲刷关闭（run 返回后由 main os.Exit 结束）
	closer = f
	return io.MultiWriter(os.Stdout, f)
}

// closer 日志文件句柄（LOG_TO_FILE=true 时非空），进程退出前关闭。
var closer io.Closer

// svcCancel 服务控制管理器的取消函数：Windows 服务收到 Stop/Shutdown 时由
// svc_windows.go 调用以触发 run() 的优雅关闭；控制台模式与其他平台恒为 nil。
var svcCancel func()

// maskDSN 脱敏数据源连接串（密码替换为 ***）。
func maskDSN(dsn string) string {
	u, err := url.Parse(dsn)
	if err != nil || u.User == nil {
		return dsn
	}
	if _, ok := u.User.Password(); ok {
		u.User = url.UserPassword(u.User.Username(), "***")
	}
	// url.String() 会把 *** 编码为 %2A%2A%2A，还原为可读形式
	return strings.ReplaceAll(u.String(), "%2A%2A%2A", "***")
}

// logFileForSummary 配置摘要里的日志文件展示（未开启时显示关闭态）。
func logFileForSummary(cfg *config.Config) string {
	if cfg.LogToFile {
		return cfg.LogFilePath
	}
	return "（关闭）"
}

// defaultShutdownGrace 外部取消或组件故障后，等待其余组件优雅退出的兜底时长。
// 须大于 asynq ShutdownTimeout（默认 8s）与 HTTP Shutdown 超时（5s），避免排空未完成就被截断。
const defaultShutdownGrace = 30 * time.Second

// runDeps 进程内子组件入口与关闭参数（可注入替身做编排单测，无需真实 DB/Redis）。
type runDeps struct {
	runAPI          func(ctx context.Context, cfg *config.Config) error
	runWorker       func(ctx context.Context, cfg *config.Config) error
	runQueueMetrics func(ctx context.Context, cfg *config.Config)
	shutdownGrace   time.Duration
}

func defaultRunDeps() runDeps {
	return runDeps{
		runAPI:          runAPI,
		runWorker:       worker.Run,
		runQueueMetrics: worker.RunQueueMetrics,
		shutdownGrace:   defaultShutdownGrace,
	}
}

// run 服务主流程；返回进程退出码（0=正常，1=异常）。
func run(mode string, cfg *config.Config) int {
	if closer != nil {
		defer func() { _ = closer.Close() }()
	}
	slog.Info("服务启动", "mode", mode, "port", cfg.Port, "env", cfg.Env)
	slog.Info("配置摘要",
		"db", maskDSN(cfg.DatabaseURL),
		"redis", cfg.RedisAddr,
		"redis_db", cfg.RedisDB,
		"redis_auth", cfg.RedisPassword != "", // 只打是否配置了密码，不输出密码本身
		"upload_dir", cfg.UploadDir,
		"log_file", logFileForSummary(cfg),
		"rate_limit_per_min", cfg.RateLimitPerMin,
	)
	sigCtx, stopSignal := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignal()
	return runServices(sigCtx, mode, cfg, defaultRunDeps())
}

// runServices 编排 api / worker 子组件并决定进程退出码：
//   - 任一关键子组件在未收到关闭信号时退出（含报错退出与意外返回 nil）：取消共享 ctx 通知其余
//     组件停止，等待其优雅收尾（上限 shutdownGrace），并以退出码 1 结束。保证 worker 启动失败时
//     --mode=worker 与 --mode=all 都返回非 0（systemd Restart=on-failure / 进程守护可感知拉起）。
//   - 外部信号 / 父 ctx 取消（或 Windows SCM 经 svcCancel 取消）：等待所有已启动组件全部退出后再
//     返回，避免 main 里的 os.Exit 在 asynq Shutdown 排空在途任务前把进程硬杀。
func runServices(parent context.Context, mode string, cfg *config.Config, deps runDeps) int {
	grace := deps.shutdownGrace
	if grace <= 0 {
		grace = defaultShutdownGrace
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	// 服务模式（Windows SCM）的 Stop 请求经 svcCancel 触发同一优雅关闭链路。
	svcCancel = cancel
	defer func() { svcCancel = nil }()

	// 任一核心组件（worker / HTTP API）非预期失败都汇总到 fatalErr，触发全进程停机并返回非 0 退出码，
	// 确保 systemd Restart=on-failure / Docker unless-stopped 能把进程重新拉起（P1-3）。
	var wg sync.WaitGroup
	fatalErr := make(chan error, 2)
	reportFatal := func(component string, err error) {
		if ctx.Err() != nil {
			return // 已处于停机流程，不再覆盖停机原因
		}
		if err == nil {
			err = errors.New("意外提前退出")
		}
		select {
		case fatalErr <- fmt.Errorf("%s: %w", component, err):
		default:
		}
	}

	if mode == "worker" || mode == "all" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := worker.Run(ctx, cfg); err != nil {
				slog.Error("worker 退出", "err", err)
				reportFatal("worker", err)
			} else if ctx.Err() == nil {
				reportFatal("worker", nil)
			}
		}()
	}

	// 队列深度指标采集：只读 Redis，跟随 ctx 退出即可（api-only 部署也能看到积压）。
	if deps.runQueueMetrics != nil {
		go deps.runQueueMetrics(ctx, cfg)
	}

	if mode == "api" || mode == "all" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := runAPI(ctx, cfg); err != nil {
				slog.Error("api 退出", "err", err)
				reportFatal("api", err)
			}
		}()
	}

	exitCode := 0
	select {
	case <-ctx.Done():
	case err := <-fatalErr:
		slog.Error("核心组件异常退出，触发全进程停机", "err", err)
		exitCode = 1
	}
	cancel()

	// 有界等待组件完成清理（http Shutdown ≤5s、asynq Shutdown ≤30s），避免永久悬挂。
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(40 * time.Second):
		slog.Warn("等待组件停机超时，强制退出")
		exitCode = 1
	}
	slog.Info("进程退出", "exit_code", exitCode)
	return exitCode
}

// serveHTTPUntilDone 运行 HTTP 服务并处理关闭：
// ListenAndServe 的非 ErrServerClosed 错误经返回值交给上层编排（不在 goroutine 里 os.Exit）；
// ctx 取消时执行优雅 Shutdown 并等待 ListenAndServe goroutine 退出。
func serveHTTPUntilDone(ctx context.Context, srv *http.Server) error {
	errCh := make(chan error, 1)
	go func() {
		slog.Info("api 已启动", "addr", srv.Addr, "mode", "api")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("正在优雅关闭 api...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := srv.Shutdown(shutdownCtx)
		<-errCh
		return err
	}
}

func runAPI(ctx context.Context, cfg *config.Config) error {
	db, err := database.Open(cfg.DatabaseURL, cfg.DBMaxOpenConns, cfg.DBMaxIdleConns, cfg.DBConnMaxLifetimeMinutes)
	if err != nil {
		return fmt.Errorf("连接数据库: %w", err)
	}
	sqlDB, _ := db.DB()
	defer func() { _ = sqlDB.Close() }()

	if err := database.MigrateWithOptions(cfg.DatabaseURL, database.Options{
		TrustUncheckedsummed: cfg.MigrationsTrustUncheckedsummed,
	}); err != nil {
		return fmt.Errorf("执行迁移: %w", err)
	}

	// 组合根：repo → service → handler
	users := repo.NewUserRepo(db)
	auditSvc := service.NewAuditService(repo.NewAuditRepo(db))
	settings := repo.NewSettingRepo(db)
	issuer := jwt.NewIssuer(cfg.JWTSecret, time.Duration(cfg.JWTTLHours)*time.Hour)
	authSvc := service.NewAuthService(users, settings, auditSvc, issuer)
	// 站内通知（P3）：邀请接受、文档摄取完成等事件；写入失败不影响主流程。
	notifSvc := service.NewNotificationService(repo.NewNotificationRepo(db))
	authSvc.SetNotifier(notifSvc)
	// 正式引导（env/web）接管首管理员创建：关闭旧的「首个注册者自动成为管理员」。
	authSvc.SetAllowFirstUserAdmin(false)
	adminSvc := service.NewUserAdminService(users, auditSvc)
	kbs := repo.NewKBRepo(db)
	kbSvc := service.NewKBService(kbs, auditSvc)
	// 删库级联只清数据库行，上传暂存（本地目录 / S3 对象）需按文档 ID 另行清理。
	blobs, err := blobstore.FromConfig(cfg)
	if err != nil {
		return fmt.Errorf("初始化上传暂存存储: %w", err)
	}
	kbSvc.SetDocumentCleanup(repo.NewDocumentRepo(db), blobs)
	kbIconSvc := service.NewKBIconService(kbs, repo.NewKBIconRepo(db), auditSvc)
	// 密码策略来自配置文件（PRD FR-01）
	policy := service.PasswordPolicy{
		MinLen:        cfg.PasswordMinLen,
		LockThreshold: cfg.PasswordLockThreshold,
		LockDuration:  time.Duration(cfg.PasswordLockMinutes) * time.Minute,
		InitialLen:    cfg.InitialPasswordLen,
	}
	authSvc.SetPolicy(policy)
	adminSvc.SetPolicy(policy)
	bootstrapSvc := service.NewBootstrapService(users, auditSvc, service.BootstrapConfig{
		Mode:                cfg.BootstrapMode,
		Token:               cfg.BootstrapToken,
		SysAdmin:            service.BootstrapAccount{Username: cfg.BootstrapSysAdminUsername, Email: cfg.BootstrapSysAdminEmail, Password: cfg.BootstrapSysAdminPassword},
		TenantAdmin:         service.BootstrapAccount{Username: cfg.BootstrapTenantAdminUsername, Email: cfg.BootstrapTenantAdminEmail, Password: cfg.BootstrapTenantAdminPassword},
		ForcePasswordChange: cfg.BootstrapForcePasswordChange,
	})
	bootstrapSvc.SetPolicy(policy)
	if err := bootstrapSvc.EnsureFromEnv(ctx); err != nil {
		return fmt.Errorf("首次启动引导失败: %w", err)
	}

	// 模型服务配置—— AES-GCM 加密 + Redis 默认配置缓存 + OpenAI 兼容 Provider
	cipher, err := crypto.NewAESGCM(cfg.EncryptionKey)
	if err != nil {
		return fmt.Errorf("初始化加密组件: %w", err)
	}
	provider := llm.NewOpenAIProvider()
	kvCache := cache.NewRedisCache(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	defer func() { _ = kvCache.Close() }()
	// 与 worker 共用装配（wiring）：知识库级重排 / 向量覆盖两边必须一致——worker 少接这一项时，
	// 启用了库级向量模型的知识库会被全局默认模型向量化，而检索按覆盖模型过滤，向量召回归零。
	modelCfgSvc := wiring.ModelConfigService(db, cipher, kvCache, provider, auditSvc)

	// M4：文档与摄取（FR-03/04/05/11）—— asynq 入队 + Document API
	docQueue := worker.NewClient(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	defer func() { _ = docQueue.Close() }()
	docSvc, err := wiring.DocumentService(db, cfg, cipher, docQueue, auditSvc)
	if err != nil {
		return fmt.Errorf("初始化文档服务: %w", err)
	}

	// 混合检索—— 查询向量化 + RRF 融合 + rerank 精排
	searchSvc := service.NewSearchService(repo.NewSearchRepo(db), modelCfgSvc, provider, provider)
	// P1-E：查询改写（默认关闭；启用后仅中文长问句触发，超时/失败回退原查询）
	searchSvc.SetQueryRewriter(service.NewQueryRewriteService(modelCfgSvc, provider.ChatStream, service.QueryRewriteOptions{
		Enabled:  cfg.QueryRewriteEnabled,
		Timeout:  time.Duration(cfg.QueryRewriteTimeoutMS) * time.Millisecond,
		MinRunes: cfg.QueryRewriteMinRunes,
		CacheTTL: time.Duration(cfg.QueryRewriteCacheTTLMinutes) * time.Minute,
	}))

	// 对话问答—— SSE 流式问答 + 会话管理 + 引用落库 + 点踩反馈
	chatSvc := service.NewChatService(repo.NewConversationRepo(db), kbs, modelCfgSvc, provider, searchSvc)
	chatSvc.SetContinuingTimeoutMinutes(cfg.ChatContinuingTimeoutMinutes)

	// 系统设置与审计/反馈查询
	settingsSvc := service.NewSettingsService(repo.NewSettingRepo(db), auditSvc)
	adminQuerySvc := service.NewAdminQueryService(repo.NewAuditRepo(db), repo.NewConversationRepo(db))

	// P1：功能开关（后台管理员维护；自助注册等入口以开关为准）
	flagStore := repo.NewFeatureFlagRepo(db)
	flagSvc := service.NewFeatureFlagService(flagStore, auditSvc)
	authSvc.SetFeatureFlags(flagSvc.Enabled)
	chatSvc.SetModelSelectionGate(flagSvc.Enabled)
	settingsSvc.SetFeatureFlagStore(flagStore)

	// M10：邮箱邀请制注册（FR-16）—— SMTP 配置（密码加密落 settings）+ 邀请生命周期
	inviteRepo := repo.NewInviteRepo(db)
	groupRepo := repo.NewGroupRepo(db)
	groupSvc := service.NewGroupService(groupRepo, users, kbs, auditSvc)
	oidcStore := &oidc.SettingStore{Store: repo.NewSettingRepo(db), Encrypt: cipher.Encrypt, Decrypt: cipher.Decrypt}
	oidcSvc := service.NewOIDCService(oidcStore, users, groupRepo, issuer, auditSvc)
	smtpStore := &mail.SMTPSettingStore{
		Store:   repo.NewSettingRepo(db),
		Encrypt: cipher.Encrypt,
		Decrypt: cipher.Decrypt,
	}
	smtpSender := mail.NewSMTPSender(smtpStore)
	inviteSvc := service.NewInviteService(inviteRepo, users, smtpSender, smtpStore, cfg.InviteBaseURL, auditSvc)
	authSvc.SetInvites(inviteRepo)

	// P1：平台首页概览（业务计数 + 引导清单 + 最近反馈）
	platformOverviewSvc := service.NewPlatformOverviewService(repo.NewOverviewRepo(db), repo.NewConversationRepo(db), smtpStore)
	// P2：全局搜索（知识库/文档名称 + 我的会话标题，按权限过滤）
	globalSearchSvc := service.NewGlobalSearchService(kbs, repo.NewDocumentRepo(db), repo.NewConversationRepo(db))

	// M15：个人 API Token（FR-20）——机器访问凭证（脚本/CI/CLI，MCP 前置依赖）
	tokenSvc := service.NewAPITokenService(repo.NewAPITokenRepo(db), auditSvc)

	// 个人资料（昵称/手机号/邮箱改绑/头像）：邮件发送复用邀请制的 SMTP 配置
	profileSvc := service.NewProfileService(users, repo.NewUserAvatarRepo(db), smtpSender, auditSvc)

	router := handler.NewRouter(handler.Deps{
		Cfg:              cfg,
		DB:               db,
		Auth:             handler.NewAuthHandler(authSvc),
		Admin:            handler.NewAdminUsersHandler(adminSvc),
		KB:               handler.NewKBHandler(kbSvc),
		KBIcon:           handler.NewKBIconHandler(kbIconSvc),
		ModelCfg:         handler.NewModelCfgHandler(modelCfgSvc),
		Document:         handler.NewDocumentHandler(docSvc),
		Search:           handler.NewSearchHandler(searchSvc),
		Chat:             handler.NewChatHandler(chatSvc),
		AdminSettings:    handler.NewAdminSettingsHandler(settingsSvc, adminQuerySvc),
		Invite:           handler.NewInviteHandler(inviteSvc, authSvc, smtpStore, smtpSender),
		Groups:           handler.NewGroupHandler(groupSvc),
		OIDC:             handler.NewOIDCHandler(oidcSvc),
		Tokens:           handler.NewAPITokenHandler(tokenSvc),
		Profile:          handler.NewProfileHandler(profileSvc),
		Setup:            handler.NewSetupHandler(bootstrapSvc),
		FeatureFlags:     handler.NewFeatureFlagHandler(flagSvc),
		Ops:              handler.NewOpsHandler(cfg, db, kvCache.Ping, flagSvc),
		PlatformOverview: handler.NewPlatformOverviewHandler(platformOverviewSvc),
		GlobalSearch:     handler.NewGlobalSearchHandler(globalSearchSvc),
		Notifications:    handler.NewNotificationHandler(notifSvc),
		UserRepo:         users,
		Issuer:           issuer,
		KBLookup:         kbs,
		// 全局限流后端（阶段三）：RATE_LIMIT_BACKEND=redis → 分布式固定窗口（复用缓存连接），
		// 默认 memory 进程内；Redis 故障 fail-open（middleware.RateLimiterFromConfig）
		RateLimiter: middleware.NewRateLimiterFromConfig(cfg, kvCache.Client()),
		// P1-A：公开认证端点按 IP 限流（登录/注册/邀请校验/OIDC），与全局限流共用后端类型、
		// 独立阈值与计数桶；多副本部署时 Redis 后端共享计数。
		PublicRateLimiter: middleware.NewRateLimiterFromConfigWithLimit(cfg, kvCache.Client(), cfg.PublicRateLimitPerMin),
		RedisPinger:       kvCache.Ping,  // /api/v1/healthz、/api/v1/readyz 探测 Redis（队列与默认配置缓存，P2-27）
		NoRoute:           web.Handler(), // 单二进制部署：内嵌前端 SPA（dist 未构建时返回指引页）
		OnAdminKBAccess: func(ctx context.Context, userID, kbID int64, method, path, ip string) {
			auditSvc.Record(ctx, &userID, "kb.admin_access", "kb", &kbID,
				map[string]any{"method": method, "path": path}, ip)
		},
	})
	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Port),
		Handler: router,
		// 慢连接防护：只设头部与空闲超时——
		// ① ReadHeaderTimeout 防 Slowloris 类攻击占住连接；
		// ② IdleTimeout 回收 keep-alive 空转连接；
		// ③ ReadTimeout 必须为 0：上传 50×5MB 的请求体在慢网下可能超过任何固定值，
		// 读取超时会直接掐断上传（体积由 MaxBytesReader 兜住）；
		// ④ WriteTimeout 必须为 0：conversations/{c}/messages 是 SSE 长连接，
		// 任何非零写超时都会在生成中途切断响应（流式输出本身可能持续数分钟）。
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// 续写占位超时清扫：与请求抢占使用同一阈值，覆盖实例崩溃后无人再次点击续写的场景。
	go func() {
		timeout := cfg.ChatContinuingTimeoutMinutes
		if timeout <= 0 {
			return
		}
		ticker := time.NewTicker(2 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				n, err := chatSvc.ReleaseStaleContinuations(context.Background())
				if err != nil {
					slog.Warn("清扫超时续写占位失败", "err", err)
				} else if n > 0 {
					slog.Info("清扫超时续写占位", "messages", n)
				}
			}
		}
	}()

	srvErr := make(chan error, 1)
	go func() {
		slog.Info("api 已启动", "addr", srv.Addr, "mode", "api")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			srvErr <- err
		}
		close(srvErr)
	}()

	select {
	case <-ctx.Done():
	case err := <-srvErr:
		// HTTP 监听失败不再在 goroutine 中 os.Exit（绕过 defer 与停机清理），
		// 先优雅关闭再向上返回错误，由 run 汇总为非 0 退出码（P1-3）。
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		if err != nil {
			return fmt.Errorf("HTTP 服务监听异常: %w", err)
		}
		return errors.New("HTTP 服务意外停止")
	}
	slog.Info("正在优雅关闭 api...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
