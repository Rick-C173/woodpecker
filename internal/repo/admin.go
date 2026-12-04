package repo

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"woodpecker/internal/model"
)

// AuditQuery 审计日志筛选（FR-15）。
type AuditQuery struct {
	UserID     int64  // 0=不过滤
	Action     string // 空=不过滤
	ObjectType string // 空=不过滤
	From       *time.Time
	To         *time.Time
	Page       int
	PerPage    int
	// ActionPrefixes 非空时只返回 action 以任一前缀开头的记录（平台管理员业务审计范围）。
	ActionPrefixes []string
	// ExcludeActions 精确排除的动作（系统/安全审计对平台管理员不可见）。
	ExcludeActions []string
}

// AuditRow 审计日志行（含操作人用户名）。
type AuditRow struct {
	// 日志 ID
	ID int64 `json:"id"`
	// 操作人 ID（匿名/系统动作为 null）
	UserID *int64 `json:"user_id"`
	// 操作人用户名（已删除用户为 null）
	Username *string `json:"username"`
	// 动作（枚举见数据库设计 §5，如 user.create、kb.delete、document.git_add、setting.update、kb.access.denied_admin_bypass 等）
	Action string `json:"action"`
	// 对象类型
	ObjectType string `json:"object_type"`
	// 对象 ID（无对象为 null）
	ObjectID *int64 `json:"object_id"`
	// 动作附加信息（JSON 对象，如 repo_url、变更字段）
	Detail map[string]any `json:"detail"`
	// 操作来源 IP
	IP string `json:"ip"`
	// 发生时间 RFC3339 UTC
	CreatedAt time.Time `json:"created_at"`
}

// List 审计日志查询（新→旧，筛选分页）。
func (r *AuditRepo) List(ctx context.Context, q AuditQuery) ([]AuditRow, int64, error) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PerPage < 1 || q.PerPage > 100 {
		q.PerPage = 20
	}
	tx := r.db.WithContext(ctx).Model(&model.AuditLog{})
	if q.UserID > 0 {
		tx = tx.Where("user_id = ?", q.UserID)
	}
	if q.Action != "" {
		tx = tx.Where("action = ?", q.Action)
	}
	if q.ObjectType != "" {
		tx = tx.Where("object_type = ?", q.ObjectType)
	}
	if len(q.ActionPrefixes) > 0 {
		// LIKE 前缀匹配（PG/SQLite 通用）；action 均为小写点分隔标识。
		conds := make([]string, 0, len(q.ActionPrefixes))
		args := make([]any, 0, len(q.ActionPrefixes))
		for _, p := range q.ActionPrefixes {
			conds = append(conds, "action LIKE ?")
			args = append(args, p+"%")
		}
		tx = tx.Where("("+strings.Join(conds, " OR ")+")", args...)
	}
	if len(q.ExcludeActions) > 0 {
		tx = tx.Where("action NOT IN ?", q.ExcludeActions)
	}
	if q.From != nil {
		tx = tx.Where("created_at >= ?", *q.From)
	}
	if q.To != nil {
		tx = tx.Where("created_at < ?", *q.To)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var logs []model.AuditLog
	if err := tx.
		Order("created_at DESC, id DESC").
		Limit(q.PerPage).Offset((q.Page - 1) * q.PerPage).
		Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	// 批量取操作人用户名
	ids := make([]int64, 0, len(logs))
	for _, a := range logs {
		if a.UserID != nil {
			ids = append(ids, *a.UserID)
		}
	}
	names := map[int64]string{}
	if len(ids) > 0 {
		var users []model.User
		if err := r.db.WithContext(ctx).Select("id, username").Where("id IN ?", ids).Find(&users).Error; err != nil {
			return nil, 0, err
		}
		for _, u := range users {
			names[u.ID] = u.Username
		}
	}
	rows := make([]AuditRow, 0, len(logs))
	for _, a := range logs {
		row := AuditRow{
			ID: a.ID, UserID: a.UserID, Action: a.Action, ObjectType: a.ObjectType,
			ObjectID: a.ObjectID, IP: a.IP, CreatedAt: a.CreatedAt,
		}
		if a.UserID != nil {
			if name, ok := names[*a.UserID]; ok {
				row.Username = &name
			}
		}
		if len(a.Detail) > 0 {
			var d map[string]any
			if err := json.Unmarshal(a.Detail, &d); err == nil {
				row.Detail = d
			}
		}
		rows = append(rows, row)
	}
	return rows, total, nil
}

// Set 写入设置（Upsert：键存在则更新值与更新人）。
func (r *SettingRepo) Set(ctx context.Context, key string, value []byte, updatedBy int64) error {
	now := time.Now()
	if isSQLiteDB(r.db) {
		return r.db.WithContext(ctx).Exec(`INSERT INTO settings (key, value, updated_at, updated_by)
			VALUES (?, ?, ?, ?)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = EXCLUDED.updated_at, updated_by = EXCLUDED.updated_by`,
			key, string(value), now, updatedBy).Error
	}
	return r.db.WithContext(ctx).Exec(`INSERT INTO settings (key, value, updated_at, updated_by)
		VALUES (?, ?::jsonb, ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = EXCLUDED.updated_at, updated_by = EXCLUDED.updated_by`,
		key, string(value), now, updatedBy).Error
}

// FeedbackQuery 管理端反馈筛选（FR-14）。
type FeedbackQuery struct {
	KBID    int64 // 0=不过滤
	Reason  int16 // 0=不过滤
	From    *time.Time
	To      *time.Time
	Page    int
	PerPage int
}

// FeedbackAdminRow 管理端反馈行（含反馈人与所属库）。
type FeedbackAdminRow struct {
	// 反馈 ID
	ID int64 `json:"id"`
	// 被点踩的回答消息 ID
	MessageID int64 `json:"message_id"`
	// 所属会话 ID
	ConvID int64 `json:"conversation_id"`
	// 所属知识库 ID
	KBID int64 `json:"kb_id"`
	// 原因 1-4：1 答案不相关 / 2 引用错误 / 3 内容过时 / 4 其他
	Reason int16 `json:"reason"`
	// 补充说明
	Comment *string `json:"comment"`
	// 反馈人用户名
	Username string `json:"username"`
	// 被点踩回答内容（截断摘要）
	MessageText string `json:"message_text"`
	// 反馈时间 RFC3339 UTC
	CreatedAt time.Time `json:"created_at"`
}

// FeedbackReasonCount 点踩原因分布行（G5 反馈统计）。
type FeedbackReasonCount struct {
	// 原因 1-4：1 答案不相关 / 2 引用错误 / 3 内容过时 / 4 其他
	Reason int16 `json:"reason"`
	// 该原因的点踩条数
	Count int64 `json:"count"`
}

// FeedbackKBCount 按知识库聚合的点踩行（G5 反馈统计，按条数降序 Top-N）。
type FeedbackKBCount struct {
	// 知识库 ID
	KBID int64 `json:"kb_id"`
	// 知识库名称
	KBName string `json:"kb_name"`
	// 该库的点踩条数
	Count int64 `json:"count"`
}

// FeedbackStats 点踩反馈统计（G5，md/功能缺口实施方案.md §2）。
type FeedbackStats struct {
	// 点踩总条数
	Total int64 `json:"total"`
	// 近 7 天点踩条数
	Last7Days int64 `json:"last_7_days"`
	// 近 30 天点踩条数
	Last30Days int64 `json:"last_30_days"`
	// 原因分布（reason 1-4 全量，无反馈的原因 count=0）
	ByReason []FeedbackReasonCount `json:"by_reason"`
	// 按知识库聚合 Top-10（条数降序；无反馈的库不出现在列表中）
	ByKB []FeedbackKBCount `json:"by_kb"`
}

// FeedbackStats 聚合点踩反馈（G5）：总量/近 7/30 天 + 原因分布 + 按库 Top-10。
func (r *ConversationRepo) FeedbackStats(ctx context.Context) (*FeedbackStats, error) {
	// 单条聚合：total / 近 7 天 / 近 30 天——平铺结构体承接（FeedbackStats 含 slice 字段，
	// 直接 Scan 会被 GORM 当关联关系解析而报错）。
	// 用 SUM(CASE) 而非 PG 专属的 COUNT(*) FILTER + interval，保证 SQLite 测试库可执行。
	now := time.Now()
	var agg struct {
		Total      int64 `gorm:"column:total"`
		Last7Days  int64 `gorm:"column:last_7_days"`
		Last30Days int64 `gorm:"column:last_30_days"`
	}
	if err := r.dbx(ctx).Raw(`SELECT COUNT(*) AS total,
			COALESCE(SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END), 0) AS last_7_days,
			COALESCE(SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END), 0) AS last_30_days
		FROM feedbacks`, now.AddDate(0, 0, -7), now.AddDate(0, 0, -30)).Scan(&agg).Error; err != nil {
		return nil, err
	}
	st := &FeedbackStats{
		Total: agg.Total, Last7Days: agg.Last7Days, Last30Days: agg.Last30Days,
		ByReason: make([]FeedbackReasonCount, 0, 4), ByKB: []FeedbackKBCount{},
	}
	if err := r.dbx(ctx).Raw(`SELECT reason, COUNT(*) AS count
		FROM feedbacks GROUP BY reason ORDER BY reason`).Scan(&st.ByReason).Error; err != nil {
		return nil, err
	}
	// 原因 1-4 补零（前端展示恒定四档）
	seen := map[int16]bool{}
	for _, rc := range st.ByReason {
		seen[rc.Reason] = true
	}
	full := make([]FeedbackReasonCount, 0, 4)
	for r16 := int16(1); r16 <= 4; r16++ {
		if seen[r16] {
			for _, rc := range st.ByReason {
				if rc.Reason == r16 {
					full = append(full, rc)
				}
			}
		} else {
			full = append(full, FeedbackReasonCount{Reason: r16, Count: 0})
		}
	}
	st.ByReason = full
	if err := r.dbx(ctx).Raw(`SELECT c.kb_id, k.name AS kb_name, COUNT(*) AS count
		FROM feedbacks f
		JOIN messages m ON m.id = f.message_id
		JOIN conversations c ON c.id = m.conversation_id
		JOIN knowledge_bases k ON k.id = c.kb_id
		GROUP BY c.kb_id, k.name ORDER BY count DESC, c.kb_id LIMIT 10`).Scan(&st.ByKB).Error; err != nil {
		return nil, err
	}
	return st, nil
}

// ListFeedbacks 反馈列表（联 messages/conversations/users；新→旧）。
func (r *ConversationRepo) ListFeedbacks(ctx context.Context, q FeedbackQuery) ([]FeedbackAdminRow, int64, error) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PerPage < 1 || q.PerPage > 100 {
		q.PerPage = 20
	}
	base := `FROM feedbacks f
		JOIN messages m ON m.id = f.message_id
		JOIN conversations c ON c.id = m.conversation_id
		JOIN users u ON u.id = f.user_id
		WHERE 1=1`
	var args []any
	if q.KBID > 0 {
		base += " AND c.kb_id = ?"
		args = append(args, q.KBID)
	}
	if q.Reason > 0 {
		base += " AND f.reason = ?"
		args = append(args, q.Reason)
	}
	if q.From != nil {
		base += " AND f.created_at >= ?"
		args = append(args, *q.From)
	}
	if q.To != nil {
		base += " AND f.created_at < ?"
		args = append(args, *q.To)
	}
	var total int64
	if err := r.dbx(ctx).Raw("SELECT COUNT(*) "+base, args...).Scan(&total).Error; err != nil {
		return nil, 0, err
	}
	sql := `SELECT f.id, f.message_id, m.conversation_id, c.kb_id, f.reason, f.comment, u.username, m.content AS message_text, f.created_at
		` + base + ` ORDER BY f.created_at DESC, f.id DESC LIMIT ? OFFSET ?`
	args = append(args, q.PerPage, (q.Page-1)*q.PerPage)
	rows := make([]FeedbackAdminRow, 0, q.PerPage)
	err := r.dbx(ctx).Raw(sql, args...).Scan(&rows).Error
	return rows, total, err
}
