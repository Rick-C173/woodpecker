package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/config"
)

// runServicesWithTimeout 给编排测试统一加防挂死超时，避免失败时测试卡到全局超时。
func runServicesWithTimeout(t *testing.T, parent context.Context, mode string, deps runDeps) int {
	t.Helper()
	type res struct{ code int }
	done := make(chan res, 1)
	go func() { done <- res{code: runServices(parent, mode, &config.Config{}, deps)} }()
	select {
	case r := <-done:
		return r.code
	case <-time.After(5 * time.Second):
		t.Fatal("runServices 超时未返回")
		return -1
	}
}

// worker 启动即失败：--mode=worker 必须返回 1（原实现 cancel 后落到 <-ctx.Done() 返回 0）。
func TestRunServicesWorkerStartupFailureExitsOne(t *testing.T) {
	deps := defaultRunDeps()
	deps.runWorker = func(context.Context, *config.Config) error { return errors.New("迁移失败") }
	deps.runQueueMetrics = nil
	assert.Equal(t, 1, runServicesWithTimeout(t, context.Background(), "worker", deps))
}

// mode=all 下 worker 失败：取消并等待 API 退出，进程返回 1 而非 0（systemd Restart=on-failure 依赖非 0）。
func TestRunServicesWorkerFailureCancelsAndWaitsAPI(t *testing.T) {
	var apiStopped atomic.Bool
	deps := defaultRunDeps()
	deps.runQueueMetrics = nil
	deps.runWorker = func(context.Context, *config.Config) error {
		time.Sleep(20 * time.Millisecond)
		return errors.New("worker redis 断连")
	}
	deps.runAPI = func(ctx context.Context, _ *config.Config) error {
		<-ctx.Done()
		time.Sleep(50 * time.Millisecond) // 模拟在途请求/状态收尾
		apiStopped.Store(true)
		return nil
	}
	assert.Equal(t, 1, runServicesWithTimeout(t, context.Background(), "all", deps))
	assert.True(t, apiStopped.Load(), "runServices 返回前 API 应已完成收尾")
}

// mode=all 下 API 启动失败（如端口占用）：取消 worker 并等 worker 排空完成，返回 1。
func TestRunServicesAPIFailureWaitsWorkerDrain(t *testing.T) {
	var workerDrained atomic.Bool
	deps := defaultRunDeps()
	deps.runQueueMetrics = nil
	deps.runAPI = func(context.Context, *config.Config) error {
		time.Sleep(20 * time.Millisecond)
		return errors.New("listen tcp :8080: bind: address already in use")
	}
	deps.runWorker = func(ctx context.Context, _ *config.Config) error {
		<-ctx.Done()
		time.Sleep(80 * time.Millisecond) // 模拟 asynq Shutdown 等待在途摄取任务完成
		workerDrained.Store(true)
		return nil
	}
	assert.Equal(t, 1, runServicesWithTimeout(t, context.Background(), "all", deps))
	assert.True(t, workerDrained.Load(), "runServices 返回前 worker 必须已完成排空")
}

// 正常收到关闭信号（父 ctx 取消）：等待 API 与 worker 都退出后返回 0，不能在 worker 排空前提前返回。
func TestRunServicesGracefulShutdownWaitsForWorker(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	var workerFinished atomic.Bool
	deps := defaultRunDeps()
	deps.runQueueMetrics = nil
	deps.runAPI = func(ctx context.Context, _ *config.Config) error {
		<-ctx.Done()
		return nil
	}
	deps.runWorker = func(ctx context.Context, _ *config.Config) error {
		<-ctx.Done()
		time.Sleep(120 * time.Millisecond)
		workerFinished.Store(true)
		return nil
	}

	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	assert.Equal(t, 0, runServicesWithTimeout(t, parent, "all", deps))
	assert.True(t, workerFinished.Load(), "正常关闭也必须等 worker 排空完再退出")
}

// 组件返回 nil 但父 ctx 并未取消（意外提前结束）也视为异常，防止静默缺组件继续运行。
func TestRunServicesPrematureNilExitIsFailure(t *testing.T) {
	deps := defaultRunDeps()
	deps.runQueueMetrics = nil
	deps.runWorker = func(context.Context, *config.Config) error { return nil }
	deps.runAPI = func(ctx context.Context, _ *config.Config) error {
		<-ctx.Done()
		return nil
	}
	assert.Equal(t, 1, runServicesWithTimeout(t, context.Background(), "all", deps))
}

// 子组件无视 ctx 卡死时，优雅关闭兜底超时生效并返回非 0，不会无限挂起。
func TestRunServicesDrainTimeoutReturnsOne(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	deps := defaultRunDeps()
	deps.shutdownGrace = 80 * time.Millisecond
	deps.runQueueMetrics = nil
	deps.runAPI = func(context.Context, *config.Config) error { return errors.New("api failed") }
	deps.runWorker = func(context.Context, *config.Config) error {
		<-block
		return nil
	}
	start := time.Now()
	assert.Equal(t, 1, runServicesWithTimeout(t, context.Background(), "all", deps))
	assert.Less(t, time.Since(start), 2*time.Second)
}

// mode=worker 不启动 API；正常取消后返回 0。
func TestRunServicesWorkerOnlyMode(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	var apiCalled atomic.Bool
	deps := defaultRunDeps()
	deps.runQueueMetrics = nil
	deps.runAPI = func(context.Context, *config.Config) error {
		apiCalled.Store(true)
		return nil
	}
	deps.runWorker = func(ctx context.Context, _ *config.Config) error {
		<-ctx.Done()
		return nil
	}
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	assert.Equal(t, 0, runServicesWithTimeout(t, parent, "worker", deps))
	assert.False(t, apiCalled.Load(), "worker 模式不应启动 API")
}

// serveHTTPUntilDone 在端口被占用时把 ListenAndServe 错误返回给调用方（原实现直接 os.Exit(1)）。
func TestServeHTTPUntilDoneListenErrorReturnsInsteadOfExit(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()

	srv := &http.Server{Addr: ln.Addr().String(), Handler: http.NewServeMux()}
	err = serveHTTPUntilDone(context.Background(), srv)
	require.Error(t, err, "端口被占用应返回 ListenAndServe 错误而不是杀进程")
}

// 正常 ctx 取消：serveHTTPUntilDone 完成优雅关闭并返回 nil。
func TestServeHTTPUntilDoneGracefulShutdown(t *testing.T) {
	srv := &http.Server{Addr: "127.0.0.1:0", Handler: http.NewServeMux()}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serveHTTPUntilDone(ctx, srv) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("HTTP 优雅关闭超时")
	}
}
