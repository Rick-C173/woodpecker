package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/hibiken/asynq"

	"woodpecker/internal/blobstore"
	"woodpecker/internal/cache"
	"woodpecker/internal/config"
	"woodpecker/internal/crypto"
	"woodpecker/internal/database"
	"woodpecker/internal/llm"
	"woodpecker/internal/metrics"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
	"woodpecker/internal/wiring"
)

// Run 独立 worker 模式入口（--mode=worker|all）：自建连接与依赖后阻塞运行。
func Run(ctx context.Context, cfg *config.Config) error {
	db, err := database.Open(cfg.DatabaseURL, cfg.DBMaxOpenConns, cfg.DBMaxIdleConns, cfg.DBConnMaxLifetimeMinutes)
	if err != nil {
		return fmt.Errorf("worker 连接数据库: %w", err)
	}
	sqlDB, _ := db.DB()
	defer func() { _ = sqlDB.Close() }()

	if err := database.MigrateWithOptions(cfg.DatabaseURL, database.Options{
		TrustUncheckedsummed: cfg.MigrationsTrustUncheckedsummed,
	}); err != nil {
		return fmt.Errorf("worker 执行迁移: %w", err)
	}

	cipher, err := crypto.NewAESGCM(cfg.EncryptionKey)
	if err != nil {
		return fmt.Errorf("worker 初始化加密组件: %w", err)
	}
	auditSvc := service.NewAuditService(repo.NewAuditRepo(db))
	settings := repo.NewSettingRepo(db)
	// 与 API 共用装配（wiring）：知识库级重排 / 向量覆盖两边必须一致——worker 少接这一项时，
	// 启用了库级向量模型的知识库会被全局默认模型向量化，而检索按覆盖模型过滤，向量召回归零。
	kvCache := cache.NewRedisCache(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	defer func() { _ = kvCache.Close() }()
	modelCfgSvc := wiring.ModelConfigService(db, cipher, kvCache, llm.NewOpenAIProvider(), auditSvc)

	docs := repo.NewDocumentRepo(db)
	queue := NewClient(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	defer func() { _ = queue.Close() }()

	provider := llm.NewOpenAIProvider()
	pipeline := NewPipeline(docs, settings, cipher, modelCfgSvc, provider, queue)
	pipeline.SetUploadDir(cfg.UploadDir)
	// 网页 / Git 拉取的出站策略（防 SSRF）：连接固定到校验通过的 IP
	pipeline.SetFetchPolicy(cfg.FetchPolicy())
	// 站内通知（P3）：摄取完成/最终失败通知文档创建人。
	pipeline.SetNotifier(service.NewNotificationService(repo.NewNotificationRepo(db)))
	// 上传暂存 BlobStore（阶段三-8）：统一走 Store（local 即 UPLOAD_DIR 本地目录，重复构造无害）。
	blobs, err := blobstore.FromConfig(cfg)
	if err != nil {
		return fmt.Errorf("worker 初始化上传暂存存储: %w", err)
	}
	pipeline.SetBlobStore(blobs)
	pipeline.SetWorkerID(cfg.WorkerID) // 审计 P1-8：重启恢复只清理本实例残留
	// 验收回归 8-1：心跳超时阈值，覆盖「WORKER_ID 跨重启变化后按归属匹配不到」的僵尸任务。
	pipeline.SetZombieTimeoutMinutes(cfg.WorkerZombieTimeoutMinutes)
	pipeline.SetQueuedTimeoutMinutes(cfg.WorkerQueuedTimeoutMinutes)
	pipeline.RecoverStartup(ctx, docs)

	// 周期性僵尸回收：覆盖「Pod 秒级重建」——崩溃后新 Pod 立刻起来时
	// 心跳还没过期，启动恢复看不到陈旧任务；由后台循环在心跳过期后的第一个周期内回收。
	// 跟随 worker 的 ctx 退出（Run 返回即停），不会泄漏。<=0 仅关闭 running 僵尸清扫。
	if cfg.WorkerZombieSweepMinutes <= 0 {
		slog.Warn("WORKER_ZOMBIE_SWEEP_MINUTES<=0：周期性僵尸回收已关闭，" +
			"心跳超时的僵尸任务只能靠 worker 重启回收")
	} else {
		pipeline.SetZombieSweepMinutes(cfg.WorkerZombieSweepMinutes)
		go pipeline.RunSweeper(ctx)
	}
	// 排队超时清扫独立运行（P2-13）：不受僵尸清扫开关影响，避免入队补偿失败的任务永久卡 queued。
	go pipeline.RunQueuedSweeper(ctx)

	// Git 定时同步扫描：周期遍历 auto_sync=true 的 git 文档并入队增量 sync
	// （内容变化由 sync 任务的文件内容 hash 比对判定，见 pipeline.go buildChunks）。<=0 关闭（webhook 触发不受影响）。
	if cfg.GitAutoSyncMinutes <= 0 {
		slog.Warn("GIT_AUTO_SYNC_MINUTES<=0：Git 定时同步已关闭（webhook 触发不受影响）")
	} else {
		docSvc, err := wiring.DocumentService(db, cfg, cipher, queue, auditSvc)
		if err != nil {
			return err
		}
		go RunAutoSyncLoop(ctx, docSvc, cfg.GitAutoSyncMinutes)
	}

	return NewServer(cfg, pipeline).Run(ctx)
}

// RunAutoSyncLoop Git 定时同步扫描循环：每 interval 分钟调一次 DocumentService.AutoSyncAll；
// 首次扫描延迟一个周期（避免启动高峰与任务恢复抢资源），跟随 ctx 退出。
func RunAutoSyncLoop(ctx context.Context, docSvc *service.DocumentService, intervalMinutes int) {
	interval := time.Duration(intervalMinutes) * time.Minute
	slog.Info("Git 定时同步已启动", "interval", interval)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			enqueued, skipped := docSvc.AutoSyncAll(ctx)
			if enqueued > 0 {
				slog.Info("Git 定时同步扫描完成", "enqueued", enqueued, "skipped", skipped)
			}
		}
	}
}

// queueMetricsInspector 队列只读采集依赖（*asynq.Inspector 满足，测试可注入故障替身）。
type queueMetricsInspector interface {
	GetQueueInfo(queue string) (*asynq.QueueInfo, error)
	Servers() ([]*asynq.ServerInfo, error)
}

// RunQueueMetrics asynq 队列深度、在线 Worker 数与新鲜度时间戳周期采集（默认每 15s）。
// 由 API 进程（--mode=api 或 --mode=all）启动，Worker 保持无 HTTP 端口；只读 Redis，跟随 ctx 退出。
func RunQueueMetrics(ctx context.Context, cfg *config.Config) {
	inspector := asynq.NewInspector(asynq.RedisClientOpt{
		Addr: cfg.RedisAddr, Password: cfg.RedisPassword, DB: cfg.RedisDB,
	})
	defer func() { _ = inspector.Close() }()
	runQueueMetricsLoop(ctx, inspector, 15*time.Second, time.Now)
}

func runQueueMetricsLoop(ctx context.Context, inspector queueMetricsInspector, interval time.Duration, now func() time.Time) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	collectQueueOnce(ctx, inspector, now)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			collectQueueOnce(ctx, inspector, now)
		}
	}
}

// collectQueueOnce 单轮队列采集：GetQueueInfo（或队列未创建的 NOT_FOUND 空队列）与同周期 Servers() 均成功后才更新队列 gauges、
// workers_online 与 last_success 时间戳；真实 Redis 故障/超时/其它错误保持上次值（不伪造 0、不刷新过期时间戳）。
func collectQueueOnce(_ context.Context, inspector queueMetricsInspector, now func() time.Time) {
	info, err := inspector.GetQueueInfo("default")
	if err != nil {
		if !isQueueNotFoundErr(err) {
			slog.Warn("asynq 队列指标采集失败（GetQueueInfo）", "err", err)
			return
		}
		// default 队列尚未创建（全新或长期空闲的 Redis 从未入队）：属于健康的空队列快照而非采集故障，
		// 五状态按 0 回填；仍需同周期 Servers() 成功才刷新新鲜度时间戳与 workers_online（下方统一处理）。
		info = &asynq.QueueInfo{Queue: "default"}
	}
	servers, err := inspector.Servers()
	if err != nil {
		slog.Warn("asynq 队列指标采集失败（Servers）", "err", err)
		return
	}
	metrics.SetQueueTasks("default", "pending", int64(info.Pending))
	metrics.SetQueueTasks("default", "active", int64(info.Active))
	metrics.SetQueueTasks("default", "scheduled", int64(info.Scheduled))
	metrics.SetQueueTasks("default", "retry", int64(info.Retry))
	metrics.SetQueueTasks("default", "archived", int64(info.Archived))
	metrics.SetWorkersOnline(len(servers))
	metrics.SetQueueMetricsLastSuccess(now())
}

// isQueueNotFoundErr 判断 GetQueueInfo 的错误是否为“default 队列尚未创建/不存在”（NOT_FOUND 空队列语义）。
// 注意 asynq v0.26 的 Inspector.GetQueueInfo 直接透传 internal/rdb.CurrentStats 的内部错误，不包装公开哨兵
// asynq.ErrQueueNotFound（公开哨兵主要用于 DeleteQueue/GetQueueConfig 等），因此同时兼容：
//  1. 公开哨兵 errors.Is(err, asynq.ErrQueueNotFound)（测试替身或未来版本包装）；
//  2. 错误链中规范 asynq NOT_FOUND 格式："NOT_FOUND: queue %q does not exist"。
//
// Redis 连接拒绝、超时走 "UNKNOWN: ..." 与 net 错误链，任务级 NOT_FOUND 为 "NOT_FOUND: cannot find task ..."，
// 均不会命中以上格式，仍按真实故障处理。
func isQueueNotFoundErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, asynq.ErrQueueNotFound) {
		return true
	}
	for cur := err; cur != nil; cur = errors.Unwrap(cur) {
		msg := cur.Error()
		if strings.HasPrefix(msg, "NOT_FOUND: queue ") && strings.HasSuffix(msg, `" does not exist`) {
			return true
		}
	}
	return false
}
