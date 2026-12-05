package handler

import (
	"context"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hibiken/asynq"
	"gorm.io/gorm"

	"woodpecker/internal/config"
	"woodpecker/internal/httpx"
	"woodpecker/internal/model"
	"woodpecker/internal/service"
)

// 构建信息可经 -ldflags 注入：
// -X woodpecker/internal/handler.BuildVersion=x.y.z
// -X woodpecker/internal/handler.BuildCommit=<git-sha>
// -X woodpecker/internal/handler.BuildTime=<RFC3339>
var (
	BuildVersion = "dev"
	BuildCommit  = "unknown"
	BuildTime    = "unknown"
)

// OpsCheck 单个依赖探针结果。
type OpsCheck struct {
	OK              bool   `json:"ok"`
	LatencyMS       int64  `json:"latency_ms"`
	Error           string `json:"error,omitempty"`
	OpenConnections int    `json:"open_connections,omitempty"`
	InUse           int    `json:"in_use,omitempty"`
	Idle            int    `json:"idle,omitempty"`
}

// OpsQueue asynq 队列概览。
type OpsQueue struct {
	Pending   int    `json:"pending"`
	Active    int    `json:"active"`
	Scheduled int    `json:"scheduled"`
	Retry     int    `json:"retry"`
	Archived  int    `json:"archived"`
	Error     string `json:"error,omitempty"`
}

// OpsIngest 摄取任务概览（近 24 小时）。
type OpsIngest struct {
	Queued     int64 `json:"queued"`
	Running    int64 `json:"running"`
	Failed24h  int64 `json:"failed_24h"`
	Success24h int64 `json:"success_24h"`
	Total24h   int64 `json:"total_24h"`
}

// OpsChecks 配置检查清单（后台首页）。
type OpsChecks struct {
	SMTPConfigured         bool `json:"smtp_configured"`
	OIDCConfigured         bool `json:"oidc_configured"`
	ModelServiceConfigured bool `json:"model_service_configured"`
	HasKB                  bool `json:"has_kb"`
	SelfRegister           bool `json:"self_register"`
}

// OpsStorage 上传存储概览（仅 local 后端统计目录占用）。
type OpsStorage struct {
	UploadDirBytes int64  `json:"upload_dir_bytes"`
	Error          string `json:"error,omitempty"`
}

// OpsOverview 运维概览（GET /api/v1/admin/system/ops/overview）。
type OpsOverview struct {
	DB            OpsCheck   `json:"db"`
	Redis         OpsCheck   `json:"redis"`
	Queue         OpsQueue   `json:"queue"`
	WorkersOnline int        `json:"workers_online"`
	Ingest        OpsIngest  `json:"ingest"`
	Checks        OpsChecks  `json:"checks"`
	Storage       OpsStorage `json:"storage"`
	Version       string     `json:"version"`
	Commit        string     `json:"commit"`
	BuildTime     string     `json:"build_time"`
	Env           string     `json:"env"`
	StartedAt     string     `json:"started_at"`
	UptimeSeconds int64      `json:"uptime_seconds"`
}

// OpsHandler 运维概览（P1，后台管理员）：只返回运维元数据，不读取知识库正文。
type OpsHandler struct {
	cfg       *config.Config
	db        *gorm.DB
	redisPing Pinger
	features  *service.FeatureFlagService
	startedAt time.Time
}

func NewOpsHandler(cfg *config.Config, db *gorm.DB, redisPing Pinger, features *service.FeatureFlagService) *OpsHandler {
	return &OpsHandler{cfg: cfg, db: db, redisPing: redisPing, features: features, startedAt: time.Now()}
}

// Overview GET /api/v1/admin/system/ops/overview
//
//	@Summary	运维概览
//	@Description	DB/Redis 探针、asynq 队列深度、在线 Worker、近 24h 摄取任务、配置检查清单与版本信息。
//	@Description	仅返回运维元数据，不含知识库正文/密钥；后台管理员专属。
//	@Tags		admin
//	@Produce	json
//	@Success	200	{object}	OpsOverview
//	@Failure	403	{object}	httpx.ErrorBody	"非后台管理员"
//	@Router		/api/v1/admin/system/ops/overview [get]
//	@Security	BearerAuth
func (h *OpsHandler) Overview(c *gin.Context) {
	ctx := c.Request.Context()
	out := OpsOverview{
		Version:       BuildVersion,
		Commit:        BuildCommit,
		BuildTime:     BuildTime,
		Env:           h.cfg.Env,
		StartedAt:     h.startedAt.UTC().Format(time.RFC3339),
		UptimeSeconds: int64(time.Since(h.startedAt).Seconds()),
	}
	dbCtx, dbCancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer dbCancel()
	out.DB = h.checkDB(dbCtx)

	redisCtx, redisCancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer redisCancel()
	out.Redis = h.checkRedis(redisCtx)

	out.Queue, out.WorkersOnline = h.checkQueue(ctx)
	out.Ingest = h.checkIngest(ctx)
	out.Checks = h.checkConfig(ctx)
	out.Storage = h.checkStorage()
	httpx.OK(c, out)
}

// checkStorage 本地上传目录占用（BLOB_BACKEND=local 时）；遍历失败只返回错误串。
func (h *OpsHandler) checkStorage() OpsStorage {
	if h.cfg.UploadDir == "" || (h.cfg.BlobBackend != "" && h.cfg.BlobBackend != "local") {
		return OpsStorage{}
	}
	var total int64
	err := filepath.WalkDir(h.cfg.UploadDir, func(_ string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil //nolint:nilerr // 单文件不可读不阻断整体统计
		}
		if d.IsDir() {
			return nil
		}
		if info, infoErr := d.Info(); infoErr == nil {
			total += info.Size()
		}
		return nil
	})
	if err != nil {
		return OpsStorage{Error: err.Error()}
	}
	return OpsStorage{UploadDirBytes: total}
}

func (h *OpsHandler) checkDB(ctx context.Context) OpsCheck {
	start := time.Now()
	check := OpsCheck{}
	sqlDB, err := h.db.DB()
	if err != nil {
		check.Error = err.Error()
		return check
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		check.Error = err.Error()
	} else {
		check.OK = true
	}
	stats := sqlDB.Stats()
	check.OpenConnections = stats.OpenConnections
	check.InUse = stats.InUse
	check.Idle = stats.Idle
	check.LatencyMS = time.Since(start).Milliseconds()
	return check
}

func (h *OpsHandler) checkRedis(ctx context.Context) OpsCheck {
	start := time.Now()
	check := OpsCheck{}
	if h.redisPing == nil {
		check.Error = "未配置 Redis"
		return check
	}
	if err := h.redisPing(ctx); err != nil {
		check.Error = err.Error()
	} else {
		check.OK = true
	}
	check.LatencyMS = time.Since(start).Milliseconds()
	return check
}

// checkQueue 读取 asynq 队列与在线 Worker；Redis 不可用时返回错误串而不是 500。
func (h *OpsHandler) checkQueue(_ context.Context) (q OpsQueue, online int) {
	inspector := asynq.NewInspector(asynq.RedisClientOpt{
		Addr: h.cfg.RedisAddr, Password: h.cfg.RedisPassword, DB: h.cfg.RedisDB,
	})
	defer func() { _ = inspector.Close() }()
	info, err := inspector.GetQueueInfo("default")
	if err != nil {
		q.Error = err.Error()
		return q, 0
	}
	q.Pending = info.Pending
	q.Active = info.Active
	q.Scheduled = info.Scheduled
	q.Retry = info.Retry
	q.Archived = info.Archived
	servers, err := inspector.Servers()
	if err != nil {
		q.Error = err.Error()
		return q, 0
	}
	return q, len(servers)
}

func (h *OpsHandler) checkIngest(ctx context.Context) OpsIngest {
	var out OpsIngest
	since := time.Now().Add(-24 * time.Hour)
	base := h.db.WithContext(ctx).Model(&model.IngestTask{})
	_ = base.Where("status = ?", model.TaskStatusQueued).Count(&out.Queued).Error
	_ = h.db.WithContext(ctx).Model(&model.IngestTask{}).
		Where("status = ?", model.TaskStatusRunning).Count(&out.Running).Error
	_ = h.db.WithContext(ctx).Model(&model.IngestTask{}).
		Where("status = ? AND created_at >= ?", model.TaskStatusFailed, since).Count(&out.Failed24h).Error
	_ = h.db.WithContext(ctx).Model(&model.IngestTask{}).
		Where("status = ? AND created_at >= ?", model.TaskStatusSuccess, since).Count(&out.Success24h).Error
	_ = h.db.WithContext(ctx).Model(&model.IngestTask{}).
		Where("created_at >= ?", since).Count(&out.Total24h).Error
	return out
}

func (h *OpsHandler) checkConfig(ctx context.Context) OpsChecks {
	var out OpsChecks
	out.SMTPConfigured = h.settingExists(ctx, "email_smtp")
	out.OIDCConfigured = h.settingExists(ctx, "oidc_config")
	var modelServices int64
	_ = h.db.WithContext(ctx).Model(&model.ModelService{}).Where("enabled = ?", true).
		Count(&modelServices).Error
	out.ModelServiceConfigured = modelServices > 0
	var kbs int64
	_ = h.db.WithContext(ctx).Model(&model.KnowledgeBase{}).Count(&kbs).Error
	out.HasKB = kbs > 0
	if h.features != nil {
		out.SelfRegister = h.features.Enabled(ctx, service.FeatureSelfRegister)
	}
	return out
}

func (h *OpsHandler) settingExists(ctx context.Context, key string) bool {
	var n int64
	err := h.db.WithContext(ctx).Model(&model.Setting{}).Where("key = ?", key).Count(&n).Error
	return err == nil && n > 0
}
