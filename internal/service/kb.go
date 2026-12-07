package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"woodpecker/internal/blobstore"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// 知识库字段上限（PRD FR-02）。
const (
	maxKBNameLen = 50
	maxKBDescLen = 500
)

// KBRepo 知识库存储接口（实现在 internal/repo）。
type KBRepo interface {
	Create(ctx context.Context, kb *model.KnowledgeBase) error
	Save(ctx context.Context, kb *model.KnowledgeBase) error
	GetByID(ctx context.Context, id int64) (*model.KnowledgeBase, error)
	GetByName(ctx context.Context, name string) (*model.KnowledgeBase, error)
	// HasIcon 是否已设置自定义图标（列表查询已带 has_icon；详情单独查询）
	HasIcon(ctx context.Context, kbID int64) (bool, error)
	// GetIconMeta 图标元信息（内置 key/color；上传图 key 为空）
	GetIconMeta(ctx context.Context, kbID int64) (iconKey, color string, exists bool, err error)
	Delete(ctx context.Context, id int64) error
	CountDocuments(ctx context.Context, kbID int64) (int64, error)
	ListForUser(ctx context.Context, userID int64) ([]repo.KBRow, error)
	ListAll(ctx context.Context) ([]repo.KBRow, error)
	GetMemberRole(ctx context.Context, kbID, userID int64) (int16, error)
	// GetEffectiveRole 有效角色（FR-18）：直接授权与组授权取最高；成员资格判定用
	GetEffectiveRole(ctx context.Context, kbID, userID int64) (int16, error)
	ListMembers(ctx context.Context, kbID int64) ([]repo.KBMemberRow, error)
	UpsertMember(ctx context.Context, m *model.KBMember) error
	DeleteMember(ctx context.Context, kbID, userID int64) error
	UserExists(ctx context.Context, userID int64) (bool, error)
}

// KBItem 知识库列表/详情响应。
type KBItem struct {
	ID            int64       `json:"id"`             // 知识库 ID
	Name          string      `json:"name"`           // 名称（同账号内唯一，≤50 字符）
	Description   string      `json:"description"`    // 描述
	DocumentCount int64       `json:"document_count"` // 库内文档总数
	MyRole        string      `json:"my_role"`        // 请求者在库内的角色：owner=管理者 editor=编辑者 member=成员 org=全员可见只读访客 admin=管理员
	Visibility    int16       `json:"visibility"`     // 可见性：1=私有 2=全员可见（FR-17）
	CreatedBy     int64       `json:"created_by"`     // 创建人用户 ID
	HasIcon       bool        `json:"has_icon"`       // 是否已上传自定义图标（无则前端回退首字母）
	Icon          *KBIconInfo `json:"icon,omitempty"` // 图标类型与内置图标参数
	CreatedAt     string      `json:"created_at"`     // 创建时间 RFC3339 UTC
	UpdatedAt     string      `json:"updated_at"`     // 最近更新时间 RFC3339 UTC
}

// KBMemberItem 成员列表响应。
type KBMemberItem struct {
	UserID      int64  `json:"user_id"`      // 用户 ID
	Username    string `json:"username"`     // 登录名
	DisplayName string `json:"display_name"` // 昵称（空=未设置，前端回退登录名）
	Role        string `json:"role"`         // 角色：owner|editor|member（R6）
	CreatedAt   string `json:"created_at"`   // 加入时间 RFC3339 UTC
}

// KBService 知识库与成员权限（PRD FR-02 / R6）。
// 库管理操作（建/改/删、成员授权）仅管理员；库内读写权限由中间件按角色把关。
type KBService struct {
	kbs   KBRepo
	audit *AuditService
	now   func() time.Time
	docs  DocRepo
	blobs blobstore.Store
}

func NewKBService(kbs KBRepo, audit *AuditService) *KBService {
	return &KBService{kbs: kbs, audit: audit, now: time.Now}
}

// SetDocumentCleanup 注入文档仓储与上传暂存存储，删库后清理各文档的 Blob 前缀。
// nil 时保持最小测试装配行为；生产组合根必须注入。
func (s *KBService) SetDocumentCleanup(docs DocRepo, blobs blobstore.Store) {
	s.docs, s.blobs = docs, blobs
}

// SetClock 注入时钟（测试用）。
func (s *KBService) SetClock(now func() time.Time) { s.now = now }

func (s *KBService) toItem(row repo.KBRow, role string) KBItem {
	item := KBItem{
		ID:            row.ID,
		Name:          row.Name,
		Description:   row.Description,
		DocumentCount: row.DocCount,
		MyRole:        role,
		Visibility:    row.Visibility,
		CreatedBy:     row.CreatedBy,
		HasIcon:       row.HasIcon,
		CreatedAt:     row.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:     row.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if row.HasIcon {
		if row.IconKey != "" {
			item.Icon = &KBIconInfo{Kind: "builtin", Key: row.IconKey, Color: row.IconColor}
		} else {
			item.Icon = &KBIconInfo{Kind: "upload"}
		}
	}
	return item
}

// myRoleName 列表行 → 对外角色名（FR-17）：0=无成员行（org 访客或管理员）。
func myRoleName(role int16, isAdmin bool) string {
	if isAdmin {
		return "admin"
	}
	if role == 0 {
		return "org"
	}
	return model.KBRoleName(role)
}

// List 我可见的库：管理员=全部（my_role=admin），普通用户=成员库 ∪ 全员可见库（org 访客 my_role=org）。
func (s *KBService) List(ctx context.Context, userID int64, isAdmin bool) ([]KBItem, error) {
	var (
		rows []repo.KBRow
		err  error
	)
	if isAdmin {
		rows, err = s.kbs.ListAll(ctx)
	} else {
		rows, err = s.kbs.ListForUser(ctx, userID)
	}
	if err != nil {
		return nil, err
	}
	items := make([]KBItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, s.toItem(row, myRoleName(row.Role, isAdmin)))
	}
	return items, nil
}

// Get 库详情（访问资格由中间件先行校验；此处再次校验以防越权调用）。
func (s *KBService) Get(ctx context.Context, kbID, userID int64, isAdmin bool) (*KBItem, error) {
	kb, err := s.kbs.GetByID(ctx, kbID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "知识库不存在")
		}
		return nil, err
	}
	role := "admin"
	if !isAdmin {
		// FR-18：成员资格按有效角色（直接 ∪ 组）判定；org 访客 fallback 同前
		r, err := s.kbs.GetEffectiveRole(ctx, kbID, userID)
		if err != nil {
			if errors.Is(err, repo.ErrNotFound) {
				// 非成员：全员可见库放行（org 只读访客）；私有库 404（不可见原则）
				if kb.Visibility == model.KBVisibilityOrg {
					role = "org"
				} else {
					return nil, NewServiceError(CodeNotFound, "知识库不存在")
				}
			} else {
				return nil, err
			}
		} else {
			role = model.KBRoleName(r)
		}
	}
	docCount, err := s.kbs.CountDocuments(ctx, kbID)
	if err != nil {
		return nil, err
	}
	iconKey, iconColor, hasIcon, err := s.kbs.GetIconMeta(ctx, kbID)
	if err != nil {
		return nil, err
	}
	item := s.toItem(repo.KBRow{
		ID:          kb.ID,
		Name:        kb.Name,
		Description: kb.Description,
		Visibility:  kb.Visibility,
		CreatedBy:   kb.CreatedBy,
		HasIcon:     hasIcon,
		IconKey:     iconKey,
		IconColor:   iconColor,
		CreatedAt:   kb.CreatedAt,
		UpdatedAt:   kb.UpdatedAt,
		DocCount:    docCount,
	}, role)
	return &item, nil
}

// ParseKBVisibility 校验可见性取值（FR-17）：1=私有 2=全员可见；0/缺省 → 私有。
func ParseKBVisibility(v int16) (int16, bool) {
	switch v {
	case 0, model.KBVisibilityPrivate:
		return model.KBVisibilityPrivate, true
	case model.KBVisibilityOrg:
		return model.KBVisibilityOrg, true
	default:
		return 0, false
	}
}

// Create 建库（仅管理员，FR-02）：名称必填且 ≤50 字符，重名 → KB_001。
func (s *KBService) Create(ctx context.Context, actorID int64, name, description string, visibility int16, ip string) (*KBItem, error) {
	vis, ok := ParseKBVisibility(visibility)
	if !ok {
		return nil, NewServiceError(CodeValidation, "visibility 取值仅 1(私有)|2(全员可见)")
	}
	name = strings.TrimSpace(name)
	if err := validateKBFields(name, &description); err != nil {
		return nil, err
	}
	if _, err := s.kbs.GetByName(ctx, name); err == nil {
		return nil, NewServiceError(CodeKBNameExists, "知识库名称已存在")
	} else if !errors.Is(err, repo.ErrNotFound) {
		return nil, err
	}
	kb := &model.KnowledgeBase{
		Name:        name,
		Description: description,
		Visibility:  vis,
		CreatedBy:   actorID,
	}
	if err := s.kbs.Create(ctx, kb); err != nil {
		return nil, err
	}
	// 创建者落 kb_members owner 行（端到端验证发现的隐患）：KBAccess 对管理员豁免
	// （role=0）时管理员操作不受影响，但成员列表展示与「创建者即管理者」语义都依赖该行。
	// 成员行写失败则不留半成品库——刚建的库无任何级联数据，补偿删除必成功。
	if err := s.kbs.UpsertMember(ctx, &model.KBMember{
		KBID: kb.ID, UserID: actorID, Role: model.KBRoleOwner,
	}); err != nil {
		_ = s.kbs.Delete(ctx, kb.ID)
		return nil, err
	}
	s.audit.Record(ctx, &actorID, "kb.create", "kb", &kb.ID,
		map[string]any{"name": kb.Name, "visibility": vis}, ip)
	item := s.toItem(repo.KBRow{
		ID:          kb.ID,
		Name:        kb.Name,
		Description: kb.Description,
		Visibility:  kb.Visibility,
		CreatedBy:   kb.CreatedBy,
		CreatedAt:   kb.CreatedAt,
		UpdatedAt:   kb.UpdatedAt,
	}, "admin")
	return &item, nil
}

// Update 改名/描述/可见性（仅管理员，FR-17）：指针字段为 nil 表示不修改。
func (s *KBService) Update(ctx context.Context, actorID, kbID int64, name, description *string, visibility *int16, ip string) (*KBItem, error) {
	kb, err := s.kbs.GetByID(ctx, kbID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "知识库不存在")
		}
		return nil, err
	}
	detail := map[string]any{}
	if name != nil {
		n := strings.TrimSpace(*name)
		if err := validateKBFields(n, nil); err != nil {
			return nil, err
		}
		if n != kb.Name {
			if existing, err := s.kbs.GetByName(ctx, n); err == nil && existing.ID != kb.ID {
				return nil, NewServiceError(CodeKBNameExists, "知识库名称已存在")
			} else if err != nil && !errors.Is(err, repo.ErrNotFound) {
				return nil, err
			}
			detail["name"] = n
			kb.Name = n
		}
	}
	if description != nil {
		if utf8.RuneCountInString(*description) > maxKBDescLen {
			return nil, NewServiceError(CodeValidation, "描述不能超过 500 字符")
		}
		detail["description"] = *description
		kb.Description = *description
	}
	if visibility != nil {
		vis, ok := ParseKBVisibility(*visibility)
		if !ok {
			return nil, NewServiceError(CodeValidation, "visibility 取值仅 1(私有)|2(全员可见)")
		}
		if vis != kb.Visibility {
			detail["visibility"] = vis
			kb.Visibility = vis
		}
	}
	kb.UpdatedAt = s.now()
	if err := s.kbs.Save(ctx, kb); err != nil {
		return nil, err
	}
	s.audit.Record(ctx, &actorID, "kb.update", "kb", &kb.ID, detail, ip)
	docCount, err := s.kbs.CountDocuments(ctx, kbID)
	if err != nil {
		return nil, err
	}
	iconKey, iconColor, hasIcon, err := s.kbs.GetIconMeta(ctx, kbID)
	if err != nil {
		return nil, err
	}
	item := s.toItem(repo.KBRow{
		ID:          kb.ID,
		Name:        kb.Name,
		Description: kb.Description,
		Visibility:  kb.Visibility,
		CreatedBy:   kb.CreatedBy,
		HasIcon:     hasIcon,
		IconKey:     iconKey,
		IconColor:   iconColor,
		CreatedAt:   kb.CreatedAt,
		UpdatedAt:   kb.UpdatedAt,
		DocCount:    docCount,
	}, "admin")
	return &item, nil
}

// Delete 删库（仅管理员）：数据库级联删除文档/分块/会话（R4）。
func (s *KBService) Delete(ctx context.Context, actorID, kbID int64, ip string) error {
	kb, err := s.kbs.GetByID(ctx, kbID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return NewServiceError(CodeNotFound, "知识库不存在")
		}
		return err
	}
	// 先列出文档 ID：数据库级联删除后无法再枚举。Blob 清理是尽力而为的副作用，
	// 不能让存储故障把已提交的删库伪装成失败；残留可由运维按 kbID 前缀清理。
	var docIDs []int64
	if s.docs != nil {
		ids, lerr := s.docs.ListDocumentIDsByKB(ctx, kbID)
		if lerr != nil {
			slog.Warn("删库前枚举文档失败，跳过上传文件清理", "kb_id", kbID, "err", lerr)
		} else {
			docIDs = ids
		}
	}
	if err := s.kbs.Delete(ctx, kbID); err != nil {
		return err
	}
	if s.blobs != nil {
		cleanupCtx := context.WithoutCancel(ctx)
		for _, docID := range docIDs {
			if derr := s.blobs.DeleteDoc(cleanupCtx, kbID, docID); derr != nil {
				slog.Warn("删库后清理上传暂存失败", "kb_id", kbID, "doc_id", docID, "err", derr)
			}
		}
	}
	s.audit.Record(ctx, &actorID, "kb.delete", "kb", &kbID,
		map[string]any{"name": kb.Name}, ip)
	return nil
}

// ListMembers 成员列表（仅管理员）。
func (s *KBService) ListMembers(ctx context.Context, kbID int64) ([]KBMemberItem, error) {
	if _, err := s.kbs.GetByID(ctx, kbID); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "知识库不存在")
		}
		return nil, err
	}
	rows, err := s.kbs.ListMembers(ctx, kbID)
	if err != nil {
		return nil, err
	}
	items := make([]KBMemberItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, KBMemberItem{
			UserID:      row.UserID,
			Username:    row.Username,
			DisplayName: row.DisplayName,
			Role:        model.KBRoleName(row.Role),
			CreatedAt:   row.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return items, nil
}

// AddMember 添加成员或直接指派角色（仅管理员）。
func (s *KBService) AddMember(ctx context.Context, actorID, kbID, userID int64, role, ip string) (*KBMemberItem, error) {
	if _, err := s.kbs.GetByID(ctx, kbID); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "知识库不存在")
		}
		return nil, err
	}
	r, ok := model.ParseKBRole(role)
	if !ok {
		return nil, NewServiceError(CodeValidation, "role 取值仅 owner|editor|member")
	}
	if userID <= 0 {
		return nil, NewServiceError(CodeValidation, "user_id 非法")
	}
	exists, err := s.kbs.UserExists(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, NewServiceError(CodeNotFound, "用户不存在")
	}
	if err := s.kbs.UpsertMember(ctx, &model.KBMember{KBID: kbID, UserID: userID, Role: r}); err != nil {
		return nil, err
	}
	s.audit.Record(ctx, &actorID, "member.grant", "kb", &kbID,
		map[string]any{"user_id": userID, "role": role}, ip)
	return &KBMemberItem{UserID: userID, Role: role}, nil
}

// UpdateMemberRole 变更成员角色（仅管理员）。
func (s *KBService) UpdateMemberRole(ctx context.Context, actorID, kbID, userID int64, role, ip string) error {
	if _, err := s.kbs.GetByID(ctx, kbID); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return NewServiceError(CodeNotFound, "知识库不存在")
		}
		return err
	}
	r, ok := model.ParseKBRole(role)
	if !ok {
		return NewServiceError(CodeValidation, "role 取值仅 owner|editor|member")
	}
	from, err := s.kbs.GetMemberRole(ctx, kbID, userID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return NewServiceError(CodeNotFound, "成员不存在")
		}
		return err
	}
	if err := s.kbs.UpsertMember(ctx, &model.KBMember{KBID: kbID, UserID: userID, Role: r}); err != nil {
		return err
	}
	s.audit.Record(ctx, &actorID, "member.role_change", "kb", &kbID,
		map[string]any{"user_id": userID, "from": model.KBRoleName(from), "to": role}, ip)
	return nil
}

// RemoveMember 移除成员（仅管理员）：历史会话随库保留，成员立即失访（R6）。
func (s *KBService) RemoveMember(ctx context.Context, actorID, kbID, userID int64, ip string) error {
	if _, err := s.kbs.GetByID(ctx, kbID); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return NewServiceError(CodeNotFound, "知识库不存在")
		}
		return err
	}
	if _, err := s.kbs.GetMemberRole(ctx, kbID, userID); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return NewServiceError(CodeNotFound, "成员不存在")
		}
		return err
	}
	if err := s.kbs.DeleteMember(ctx, kbID, userID); err != nil {
		return err
	}
	s.audit.Record(ctx, &actorID, "member.remove", "kb", &kbID,
		map[string]any{"user_id": userID}, ip)
	return nil
}

func validateKBFields(name string, description *string) error {
	if name == "" {
		return NewServiceError(CodeValidation, "知识库名称不能为空")
	}
	if utf8.RuneCountInString(name) > maxKBNameLen {
		return NewServiceError(CodeValidation, "知识库名称不能超过 50 字符")
	}
	if description != nil && utf8.RuneCountInString(*description) > maxKBDescLen {
		return NewServiceError(CodeValidation, "描述不能超过 500 字符")
	}
	return nil
}
