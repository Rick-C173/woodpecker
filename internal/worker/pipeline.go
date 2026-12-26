// Package worker asynq 摄取任务：拉取→ 切块 → 批量向量化 → 写 chunks。
// 重试由本包自管理（≤3 次间隔递增），asynq 层关闭自动重试。
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgconn"

	"woodpecker/internal/blobstore"
	"woodpecker/internal/config"
	"woodpecker/internal/llm"
	"woodpecker/internal/model"
	"woodpecker/internal/netguard"
	"woodpecker/internal/rag"
	"woodpecker/internal/repo"
)

// TypeIngest asynq 任务类型名。
const TypeIngest = "wp:ingest"

// IngestPayload 任务载荷（队列里只传 task_id，状态以库为准）。
type IngestPayload struct {
	TaskID int64 `json:"task_id"`
}

// Enqueuer asynq 入队抽象（asynq.Client 满足；测试用假实现）。
type Enqueuer interface {
	EnqueueContext(ctx context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)
}

// Embedder 向量化能力（llm.Provider 满足）。
type Embedder interface {
	Embed(ctx context.Context, cfg llm.ResolvedConfig, texts []string) ([][]float32, error)
}

// ConfigResolver 模型配置解析（service.ModelConfigService 满足）。
type ConfigResolver interface {
	GetDefault(ctx context.Context, purpose int16) (llm.ResolvedConfig, error)
}

// kbEmbeddingResolver 可选能力：按知识库解析向量模型（三期库级覆盖）。
type kbEmbeddingResolver interface {
	ResolveEmbedding(ctx context.Context, kbID int64) (llm.ResolvedConfig, error)
}

// CredentialCipher 凭证解密（crypto.AESGCM 满足）。
type CredentialCipher interface {
	Decrypt(ciphertext []byte) ([]byte, error)
}

// DocStore 摄取所需的文档存储（repo.DocumentRepo 满足）。
type DocStore interface {
	GetTaskByID(ctx context.Context, id int64) (*model.IngestTask, error)
	// ClaimQueuedTask 原子领取 queued 任务：仅一个重复投递执行者能返回 true。
	ClaimQueuedTask(ctx context.Context, taskID int64, workerID string, startedAt time.Time) (bool, error)
	GetDocumentByID(ctx context.Context, id int64) (*model.Document, error)
	ListFiles(ctx context.Context, documentID int64) ([]model.DocumentFile, error)
	// 带 fencing 的写入：事务内校验任务仍 running 才写，
	// 任务被 sweeper 回收后拒绝落库，避免与新任务并发写同一文档。
	IsTaskRunning(ctx context.Context, taskID int64) (bool, error)
	ReplaceFileChunksIfTaskRunning(ctx context.Context, taskID, documentID int64, filePath string, file *model.DocumentFile, chunks []model.Chunk) (bool, error)
	ReplaceDocumentChunksIfTaskRunning(ctx context.Context, taskID, documentID int64, files []*model.DocumentFile, chunks []model.Chunk, keepPaths []string) (bool, error)
	// MaintainFilesIfTaskRunning 带 fencing 的清单维护：删除远端已删文件及其分块、写入排除/超大标记。
	MaintainFilesIfTaskRunning(ctx context.Context, taskID, documentID int64, removePaths []string, files []*model.DocumentFile) (bool, error)
	// UpdateDocumentIfTaskRunning 带 fencing 的文档状态写入（阶段推进）。
	UpdateDocumentIfTaskRunning(ctx context.Context, taskID, documentID int64, updates map[string]any) (bool, error)
	// FinishTaskIfRunning 原子收尾任务终态与文档终态。
	FinishTaskIfRunning(ctx context.Context, taskID, documentID int64, taskUpdates, docUpdates map[string]any) (bool, error)
	// FinishTaskIfQueued 原子收尾仍处于 queued 的任务与文档终态（重排入队失败补偿用）。
	FinishTaskIfQueued(ctx context.Context, taskID, documentID int64, taskUpdates, docUpdates map[string]any) (bool, error)
	// HeartbeatTask 刷新运行中任务的心跳时刻（跨实例僵尸任务的时间兜底依据）。
	HeartbeatTask(ctx context.Context, taskID int64) error
	// TransitionTaskIfRunning 带守卫的状态流转：仅当任务仍为 running 时应用 updates
	// （任务被 sweeper 回收后，原 worker 的收尾不得覆写其失败判定）。
	TransitionTaskIfRunning(ctx context.Context, taskID int64, updates map[string]any) (bool, error)
	// FailStaleTasks 周期性僵尸回收：只按心跳时间判定，**不带归属条件**（否则会杀掉本实例
	// 正在处理的任务）。返回任务数与被波及文档 ID。
	FailStaleTasks(ctx context.Context, timeoutMinutes int) (int64, []int64, error)
	// FailStaleQueuedTasks 回收长时间未开始的 queued 任务（队列消息丢失/入队补偿失败等）。
	// 返回任务数与被波及文档 ID。
	FailStaleQueuedTasks(ctx context.Context, timeoutMinutes int) (int64, []int64, error)
	// FailProcessingDocs 只把给定文档中仍是处理中的置失败。
	FailProcessingDocs(ctx context.Context, docIDs []int64) (int64, error)
}

// FailZombieStore 启动恢复所需操作（repo.DocumentRepo 满足）。
// 两个方法都按 worker 限定范围：多实例部署下不得全库 UPDATE。
type FailZombieStore interface {
	// FailZombieTasks 置失败本实例遗留的运行中任务，以及心跳超过 timeoutMinutes 未更新的运行中任务；
	// 排队任务（status=1）无论归属如何都不动（asynq 会重投）。返回任务数与被波及文档 ID。
	// timeoutMinutes 为心跳超时阈值（WORKER_ID 跨重启变化时按归属匹配不到，靠时间兜底）。
	FailZombieTasks(ctx context.Context, workerID string, timeoutMinutes int) (int64, []int64, error)
	// FailProcessingDocs 只把给定文档（本实例刚失败任务对应的）置失败。
	FailProcessingDocs(ctx context.Context, docIDs []int64) (int64, error)
}

// Pipeline 摄取管道。
type Pipeline struct {
	docs      DocStore
	settings  SettingGetter
	cipher    CredentialCipher
	resolver  ConfigResolver
	embedder  Embedder
	queue     Enqueuer
	uploadDir string
	// blobs 上传暂存存储（阶段三-8）。缺省 nil：fetch 直接读 uploadDir 下的本地目录
	// （与旧行为一致）；SetUploadDir 会置为同目录的 LocalStore，SetBlobStore 可注入 S3 等。
	blobs    blobstore.Store
	workerID string
	// notifier 站内通知（P3）：摄取完成/最终失败时通知文档创建人；nil=不发送。
	notifier Notifier
	// zombieTimeoutMinutes 僵尸任务心跳超时阈值（分钟，验收回归 8-1），来自配置。
	zombieTimeoutMinutes int
	// queuedTimeoutMinutes queued 任务排队超时阈值；<=0 关闭清扫。
	queuedTimeoutMinutes int
	// sweepInterval 周期性僵尸回收间隔（验收回归 8-1 补强）；<=0 表示不启动 sweeper。
	sweepInterval time.Duration
	// fetchPolicy 网页/Git 拉取的出站策略（防 SSRF）；nil 时 rag 层使用默认策略。
	fetchPolicy *netguard.Policy
	now         func() time.Time
	// processWG 跟踪在途 Process 调用：优雅停机时 asynq 超时放弃等待后仍须等 Process 完成补偿落库，才能关闭 DB/退出。
	processWG sync.WaitGroup
}

// WaitInflight 阻塞直到当前在途的 Process 调用全部返回（须在停止接收新任务后调用）。
func (p *Pipeline) WaitInflight() { p.processWG.Wait() }

// SetFetchPolicy 注入网页/Git 拉取的出站策略（FETCH_ALLOW_CIDRS）；nil = 默认策略（仅公网地址）。
func (p *Pipeline) SetFetchPolicy(policy *netguard.Policy) { p.fetchPolicy = policy }

// SettingGetter R1b 排除清单读取（repo.SettingRepo 满足）。
type SettingGetter interface {
	GetString(ctx context.Context, key, def string) (string, error)
}

// Notifier 站内通知写入（service.NotificationService 满足）。
type Notifier interface {
	Notify(ctx context.Context, userID int64, typ, title, body, link string)
}

// SetNotifier 注入站内通知（P3）；nil=不发送。
func (p *Pipeline) SetNotifier(n Notifier) { p.notifier = n }

// notify 发送站内通知（best-effort）。
func (p *Pipeline) notify(ctx context.Context, userID int64, typ, title, body, link string) {
	if p.notifier != nil && userID > 0 {
		p.notifier.Notify(ctx, userID, typ, title, body, link)
	}
}

func NewPipeline(docs DocStore, settings SettingGetter, cipher CredentialCipher, resolver ConfigResolver, embedder Embedder, queue Enqueuer) *Pipeline {
	return &Pipeline{
		docs: docs, settings: settings, cipher: cipher, resolver: resolver,
		embedder: embedder, queue: queue, uploadDir: "data/uploads",
		workerID: config.DefaultWorkerID(), now: time.Now,
		zombieTimeoutMinutes: config.DefaultWorkerZombieTimeoutMinutes,
		queuedTimeoutMinutes: config.DefaultWorkerQueuedTimeoutMinutes,
		sweepInterval:        sweeperIntervalDefault,
	}
}

// SetZombieTimeoutMinutes 设置僵尸任务心跳超时阈值（分钟）。
// <=0 忽略，保持缺省值——阈值配成 0 会让「任何心跳都算超时」，把活任务当僵尸杀掉。
func (p *Pipeline) SetZombieTimeoutMinutes(minutes int) {
	if minutes > 0 {
		p.zombieTimeoutMinutes = minutes
	}
}

// SetZombieSweepMinutes 设置周期性僵尸回收间隔（分钟）。
// 缺省 2 分钟；<=0 关闭 sweeper（RunSweeper 立即返回），此时心跳超时的僵尸任务只能靠
// worker 重启时的 RecoverStartup 回收——Pod 秒级重建 + 长期不重启的场景会再次卡死，慎用。
func (p *Pipeline) SetZombieSweepMinutes(minutes int) {
	if minutes > 0 {
		p.sweepInterval = time.Duration(minutes) * time.Minute
	}
}

// SetZombieSweepInterval 直接设置回收间隔（测试注入用；生产走 SetZombieSweepMinutes）。
func (p *Pipeline) SetZombieSweepInterval(d time.Duration) { p.sweepInterval = d }

// SetQueuedTimeoutMinutes 设置排队超时阈值；<=0 关闭 queued 清扫。
func (p *Pipeline) SetQueuedTimeoutMinutes(minutes int) { p.queuedTimeoutMinutes = minutes }

// SetUploadDir 修改上传目录（与 service.CreateUpload 的落地规则一致）：
// 同时置 blobs 为该目录的 LocalStore（fetch 走 EnsureLocal，本地实现返回同一目录）。
func (p *Pipeline) SetUploadDir(dir string) {
	p.uploadDir = dir
	p.blobs = blobstore.NewLocalStore(dir)
}

// SetBlobStore 替换上传暂存存储（阶段三-8：Local/S3 等后端注入；nil 恢复直读 uploadDir）。
func (p *Pipeline) SetBlobStore(b blobstore.Store) { p.blobs = b }

// SetWorkerID 设置本实例标识（配置 WORKER_ID，缺省主机名）。
// 空值忽略，保持缺省值——留空会让重启恢复退化为清理 worker_id IS NULL 的分支，误杀刚入队的任务。
func (p *Pipeline) SetWorkerID(id string) {
	if id = strings.TrimSpace(id); id != "" {
		p.workerID = id
	}
}

// WorkerID 当前实例标识（日志与断言用）。
func (p *Pipeline) WorkerID() string { return p.workerID }

// Process 处理一次摄取任务。
// 返回 nil：任务终结（成功/最终失败/已排重试/已被其他执行方处理）；
// 返回 error：置 running 前后的 DB 等临时故障。asynq 入队为 MaxRetry(0)，不会自动重投；
// running 由心跳僵尸清扫兜底，仍为 queued 的由排队超时清扫兜底。
func (p *Pipeline) Process(ctx context.Context, taskID int64) error {
	p.processWG.Add(1)
	defer p.processWG.Done()

	t, err := p.docs.GetTaskByID(ctx, taskID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			slog.Warn("摄取任务不存在，跳过", "task_id", taskID)
			return nil
		}
		return p.requeueInfra(ctx, taskID, 0, err, false)
	}
	if t.Status != model.TaskStatusQueued {
		return nil // 已被处理或已取消
	}
	now := p.now()
	// 原子领取（D19）：先读到 queued 的重复投递可能有多个，只有条件更新成功者继续。
	// worker_id 与 running 同一条 UPDATE 落库，避免「running 但无归属」的中间态。
	claimed, err := p.docs.ClaimQueuedTask(ctx, t.ID, p.workerID, now)
	if err != nil {
		return p.requeueInfra(ctx, taskID, t.DocumentID, err, false)
	}
	if !claimed {
		slog.Info("任务已被其他执行者领取或终结，跳过重复投递", "task", t.ID, "worker_id", p.workerID)
		return nil
	}
	t.Status = model.TaskStatusRunning
	t.StartedAt = &now
	t.HeartbeatAt = nil
	if p.workerID != "" {
		workerID := p.workerID
		t.WorkerID = &workerID
	}

	// 心跳：任务进入 running 后周期性刷新 heartbeat_at，供其它实例按「时间兜底」
	// 判定本任务是否还活着——WORKER_ID 跨重启变化（k8s 重建 Pod → 主机名必变）时按归属匹配不到，
	// 只能靠心跳时间识别僵尸。WithoutCancel：请求 ctx 被取消也要能落心跳；defer + WaitGroup
	// 保证 Process 返回前心跳 goroutine 已退出，不留泄漏。
	hbCtx, hbCancel := context.WithCancel(context.WithoutCancel(ctx))
	var hbWG sync.WaitGroup
	hbWG.Add(1)
	go func() {
		defer hbWG.Done()
		p.heartbeatLoop(hbCtx, t.ID)
	}()
	defer func() {
		hbCancel()
		hbWG.Wait()
	}()

	d, err := p.docs.GetDocumentByID(ctx, t.DocumentID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return p.finishTask(ctx, t, model.TaskStatusFailed, "文档已删除") // 删除处理中文档即中止任务
		}
		// d 在 err != nil 时为 nil（GetDocumentByID 失败返回 nil），文档 ID 必须取任务行的 DocumentID。
		return p.requeueInfra(ctx, t.ID, t.DocumentID, err, true)
	}

	// ---- 解析（stage 1）----
	if err := p.markStage(ctx, t, d, model.DocStageParse); err != nil {
		if errors.Is(err, ErrTaskFenced) {
			return p.abandonFenced(t, d)
		}
		return p.requeueInfra(ctx, t.ID, d.ID, err, true)
	}
	res, err := p.fetch(ctx, d, t)
	if err != nil {
		return p.fail(ctx, t, d, err)
	}

	// ---- 切块 + 文件清单（stage 2）----
	if err := p.markStage(ctx, t, d, model.DocStageChunk); err != nil {
		if errors.Is(err, ErrTaskFenced) {
			return p.abandonFenced(t, d)
		}
		return p.requeueInfra(ctx, t.ID, d.ID, err, true)
	}
	isSync := t.Type == model.TaskTypeSync
	groups, fileCount, totalSize, keepPaths, err := p.buildChunks(ctx, t.ID, d, res, isSync)
	if err != nil {
		if errors.Is(err, ErrTaskFenced) {
			return p.abandonFenced(t, d)
		}
		return p.fail(ctx, t, d, err)
	}

	// ---- 向量化 + 入库（stage 3）----
	if err := p.markStage(ctx, t, d, model.DocStageEmbed); err != nil {
		if errors.Is(err, ErrTaskFenced) {
			return p.abandonFenced(t, d)
		}
		return p.requeueInfra(ctx, t.ID, d.ID, err, true)
	}
	// 同步只处理新增/变更分组，未变更文件不在待处理集合中；
	// 只有全量替换才能用完整清单清理消失文件，避免误删未变更文件记录。
	if isSync {
		keepPaths = nil
	}
	if err := p.embedAndStore(ctx, t.ID, d, groups, isSync, keepPaths); err != nil {
		if errors.Is(err, ErrTaskFenced) {
			return p.abandonFenced(t, d)
		}
		return p.fail(ctx, t, d, err)
	}

	// ---- 完成（任务终态与文档终态同事务，防止僵尸回收后互相覆盖）----
	docUpdates := map[string]any{
		"status":     model.DocStatusReady,
		"stage":      nil,
		"error":      nil,
		"file_count": fileCount,
		"total_size": totalSize,
		"updated_at": p.now(),
	}
	if d.Type == model.DocTypeGit && res.Commit != "" {
		docUpdates["last_commit"] = res.Commit
		docUpdates["last_synced_at"] = p.now()
	}
	applied, err := p.docs.FinishTaskIfRunning(ctx, t.ID, d.ID,
		map[string]any{"status": model.TaskStatusSuccess, "finished_at": p.now()}, docUpdates)
	if err != nil {
		return p.requeueInfra(ctx, t.ID, d.ID, err, true)
	}
	if !applied {
		return p.abandonFenced(t, d)
	}
	if t.Type == model.TaskTypeFull {
		p.notify(ctx, d.CreatedBy, "document.ready", "文档摄取完成", d.Name,
			fmt.Sprintf("/kbs/%d/documents/%d", d.KBID, d.ID))
	}
	return nil
}

// retryDelays R3 重试策略：最多 3 次，间隔递增。
var retryDelays = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute}

// infraRetryDelay 临时基础设施（DB/Redis）故障重投延迟。
const infraRetryDelay = 15 * time.Second

// requeueInfra 处理领取前/后的临时 DB 等基础设施错误（P2-13 位置 B）：
// 入队使用 asynq.MaxRetry(0)，直接返回 error 会被 asynq 立即归档且不重投。
// 这里显式把任务保持/恢复为 queued 并以延迟 asynq 消息重投；成功后返回 nil 消费掉当前投递。
// 若重投写 Redis 也失败，说明消息根本不在队列里，必须立即用 FinishTaskIfQueued 原子补偿置 failed，
// 否则任务会在 DB 空挂 queued 并占住唯一索引/HasRunningTask 最长 120 分钟，期间用户重试全部 409。
func (p *Pipeline) requeueInfra(ctx context.Context, taskID, docID int64, cause error, restoreQueued bool) error {
	if p.queue == nil {
		return cause
	}
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if restoreQueued {
		ok, err := p.docs.TransitionTaskIfRunning(cctx, taskID, map[string]any{
			"status": model.TaskStatusQueued, "queued_at": p.now(), "error": nil,
		})
		if err != nil {
			slog.Error("基础设施错误恢复 queued 状态失败，留待心跳/僵尸清扫接管", "task", taskID, "err", err)
			return cause
		}
		if !ok {
			// 任务已被终结或删除：无需重投。
			slog.Warn("任务已不在 running，跳过重投", "task", taskID)
			return nil
		}
	}
	payload, _ := json.Marshal(IngestPayload{TaskID: taskID})
	if _, err := p.queue.EnqueueContext(cctx, asynq.NewTask(TypeIngest, payload, asynq.MaxRetry(0), asynq.ProcessIn(infraRetryDelay))); err != nil {
		msg := "任务基础设施异常且延迟重投失败，请手动重试（DOC_003）"
		taskUpd := map[string]any{"status": model.TaskStatusFailed, "finished_at": p.now(), "error": msg}
		docUpd := map[string]any{"status": model.DocStatusFailed, "stage": nil, "error": msg, "updated_at": p.now()}
		fctx, fcancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		applied, ferr := p.docs.FinishTaskIfQueued(fctx, taskID, docID, taskUpd, docUpd)
		fcancel()
		if ferr != nil || !applied {
			slog.Error("基础设施重投失败后补偿置失败未生效，留待独立清扫兜底", "task", taskID, "applied", applied, "err", ferr)
			return cause
		}
		slog.Error("基础设施错误延迟重投失败，已原子补偿任务与文档为 failed（可手动重试）", "task", taskID, "err", err)
		return nil
	}
	slog.Warn("摄取任务遇到临时基础设施错误，已延迟重投", "task", taskID, "delay", infraRetryDelay.String(), "err", cause)
	return nil
}

// fail 单次失败：重试未达上限 → 复位任务状态并按递增间隔重排；达到上限 → 文档与任务置失败（R3）。
// 确定性失败不重试：出站策略拒绝（改配置才有变化）、仓库超限、地址不可达/凭证无效、
// 非 HTML 页面。后者在 Git 场景多为仓库不存在或凭证错误，重试只会重复克隆并放大限流。
func (p *Pipeline) fail(ctx context.Context, t *model.IngestTask, d *model.Document, cause error) error {
	if ctx.Err() != nil {
		// 停机 / asynq 超时取消不是业务处理失败：不扣业务 retries、不把任务/文档置 failed，恢复 queued 延迟重投。
		return p.requeueInfra(context.WithoutCancel(ctx), t.ID, t.DocumentID, cause, true)
	}
	msg := classifyFail(cause)
	noRetry := isNonRetryable(cause)
	// isQueuedState 记录当前任务行是否已被本方法流转回 queued（重排后投递失败时必须按 queued 收尾）。
	isQueuedState := false
	if !noRetry && t.Retries < len(retryDelays) && p.queue != nil {
		t.Retries++
		t.Status = model.TaskStatusQueued // 重排后等待下一次投递重新进入 running
		// 与 finishTask 同一守卫——任务已被 sweeper 回收（failed）时不得把它写回
		// queued（否则僵尸任务重新占用唯一索引、与回收判定打架）。
		requeued, err := p.docs.TransitionTaskIfRunning(ctx, t.ID, map[string]any{
			"status": model.TaskStatusQueued, "retries": t.Retries, "queued_at": p.now(),
		})
		if err != nil {
			return p.requeueInfra(context.WithoutCancel(ctx), t.ID, d.ID, err, true)
		}
		if !requeued {
			slog.Warn("任务已被先行终结（僵尸回收），放弃重试重排", "task", t.ID)
			return nil
		}
		isQueuedState = true
		delay := retryDelays[t.Retries-1]
		payload, _ := json.Marshal(IngestPayload{TaskID: t.ID})
		if _, qerr := p.queue.EnqueueContext(context.WithoutCancel(ctx), asynq.NewTask(TypeIngest, payload, asynq.MaxRetry(0), asynq.ProcessIn(delay))); qerr != nil {
			slog.Error("重试入队失败，按最终失败处理（按 queued 状态原子补偿）", "task", t.ID, "err", qerr)
		} else {
			slog.Warn("摄取失败，已排重试", "task", t.ID, "doc", d.ID, "retries", t.Retries, "delay", delay.String(), "err", msg)
			return nil
		}
	}
	// 文档失败态与任务失败态同事务落库。任务已被 sweeper 回收时两者都不写——
	// 否则旧 worker 会把接管方（新任务）刚写入的文档状态覆盖回 failed。
	taskUpd := map[string]any{"status": model.TaskStatusFailed, "finished_at": p.now(), "error": msg}
	docUpd := map[string]any{
		"status": model.DocStatusFailed, "stage": nil, "error": msg, "updated_at": p.now(),
	}
	var (
		applied bool
		err     error
	)
	if isQueuedState {
		// P2-13：任务刚被改为 queued，不能再调只匹配 running 的 FinishTaskIfRunning（否则补偿失效）。
		applied, err = p.docs.FinishTaskIfQueued(context.WithoutCancel(ctx), t.ID, d.ID, taskUpd, docUpd)
	} else {
		applied, err = p.docs.FinishTaskIfRunning(context.WithoutCancel(ctx), t.ID, d.ID, taskUpd, docUpd)
	}
	if err != nil {
		slog.Error("置文档失败态出错", "doc", d.ID, "err", err)
		return p.requeueInfra(context.WithoutCancel(ctx), t.ID, d.ID, err, !isQueuedState)
	}
	if !applied {
		slog.Warn("任务已被先行终结（僵尸回收/级联删除），放弃收尾覆写",
			"task", t.ID, "intended_status", model.TaskStatusFailed)
	} else {
		p.notify(ctx, d.CreatedBy, "document.failed", "文档摄取失败", d.Name+"："+msg,
			fmt.Sprintf("/kbs/%d/documents/%d", d.KBID, d.ID))
	}
	return nil
}

// finishTask 收尾任务状态（CAS 守卫）。
// 仅当任务仍为 running 时写终态——任务已被 sweeper 回收（僵尸判定）或随文档级联删除时，
// 放弃覆写并视为终结，不返回临时错误：交给 asynq 重投只会重复失败，覆写失败态会与
// 回收判定打架并给 retry 让出双跑窗口。
func (p *Pipeline) finishTask(ctx context.Context, t *model.IngestTask, status int16, errMsg string) error {
	updates := map[string]any{"status": status, "finished_at": p.now()}
	if errMsg != "" {
		updates["error"] = errMsg
	}
	ok, err := p.docs.TransitionTaskIfRunning(ctx, t.ID, updates)
	if err != nil {
		return err
	}
	if !ok {
		slog.Warn("任务已被先行终结（僵尸回收/级联删除），放弃收尾覆写",
			"task", t.ID, "intended_status", status)
	}
	return nil
}

// abandonFenced 任务已被僵尸回收/终结：放弃本次处理。
// 不返回错误（asynq 不重投——重投只会再次被 fencing 拒绝），也不覆写文档状态：
// 文档已由回收方（sweeper/重启恢复）置 failed，用户 Retry 后由新任务重新接管。
func (p *Pipeline) abandonFenced(t *model.IngestTask, d *model.Document) error {
	slog.Warn("任务已被先行终结（僵尸回收），放弃本次写入",
		"task", t.ID, "doc", d.ID, "worker_id", p.workerID)
	return nil
}

// isNonRetryable 判断是否为重试也不会改变结果的确定性失败。
// ErrRepoUnreachable 也可能由临时网络故障包装而来，因此只对明确的认证/仓库不存在
// 错误文本及明确的 ErrGitRefNotFound 免重试；DNS、连接超时等仍走最多 3 次递增重试。
func isNonRetryable(err error) bool {
	switch {
	case errors.Is(err, rag.ErrRepoBlocked), errors.Is(err, rag.ErrURLBlocked),
		errors.Is(err, rag.ErrRepoTooLarge), errors.Is(err, rag.ErrURLNotHTML),
		errors.Is(err, rag.ErrRepoURLUserInfo), errors.Is(err, rag.ErrGitRefNotFound):
		return true
	}
	// SQLSTATE 22 类（data_exception：22001 超长、22021 非法 UTF-8 等）与 54000（program_limit_exceeded：索引项过大）
	// 是确定性数据/输入异常，重抓+重嵌入再重试 3 次也必败，应直接判为不可重试失败。
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (strings.HasPrefix(pgErr.Code, "22") || pgErr.Code == "54000") {
		return true
	}
	if errors.Is(err, rag.ErrRepoUnreachable) {
		msg := strings.ToLower(err.Error())
		for _, marker := range []string{
			"authentication required", "invalid or unknown remote ssh hostkey",
			"repository not found", "could not be found", "not found", "unauthorized",
			"access denied", "could not read username",
		} {
			if strings.Contains(msg, marker) {
				return true
			}
		}
	}
	return false
}

// classifyFail 归类错误为对外可见的失败摘要。
func classifyFail(err error) string {
	switch {
	case errors.Is(err, rag.ErrRepoTooLarge):
		return "仓库超过大小或文件数限制（DOC_001）"
	case errors.Is(err, rag.ErrGitRefNotFound):
		return "指定的分支或标签不存在，请检查 git_ref 配置（DOC_003）"
	case errors.Is(err, rag.ErrRepoUnreachable):
		return "仓库地址不可达或凭证无效（DOC_003）"
	case errors.Is(err, rag.ErrURLUnreachable):
		return "URL 无法访问（DOC_003）"
	case errors.Is(err, rag.ErrURLNotHTML):
		return "URL 内容不是 HTML 页面（DOC_002）"
	case errors.Is(err, rag.ErrRepoBlocked), errors.Is(err, rag.ErrURLBlocked):
		return "地址不允许访问：回环、内网与云元数据地址默认拒绝，需要时请管理员配置 FETCH_ALLOW_CIDRS 放行（DOC_003）"
	case errors.Is(err, rag.ErrRepoURLUserInfo):
		return "仓库地址不能包含用户名或密码，请重新接入并使用 credential 字段传入凭据（DOC_003）"
	default:
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			// 不把原始 SQL / SQLSTATE / 约束名写进任务与文档 error 展示给终端用户；明细只留在服务端日志。
			return "文档数据写入数据库失败（请检查文本编码、字段大小或路径长度是否符合限制）（DOC_003）"
		}
		return strings.TrimSpace(err.Error())
	}
}
