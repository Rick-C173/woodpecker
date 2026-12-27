package repo

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"woodpecker/internal/model"
)

// ConversationRow 会话列表行（含消息数与最近时间）。
type ConversationRow struct {
	ID           int64
	KBID         int64
	UserID       int64
	Title        *string
	MessageCount int64
	UpdatedAt    time.Time
}

// RecentConversationRow 跨库最近会话行（含知识库名称）。
type RecentConversationRow struct {
	ID           int64
	KBID         int64
	KBName       string
	Title        *string
	MessageCount int64
	UpdatedAt    time.Time
}

// CitationRow 引用行（消息历史内嵌）。
type CitationRow struct {
	ID          int64
	MessageID   int64
	DocumentID  int64
	Seq         int
	SourceIndex int
	ChunkID     int64
	FilePath    *string
	LineStart   *int
	LineEnd     *int
	HeadingPath *string
	SourceURL   *string
	Snippet     *string
}

// MessageRow 消息行（含引用）。
type MessageRow struct {
	ID               int64
	ConversationID   int64
	Role             int16
	Content          string
	Interrupted      bool
	Continuing       bool
	ContinuingAt     *time.Time
	PromptTokens     *int
	CompletionTokens *int
	ModelEntryID     *int64
	CreatedAt        time.Time
	Citations        []CitationRow
	Feedback         *FeedbackRow
}

// FeedbackRow 反馈行。
type FeedbackRow struct {
	MessageID int64
	UserID    int64
	Reason    int16
	Comment   *string
	CreatedAt time.Time
}

// ConversationRepo 会话/消息/引用/反馈存储。
type ConversationRepo struct{ db *gorm.DB }

func NewConversationRepo(db *gorm.DB) *ConversationRepo { return &ConversationRepo{db: db} }

func (r *ConversationRepo) dbx(ctx context.Context) *gorm.DB { return r.db.WithContext(ctx) }

// ---- conversations ----

func (r *ConversationRepo) CreateConversation(ctx context.Context, c *model.Conversation) error {
	return r.dbx(ctx).Create(c).Error
}

func (r *ConversationRepo) SaveConversation(ctx context.Context, c *model.Conversation) error {
	return r.dbx(ctx).Save(c).Error
}

// GetConversationByID 未找到返回 ErrNotFound。
func (r *ConversationRepo) GetConversationByID(ctx context.Context, id int64) (*model.Conversation, error) {
	var c model.Conversation
	if err := r.dbx(ctx).First(&c, id).Error; err != nil {
		return nil, mapNotFound(err)
	}
	return &c, nil
}

// ListMine 我的会话列表（按知识库，最近更新倒序；标题缺省取首条提问摘要）。
func (r *ConversationRepo) ListMine(ctx context.Context, kbID, userID int64) ([]ConversationRow, error) {
	var rows []ConversationRow
	err := r.dbx(ctx).Raw(`
		SELECT c.id, c.kb_id, c.user_id, c.title, c.updated_at,
		       (SELECT COUNT(*) FROM messages m WHERE m.conversation_id = c.id) AS message_count
		FROM conversations c
		WHERE c.kb_id = ? AND c.user_id = ?
		ORDER BY c.updated_at DESC`, kbID, userID).Scan(&rows).Error
	return rows, err
}

// ListRecentByUser 我的跨库最近会话（仅自己）。
// 非管理员仅返回仍可访问的库（成员，或全员可见库）；管理员不过滤（可访问任意库）。
func (r *ConversationRepo) ListRecentByUser(ctx context.Context, userID int64, limit int, isAdmin bool) ([]RecentConversationRow, error) {
	sql := `
		SELECT c.id, c.kb_id, kb.name AS kb_name, c.title, c.updated_at,
		       (SELECT COUNT(*) FROM messages m WHERE m.conversation_id = c.id) AS message_count
		FROM conversations c
		JOIN knowledge_bases kb ON kb.id = c.kb_id
		WHERE c.user_id = ?`
	args := []any{userID}
	if !isAdmin {
		sql += ` AND (kb.visibility = ? OR EXISTS (
			SELECT 1 FROM kb_members km WHERE km.kb_id = c.kb_id AND km.user_id = ?
		) OR EXISTS (
			SELECT 1 FROM kb_group_roles gr
			JOIN group_members gm ON gm.group_id = gr.group_id
			WHERE gr.kb_id = c.kb_id AND gm.user_id = ?
		))`
		args = append(args, model.KBVisibilityOrg, userID, userID)
	}
	sql += ` ORDER BY c.updated_at DESC LIMIT ?`
	args = append(args, limit)

	var rows []RecentConversationRow
	err := r.dbx(ctx).Raw(sql, args...).Scan(&rows).Error
	return rows, err
}

// ConversationSearchRow 全局搜索会话行（P2）。
type ConversationSearchRow struct {
	ID     int64
	KBID   int64
	KBName string
	Title  *string
}

// SearchConversations 我的会话标题搜索（大小写不敏感，最近更新优先）；
// 权限与 ListRecentByUser 一致：非管理员仅返回仍可访问库中的自己的会话。
func (r *ConversationRepo) SearchConversations(ctx context.Context, userID int64, q string, limit int, isAdmin bool) ([]ConversationSearchRow, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return []ConversationSearchRow{}, nil
	}
	if limit < 1 || limit > 50 {
		limit = 10
	}
	sql := `
		SELECT c.id, c.kb_id, kb.name AS kb_name, c.title
		FROM conversations c
		JOIN knowledge_bases kb ON kb.id = c.kb_id
		WHERE c.user_id = ? AND LOWER(c.title) LIKE ?`
	args := []any{userID, "%" + strings.ToLower(q) + "%"}
	if !isAdmin {
		sql += ` AND (kb.visibility = ? OR EXISTS (
			SELECT 1 FROM kb_members km WHERE km.kb_id = c.kb_id AND km.user_id = ?
		) OR EXISTS (
			SELECT 1 FROM kb_group_roles gr
			JOIN group_members gm ON gm.group_id = gr.group_id
			WHERE gr.kb_id = c.kb_id AND gm.user_id = ?
		))`
		args = append(args, model.KBVisibilityOrg, userID, userID)
	}
	sql += ` ORDER BY c.updated_at DESC LIMIT ?`
	args = append(args, limit)
	rows := make([]ConversationSearchRow, 0, limit)
	err := r.dbx(ctx).Raw(sql, args...).Scan(&rows).Error
	return rows, err
}

// DeleteConversation 删除会话（messages/citations/feedbacks 外键级联）。
func (r *ConversationRepo) DeleteConversation(ctx context.Context, id int64) error {
	return r.dbx(ctx).Delete(&model.Conversation{}, id).Error
}

// ---- messages ----

func (r *ConversationRepo) CreateMessage(ctx context.Context, m *model.Message) error {
	return r.dbx(ctx).Create(m).Error
}

func (r *ConversationRepo) SaveMessage(ctx context.Context, m *model.Message) error {
	return r.dbx(ctx).Save(m).Error
}

// GetMessageByID 未找到返回 ErrNotFound。
func (r *ConversationRepo) GetMessageByID(ctx context.Context, id int64) (*model.Message, error) {
	var m model.Message
	if err := r.dbx(ctx).First(&m, id).Error; err != nil {
		return nil, mapNotFound(err)
	}
	return &m, nil
}

// ClaimMessageForContinuation 原子抢占「继续生成」资格（P2-A 幂等）：
// 仅当消息是 assistant、interrupted=true，且未在续写或占位已超过 timeoutMinutes 时成功。
// timeoutMinutes<=0 表示不允许抢占未超时的占位；成功时刷新 continuing_at。
func (r *ConversationRepo) ClaimMessageForContinuation(ctx context.Context, messageID int64, timeoutMinutes int) (bool, error) {
	q := r.dbx(ctx).Model(&model.Message{}).
		Where("id = ? AND role = ? AND interrupted = ?", messageID, model.MsgRoleAssistant, true)
	if timeoutMinutes > 0 {
		cutoff := time.Now().Add(-time.Duration(timeoutMinutes) * time.Minute)
		q = q.Where("(continuing = ? OR COALESCE(continuing_at, created_at) < ?)", false, cutoff)
	} else {
		q = q.Where("continuing = ?", false)
	}
	res := q.Updates(map[string]any{"continuing": true, "continuing_at": time.Now()})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// HeartbeatContinuation 刷新续写占位时间；只更新仍由当前请求持有的 continuing 行。
func (r *ConversationRepo) HeartbeatContinuation(ctx context.Context, messageID int64) error {
	return r.dbx(ctx).Model(&model.Message{}).
		Where("id = ? AND continuing = ?", messageID, true).
		Update("continuing_at", time.Now()).Error
}

// ReleaseContinuation 释放续写占位（失败/客户端断开后保持 interrupted=true，可再次续写）。
func (r *ConversationRepo) ReleaseContinuation(ctx context.Context, messageID int64) error {
	return r.dbx(ctx).Model(&model.Message{}).Where("id = ?", messageID).
		Updates(map[string]any{"continuing": false, "continuing_at": nil}).Error
}

// ReleaseStaleContinuations 复位超过 timeoutMinutes 未心跳的续写占位；
// timeoutMinutes<=0 关闭。返回复位条数，供 API 多实例周期清扫使用。
func (r *ConversationRepo) ReleaseStaleContinuations(ctx context.Context, timeoutMinutes int) (int64, error) {
	if timeoutMinutes <= 0 {
		return 0, nil
	}
	cutoff := time.Now().Add(-time.Duration(timeoutMinutes) * time.Minute)
	res := r.dbx(ctx).Model(&model.Message{}).
		Where("continuing = ? AND COALESCE(continuing_at, created_at) < ?", true, cutoff).
		Updates(map[string]any{"continuing": false, "continuing_at": nil})
	return res.RowsAffected, res.Error
}

// ListMessages 会话全部消息（按时间正序）。
func (r *ConversationRepo) ListMessages(ctx context.Context, conversationID int64) ([]MessageRow, error) {
	var msgs []model.Message
	if err := r.dbx(ctx).Where("conversation_id = ?", conversationID).Order("id").Find(&msgs).Error; err != nil {
		return nil, err
	}
	// 引用批量装配
	ids := make([]int64, 0, len(msgs))
	for _, m := range msgs {
		ids = append(ids, m.ID)
	}
	cites := map[int64][]CitationRow{}
	if len(ids) > 0 {
		var cs []model.MessageCitation
		if err := r.dbx(ctx).Where("message_id IN ?", ids).Order("seq").Find(&cs).Error; err != nil {
			return nil, err
		}
		for _, c := range cs {
			cites[c.MessageID] = append(cites[c.MessageID], CitationRow{
				ID: c.ID, MessageID: c.MessageID, DocumentID: c.DocumentID, Seq: c.Seq,
				SourceIndex: c.SourceIndex,
				ChunkID:     c.ChunkID, FilePath: c.FilePath, LineStart: c.LineStart, LineEnd: c.LineEnd,
				HeadingPath: c.HeadingPath, SourceURL: c.SourceURL, Snippet: c.Snippet,
			})
		}
	}
	rows := make([]MessageRow, 0, len(msgs))
	for _, m := range msgs {
		rows = append(rows, MessageRow{
			ID: m.ID, ConversationID: m.ConversationID, Role: m.Role, Content: m.Content,
			Interrupted: m.Interrupted, Continuing: m.Continuing, ContinuingAt: m.ContinuingAt,
			PromptTokens: m.PromptTokens, CompletionTokens: m.CompletionTokens,
			ModelEntryID: m.ModelEntryID, CreatedAt: m.CreatedAt, Citations: cites[m.ID],
		})
	}
	return rows, nil
}

// LastMessages 最近 N 条消息（正序返回，供多轮上下文）。
func (r *ConversationRepo) LastMessages(ctx context.Context, conversationID int64, n int) ([]model.Message, error) {
	var msgs []model.Message
	if err := r.dbx(ctx).Where("conversation_id = ?", conversationID).
		Order("id DESC").Limit(n).Find(&msgs).Error; err != nil {
		return nil, err
	}
	reverseMessages(msgs)
	return msgs, nil
}

// UserMessageBefore 目标消息（回答）之前最近的一条 user 消息（P1-2）：
// 严格 `id < beforeID`，绝不因目标回答不在最近 N 条内而误取后续提问。
func (r *ConversationRepo) UserMessageBefore(ctx context.Context, convID, beforeID int64) (*model.Message, error) {
	var m model.Message
	if err := r.dbx(ctx).
		Where("conversation_id = ? AND role = ? AND id < ?", convID, model.MsgRoleUser, beforeID).
		Order("id DESC").First(&m).Error; err != nil {
		return nil, mapNotFound(err)
	}
	return &m, nil
}

// LastMessagesBefore beforeID 之前（严格 id < beforeID）的最近 n 条消息（正序返回，P1-2）。
// 重生成/续写只使用目标回答之前的上下文，不把后续轮次混入提示词或查询改写。
func (r *ConversationRepo) LastMessagesBefore(ctx context.Context, conversationID, beforeID int64, n int) ([]model.Message, error) {
	var msgs []model.Message
	if err := r.dbx(ctx).Where("conversation_id = ? AND id < ?", conversationID, beforeID).
		Order("id DESC").Limit(n).Find(&msgs).Error; err != nil {
		return nil, err
	}
	reverseMessages(msgs)
	return msgs, nil
}

func reverseMessages(msgs []model.Message) {
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
}

// ClaimMessageForGeneration 统一的「生成/重生成/续写」消息级条件抢占（P2-9）：
// 事务内行锁校验 `continuing` 互斥（复用 continuing_at 超时清理），成功后 gen_version+1、
// 置 continuing=true 并刷新心跳时间；requireInterrupted=true（续写）时额外要求 interrupted=true。
// 返回本次持有代际的 genVersion，供心跳、释放与落库做版本 fencing。
func (r *ConversationRepo) ClaimMessageForGeneration(ctx context.Context, messageID int64, timeoutMinutes int, requireInterrupted bool) (version int64, claimed bool, err error) {
	var newVer int64
	err = r.dbx(ctx).Transaction(func(tx *gorm.DB) error {
		var m model.Message
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", messageID).Take(&m).Error; err != nil {
			if isNoRows(err) {
				return nil
			}
			return err
		}
		if m.Role != model.MsgRoleAssistant || (requireInterrupted && !m.Interrupted) {
			return nil
		}
		if m.Continuing {
			if timeoutMinutes <= 0 {
				return nil
			}
			base := m.CreatedAt
			if m.ContinuingAt != nil {
				base = *m.ContinuingAt
			}
			if time.Since(base) < time.Duration(timeoutMinutes)*time.Minute {
				return nil
			}
		}
		now := time.Now()
		newVer = m.GenVersion + 1
		res := tx.Model(&model.Message{}).Where("id = ?", messageID).Updates(map[string]any{
			"continuing": true, "continuing_at": now, "gen_version": newVer,
		})
		if res.Error != nil {
			return res.Error
		}
		claimed = res.RowsAffected == 1
		return nil
	})
	return newVer, claimed, err
}

// HeartbeatGeneration 按代际版本刷新生成占位心跳；旧版本请求不会续命新持有者（P2-9）。
func (r *ConversationRepo) HeartbeatGeneration(ctx context.Context, messageID, genVersion int64) error {
	return r.dbx(ctx).Model(&model.Message{}).
		Where("id = ? AND gen_version = ? AND continuing = ?", messageID, genVersion, true).
		Update("continuing_at", time.Now()).Error
}

// ReleaseGeneration 按代际版本释放占位（只释放自己持有的版本，不影响抢占者的新版本）。
func (r *ConversationRepo) ReleaseGeneration(ctx context.Context, messageID, genVersion int64) error {
	return r.dbx(ctx).Model(&model.Message{}).
		Where("id = ? AND gen_version = ? AND continuing = ?", messageID, genVersion, true).
		Updates(map[string]any{"continuing": false, "continuing_at": nil}).Error
}

// SaveGeneratedMessage 单事务保存生成结果（P2-10）：
//   - m.ID > 0（重生成/续写）：锁行校验 gen_version 仍为本次持有版本（genVersion>0 时）后，
//     同事务更新正文/状态/token 字段并清除占位、替换引用；clearFeedbacks=true（重生成）时同事务清理旧点踩（P3-4）；
//   - m.ID == 0（新回答）：同事务插入 assistant 消息与引用。
//
// 若返回 applied=false（占位已被新版本抢占或消息已删除），调用方不得把本次结果视为已落库或发 done。
func (r *ConversationRepo) SaveGeneratedMessage(ctx context.Context, m *model.Message, genVersion int64, cs []model.MessageCitation, clearFeedbacks bool) (bool, error) {
	applied := false
	err := r.dbx(ctx).Transaction(func(tx *gorm.DB) error {
		// model_entry_id 有 ON DELETE SET NULL 外键：管理员在生成期间删掉非默认条目时，SET NULL 只作用于已提交行，
		// 本事务若再写旧 ID 会撞 23503 丢掉整篇回答。先对条目行加 FOR KEY SHARE 锁（阻止并发 DELETE 至本事务提交），
		// 不存在则降级写 NULL 保住正文（SQLite 忽略锁子句）。
		if m.ModelEntryID != nil {
			var entries []model.ModelEntry
			if err := tx.Clauses(clause.Locking{Strength: "KEY SHARE"}).
				Select("id").Where("id = ?", *m.ModelEntryID).Limit(1).Find(&entries).Error; err != nil {
				return err
			}
			if len(entries) == 0 {
				m.ModelEntryID = nil
			}
		}
		if m.ID > 0 {
			var cur model.Message
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Select("id", "gen_version", "continuing").Where("id = ?", m.ID).Take(&cur).Error; err != nil {
				if isNoRows(err) {
					return nil
				}
				return err
			}
			if genVersion > 0 && (cur.GenVersion != genVersion || !cur.Continuing) {
				return nil // 已被新代际抢占/超时复位：拒绝迟到写入覆盖新答案
			}
			cols := map[string]any{
				"content":           m.Content,
				"interrupted":       m.Interrupted,
				"continuing":        false,
				"continuing_at":     nil,
				"prompt_tokens":     m.PromptTokens,
				"completion_tokens": m.CompletionTokens,
				"model_entry_id":    m.ModelEntryID,
				"prompt_version":    m.PromptVersion,
			}
			if err := tx.Model(&model.Message{}).Where("id = ?", m.ID).Updates(cols).Error; err != nil {
				return err
			}
			msgID := m.ID
			if err := replaceCitationsTx(tx, msgID, cs); err != nil {
				return err
			}
			if clearFeedbacks {
				if err := tx.Where("message_id = ?", msgID).Delete(&model.Feedback{}).Error; err != nil {
					return err
				}
			}
			applied = true
			return nil
		}
		if err := tx.Create(m).Error; err != nil {
			return err
		}
		for i := range cs {
			cs[i].MessageID = m.ID
		}
		if err := replaceCitationsTx(tx, m.ID, cs); err != nil {
			return err
		}
		applied = true
		return nil
	})
	return applied, err
}

// ---- citations ----

// replaceCitationsTx 事务内替换引用（供 ReplaceCitations 与 SaveGeneratedMessage 共用同一事务）。
func replaceCitationsTx(tx *gorm.DB, messageID int64, cs []model.MessageCitation) error {
	if err := tx.Where("message_id = ?", messageID).Delete(&model.MessageCitation{}).Error; err != nil {
		return err
	}
	if len(cs) == 0 {
		return nil
	}
	return tx.CreateInBatches(cs, 100).Error
}

// ReplaceCitations 整体替换某消息的引用（事务：先删后插）。
func (r *ConversationRepo) ReplaceCitations(ctx context.Context, messageID int64, cs []model.MessageCitation) error {
	return r.dbx(ctx).Transaction(func(tx *gorm.DB) error {
		return replaceCitationsTx(tx, messageID, cs)
	})
}

// ---- feedbacks ----

// UpsertFeedback 重复点踩覆盖前次（UNIQUE(message_id, user_id) ON CONFLICT 语义）。
func (r *ConversationRepo) UpsertFeedback(ctx context.Context, f *model.Feedback) error {
	return r.dbx(ctx).Exec(`INSERT INTO feedbacks (message_id, user_id, reason, comment, created_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (message_id, user_id)
		DO UPDATE SET reason = EXCLUDED.reason, comment = EXCLUDED.comment`,
		f.MessageID, f.UserID, f.Reason, f.Comment, f.CreatedAt).Error
}

// DeleteFeedback 撤销点踩；无记录返回 ErrNotFound。
func (r *ConversationRepo) DeleteFeedback(ctx context.Context, messageID, userID int64) error {
	res := r.dbx(ctx).Where("message_id = ? AND user_id = ?", messageID, userID).Delete(&model.Feedback{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// ListFeedbacksByUser 批量查询某用户在多条消息上的点踩（P3-4：消除会话详情逐条查询的 N+1）。
func (r *ConversationRepo) ListFeedbacksByUser(ctx context.Context, messageIDs []int64, userID int64) ([]FeedbackRow, error) {
	rows := make([]FeedbackRow, 0)
	if len(messageIDs) == 0 {
		return rows, nil
	}
	var fs []model.Feedback
	if err := r.dbx(ctx).Where("message_id IN ? AND user_id = ?", messageIDs, userID).Find(&fs).Error; err != nil {
		return nil, err
	}
	for _, f := range fs {
		rows = append(rows, FeedbackRow{
			MessageID: f.MessageID, UserID: f.UserID, Reason: f.Reason, Comment: f.Comment, CreatedAt: f.CreatedAt,
		})
	}
	return rows, nil
}

// GetFeedbackByUser 我的点踩（消息历史装配）。
func (r *ConversationRepo) GetFeedbackByUser(ctx context.Context, messageID, userID int64) (*FeedbackRow, error) {
	var f model.Feedback
	err := r.dbx(ctx).First(&f, "message_id = ? AND user_id = ?", messageID, userID).Error
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, err
	}
	return &FeedbackRow{MessageID: f.MessageID, UserID: f.UserID, Reason: f.Reason, Comment: f.Comment, CreatedAt: f.CreatedAt}, nil
}
