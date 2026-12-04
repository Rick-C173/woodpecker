package service

// 知识库自定义图标：上传图片（方案 C）或内置图标库。
// 上传图片统一裁剪缩放为 256×256 PNG 存库（kb_icons）；内置图标只存 key + color，
// 由前端按 key 渲染，避免服务端生成 SVG。写操作：管理员或库内管理者（owner）。

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

const (
	// KBIconMaxBytes 上传图标原图体积上限（1 MiB；规范化后的 PNG 远小于此）。
	KBIconMaxBytes = 1 << 20
	// KBIconBodyLimit multipart 请求体上限（handler 做 MaxBytesReader 用）。
	KBIconBodyLimit = KBIconMaxBytes + (1 << 20)
)

// KBIconKeys 内置图标白名单（前端 lib/kb-icons.ts 必须保持同一集合）。
var KBIconKeys = map[string]bool{
	"book-open":      true,
	"database":       true,
	"code":           true,
	"globe":          true,
	"shield":         true,
	"bot":            true,
	"flask":          true,
	"briefcase":      true,
	"graduation-cap": true,
	"layers":         true,
	"zap":            true,
	"file-text":      true,
}

var kbIconColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// KBIconInfo 知识库图标元信息（列表/详情响应，前端据此渲染）。
type KBIconInfo struct {
	// 类型：upload=上传图片（走 GET /icon），builtin=内置图标
	Kind string `json:"kind"`
	// 内置图标 key（kind=builtin）
	Key string `json:"key,omitempty"`
	// 内置图标颜色 #RRGGBB（kind=builtin）
	Color string `json:"color,omitempty"`
}

// KBIconRepo 图标存取（*repo.KBIconRepo 满足）。
type KBIconRepo interface {
	UpsertUpload(ctx context.Context, kbID int64, data []byte) error
	UpsertBuiltin(ctx context.Context, kbID int64, iconKey, color string) error
	Get(ctx context.Context, kbID int64) (*model.KBIcon, error)
	Delete(ctx context.Context, kbID int64) error
}

// KBIconKBRepo 知识库存在性校验（*repo.KBRepo 满足）。
type KBIconKBRepo interface {
	GetByID(ctx context.Context, id int64) (*model.KnowledgeBase, error)
}

// KBIconService 知识库图标读写。
type KBIconService struct {
	kbs   KBIconKBRepo
	icons KBIconRepo
	audit *AuditService
}

func NewKBIconService(kbs KBIconKBRepo, icons KBIconRepo, audit *AuditService) *KBIconService {
	return &KBIconService{kbs: kbs, icons: icons, audit: audit}
}

func (s *KBIconService) ensureKB(ctx context.Context, kbID int64) error {
	if _, err := s.kbs.GetByID(ctx, kbID); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return NewServiceError(CodeNotFound, "知识库不存在")
		}
		return err
	}
	return nil
}

// Get 取图标记录；库不存在或未设置图标返回 NOT_FOUND。
func (s *KBIconService) Get(ctx context.Context, kbID int64) (*model.KBIcon, error) {
	if err := s.ensureKB(ctx, kbID); err != nil {
		return nil, err
	}
	icon, err := s.icons.Get(ctx, kbID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "未设置图标")
		}
		return nil, err
	}
	return icon, nil
}

// Upload 上传并规范化图标（≤1MB，PNG/JPEG/GIF/WebP → 256×256 PNG）。
func (s *KBIconService) Upload(ctx context.Context, actorID, kbID int64, raw []byte, ip string) error {
	if err := s.ensureKB(ctx, kbID); err != nil {
		return err
	}
	if len(raw) == 0 {
		return NewServiceError(CodeValidation, "请选择图标图片")
	}
	if len(raw) > KBIconMaxBytes {
		return NewServiceError(CodeDocRepoTooLarge, fmt.Sprintf("图标不能超过 %d MB", KBIconMaxBytes>>20))
	}
	img, err := ProcessAvatar(raw)
	if err != nil {
		return NewServiceError(CodeValidation, "图标必须是 JPEG / PNG / GIF / WebP 图片，且尺寸不超过 4096×4096")
	}
	if err := s.icons.UpsertUpload(ctx, kbID, img); err != nil {
		return err
	}
	s.audit.Record(ctx, &actorID, "kb.update_icon", "kb", &kbID,
		map[string]any{"kind": "upload", "bytes": len(img)}, ip)
	return nil
}

// SetBuiltin 设置内置图标（key 白名单 + #RRGGBB 颜色）。
func (s *KBIconService) SetBuiltin(ctx context.Context, actorID, kbID int64, iconKey, color, ip string) error {
	if err := s.ensureKB(ctx, kbID); err != nil {
		return err
	}
	if !KBIconKeys[iconKey] {
		return NewServiceError(CodeValidation, "内置图标 key 非法")
	}
	if !kbIconColorPattern.MatchString(color) {
		return NewServiceError(CodeValidation, "图标颜色必须是 #RRGGBB")
	}
	if err := s.icons.UpsertBuiltin(ctx, kbID, iconKey, color); err != nil {
		return err
	}
	s.audit.Record(ctx, &actorID, "kb.update_icon", "kb", &kbID,
		map[string]any{"kind": "builtin", "key": iconKey, "color": color}, ip)
	return nil
}

// Remove 移除图标（前端回退首字母）。
func (s *KBIconService) Remove(ctx context.Context, actorID, kbID int64, ip string) error {
	if err := s.ensureKB(ctx, kbID); err != nil {
		return err
	}
	if err := s.icons.Delete(ctx, kbID); err != nil {
		return err
	}
	s.audit.Record(ctx, &actorID, "kb.remove_icon", "kb", &kbID, nil, ip)
	return nil
}
