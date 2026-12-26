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

// sweepRunningZombies 只回收心跳超时的 running 僵尸任务（FailStaleTasks 已在单事务内同步终结任务与文档）。
func (p *Pipeline) sweepRunningZombies(ctx context.Context) (int64, error) {
	tasks, docIDs, err := p.docs.FailStaleTasks(ctx, p.zombieTimeoutMinutes)
	if err != nil {
		return 0, err
	}
	if tasks == 0 {
		return 0, nil
	}
	// FailProcessingDocs 仅作幂等兜底（覆盖仓储替身/历史实现未在 FailStaleTasks 内写文档的情况）。
	if _, derr := p.docs.FailProcessingDocs(ctx, docIDs); derr != nil {
		slog.Warn("回收僵尸任务：文档置失败兜底更新出错", "tasks", tasks, "docs", docIDs, "err", derr)
	}
	slog.Info("回收僵尸任务", "tasks", tasks, "timeout_minutes", p.zombieTimeoutMinutes)
	return tasks, nil
}

// SweepZombies 回收一次心跳超时的僵尸任务与排队超时任务（手动/测试入口；周期循环由 RunSweeper + RunQueuedSweeper 分别驱动）。
func (p *Pipeline) SweepZombies(ctx context.Context) (int64, error) {
	tasks, err := p.sweepRunningZombies(ctx)
	if err != nil {
		return 0, err
	}
	queued, _, qerr := p.docs.FailStaleQueuedTasks(ctx, p.queuedTimeoutMinutes)
	if qerr != nil {
		return tasks, qerr
	}
	if queued > 0 {
		slog.Warn("回收排队超时任务", "tasks", queued, "timeout_minutes", p.queuedTimeoutMinutes)
	}
	return tasks + queued, nil
}

// RunSweeper 周期性回收心跳超时的 running 僵尸任务，直到 ctx 结束（阻塞，调用方用 go 启动）。
// 排队超时清扫由独立的 RunQueuedSweeper 驱动，不受僵尸清扫开关影响（P2-13）。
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
			if _, err := p.sweepRunningZombies(ctx); err != nil {
				slog.Warn("周期性僵尸回收失败", "err", err)
			}
		}
	}
}

// RunQueuedSweeper 独立的排队超时清扫循环（P2-13）：不与 WORKER_ZOMBIE_SWEEP_MINUTES 绑定，
// 只要 WORKER_QUEUED_TIMEOUT_MINUTES > 0 就持续运行，保证入队补偿失败/队列消息丢失的 queued 任务可被回收。
func (p *Pipeline) RunQueuedSweeper(ctx context.Context) {
	if p.queuedTimeoutMinutes <= 0 {
		slog.Warn("WORKER_QUEUED_TIMEOUT_MINUTES<=0：排队超时清扫已关闭")
		return
	}
	interval := time.Minute
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	slog.Info("排队超时清扫已启动", "interval", interval.String(), "timeout_minutes", p.queuedTimeoutMinutes)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			queued, docIDs, err := p.docs.FailStaleQueuedTasks(ctx, p.queuedTimeoutMinutes)
			if err != nil {
				slog.Warn("排队超时清扫失败", "err", err)
			} else if queued > 0 {
				slog.Warn("回收排队超时任务", "tasks", queued, "docs", docIDs, "timeout_minutes", p.queuedTimeoutMinutes)
			}
		}
	}
}

// RecoverStartup 重启恢复：把**本实例遗留**及心跳超时的跨实例运行中任务/文档置失败（FR-06 / 8-1）。
// FailZombieTasks 已在单事务内同步更新任务与文档；FailProcessingDocs 为幂等兜底（P2-12）。
func (p *Pipeline) RecoverStartup(ctx context.Context, store FailZombieStore) {
	tasks, docIDs, err := store.FailZombieTasks(ctx, p.workerID, p.zombieTimeoutMinutes)
	if err != nil {
		slog.Error("重启恢复：遗留任务置失败", "worker_id", p.workerID, "err", err)
		return
	}
	if _, err := store.FailProcessingDocs(ctx, docIDs); err != nil {
		slog.Error("重启恢复：处理中文档置失败兜底出错", "worker_id", p.workerID, "err", err)
	}
	if tasks > 0 {
		slog.Info("重启恢复：中断任务按失败处理",
			"worker_id", p.workerID, "tasks", tasks)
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
