package service

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"sort"
	"strings"
	"time"

	"woodpecker/internal/blobstore"
	"woodpecker/internal/model"
	"woodpecker/internal/netguard"
	"woodpecker/internal/rag"
	"woodpecker/internal/repo"
)

// R2 限制与配额（PRD §6）。仓库级配额（maxRepoBytes/MaxRepoFiles）唯一定义于
// internal/domain（阶段四-13：worker 拉取侧同一硬限制），此处不再重复。
const (
	maxUploadFiles     = 50
	maxUploadFileBytes = 5 << 20
	maxKBDocuments     = 1000
	maxKBNameDocLen    = 500
	maxCredentialLen   = 4096  // token 长度上限
	maxSSHKeyLen       = 16384 // SSH 私钥（PEM）长度上限
)

// 导出给 handler 做上传前置限制复用（避免两处魔数漂移）。
const (
	// MaxUploadFiles 单次上传文件数上限。
	MaxUploadFiles = maxUploadFiles
	// MaxUploadFileBytes 单文件字节上限（5MB）。
	MaxUploadFileBytes = maxUploadFileBytes
)

// SettingGetter 设置读取（repo.SettingRepo 满足）。
type SettingGetter interface {
	GetString(ctx context.Context, key, def string) (string, error)
}

// Enqueuer 摄取任务入队（worker 包 asynq 实现；测试用假实现）。
type Enqueuer interface {
	EnqueueIngest(ctx context.Context, taskID int64) error
}

// DocRepo 文档存储接口（internal/repo.DocumentRepo 满足）。
type DocRepo interface {
	CreateDocument(ctx context.Context, d *model.Document) error
	CreateDocumentWithTask(ctx context.Context, d *model.Document, t *model.IngestTask) error
	SaveDocument(ctx context.Context, d *model.Document) error
	// UpdateDocumentColumns 只更新指定列，避免元数据开关的整行 Save 覆盖 worker 写入的状态/提交号。
	UpdateDocumentColumns(ctx context.Context, id int64, updates map[string]any) error
	GetDocumentByID(ctx context.Context, id int64) (*model.Document, error)
	CountByKB(ctx context.Context, kbID int64) (int64, error)
	ListDocuments(ctx context.Context, q repo.DocumentListQuery) ([]repo.DocumentRow, int64, error)
	// ListReadyIDsByKB 库内已就绪文档 ID（三期：切换向量模型后全库重建索引）。
	ListReadyIDsByKB(ctx context.Context, kbID int64) ([]int64, error)
	// ListDocumentIDsByKB 删库级联前枚举文档，用于清理上传 Blob。
	ListDocumentIDsByKB(ctx context.Context, kbID int64) ([]int64, error)
	DeleteDocument(ctx context.Context, id int64) error
	UpsertFile(ctx context.Context, f *model.DocumentFile) error
	ListFiles(ctx context.Context, documentID int64) ([]model.DocumentFile, error)
	// GetFileByID 单个文件（预览时校验 file 属于该文档）
	GetFileByID(ctx context.Context, id int64) (*model.DocumentFile, error)
	// ListChunksByFile 按文件内序号取分块（无原文时拼接索引快照）
	ListChunksByFile(ctx context.Context, documentID, fileID int64) ([]model.Chunk, error)
	DeleteFilesByPath(ctx context.Context, documentID int64, paths []string) error
	CreateTask(ctx context.Context, t *model.IngestTask) error
	// CreateTaskAndResetDoc 同事务创建 queued 任务并仅更新文档 status/stage/error/updated_at 列。
	CreateTaskAndResetDoc(ctx context.Context, t *model.IngestTask, docUpdates map[string]any) error
	// FinishTaskIfQueued 入队失败补偿：仅当任务仍为 queued 时将任务与文档同事务置失败。
	FinishTaskIfQueued(ctx context.Context, taskID, documentID int64, taskUpdates, docUpdates map[string]any) (bool, error)
	SaveTask(ctx context.Context, t *model.IngestTask) error
	GetTaskByID(ctx context.Context, id int64) (*model.IngestTask, error)
	HasRunningTask(ctx context.Context, documentID int64) (bool, error)
	ListTaskHistory(ctx context.Context, documentID int64, limit int) ([]repo.TaskRow, error)
	// ListAutoSyncDocs 待定时同步的 Git 文档（auto_sync=true 且非 processing）
	ListAutoSyncDocs(ctx context.Context) ([]model.Document, error)
}

// DocumentItem 文档列表/详情条目。
type DocumentItem struct {
	// 文档 ID
	ID int64 `json:"id"`
	// 来源类型
	Type string `json:"type"`
	// 名称（仓库名/文件名/网页标题）
	Name string `json:"name"`
	// 摄取状态
	Status string `json:"status"`
	// processing 阶段：parsing/chunking/embedding（其他状态为 null）
	Stage *string `json:"stage,omitempty"`
	// 失败原因（仅 failed）
	Error string `json:"error,omitempty"`
	// 仓库地址（仅 git）
	RepoURL string `json:"repo_url,omitempty"`
	// 分支/标签（仅 git，空=默认分支）
	GitRef string `json:"git_ref,omitempty"`
	// 网页地址（仅 url）
	SourceURL string `json:"source_url,omitempty"`
	// 已入库文件数（含已排除）
	FileCount int `json:"file_count"`
	// 入库文件总字节数
	TotalSize int64 `json:"total_size"`
	// 最近一次同步完成时间 RFC3339（未同步过为空）
	LastSyncedAt string `json:"last_synced_at,omitempty"`
	// 当前用户可否手动同步（git 类型且编辑者+）
	CanSync bool `json:"can_sync"` // git 类型且编辑者以上
	// 当前用户可否重建索引（管理者+且 ready）
	CanReindex bool `json:"can_reindex"` // 管理者以上
	// 当前用户可否重试（失败态且编辑者+）
	CanRetry bool `json:"can_retry"` // 失败态
	// 定时同步开关（仅 git 类型）：true=worker 周期扫描并入队增量 sync
	AutoSync bool `json:"auto_sync"`
	// 是否已配置 webhook 验签 token（仅 git 类型；secret 本体永不回显）
	HasWebhook bool `json:"has_webhook"`
	// G1 入门清单：置顶「必读」文档（管理者+ 切换，列表 pinned 优先）
	Pinned bool `json:"pinned"`
	// 创建人用户 ID
	CreatedBy int64 `json:"created_by"`
	// 创建时间 RFC3339 UTC
	CreatedAt string `json:"created_at"`
	// 最近更新时间 RFC3339 UTC
	UpdatedAt string `json:"updated_at"`
}

// DocumentDetail 文档详情。
type DocumentDetail struct {
	DocumentItem
	// 文件清单（git 仓库=仓库内文件，upload=上传文件，url=抓取页面）
	Files []DocumentFileItem `json:"files"`
	// 文件总数（大仓库时 files 仅保留根级文件，完整清单走 /files 懒加载）
	FilesTotal int `json:"files_total"`
	// 是否进入大仓库懒加载模式（files_total 超过阈值）
	FilesLazy bool `json:"files_lazy"`
	// 任务历史（新到旧）
	Tasks []DocumentTaskItem `json:"tasks"`
}

// DocumentDirItem 文件树目录节点（懒加载响应）。
type DocumentDirItem struct {
	// 目录名
	Name string `json:"name"`
	// 目录相对路径（不含尾部 /）
	Path string `json:"path"`
	// 该目录下文件总数（递归）
	FileCount int `json:"file_count"`
}

// DocumentFilesPage 文件清单懒加载响应：按目录返回直接子目录与文件，
// q 非空时返回跨全目录的路径搜索结果（dirs 为空）。
type DocumentFilesPage struct {
	// 当前目录（空=根）
	Parent string `json:"parent"`
	// 直接子目录
	Dirs []DocumentDirItem `json:"dirs"`
	// 当前目录下的文件（分页）
	Files []DocumentFileItem `json:"files"`
	// 当前目录直接文件总数（分页依据；搜索模式为匹配总数）
	TotalFiles int `json:"total_files"`
	// 页码（从 1 开始）
	Page int `json:"page"`
	// 每页条数
	PageSize int `json:"page_size"`
	// 是否大仓库（文件总数超过懒加载阈值）
	Lazy bool `json:"lazy"`
	// 是否搜索模式（q 非空）
	Search bool `json:"search"`
}

// DocumentFileItem 文件清单条目。
type DocumentFileItem struct {
	// 文件记录 ID
	ID int64 `json:"id"`
	// 仓库内相对路径（git/url）或文件名（upload）
	Path string `json:"path"`
	// 文件状态
	Status string `json:"status"` // indexed | excluded | failed
	// 语言（代码文件按扩展名推断）
	Language string `json:"language,omitempty"`
	// 字节数
	Size int64 `json:"size"`
	// 失败/排除原因（仅 failed/excluded 时可能携带）
	Error string `json:"error,omitempty"`
}

// DocumentTaskItem 任务历史条目。
type DocumentTaskItem struct {
	// 任务 ID
	ID int64 `json:"id"`
	// 任务类型
	Type string `json:"type"` // full | sync
	// 任务状态
	Status string `json:"status"`
	// 已重试次数
	Retries int `json:"retries"`
	// 失败原因（仅 failed）
	Error string `json:"error,omitempty"`
	// 任务创建时间 RFC3339
	CreatedAt string `json:"created_at"`
	// 完成时间 RFC3339（未完成为空）
	FinishedAt string `json:"finished_at,omitempty"`
}

// FetchChecker 拉取目标的出站校验（*netguard.Policy 满足）。做成接口是为了让测试注入
// "全部放行"的实现：用例里的仓库与网页地址是占位值，不应触发真实的 DNS 解析。
type FetchChecker interface {
	CheckHost(ctx context.Context, host string) error
}

// DocumentService 文档接入与摄取编排（FR-03/04/05/06/11、R1/R1b/R2/R3）。
type DocumentService struct {
	docs     DocRepo
	settings SettingGetter
	// autoSyncEnabled 可选：worker 周期扫描前检查 auto_sync 功能开关；nil=放行（兼容最小装配）。
	autoSyncEnabled func(ctx context.Context) bool
	cipher          ModelCipher
	queue           Enqueuer
	audit           *AuditService
	now             func() time.Time
	blobs           blobstore.Store
	// fetchPolicy 网页 / Git 拉取的出站策略（防 SSRF）：创建任务前校验目标地址，
	// 默认只允许公网地址；连接时的校验与 IP 固定在 rag 层兜底。
	fetchPolicy FetchChecker
}

func NewDocumentService(docs DocRepo, settings SettingGetter, cipher ModelCipher, queue Enqueuer, audit *AuditService) *DocumentService {
	return &DocumentService{
		docs: docs, settings: settings, cipher: cipher, queue: queue, audit: audit,
		now: time.Now, blobs: blobstore.NewLocalStore("data/uploads"),
		fetchPolicy: netguard.DefaultPolicy(),
	}
}

// SetUploadDir 修改上传目录（配置注入/测试用）：即替换 blobs 为该目录的 LocalStore，
// 语义与上传落地规则一致（{dir}/{kbID}/{docId}）。
func (s *DocumentService) SetUploadDir(dir string) { s.blobs = blobstore.NewLocalStore(dir) }

// SetBlobStore 替换上传暂存存储（BlobStore 注入用）。
func (s *DocumentService) SetBlobStore(b blobstore.Store) { s.blobs = b }

// SetAutoSyncGate 注入 auto_sync 功能开关；关闭时 worker 不再周期入队同步任务。
func (s *DocumentService) SetAutoSyncGate(enabled func(ctx context.Context, key string) bool) {
	if enabled == nil {
		s.autoSyncEnabled = nil
		return
	}
	s.autoSyncEnabled = func(ctx context.Context) bool { return enabled(ctx, FeatureAutoSync) }
}

// SetFetchPolicy 注入网页 / Git 拉取的出站策略（配置 FETCH_ALLOW_CIDRS）。
func (s *DocumentService) SetFetchPolicy(p *netguard.Policy) {
	if p != nil {
		s.fetchPolicy = p
	}
}

// SetFetchChecker 替换拉取目标的出站校验（测试注入）。
func (s *DocumentService) SetFetchChecker(c FetchChecker) {
	if c != nil {
		s.fetchPolicy = c
	}
}

// checkFetchTarget 创建任务前校验拉取目标：被出站策略拒绝的地址直接返回业务错误，
// 不等到 worker 异步失败。错误文案同时说明放行方式。
func (s *DocumentService) checkFetchTarget(ctx context.Context, host string) error {
	if err := s.fetchPolicy.CheckHost(ctx, host); err != nil {
		return NewServiceError(CodeValidation,
			"地址不允许访问："+err.Error()+"。回环、内网与云元数据地址默认拒绝，需要时请管理员配置 FETCH_ALLOW_CIDRS 放行")
	}
	return nil
}

// SetClock 注入时钟（测试用）。
func (s *DocumentService) SetClock(now func() time.Time) { s.now = now }

// ExclusionRules 读取 排除清单（settings 可覆盖）。
func (s *DocumentService) ExclusionRules(ctx context.Context) rag.ExclusionRules {
	raw, err := s.settings.GetString(ctx, "exclusion_rules", "")
	if err != nil {
		return rag.ParseExclusionRules("")
	}
	return rag.ParseExclusionRules(raw)
}

// checkKBCapacity：每库文档数 ≤ 1000。
func (s *DocumentService) checkKBCapacity(ctx context.Context, kbID int64) error {
	n, err := s.docs.CountByKB(ctx, kbID)
	if err != nil {
		return err
	}
	if n >= maxKBDocuments {
		return NewServiceError(CodeDocRepoTooLarge, fmt.Sprintf("知识库文档数已达上限 %d", maxKBDocuments))
	}
	return nil
}

// CreateURL 接入网页（编辑者+，FR-05）。
func (s *DocumentService) CreateURL(ctx context.Context, actorID, kbID int64, rawURL, ip string) (*DocumentItem, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" || len(rawURL) > 2000 {
		return nil, NewServiceError(CodeValidation, "url 不能为空且不超过 2000 字符")
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return nil, NewServiceError(CodeValidation, "url 必须以 http:// 或 https:// 开头")
	}
	if u, err := url.Parse(rawURL); err != nil || u.Hostname() == "" {
		return nil, NewServiceError(CodeValidation, "url 格式不正确")
	} else if u.User != nil {
		return nil, NewServiceError(CodeValidation, "url 不能包含用户名或密码")
	} else if err := s.checkFetchTarget(ctx, u.Hostname()); err != nil {
		return nil, err
	}
	if err := s.checkKBCapacity(ctx, kbID); err != nil {
		return nil, err
	}
	d := &model.Document{KBID: kbID, Type: model.DocTypeURL, Name: rag.URLDisplayName(rawURL), SourceURL: &rawURL, CreatedBy: actorID}
	id, err := s.newDocAndTask(ctx, d, model.TaskTypeFull, ip, nil)
	if err != nil {
		return nil, err
	}
	return s.itemOf(d, id, model.KBRoleEditor), nil
}

// List 文档列表（成员，API设计.md §3.6）。
func (s *DocumentService) List(ctx context.Context, kbID int64, role, typ, status int16, page, perPage int) ([]DocumentItem, int64, error) {
	rows, total, err := s.docs.ListDocuments(ctx, repo.DocumentListQuery{KBID: kbID, Type: typ, Status: status, Page: page, PerPage: perPage})
	if err != nil {
		return nil, 0, err
	}
	items := make([]DocumentItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, s.rowToItem(r, role))
	}
	return items, total, nil
}

// fileListLazyThreshold 文件清单懒加载阈值：超过后详情只返回根级文件，
// 完整树走 GET /kbs/{kb}/documents/{doc}/files（按目录分页）。
const fileListLazyThreshold = 2000

// filesPageMax 文件清单懒加载单页上限。
const filesPageMax = 200

// Get 文档详情（成员）：状态、错误、文件清单（含已排除）、任务历史。
func (s *DocumentService) Get(ctx context.Context, kbID, docID int64, role int16) (*DocumentDetail, error) {
	d, err := s.getOwned(ctx, kbID, docID)
	if err != nil {
		return nil, err
	}
	detail := &DocumentDetail{DocumentItem: *s.itemOf(d, d.ID, role)}
	files, err := s.docs.ListFiles(ctx, docID)
	if err != nil {
		return nil, err
	}
	detail.FilesTotal = len(files)
	detail.FilesLazy = detail.FilesTotal > fileListLazyThreshold
	for _, f := range files {
		// 大仓库：详情只保留根级文件（无子目录）；完整清单按目录懒加载。
		if detail.FilesLazy && strings.Contains(strings.TrimPrefix(f.Path, "/"), "/") {
			continue
		}
		detail.Files = append(detail.Files, toDocumentFileItem(f))
	}
	tasks, err := s.docs.ListTaskHistory(ctx, docID, 20)
	if err != nil {
		return nil, err
	}
	for _, t := range tasks {
		item := DocumentTaskItem{ID: t.ID, Type: taskTypeName(t.Type), Status: taskStatusName(t.Status), Retries: t.Retries, CreatedAt: t.CreatedAt.UTC().Format(time.RFC3339)}
		if t.Error != nil {
			item.Error = *t.Error
		}
		if t.FinishedAt != nil {
			item.FinishedAt = t.FinishedAt.UTC().Format(time.RFC3339)
		}
		detail.Tasks = append(detail.Tasks, item)
	}
	return detail, nil
}

// redactSourceURL URL 出参脱敏指针：去除历史 userinfo 明文凭据（仅在响应 DTO 调用，不影响磁盘预览路径查找）。
func redactSourceURL(p *string) *string {
	if p == nil {
		return nil
	}
	s := rag.RedactURLUserInfo(*p)
	return &s
}

// toDocumentFileItem 文件记录 → API 条目。
func toDocumentFileItem(f model.DocumentFile) DocumentFileItem {
	item := DocumentFileItem{ID: f.ID, Path: rag.RedactURLUserInfo(f.Path), Status: fileStatusName(f.Status)}
	if f.Language != nil {
		item.Language = *f.Language
	}
	if f.Size != nil {
		item.Size = *f.Size
	}
	if f.Error != nil {
		item.Error = *f.Error
	}
	return item
}

// ListFilesPage 文件清单懒加载（成员）：parent 返回直接子目录与分页文件；
// q 非空时跨全部目录按路径搜索（返回扁平文件列表）。
func (s *DocumentService) ListFilesPage(ctx context.Context, kbID, docID int64, parent, q string, page, pageSize int) (*DocumentFilesPage, error) {
	if _, err := s.getOwned(ctx, kbID, docID); err != nil {
		return nil, err
	}
	files, err := s.docs.ListFiles(ctx, docID)
	if err != nil {
		return nil, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > filesPageMax {
		pageSize = filesPageMax
	}
	out := &DocumentFilesPage{
		Parent: parent, Dirs: []DocumentDirItem{}, Files: []DocumentFileItem{},
		Page: page, PageSize: pageSize, Lazy: len(files) > fileListLazyThreshold,
	}

	// 搜索模式：路径包含关键词（大小写不敏感），返回扁平结果。
	if kw := strings.ToLower(strings.TrimSpace(q)); kw != "" {
		matches := make([]model.DocumentFile, 0, 32)
		for _, f := range files {
			if strings.Contains(strings.ToLower(f.Path), kw) {
				matches = append(matches, f)
			}
		}
		out.Search = true
		out.TotalFiles = len(matches)
		start, end := pageWindow(len(matches), page, pageSize)
		for _, f := range matches[start:end] {
			out.Files = append(out.Files, toDocumentFileItem(f))
		}
		return out, nil
	}

	// 目录模式：规范 parent（去首尾 /），返回直接子目录与直接文件。
	parent = strings.Trim(strings.TrimSpace(parent), "/")
	prefix := ""
	if parent != "" {
		prefix = parent + "/"
	}
	out.Parent = parent
	dirCounts := map[string]int{}
	directFiles := make([]model.DocumentFile, 0, 64)
	for _, f := range files {
		p := strings.TrimPrefix(f.Path, "/")
		if !strings.HasPrefix(p, prefix) {
			continue
		}
		rest := strings.TrimPrefix(p, prefix)
		if rest == "" {
			continue
		}
		if i := strings.Index(rest, "/"); i >= 0 {
			dirCounts[rest[:i]]++
			continue
		}
		directFiles = append(directFiles, f)
	}
	for name, count := range dirCounts {
		p := name
		if parent != "" {
			p = parent + "/" + name
		}
		out.Dirs = append(out.Dirs, DocumentDirItem{Name: name, Path: p, FileCount: count})
	}
	sort.Slice(out.Dirs, func(i, j int) bool { return out.Dirs[i].Name < out.Dirs[j].Name })
	sort.Slice(directFiles, func(i, j int) bool { return directFiles[i].Path < directFiles[j].Path })
	out.TotalFiles = len(directFiles)
	start, end := pageWindow(len(directFiles), page, pageSize)
	for _, f := range directFiles[start:end] {
		out.Files = append(out.Files, toDocumentFileItem(f))
	}
	return out, nil
}

// pageWindow 计算分页切片边界（越界返回空区间；先比较再相乘防 int 溢出）。
func pageWindow(total, page, pageSize int) (start, end int) {
	if page < 1 {
		page = 1
	}
	start = total
	if pageSize > 0 && int64(page-1) <= int64(total)/int64(pageSize) {
		start = (page - 1) * pageSize
		if start > total {
			start = total
		}
	}
	end = start + pageSize
	if end > total || end < start {
		end = total
	}
	return start, end
}

// Delete 删除文档（管理者+，R4：分块/文件清单/任务级联）。
// 上传暂存内容（{uploadDir}/{kbID}/{docID}）best-effort 同步清理（阶段三-8：补孤儿目录缺口）：
// 失败只记日志不阻断——文档已删除，残留可人工清理，不应让删除结果回滚。
func (s *DocumentService) Delete(ctx context.Context, actorID, kbID, docID int64, ip string) error {
	if _, err := s.getOwned(ctx, kbID, docID); err != nil {
		return err
	}
	if err := s.docs.DeleteDocument(ctx, docID); err != nil {
		return err
	}
	// WithoutCancel：请求断连/超时时也要尽量清理，避免留下孤儿目录。
	if derr := s.blobs.DeleteDoc(context.WithoutCancel(ctx), kbID, docID); derr != nil {
		slog.Warn("清理上传暂存内容失败", "kb_id", kbID, "doc_id", docID, "err", derr)
	}
	s.audit.Record(ctx, &actorID, "document.delete", "document", &docID, map[string]any{"kb_id": kbID}, ip)
	return nil
}

// itemOf 从已落库的文档构造列表条目（id 为库中主键）。
func (s *DocumentService) itemOf(d *model.Document, id int64, role int16) *DocumentItem {
	var fc int
	var ts int64
	if d.FileCount != nil {
		fc = *d.FileCount
	}
	if d.TotalSize != nil {
		ts = *d.TotalSize
	}
	item := s.rowToItem(repo.DocumentRow{
		ID: id, Type: d.Type, Name: d.Name, Status: d.Status, Stage: d.Stage,
		Error: d.Error, SourceURL: d.SourceURL, RepoURL: d.RepoURL, GitRef: d.GitRef,
		AutoSync: d.AutoSync, HasWebhook: len(d.WebhookSecret) > 0, Pinned: d.Pinned,
		FileCount: &fc, TotalSize: &ts, LastSyncedAt: d.LastSyncedAt,
		CreatedBy: d.CreatedBy, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}, role)
	// FileCount/TotalSize 指针指向临时变量：立即拷贝值，避免悬挂语义
	item.FileCount = fc
	item.TotalSize = ts
	return &item
}

func (s *DocumentService) rowToItem(r repo.DocumentRow, role int16) DocumentItem {
	item := DocumentItem{
		ID: r.ID, Type: docTypeName(r.Type), Name: rag.RedactURLUserInfo(r.Name),
		Status: docStatusName(r.Status), Stage: stageName(r.Stage),
		FileCount: int64PtrCount(r.FileCount), TotalSize: int64PtrVal(r.TotalSize),
		LastSyncedAt: timePtrString(r.LastSyncedAt),
		CreatedBy:    r.CreatedBy,
		CreatedAt:    r.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:    r.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if r.Error != nil {
		item.Error = *r.Error
	}
	if r.RepoURL != nil {
		// 防御性脱敏：历史存量 repo_url 若仍含 userinfo，接口层也不回显明文凭据。
		item.RepoURL = rag.RedactURLUserInfo(*r.RepoURL)
	}
	if r.GitRef != nil {
		item.GitRef = *r.GitRef
	}
	if r.SourceURL != nil {
		// 防御性脱敏：历史存量 source_url 若仍含 userinfo，接口层也不回显明文凭据。
		item.SourceURL = rag.RedactURLUserInfo(*r.SourceURL)
	}
	// 操作字段同时按请求者角色与文档状态收敛：0=管理员；owner=1；editor=2。
	canEdit := role == 0 || role <= model.KBRoleEditor
	canOwn := role == 0 || role <= model.KBRoleOwner
	item.CanSync = canEdit && r.Type == model.DocTypeGit && (r.Status == model.DocStatusReady || r.Status == model.DocStatusFailed)
	item.CanReindex = canOwn && r.Status == model.DocStatusReady
	item.CanRetry = canEdit && r.Status == model.DocStatusFailed
	item.AutoSync = r.AutoSync
	item.HasWebhook = r.HasWebhook
	item.Pinned = r.Pinned
	return item
}

func docTypeName(t int16) string {
	switch t {
	case model.DocTypeGit:
		return "git"
	case model.DocTypeUpload:
		return "upload"
	case model.DocTypeURL:
		return "url"
	}
	return ""
}

func docStatusName(s int16) string {
	switch s {
	case model.DocStatusPending:
		return "pending"
	case model.DocStatusProcessing:
		return "processing"
	case model.DocStatusReady:
		return "ready"
	case model.DocStatusFailed:
		return "failed"
	}
	return ""
}

func stageName(stage *int16) *string {
	if stage == nil {
		return nil
	}
	var v string
	switch *stage {
	case model.DocStageParse:
		v = "parsing"
	case model.DocStageChunk:
		v = "chunking"
	case model.DocStageEmbed:
		v = "embedding"
	default:
		return nil
	}
	return &v
}

func fileStatusName(s int16) string {
	switch s {
	case model.FileStatusIndexed:
		return "indexed"
	case model.FileStatusExcluded:
		return "excluded"
	case model.FileStatusFailed:
		return "failed"
	}
	return ""
}

func taskTypeName(t int16) string {
	if t == model.TaskTypeSync {
		return "sync"
	}
	return "full"
}

func taskStatusName(s int16) string {
	switch s {
	case model.TaskStatusQueued:
		return "queued"
	case model.TaskStatusRunning:
		return "running"
	case model.TaskStatusSuccess:
		return "success"
	case model.TaskStatusFailed:
		return "failed"
	}
	return ""
}

func int64PtrCount(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func int64PtrVal(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func timePtrString(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
