package repo

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"woodpecker/internal/model"
)

// KBRow 知识库列表/详情行：含当前用户角色与文档数。
type KBRow struct {
	ID          int64
	Name        string
	Description string
	Visibility  int16
	CreatedBy   int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DocCount    int64
	Role        int16 // 0=无成员行（管理员视角或全员可见访客）
	HasIcon     bool
	IconKey     string // 内置图标 key；空=未设置或上传图片
	IconColor   string // 内置图标颜色 #RRGGBB
}

// KBMemberRow 成员列表行（含登录名与昵称）。
type KBMemberRow struct {
	UserID      int64
	Username    string
	DisplayName string
	Role        int16
	CreatedAt   time.Time
}

type KBRepo struct{ db *gorm.DB }

func NewKBRepo(db *gorm.DB) *KBRepo { return &KBRepo{db: db} }

func (r *KBRepo) dbx(ctx context.Context) *gorm.DB { return r.db.WithContext(ctx) }

func (r *KBRepo) Create(ctx context.Context, kb *model.KnowledgeBase) error {
	return r.dbx(ctx).Create(kb).Error
}

func (r *KBRepo) Save(ctx context.Context, kb *model.KnowledgeBase) error {
	return r.dbx(ctx).Save(kb).Error
}

func (r *KBRepo) GetByID(ctx context.Context, id int64) (*model.KnowledgeBase, error) {
	var kb model.KnowledgeBase
	if err := r.dbx(ctx).First(&kb, id).Error; err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &kb, nil
}

func (r *KBRepo) GetByName(ctx context.Context, name string) (*model.KnowledgeBase, error) {
	var kb model.KnowledgeBase
	if err := r.dbx(ctx).Where("name = ?", name).First(&kb).Error; err != nil {
		if isNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &kb, nil
}

// HasIcon 知识库是否已设置自定义图标（详情接口填充 has_icon）。
func (r *KBRepo) HasIcon(ctx context.Context, kbID int64) (bool, error) {
	var ok bool
	err := r.dbx(ctx).Raw("SELECT EXISTS(SELECT 1 FROM kb_icons WHERE kb_id = ?)", kbID).Scan(&ok).Error
	return ok, err
}

// GetIconMeta 图标元信息：内置图标返回 key/color，上传图片 key 为空；未设置 exists=false。
func (r *KBRepo) GetIconMeta(ctx context.Context, kbID int64) (iconKey, color string, exists bool, err error) {
	var icon model.KBIcon
	err = r.dbx(ctx).Select("icon_key", "color").Where("kb_id = ?", kbID).First(&icon).Error
	if err != nil {
		if isNoRows(err) {
			return "", "", false, nil
		}
		return "", "", false, err
	}
	return icon.IconKey, icon.Color, true, nil
}

func (r *KBRepo) Delete(ctx context.Context, id int64) error {
	return r.dbx(ctx).Where("id = ?", id).Delete(&model.KnowledgeBase{}).Error
}

// GetRerankEntryID 知识库级重排模型覆盖（nil = 跟随全局默认）；库不存在 → ErrNotFound。
func (r *KBRepo) GetRerankEntryID(ctx context.Context, kbID int64) (*int64, error) {
	kb, err := r.GetByID(ctx, kbID)
	if err != nil {
		return nil, err
	}
	return kb.RerankEntryID, nil
}

// SetRerankEntryID 设置/清空知识库级重排模型覆盖；库不存在 → ErrNotFound。
func (r *KBRepo) SetRerankEntryID(ctx context.Context, kbID int64, entryID *int64) error {
	return r.setModelEntryID(ctx, kbID, "rerank_entry_id", entryID)
}

// GetEmbeddingEntryID 知识库级向量模型覆盖（nil = 跟随全局默认）；库不存在 → ErrNotFound。
func (r *KBRepo) GetEmbeddingEntryID(ctx context.Context, kbID int64) (*int64, error) {
	kb, err := r.GetByID(ctx, kbID)
	if err != nil {
		return nil, err
	}
	return kb.EmbeddingEntryID, nil
}

// SetEmbeddingEntryID 设置/清空知识库级向量模型覆盖；库不存在 → ErrNotFound。
func (r *KBRepo) SetEmbeddingEntryID(ctx context.Context, kbID int64, entryID *int64) error {
	return r.setModelEntryID(ctx, kbID, "embedding_entry_id", entryID)
}

func (r *KBRepo) setModelEntryID(ctx context.Context, kbID int64, column string, entryID *int64) error {
	var val any
	if entryID != nil {
		val = *entryID
	} else {
		val = gorm.Expr("NULL")
	}
	res := r.dbx(ctx).Model(&model.KnowledgeBase{}).Where("id = ?", kbID).
		Update(column, val)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *KBRepo) CountDocuments(ctx context.Context, kbID int64) (int64, error) {
	var n int64
	err := r.dbx(ctx).Table("documents").Where("kb_id = ?", kbID).Count(&n).Error
	return n, err
}

// GetVisibility 库可见性（FR-17）：KBAccess 中间件判定非成员访问用。
func (r *KBRepo) GetVisibility(ctx context.Context, kbID int64) (int16, error) {
	var vis int16
	err := r.dbx(ctx).Table("knowledge_bases").Select("visibility").Where("id = ?", kbID).Scan(&vis).Error
	if err != nil {
		return 0, err
	}
	if vis == 0 {
		return 0, ErrNotFound // Scan 未命中不报错，行不存在以 0 值判别
	}
	return vis, nil
}

// ListForUser 我可见的库（FR-02 列表页 + FR-17）：成员库 ∪ 全员可见库，附角色与文档数。
// role=0 表示无成员行（仅全员可见访客），由 service 层映射为 my_role=org。
func (r *KBRepo) ListForUser(ctx context.Context, userID int64) ([]KBRow, error) {
	const q = `
SELECT kb.id, kb.name, COALESCE(kb.description, '') AS description, kb.visibility, kb.created_by,
       kb.created_at, kb.updated_at, COALESCE(m.role, 0) AS role,
       EXISTS(SELECT 1 FROM kb_icons i WHERE i.kb_id = kb.id) AS has_icon,
       COALESCE((SELECT icon_key FROM kb_icons i WHERE i.kb_id = kb.id), '') AS icon_key,
       COALESCE((SELECT color FROM kb_icons i WHERE i.kb_id = kb.id), '') AS icon_color,
       (SELECT COUNT(*) FROM documents d WHERE d.kb_id = kb.id) AS doc_count
FROM knowledge_bases kb
LEFT JOIN kb_members m ON m.kb_id = kb.id AND m.user_id = ?
WHERE m.id IS NOT NULL OR kb.visibility = 2 OR EXISTS (
    SELECT 1 FROM kb_group_roles gr
    JOIN group_members gm ON gm.group_id = gr.group_id
    WHERE gr.kb_id = kb.id AND gm.user_id = ?
)
ORDER BY kb.updated_at DESC, kb.id DESC`
	var rows []KBRow
	if err := r.dbx(ctx).Raw(q, userID, userID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	// 列表角色必须与详情/中间件的 effectiveRole 一致（直接 ∪ 组取最高）。
	// 上面的主查询只取直接成员行；组授权角色单独批量取出后在内存合并，避免方言相关的 LEAST/MIN 差异。
	var grants []struct {
		KBID int64 `gorm:"column:kb_id"`
		Role int16 `gorm:"column:role"`
	}
	if err := r.dbx(ctx).Raw(`
		SELECT gr.kb_id, MIN(gr.role) AS role
		FROM kb_group_roles gr
		JOIN group_members gm ON gm.group_id = gr.group_id
		WHERE gm.user_id = ?
		GROUP BY gr.kb_id`, userID).Scan(&grants).Error; err != nil {
		return nil, err
	}
	groupRole := make(map[int64]int16, len(grants))
	for _, g := range grants {
		groupRole[g.KBID] = g.Role
	}
	for i := range rows {
		if gr, ok := groupRole[rows[i].ID]; ok && gr > 0 && (rows[i].Role == 0 || gr < rows[i].Role) {
			rows[i].Role = gr
		}
	}
	return rows, nil
}

// ListAll 管理员视角：全部知识库（role=0 表示无库内角色）。
func (r *KBRepo) ListAll(ctx context.Context) ([]KBRow, error) {
	const q = `
SELECT kb.id, kb.name, COALESCE(kb.description, '') AS description, kb.visibility, kb.created_by,
       kb.created_at, kb.updated_at, 0 AS role,
       EXISTS(SELECT 1 FROM kb_icons i WHERE i.kb_id = kb.id) AS has_icon,
       COALESCE((SELECT icon_key FROM kb_icons i WHERE i.kb_id = kb.id), '') AS icon_key,
       COALESCE((SELECT color FROM kb_icons i WHERE i.kb_id = kb.id), '') AS icon_color,
       (SELECT COUNT(*) FROM documents d WHERE d.kb_id = kb.id) AS doc_count
FROM knowledge_bases kb
ORDER BY kb.updated_at DESC, kb.id DESC`
	var rows []KBRow
	err := r.dbx(ctx).Raw(q).Scan(&rows).Error
	return rows, err
}

// GetMemberRole 指定用户在库内直接角色；非成员返回 ErrNotFound。
// 注意：成员资格判定请用 GroupRepo.GetEffectiveRole（FR-18：直接 ∪ 组取最高）。
func (r *KBRepo) GetMemberRole(ctx context.Context, kbID, userID int64) (int16, error) {
	var m model.KBMember
	if err := r.dbx(ctx).Where("kb_id = ? AND user_id = ?", kbID, userID).First(&m).Error; err != nil {
		if isNoRows(err) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	return m.Role, nil
}

// GetEffectiveRole 库内有效角色（FR-18）：
// 直接授权(kb_members) 与组授权(kb_group_roles ∩ group_members) 的最高者（数值越小权限越高）；
// 无任何角色 → ErrNotFound。实时查询，组员/授权变化即时生效。
func (r *KBRepo) GetEffectiveRole(ctx context.Context, kbID, userID int64) (int16, error) {
	least := "LEAST"
	if isSQLiteDB(r.db) {
		least = "MIN" // SQLite 无 LEAST，MIN(a,b) 为标量函数
	}
	q := `
SELECT ` + least + `(
  COALESCE((SELECT role FROM kb_members WHERE kb_id = ? AND user_id = ?), 99),
  COALESCE((SELECT MIN(r.role) FROM kb_group_roles r
            JOIN group_members m ON m.group_id = r.group_id
            WHERE r.kb_id = ? AND m.user_id = ?), 99)
) AS effective`
	var eff int16
	if err := r.dbx(ctx).Raw(q, kbID, userID, kbID, userID).Scan(&eff).Error; err != nil {
		return 0, err
	}
	if eff == 0 || eff >= 99 {
		return 0, ErrNotFound
	}
	return eff, nil
}

func (r *KBRepo) ListMembers(ctx context.Context, kbID int64) ([]KBMemberRow, error) {
	const q = `
	SELECT m.user_id, u.username, u.display_name, m.role, m.created_at
	FROM kb_members m
	JOIN users u ON u.id = m.user_id
	WHERE m.kb_id = ?
	ORDER BY m.role ASC, u.username ASC`
	var rows []KBMemberRow
	err := r.dbx(ctx).Raw(q, kbID).Scan(&rows).Error
	return rows, err
}

// UpsertMember 添加成员或更新角色（kb_id+user_id 唯一）。
func (r *KBRepo) UpsertMember(ctx context.Context, m *model.KBMember) error {
	return r.dbx(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "kb_id"}, {Name: "user_id"}},
		DoUpdates: clause.Assignments(map[string]any{"role": m.Role}),
	}).Create(m).Error
}

func (r *KBRepo) DeleteMember(ctx context.Context, kbID, userID int64) error {
	return r.dbx(ctx).Where("kb_id = ? AND user_id = ?", kbID, userID).Delete(&model.KBMember{}).Error
}

func (r *KBRepo) UserExists(ctx context.Context, userID int64) (bool, error) {
	var ok bool
	err := r.dbx(ctx).Raw("SELECT EXISTS(SELECT 1 FROM users WHERE id = ?)", userID).Scan(&ok).Error
	return ok, err
}
