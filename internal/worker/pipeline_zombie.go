// 本文件由 pipeline.go 拆分（阶段四-11）：任务心跳与僵尸回收（验收回归 8-1）主题。
package worker

import (
	"context"
	"log/slog"
	"time"
)

// heartbeatIntervalDefault 任务心跳间隔缺省值（验收回归 8-1）。
// 必须是 WorkerZombieTimeoutMinutes 的 1/5 以下，否则正常任务会被时间兜底误判为僵尸。
const heartbeatIntervalDefault = 30 * time.Second

// heartbeatInterval 心跳实际间隔（包级变量便于测试注入，生产恒为 heartbeatIntervalDefault）。
var heartbeatInterval = heartbeatIntervalDefault

// sweeperIntervalDefault 周期性僵尸回收间隔缺省值（配置 WORKER_ZOMBIE_SWEEP_MINUTES，单位分钟）。
// 需大于心跳间隔（30s），否则同一批任务会被反复判定；2 分钟 = 4 个心跳周期，足够稳。
const sweeperIntervalDefault = 2 * time.Minute

// SweepZombies 回收一次心跳超时的僵尸任务（验收回归 8-1 补强）。
// 只调 FailStaleTasks（无归属条件），故不会杀掉本实例正在处理的任务；
// 随后用 docIDs 限定把对应文档置失败（不做全库 UPDATE）。
func (p *Pipeline) SweepZombies(ctx context.Context) (int64, error) {
	tasks, docIDs, err := p.docs.FailStaleTasks(ctx, p.zombieTimeoutMinutes)
	if err != nil {
		return 0, err
	}
	queued, queuedDocIDs, qerr := p.docs.FailStaleQueuedTasks(ctx, p.queuedTimeoutMinutes)
	if qerr != nil {
		return tasks, qerr
	}
	if queued > 0 {
		slog.Warn("回收排队超时任务", "tasks", queued, "docs", queuedDocIDs,
			"timeout_minutes", p.queuedTimeoutMinutes)
	}
	if tasks == 0 {
		return queued, nil
	}
	docs, derr := p.docs.FailProcessingDocs(ctx, docIDs)
	if derr != nil {
		// 任务已置失败，文档置失败失败可重试：下次 sweeper 不会再命中（任务已非 running），
		// 故这里显式补一次日志，便于排障；返回错误交由调用方记录。
		slog.Warn("回收僵尸任务：文档置失败出错", "tasks", tasks, "docs", docIDs, "err", derr)
		return tasks, derr
	}
	slog.Info("回收僵尸任务", "tasks", tasks, "docs", docs, "timeout_minutes", p.zombieTimeoutMinutes)
	return tasks, nil
}

// RunSweeper 周期性回收心跳超时的僵尸任务，直到 ctx 结束（阻塞，调用方用 go 启动）。
// 覆盖「Pod 秒级重建」场景：崩溃后新 Pod 立刻起来时心跳尚未过期，启动恢复看不到陈旧任务，
// 由本循环在心跳过期后的第一个周期内回收，无需等到下一次重启。
func (p *Pipeline) RunSweeper(ctx context.Context) {
	if p.sweepInterval <= 0 {
		slog.Warn("周期性僵尸回收未启动（间隔 <=0）：心跳超时的僵尸任务只能靠 worker 重启回收")
		return
	}
	slog.Info("周期性僵尸回收已启动", "interval", p.sweepInterval.String())
	ticker := time.NewTicker(p.sweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := p.SweepZombies(ctx); err != nil {
				slog.Warn("周期性僵尸回收失败", "err", err)
			}
		}
	}
}

// RecoverStartup 重启恢复：把**本实例遗留**的运行中任务/文档置失败（FR-06），
// 以及心跳超时（zombieTimeoutMinutes）的跨实例僵尸任务置失败（验收回归 8-1）。
// 旧实现是无条件全库 UPDATE，多实例部署下任一 worker 启动都会杀掉其它实例的任务（审计 P1-8）；
// 排队中（status=1）的任务无论归属如何都不清理——asynq 队列持久化，重启后会重投执行。
func (p *Pipeline) RecoverStartup(ctx context.Context, store FailZombieStore) {
	tasks, docIDs, err := store.FailZombieTasks(ctx, p.workerID, p.zombieTimeoutMinutes)
	if err != nil {
		slog.Error("重启恢复：遗留任务置失败", "worker_id", p.workerID, "err", err)
		return
	}
	docs, err := store.FailProcessingDocs(ctx, docIDs)
	if err != nil {
		slog.Error("重启恢复：处理中文档置失败", "worker_id", p.workerID, "err", err)
		return
	}
	if tasks+docs > 0 {
		slog.Info("重启恢复：中断任务按失败处理",
			"worker_id", p.workerID, "docs", docs, "tasks", tasks)
	}
}

// heartbeatLoop 周期性刷新任务心跳，直到 ctx 结束（由 Process 的 defer 取消）。
// 进入循环先立即写一次：否则刚 running 的任务在第一个心跳周期内没有 heartbeat_at，
// 会被时间兜底按 started_at 判定（大任务若启动即慢，仍不会被误杀，但立即写更稳妥）。
func (p *Pipeline) heartbeatLoop(ctx context.Context, taskID int64) {
	beat := func() {
		if err := p.docs.HeartbeatTask(ctx, taskID); err != nil {
			slog.Warn("刷新摄取任务心跳失败", "task", taskID, "err", err)
		}
	}
	beat()
	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			beat()
		}
	}
}
