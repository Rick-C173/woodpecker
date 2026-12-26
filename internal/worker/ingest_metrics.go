package worker

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"woodpecker/internal/config"
	"woodpecker/internal/metrics"
	"woodpecker/internal/model"
)

// DB 摄取采集器默认参数（NB-4 §4.5 指标字典）。
const (
	DefaultIngestMetricsInterval = 30 * time.Second
	DefaultIngestQueryTimeout    = 3 * time.Second
	ingestFinishedWindowMinutes  = 15
)

// IngestMetricsCollector 在 API 进程内周期只读聚合 ingest_tasks 并回填窗口快照 gauge 与新鲜度时间戳。
// 不在请求热路径执行 SQL；任一查询失败时本轮所有 DB gauges 与新鲜度时间戳均保持不变。
type IngestMetricsCollector struct {
	db            *gorm.DB
	zombieTimeout time.Duration
	interval      time.Duration
	queryTimeout  time.Duration
	now           func() time.Time
}

// NewIngestMetricsCollector 构造采集器；zombieTimeoutMinutes 取 WORKER_ZOMBIE_TIMEOUT_MINUTES（<=0 用缺省值 5）。
func NewIngestMetricsCollector(db *gorm.DB, zombieTimeoutMinutes int) *IngestMetricsCollector {
	if zombieTimeoutMinutes <= 0 {
		zombieTimeoutMinutes = config.DefaultWorkerZombieTimeoutMinutes
	}
	return &IngestMetricsCollector{
		db:            db,
		zombieTimeout: time.Duration(zombieTimeoutMinutes) * time.Minute,
		interval:      DefaultIngestMetricsInterval,
		queryTimeout:  DefaultIngestQueryTimeout,
		now:           time.Now,
	}
}

// Run 立即执行首轮采集后按 interval（默认 30s）周期采集，跟随 ctx 取消退出。
func (c *IngestMetricsCollector) Run(ctx context.Context) {
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	c.round(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.round(ctx)
		}
	}
}

func (c *IngestMetricsCollector) round(ctx context.Context) {
	if err := c.CollectOnce(ctx); err != nil {
		if ctx.Err() == nil {
			slog.Warn("ingest DB 指标采集失败（保留上次快照与时间戳）", "err", err)
		}
	}
}

// CollectOnce 执行一轮 4 项只读聚合查询（每条查询独立超时 queryTimeout，默认 3s）。
// 全部成功后才原子更新 gauges 与 last_success 时间戳，避免部分更新造成误导性组合。
func (c *IngestMetricsCollector) CollectOnce(ctx context.Context) error {
	now := c.now()
	windowStart := now.Add(-ingestFinishedWindowMinutes * time.Minute)
	staleBefore := now.Add(-c.zombieTimeout)

	// 1. 最老 queued 任务（按 COALESCE(queued_at, created_at) 升序取第 1 条的 id，再取该行的两个时间字段）。
	// 走模型 Find 而非标量 Scan：GORM 模型字段解析可正确转换 PG time.Time 与 SQLite DATETIME 字符串。
	var oldestRows []model.IngestTask
	{
		qctx, cancel := context.WithTimeout(ctx, c.queryTimeout)
		err := c.db.WithContext(qctx).
			Where("status = ?", model.TaskStatusQueued).
			Order("COALESCE(queued_at, created_at) ASC, id ASC").
			Limit(1).
			Find(&oldestRows).Error
		cancel()
		if err != nil {
			return err
		}
	}

	// 2/3. 近 15m 窗口内 finished_at 且当前 status 分别为 success / failed 的任务数。
	var succCount, failCount int64
	{
		qctx, cancel := context.WithTimeout(ctx, c.queryTimeout)
		err := c.db.WithContext(qctx).Model(&model.IngestTask{}).
			Where("status = ? AND finished_at >= ? AND finished_at <= ?", model.TaskStatusSuccess, windowStart, now).
			Count(&succCount).Error
		cancel()
		if err != nil {
			return err
		}
	}
	{
		qctx, cancel := context.WithTimeout(ctx, c.queryTimeout)
		err := c.db.WithContext(qctx).Model(&model.IngestTask{}).
			Where("status = ? AND finished_at >= ? AND finished_at <= ?", model.TaskStatusFailed, windowStart, now).
			Count(&failCount).Error
		cancel()
		if err != nil {
			return err
		}
	}

	// 4. 心跳/开始/创建时间早于僵尸阈值的 running 任务数。
	var staleCount int64
	{
		qctx, cancel := context.WithTimeout(ctx, c.queryTimeout)
		err := c.db.WithContext(qctx).Model(&model.IngestTask{}).
			Where("status = ? AND COALESCE(heartbeat_at, started_at, created_at) < ?", model.TaskStatusRunning, staleBefore).
			Count(&staleCount).Error
		cancel()
		if err != nil {
			return err
		}
	}

	// 全部查询成功：一次性提交本轮快照。
	ageSec := 0.0
	if len(oldestRows) > 0 {
		oldest := oldestRows[0].CreatedAt
		if oldestRows[0].QueuedAt != nil {
			oldest = *oldestRows[0].QueuedAt
		}
		ageSec = now.Sub(oldest).Seconds()
		if ageSec < 0 {
			ageSec = 0 // 时钟偏差保护，避免出现负排队时长
		}
	}
	metrics.SetIngestBacklogAge(ageSec)
	metrics.SetIngestFinishedWindow("success", succCount)
	metrics.SetIngestFinishedWindow("failed", failCount)
	metrics.SetIngestStaleRunning(staleCount)
	metrics.SetIngestMetricsLastSuccess(c.now())
	return nil
}
