package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"woodpecker/internal/llm"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// 会话与问答参数（技术选型/调参笔记）。
const (
	chatMaxContentLen = 4000 // 提问长度上限（rune）
	chatHistoryTurns  = 8    // 多轮上下文携带的最近消息数
	chatTopN          = 5    // 引用上限
	titleMaxRunes     = 50   // 会话标题截断（首条提问摘要）
	chatMaxAttempts   = 2    // 回答生成次数上限（引用编号越界时重试一次）

	recentConvDefaultLimit = 10 // 最近会话默认条数
	recentConvMaxLimit     = 50 // 最近会话最大条数
)

// ChatEvent SSE 事件（handler 序列化为 event/data 帧）。
type ChatEvent struct {
	Type             string         `json:"type"` // delta | reset | citations | done | error
	Content          string         `json:"content,omitempty"`
	Items            []CitationItem `json:"items,omitempty"`
	MessageID        int64          `json:"message_id,omitempty"`
	PromptTokens     int            `json:"prompt_tokens,omitempty"`
	CompletionTokens int            `json:"completion_tokens,omitempty"`
	Code             string         `json:"code,omitempty"`
	Message          string         `json:"message,omitempty"`
}

// ConversationItem 会话列表条目。
type ConversationItem struct {
	// 会话 ID
	ID int64 `json:"id"`
	// 所属知识库 ID
	KBID int64 `json:"kb_id"`
	// 标题（默认取首条提问摘要，不超过 50 字）
	Title string `json:"title"`
	// 消息条数
	MessageCount int64 `json:"message_count"`
	// 最近活跃时间 RFC3339 UTC
	UpdatedAt string `json:"updated_at"`
}

// RecentConversationItem 跨库最近会话条目（首页「继续上次提问」）。
type RecentConversationItem struct {
	// 会话 ID
	ID int64 `json:"id"`
	// 所属知识库 ID
	KBID int64 `json:"kb_id"`
	// 知识库名称
	KBName string `json:"kb_name"`
	// 标题（默认取首条提问摘要）
	Title string `json:"title"`
	// 消息条数
	MessageCount int64 `json:"message_count"`
	// 最近活跃时间 RFC3339 UTC
	UpdatedAt string `json:"updated_at"`
}

// MessageItem 消息历史条目（含引用与我的反馈）。
type MessageItem struct {
	// 消息 ID
	ID int64 `json:"id"`
	// 角色
	Role string `json:"role"` // user | assistant
	// 消息内容（回答中的引用以 [n] 形式内嵌）
	Content string `json:"content"`
	// 回答是否被中断（客户端断开）
	Interrupted bool `json:"interrupted"`
	// 是否正在继续生成（P2-A 幂等占位）
	Continuing bool `json:"continuing"`
	// 回答生成 token 数（user 消息为 0）
	CompletionTokens int `json:"completion_tokens"`
	// 创建时间 RFC3339 UTC
	CreatedAt string `json:"created_at"`
	// 引用列表（仅 assistant 且回答中有 [n] 标注时非空）
	Citations []CitationItem `json:"citations"`
	// 我（当前请求者）对该回答的点踩，未点踩为 null
	Feedback *FeedbackItem `json:"feedback,omitempty"`
}

// FeedbackItem 我的点踩。
type FeedbackItem struct {
	// 点踩原因 1-4：1 答案不相关 / 2 引用错误 / 3 内容过时 / 4 其他
	Reason int `json:"reason"`
	// 补充说明（可空）
	Comment string `json:"comment,omitempty"`
}

// ConversationDetail 会话详情（消息历史含引用）。
type ConversationDetail struct {
	ID       int64         `json:"id"`
	KBID     int64         `json:"kb_id"`
	Title    string        `json:"title"`
	Messages []MessageItem `json:"messages"`
}

// ConvStore 会话存储（repo.ConversationRepo 满足）。
type ConvStore interface {
	CreateConversation(ctx context.Context, c *model.Conversation) error
	SaveConversation(ctx context.Context, c *model.Conversation) error
	GetConversationByID(ctx context.Context, id int64) (*model.Conversation, error)
	ListMine(ctx context.Context, kbID, userID int64) ([]repo.ConversationRow, error)
	ListRecentByUser(ctx context.Context, userID int64, limit int, isAdmin bool) ([]repo.RecentConversationRow, error)
	DeleteConversation(ctx context.Context, id int64) error
	CreateMessage(ctx context.Context, m *model.Message) error
	SaveMessage(ctx context.Context, m *model.Message) error
	GetMessageByID(ctx context.Context, id int64) (*model.Message, error)
	ClaimMessageForContinuation(ctx context.Context, messageID int64, timeoutMinutes int) (bool, error)
	HeartbeatContinuation(ctx context.Context, messageID int64) error
	ReleaseContinuation(ctx context.Context, messageID int64) error
	ReleaseStaleContinuations(ctx context.Context, timeoutMinutes int) (int64, error)
	ListMessages(ctx context.Context, conversationID int64) ([]repo.MessageRow, error)
	LastMessages(ctx context.Context, conversationID int64, n int) ([]model.Message, error)
	ReplaceCitations(ctx context.Context, messageID int64, cs []model.MessageCitation) error
	UpsertFeedback(ctx context.Context, f *model.Feedback) error
	DeleteFeedback(ctx context.Context, messageID, userID int64) error
	GetFeedbackByUser(ctx context.Context, messageID, userID int64) (*repo.FeedbackRow, error)
	// P1-2：严格限定目标回答之前的提问与上下文，避免历史回答重生成/续写拿错提问或混入后续轮次。
	UserMessageBefore(ctx context.Context, convID, beforeID int64) (*model.Message, error)
	LastMessagesBefore(ctx context.Context, conversationID, beforeID int64, n int) ([]model.Message, error)
	// P2-9/P2-10：生成/重生成/续写共用的代际互斥与单事务落库。
	ClaimMessageForGeneration(ctx context.Context, messageID int64, timeoutMinutes int, requireInterrupted bool) (int64, bool, error)
	HeartbeatGeneration(ctx context.Context, messageID, genVersion int64) error
	ReleaseGeneration(ctx context.Context, messageID, genVersion int64) error
	SaveGeneratedMessage(ctx context.Context, m *model.Message, genVersion int64, cs []model.MessageCitation, clearFeedbacks bool) (bool, error)
	// P3-4：批量查询当前请求者在多条消息上的点踩（消除 N+1）。
	ListFeedbacksByUser(ctx context.Context, messageIDs []int64, userID int64) ([]repo.FeedbackRow, error)
}

// ChatMemberChecker 会话所属库的访问资格查询（repo.KBRepo 满足）：
// 有效角色合并直接成员与用户组；GetVisibility 用于全员可见库的只读访客（FR-17/18）。
type ChatMemberChecker interface {
	GetEffectiveRole(ctx context.Context, kbID, userID int64) (int16, error)
	GetVisibility(ctx context.Context, kbID int64) (int16, error)
}

// ChatStreamer 流式对话（llm.Provider 满足）。
type ChatStreamer interface {
	ChatStream(ctx context.Context, cfg llm.ResolvedConfig, req llm.ChatRequest) (<-chan llm.ChatDelta, error)
}

// ChatConfigResolver 默认对话模型配置（*ModelConfigService 满足）。
type ChatConfigResolver interface {
	GetDefault(ctx context.Context, purpose int16) (llm.ResolvedConfig, error)
}

// ChatSearcher 问答检索（*SearchService 满足）。
type ChatSearcher interface {
	SearchTopN(ctx context.Context, kbID int64, q string, n int) ([]SearchItem, error)
}

// ChatContextSearcher 可选能力：检索时带上最近几轮问答，追问先改写成独立问题
// （*SearchService 满足）。
type ChatContextSearcher interface {
	SearchTopNWithHistory(ctx context.Context, kbID int64, q string, history []ChatTurn, n int) ([]SearchItem, error)
}

// ChatService 会话与问答（FR-07/08/09/14）。
type ChatService struct {
	store    ConvStore
	members  ChatMemberChecker
	resolver ChatConfigResolver
	streamer ChatStreamer
	search   ChatSearcher
	now      func() time.Time
	// continuingTimeoutMinutes 续写占位超时；<=0 关闭抢占与周期清扫。
	continuingTimeoutMinutes int
	// modelSelectionEnabled 运行时判断 model_selection 开关；nil=保持测试/旧装配的启用语义。
	modelSelectionEnabled func(ctx context.Context) bool
	// askLocks 按会话互斥未完成的新提问 Ask（值为 cap=1 的 chan 作非阻塞占位）：
	// 防止并发新 Ask 按模型完成顺序插入 assistant 导致 U1,U2,A2,A1 交错、Regenerate 错配提问。
	askLocks sync.Map
}

// tryLockConversationAsk 非阻塞获取会话新提问生成互斥锁；释放函数幂等性由单次消费 chan 元素保证（仅调用一次）。
func (s *ChatService) tryLockConversationAsk(convID int64) (func(), bool) {
	ch := make(chan struct{}, 1)
	actual, _ := s.askLocks.LoadOrStore(convID, ch)
	lk, ok := actual.(chan struct{})
	if !ok {
		return nil, false
	}
	select {
	case lk <- struct{}{}:
		return func() { <-lk }, true
	default:
		return nil, false
	}
}

func NewChatService(store ConvStore, members ChatMemberChecker, resolver ChatConfigResolver, streamer ChatStreamer, search ChatSearcher) *ChatService {
	return &ChatService{store: store, members: members, resolver: resolver, streamer: streamer, search: search,
		now: time.Now, continuingTimeoutMinutes: 30}
}

// SetContinuingTimeoutMinutes 设置续写占位超时（分钟）；<=0 关闭超时抢占/清扫。
func (s *ChatService) SetContinuingTimeoutMinutes(minutes int) {
	s.continuingTimeoutMinutes = minutes
}

// ReleaseStaleContinuations 清扫超时续写占位（API 多实例均可周期调用）。
func (s *ChatService) ReleaseStaleContinuations(ctx context.Context) (int64, error) {
	return s.store.ReleaseStaleContinuations(ctx, s.continuingTimeoutMinutes)
}

// SetModelSelectionGate 注入 model_selection 开关判断（仅影响显式/历史模型选择，不影响系统默认问答）。
func (s *ChatService) SetModelSelectionGate(enabled func(ctx context.Context, key string) bool) {
	if enabled == nil {
		s.modelSelectionEnabled = nil
		return
	}
	s.modelSelectionEnabled = func(ctx context.Context) bool {
		return enabled(ctx, FeatureModelSelect)
	}
}

// chatEntryResolver 可选能力：按条目解析用户可用的对话模型（对话模型选择一期）。
type chatEntryResolver interface {
	ResolveChatEntry(ctx context.Context, userID, entryID int64) (llm.ResolvedConfig, error)
}

// resolveChatConfig 对话模型解析：显式选择 > 原回答记录 > 全局默认。
// 显式选择严格报错；记录模型不可用时静默回退默认（删除/停用后重新生成不阻断）。
func (s *ChatService) resolveChatConfig(
	ctx context.Context, userID int64, explicit, recorded *int64,
) (llm.ResolvedConfig, error) {
	selectionEnabled := s.modelSelectionEnabled == nil || s.modelSelectionEnabled(ctx)
	if !selectionEnabled {
		return s.resolver.GetDefault(ctx, model.ModelPurposeChat)
	}
	if explicit != nil && *explicit > 0 {
		r, ok := s.resolver.(chatEntryResolver)
		if !ok {
			return llm.ResolvedConfig{}, NewServiceError(CodeValidation, "当前配置不支持选择模型")
		}
		return r.ResolveChatEntry(ctx, userID, *explicit)
	}
	if recorded != nil && *recorded > 0 {
		if r, ok := s.resolver.(chatEntryResolver); ok {
			if cfg, err := r.ResolveChatEntry(ctx, userID, *recorded); err == nil {
				return cfg, nil
			}
		}
	}
	return s.resolver.GetDefault(ctx, model.ModelPurposeChat)
}

// canAccess 会话访问规则（md/API设计.md）：非成员 404（不泄露库名）→ 他人会话 404 → 管理员放行。
func (s *ChatService) canAccess(ctx context.Context, convID, userID int64, isAdmin bool) (*model.Conversation, error) {
	c, err := s.store.GetConversationByID(ctx, convID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, NewServiceError(CodeNotFound, "会话不存在")
		}
		return nil, err
	}
	if !isAdmin {
		// 直接成员 ∪ 组授权；全员可见库的非成员按只读访客放行（可使用问答）。
		if _, err := s.members.GetEffectiveRole(ctx, c.KBID, userID); err != nil {
			if !errors.Is(err, repo.ErrNotFound) {
				return nil, err
			}
			vis, verr := s.members.GetVisibility(ctx, c.KBID)
			if verr != nil {
				if errors.Is(verr, repo.ErrNotFound) {
					return nil, NewServiceError(CodeNotFound, "会话不存在")
				}
				return nil, verr
			}
			if vis != model.KBVisibilityOrg {
				return nil, NewServiceError(CodeNotFound, "会话不存在")
			}
		}
	}
	if !isAdmin && c.UserID != userID {
		return nil, NewServiceError(CodeNotFound, "会话不存在")
	}
	return c, nil
}

// CreateConversation 新建会话。
func (s *ChatService) CreateConversation(ctx context.Context, kbID, userID int64) (*ConversationItem, error) {
	c := &model.Conversation{KBID: kbID, UserID: userID, CreatedAt: s.now(), UpdatedAt: s.now()}
	if err := s.store.CreateConversation(ctx, c); err != nil {
		return nil, err
	}
	return &ConversationItem{ID: c.ID, KBID: kbID, Title: "", UpdatedAt: c.UpdatedAt.UTC().Format(time.RFC3339)}, nil
}

// ListMine 我的会话列表。
func (s *ChatService) ListMine(ctx context.Context, kbID, userID int64) ([]ConversationItem, error) {
	rows, err := s.store.ListMine(ctx, kbID, userID)
	if err != nil {
		return nil, err
	}
	items := make([]ConversationItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, ConversationItem{
			ID: r.ID, KBID: r.KBID, Title: derefTitle(r.Title),
			MessageCount: r.MessageCount, UpdatedAt: r.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	return items, nil
}

// ListRecent 跨库最近会话（当前用户；首页「继续上次提问」）。
// limit 缺省 10，最大 50；非管理员隐藏已失去访问权限的私有库会话。
func (s *ChatService) ListRecent(ctx context.Context, userID int64, isAdmin bool, limit int) ([]RecentConversationItem, error) {
	if limit <= 0 {
		limit = recentConvDefaultLimit
	}
	if limit > recentConvMaxLimit {
		limit = recentConvMaxLimit
	}
	rows, err := s.store.ListRecentByUser(ctx, userID, limit, isAdmin)
	if err != nil {
		return nil, err
	}
	items := make([]RecentConversationItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, RecentConversationItem{
			ID: r.ID, KBID: r.KBID, KBName: r.KBName, Title: derefTitle(r.Title),
			MessageCount: r.MessageCount, UpdatedAt: r.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	return items, nil
}

// Get 会话详情：消息历史（含引用与我的反馈）。
func (s *ChatService) Get(ctx context.Context, convID, userID int64, isAdmin bool) (*ConversationDetail, error) {
	c, err := s.canAccess(ctx, convID, userID, isAdmin)
	if err != nil {
		return nil, err
	}
	msgRows, err := s.store.ListMessages(ctx, convID)
	if err != nil {
		return nil, err
	}
	// 批量查「当前请求者」本人的反馈（P3-4：原实现逐条查且误传会话属主 c.UserID，
	// 既产生 N+1 又使管理员查看他人会话时看到库主的点踩）。
	assistantIDs := make([]int64, 0, len(msgRows))
	for _, m := range msgRows {
		if m.Role == model.MsgRoleAssistant {
			assistantIDs = append(assistantIDs, m.ID)
		}
	}
	fbRows, err := s.store.ListFeedbacksByUser(ctx, assistantIDs, userID)
	if err != nil {
		return nil, err
	}
	fbByMsg := make(map[int64]*repo.FeedbackRow, len(fbRows))
	for i := range fbRows {
		fbByMsg[fbRows[i].MessageID] = &fbRows[i]
	}

	detail := &ConversationDetail{ID: c.ID, KBID: c.KBID, Title: derefTitle(c.Title), Messages: []MessageItem{}}
	for _, m := range msgRows {
		item := MessageItem{
			ID: m.ID, Role: msgRoleName(m.Role), Content: m.Content,
			Interrupted: m.Interrupted, Continuing: m.Continuing,
			CreatedAt: m.CreatedAt.UTC().Format(time.RFC3339),
			Citations: []CitationItem{},
		}
		if m.CompletionTokens != nil {
			item.CompletionTokens = *m.CompletionTokens
		}
		for _, ct := range m.Citations {
			item.Citations = append(item.Citations, citationItem(ct))
		}
		if fb, ok := fbByMsg[m.ID]; ok && fb != nil {
			fi := &FeedbackItem{Reason: int(fb.Reason)}
			if fb.Comment != nil {
				fi.Comment = *fb.Comment
			}
			item.Feedback = fi
		}
		detail.Messages = append(detail.Messages, item)
	}
	return detail, nil
}

// Rename 重命名会话（所属用户；管理员不可改他人会话）。
func (s *ChatService) Rename(ctx context.Context, convID, userID int64, isAdmin bool, title string) error {
	c, err := s.canAccess(ctx, convID, userID, isAdmin)
	if err != nil {
		return err
	}
	if isAdmin && c.UserID != userID {
		return NewServiceError(CodeNotFound, "会话不存在")
	}
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > 200 {
		return NewServiceError(CodeValidation, "标题不能为空且不超过 200 字符")
	}
	c.Title = &title
	c.UpdatedAt = s.now()
	return s.store.SaveConversation(ctx, c)
}

// Delete 删除会话：仅所属用户；管理员可读取他人会话，但同样不能删除（反馈级联删）。
func (s *ChatService) Delete(ctx context.Context, convID, userID int64, isAdmin bool) error {
	c, err := s.canAccess(ctx, convID, userID, isAdmin)
	if err != nil {
		return err
	}
	if isAdmin && c.UserID != userID {
		return NewServiceError(CodeNotFound, "会话不存在")
	}
	return s.store.DeleteConversation(ctx, convID)
}

func msgRoleName(r int16) string {
	if r == model.MsgRoleAssistant {
		return "assistant"
	}
	return "user"
}

func derefTitle(t *string) string {
	if t == nil {
		return ""
	}
	return *t
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
