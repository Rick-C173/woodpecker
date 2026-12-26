package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"

	"woodpecker/internal/config"
)

// Client 封装 asynq.Client，实现 service.Enqueuer 与 Pipeline.Enqueuer（API 侧入队用）。
type Client struct{ inner *asynq.Client }

// NewClient 创建 asynq 客户端（复用 Redis）。password 为空=不认证；db 须与 RedisCache 同库。
func NewClient(redisAddr, redisPassword string, redisDB int) *Client {
	return &Client{inner: asynq.NewClient(asynq.RedisClientOpt{
		Addr: redisAddr, Password: redisPassword, DB: redisDB,
	})}
}

// EnqueueIngest 入队一个摄取任务（service.Enqueuer 接口实现）。
func (c *Client) EnqueueIngest(ctx context.Context, taskID int64) error {
	payload, err := json.Marshal(IngestPayload{TaskID: taskID})
	if err != nil {
		return fmt.Errorf("序列化任务载荷: %w", err)
	}
	_, err = c.inner.EnqueueContext(ctx, asynq.NewTask(TypeIngest, payload, asynq.MaxRetry(0)))
	return err
}

// EnqueueContext 透传 asynq 任务入队（Pipeline.Enqueuer 接口实现，重试重排用）。
func (c *Client) EnqueueContext(ctx context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error) {
	return c.inner.EnqueueContext(ctx, task, opts...)
}

// Close 关闭客户端连接。
func (c *Client) Close() error { return c.inner.Close() }

// workerShutdownTimeout asynq 等待在途 handler 完成的时间上限。
// asynq 默认仅 8s，会让正常长任务在停机时提前被 abort 推回队列并取消 ctx；20s 配合
// Process 取消即 requeue 补偿（≤10s 写库）与外层 30s 上限协调，且小于 main.go 的 40s 总预算。
const workerShutdownTimeout = 20 * time.Second

// Server asynq 服务端（worker 模式运行）。
type Server struct {
	srv      *asynq.Server
	pipeline *Pipeline
	// runCtx 为 Server.Run 的停机上下文：取消时立即传播给在途任务 ctx，触发 Process 的取消重投补偿，
	// 避免 asynq Shutdown 只等自然结束/超时才取消任务 ctx。
	runCtx context.Context
}

// NewServer 创建 asynq 服务端并注册摄取处理器。
func NewServer(cfg *config.Config, pipeline *Pipeline) *Server {
	srv := asynq.NewServer(
		asynq.RedisClientOpt{Addr: cfg.RedisAddr, Password: cfg.RedisPassword, DB: cfg.RedisDB},
		asynq.Config{
			Concurrency:     4,
			Queues:          map[string]int{"default": 1},
			ShutdownTimeout: workerShutdownTimeout,
			// 重试由 Pipeline 自管理，此处关闭自动重试
		},
	)
	return &Server{srv: srv, pipeline: pipeline}
}

// Run 启动 worker（阻塞直到 ctx 取消）；停机时在有界超时内等待 asynq.Server.Shutdown 完成（P1-3）。
func (s *Server) Run(ctx context.Context) error {
	mux := asynq.NewServeMux()
	mux.HandleFunc(TypeIngest, s.handleIngest)
	s.runCtx = ctx
	slog.Info("worker 已启动", "queue", TypeIngest, "concurrency", 4)
	if err := s.srv.Start(mux); err != nil {
		return err
	}
	<-ctx.Done()
	done := make(chan struct{})
	go func() {
		s.srv.Shutdown()
		// asynq 超时放弃等待后，内层 Process 可能仍在执行补偿落库；必须等它退出再允许上层关连接/退出进程。
		s.pipeline.WaitInflight()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		slog.Warn("等待摄取任务优雅停机超时（30s），强制退出 worker 循环")
	}
	return nil
}

// handleIngest asynq 处理入口：载荷只含 task_id，业务状态以库为准。
// Pipeline.Process 对临时 DB 故障已尽量自行延迟重投并返回 nil；仅在连重投都无法完成时返回 error。
func (s *Server) handleIngest(ctx context.Context, t *asynq.Task) error {
	var payload IngestPayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		slog.Error("摄取任务载荷非法", "err", err)
		return nil // 永久性坏载荷：不再重投
	}
	taskCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if s.runCtx != nil {
		stop := context.AfterFunc(s.runCtx, cancel)
		defer stop()
	}
	if err := s.pipeline.Process(taskCtx, payload.TaskID); err != nil {
		slog.Error("摄取任务处理异常", "task_id", payload.TaskID, "err", err)
		return fmt.Errorf("摄取任务 %d: %w", payload.TaskID, err)
	}
	return nil
}
