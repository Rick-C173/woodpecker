package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"woodpecker/internal/config"
)

// P1-3：Worker / API 启动遇到致命错误（如数据库不可达导致连接或迁移失败）时，
// run 必须返回非 0 退出码，保证 systemd Restart=on-failure 能拉起进程（实测旧代码返回 0）。
func TestReviewWorkerAndAPIDBFatalExitNonZero(t *testing.T) {
	for _, mode := range []string{"worker", "api", "all"} {
		t.Run(mode, func(t *testing.T) {
			cfg := &config.Config{
				// 127.0.0.1:1 立即拒绝连接（不接触任何真实数据库）
				DatabaseURL:                "postgres://user:pass@127.0.0.1:1/db?sslmode=disable&connect_timeout=2",
				RedisAddr:                  "127.0.0.1:1",
				Port:                       0, // 不会被真正监听（迁移阶段已失败）
				Env:                        "development",
				UploadDir:                  t.TempDir(),
				WorkerZombieSweepMinutes:   0,
				GitAutoSyncMinutes:         0,
				WorkerQueuedTimeoutMinutes: 0,
				LogLevel:                   "error",
			}
			done := make(chan int, 1)
			go func() { done <- run(mode, cfg) }()
			select {
			case code := <-done:
				assert.NotEqual(t, 0, code, "mode=%s 数据库不可达时进程退出码必须非 0（P1-3）", mode)
			case <-time.After(20 * time.Second):
				t.Fatalf("mode=%s 数据库不可达时 run 未在超时内退出", mode)
			}
		})
	}
}
