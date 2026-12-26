// 本文件由 document.go 拆分（阶段四-11）：Git 接入与同步（FR-03 / M14）主题。
package service

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"woodpecker/internal/model"
	"woodpecker/internal/rag"
)

// 凭证类型（API设计.md §5 / 数据库设计.md §3.2：credential = {"kind","secret"}）。
const (
	CredentialKindToken = "token" // HTTPS 访问令牌（放 BasicAuth 密码位）
	CredentialKindSSH   = "ssh"   // SSH 私钥（PEM 明文），走 PublicKeys 认证
)

// GitCredential Git 仓库凭证明文结构（落库前 JSON 序列化后 AES-GCM 加密）。
// 零值表示匿名访问；旧数据（加密的是裸 token 字符串）由 rag.ParseCredential 兼容。
type GitCredential struct {
	Kind   string `json:"kind"`   // token | ssh
	Secret string `json:"secret"` // token 明文或 SSH 私钥 PEM
}

// validateGitCredential 凭证校验（422）：kind 必须为 token/ssh，secret 非空。
// 兼容旧客户端：kind 缺省但 secret 非空时按 token 处理（审计 P1-12 向后兼容）。
func validateGitCredential(c GitCredential) (GitCredential, error) {
	c.Kind = strings.ToLower(strings.TrimSpace(c.Kind))
	c.Secret = strings.TrimSpace(c.Secret)
	if c.Secret == "" {
		return GitCredential{}, nil // 匿名访问
	}
	if c.Kind == "" {
		c.Kind = CredentialKindToken
	}
	switch c.Kind {
	case CredentialKindToken:
		if len(c.Secret) > maxCredentialLen {
			return GitCredential{}, NewServiceError(CodeValidation, "凭证长度超过上限")
		}
	case CredentialKindSSH:
		if len(c.Secret) > maxSSHKeyLen {
			return GitCredential{}, NewServiceError(CodeValidation, "SSH 私钥长度超过上限")
		}
		if !strings.Contains(c.Secret, "PRIVATE KEY") {
			return GitCredential{}, NewServiceError(CodeValidation, "credential.kind=ssh 时 secret 必须是 PEM 私钥")
		}
	default:
		return GitCredential{}, NewServiceError(CodeValidation, "credential.kind 必须是 token 或 ssh")
	}
	return c, nil
}

// CreateGit 接入 Git 仓库（编辑者+，FR-03）。凭证按 {kind,secret} JSON 序列化后 AES-GCM 加密落库，
// 不回显（审计 P1-12：kind 必须持久化，否则 worker 无法区分 token/ssh）。
func (s *DocumentService) CreateGit(ctx context.Context, actorID, kbID int64, repoURL, gitRef string, credential GitCredential, ignoreRules []string, ip string) (*DocumentItem, error) {
	repoURL = strings.TrimSpace(repoURL)
	if repoURL == "" || len(repoURL) > 1000 {
		return nil, NewServiceError(CodeValidation, "repo_url 不能为空且不超过 1000 字符")
	}
	if !strings.HasPrefix(repoURL, "http://") && !strings.HasPrefix(repoURL, "https://") &&
		!strings.HasPrefix(repoURL, "git@") && !strings.HasPrefix(repoURL, "ssh://") {
		return nil, NewServiceError(CodeValidation, "repo_url 必须是 http(s)、ssh:// 或 git@ 形式")
	}
	// 凭据必须走加密 credential 字段：拒绝 URL userinfo 携带明文 token/密码（P1-1）。
	// ssh:// 允许无密码用户名（如 ssh://git@host/repo.git），不允许内嵌密码。
	if err := rag.ValidateGitURLUserInfo(repoURL); err != nil {
		return nil, NewServiceError(CodeValidation, "repo_url 不能包含用户名或密码（ssh:// 仅允许无密码用户名）；请通过 credential 字段传入令牌或私钥")
	}
	if err := s.checkFetchTarget(ctx, rag.GitHost(repoURL)); err != nil {
		return nil, err
	}
	gitRef = strings.TrimSpace(gitRef)
	if err := rag.ValidateGitRef(gitRef); err != nil {
		return nil, NewServiceError(CodeValidation, err.Error())
	}
	if len(ignoreRules) > 50 {
		return nil, NewServiceError(CodeValidation, "ignore_rules 不超过 50 条")
	}
	cred, err := validateGitCredential(credential)
	if err != nil {
		return nil, err
	}
	if err := s.checkKBCapacity(ctx, kbID); err != nil {
		return nil, err
	}
	d := &model.Document{
		KBID: kbID, Type: model.DocTypeGit, Name: rag.GitRepoName(repoURL),
		RepoURL: &repoURL, IgnoreRules: model.StringArray(ignoreRules), CreatedBy: actorID,
	}
	if gitRef != "" {
		d.GitRef = &gitRef
	}
	if cred.Secret != "" {
		plain, merr := json.Marshal(cred) // {"kind","secret"}（数据库设计 §3.2）
		if merr != nil {
			return nil, fmt.Errorf("序列化仓库凭证: %w", merr)
		}
		enc, eerr := s.cipher.Encrypt(plain)
		if eerr != nil {
			return nil, eerr
		}
		d.CredentialEnc = enc
	}
	id, nerr := s.newDocAndTask(ctx, d, model.TaskTypeFull, ip, nil)
	if nerr != nil {
		return nil, nerr
	}
	return s.itemOf(d, id, model.KBRoleEditor), nil
}

// Sync 手动同步（编辑者+，FR-03）：仅 git 类型；增量摄取，比对 last_commit。
func (s *DocumentService) Sync(ctx context.Context, actorID, kbID, docID int64, ip string) error {
	d, err := s.getOwned(ctx, kbID, docID)
	if err != nil {
		return err
	}
	if d.Type != model.DocTypeGit {
		return NewServiceError(CodeValidation, "仅 Git 类型文档支持同步")
	}
	if d.Status == model.DocStatusProcessing {
		return NewServiceError(CodeValidation, "文档处理中，无需同步")
	}
	return s.enqueueNewTask(ctx, &actorID, d, model.TaskTypeSync, ip)
}

// ---- M14 Git 自动同步（FR-03 增强）：定时拉取 + webhook 双通道 ----

// RotateWebhookSecret 生成/轮换 webhook 验签 token（编辑者+）：32 字节随机 → hex(64)，
// AES-GCM 加密落库；明文仅本次响应返回（与初始密码同一展示语义）。
// 已有运行中任务不影响轮换（token 在下次 webhook 才被比对）。
func (s *DocumentService) RotateWebhookSecret(ctx context.Context, actorID, kbID, docID int64, ip string) (string, error) {
	d, err := s.getOwned(ctx, kbID, docID)
	if err != nil {
		return "", err
	}
	if d.Type != model.DocTypeGit {
		return "", NewServiceError(CodeValidation, "仅 Git 类型文档支持 webhook")
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("生成 webhook secret: %w", err)
	}
	plain := hex.EncodeToString(raw)
	enc, err := s.cipher.Encrypt([]byte(plain))
	if err != nil {
		return "", fmt.Errorf("加密 webhook secret: %w", err)
	}
	if err := s.docs.UpdateDocumentColumns(ctx, d.ID, map[string]any{
		"webhook_secret": enc, "updated_at": s.now(),
	}); err != nil {
		return "", err
	}
	s.audit.Record(ctx, &actorID, "document.webhook_rotate", "document", &d.ID,
		map[string]any{"has_webhook": true}, ip)
	return plain, nil
}

// HandleWebhook Git 平台 push 事件入口（公开端点 + token 校验）：
// X-Woodpecker-Token 与加密落库的 secret 常量时间比对；通过即入队增量 sync
// （审计 actor=NULL=系统）。未配置 webhook 与文档不存在统一 404（不泄露）。
func (s *DocumentService) HandleWebhook(ctx context.Context, kbID, docID int64, token, ip string) error {
	d, err := s.getOwned(ctx, kbID, docID)
	if err != nil {
		return err
	}
	if d.Type != model.DocTypeGit || len(d.WebhookSecret) == 0 {
		return NewServiceError(CodeNotFound, "文档不存在")
	}
	plain, err := s.cipher.Decrypt(d.WebhookSecret)
	if err != nil {
		return fmt.Errorf("解密 webhook secret: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(token)), plain) != 1 {
		return NewServiceError(CodeDocWebhookAuth, "webhook token 无效")
	}
	if d.Status == model.DocStatusProcessing {
		return NewServiceError(CodeDocTaskRunning, "文档处理中，无需同步")
	}
	return s.enqueueNewTask(ctx, nil, d, model.TaskTypeSync, ip)
}

// AutoSyncAll 定时同步扫描入口（worker 周期调用）：遍历 auto_sync 的 git 文档，
// 逐个幂等入队增量 sync；有运行中任务的跳过（计数返回，单个失败不中断整批）。
func (s *DocumentService) AutoSyncAll(ctx context.Context) (enqueued, skipped int) {
	if s.autoSyncEnabled != nil && !s.autoSyncEnabled(ctx) {
		slog.Info("auto_sync 功能开关已关闭，跳过本轮 Git 定时同步")
		return 0, 0
	}
	docs, err := s.docs.ListAutoSyncDocs(ctx)
	if err != nil {
		slog.Error("定时同步扫描失败", "err", err)
		return 0, 0
	}
	for i := range docs {
		d := &docs[i]
		running, err := s.docs.HasRunningTask(ctx, d.ID)
		if err != nil {
			slog.Warn("定时同步跳过（查询运行中任务失败）", "doc_id", d.ID, "err", err)
			skipped++
			continue
		}
		if running {
			skipped++
			continue
		}
		if err := s.enqueueNewTask(ctx, nil, d, model.TaskTypeSync, ""); err != nil {
			// 409（并发下他人先入队）与临时错误均不中断整批，下个周期自然重试
			slog.Warn("定时同步入队失败", "doc_id", d.ID, "err", err)
			skipped++
			continue
		}
		enqueued++
	}
	return enqueued, skipped
}
