package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/glebarez/sqlite"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"woodpecker/internal/config"
	"woodpecker/internal/metrics"
	"woodpecker/internal/model"
)

func readGaugeVal(t *testing.T, name string) float64 {
	t.Helper()
	fams, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, f := range fams {
		if f.GetName() == name {
			var v float64
			for _, m := range f.GetMetric() {
				v += m.GetGauge().GetValue()
			}
			return v
		}
	}
	return 0
}

func TestStartAPIMetricsCollectorsModeScopeAndLifecycle(t *testing.T) {
	// 1) 纯 worker 模式：两个采集器都不启动（done 立即关闭，时间戳保持 0）。
	{
		mr := miniredis.RunT(t)
		dbPath := filepath.Join(t.TempDir(), "w.db")
		db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
		require.NoError(t, err)
		require.NoError(t, db.AutoMigrate(&model.IngestTask{}))

		cfg := &config.Config{RedisAddr: mr.Addr(), RedisDB: 0, WorkerZombieTimeoutMinutes: 5}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := startAPIMetricsCollectors(ctx, cfg, db, "worker")
		select {
		case <-done:
		default:
			t.Fatal("worker 模式下不应启动采集 goroutine（done 应立即关闭）")
		}
		metrics.SetQueueMetricsLastSuccess(time.Unix(111111, 0))
		metrics.SetIngestMetricsLastSuccess(time.Unix(222222, 0))
		time.Sleep(60 * time.Millisecond)
		assert.InDelta(t, 111111, readGaugeVal(t, "woodpecker_queue_metrics_last_success_timestamp_seconds"), 0, "worker 模式不得刷新队列采集时间戳")
		assert.InDelta(t, 222222, readGaugeVal(t, "woodpecker_ingest_metrics_last_success_timestamp_seconds"), 0, "worker 模式不得刷新摄取采集时间戳")
	}

	// 2) api 与 all 模式：两个采集器均启动，首轮即采集成功；ctx 取消后全部退出。
	for _, mode := range []string{"api", "all"} {
		t.Run(mode, func(t *testing.T) {
			mr := miniredis.RunT(t)
			dbPath := filepath.Join(t.TempDir(), mode+".db")
			db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
			require.NoError(t, err)
			require.NoError(t, db.AutoMigrate(&model.IngestTask{}))
			require.NoError(t, db.Create(&model.IngestTask{
				DocumentID: 1, Type: model.TaskTypeFull, Status: model.TaskStatusQueued,
				CreatedAt: time.Now(), QueuedAt: ptrTime(time.Now().Add(-time.Minute)),
			}).Error)

			cfg := &config.Config{RedisAddr: mr.Addr(), RedisDB: 0, WorkerZombieTimeoutMinutes: 5}
			ctx, cancel := context.WithCancel(context.Background())
			done := startAPIMetricsCollectors(ctx, cfg, db, mode)

			require.Eventually(t, func() bool {
				return readGaugeVal(t, "woodpecker_queue_metrics_last_success_timestamp_seconds") > 0 &&
					readGaugeVal(t, "woodpecker_ingest_metrics_last_success_timestamp_seconds") > 0
			}, 3*time.Second, 10*time.Millisecond, "api/all 模式下两个采集器首轮采集均应成功写入新鲜度时间戳")

			cancel()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("ctx 取消后采集 goroutine 未在超时内退出")
			}
		})
	}
}

func ptrTime(t time.Time) *time.Time { return &t }
