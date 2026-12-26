package main

import (
	"context"
	"sync"

	"gorm.io/gorm"

	"woodpecker/internal/config"
	"woodpecker/internal/worker"
)

// startAPIMetricsCollectors 启动 API 进程内的队列与 DB 摄取周期采集器（由 runAPI 调用）。
// 只在 --mode=api 与 --mode=all 下运行；纯 --mode=worker 不启动采集、不新增任何 HTTP 端口。
// 返回 done 通道：两个采集 goroutine 均随 ctx 取消退出后关闭（便于测试验证生命周期收敛）。
func startAPIMetricsCollectors(ctx context.Context, cfg *config.Config, db *gorm.DB, mode string) <-chan struct{} {
	if mode != "api" && mode != "all" {
		done := make(chan struct{})
		close(done)
		return done
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		worker.RunQueueMetrics(ctx, cfg)
	}()
	go func() {
		defer wg.Done()
		worker.NewIngestMetricsCollector(db, cfg.WorkerZombieTimeoutMinutes).Run(ctx)
	}()
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	return done
}
