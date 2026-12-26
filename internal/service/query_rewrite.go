// Package service 查询改写（P1-E）：对中文长问句用一次 LLM 调用生成更适合
// 混合检索的查询。设计约束：
//   - 默认关闭；启用后仅对「足够长且中文占比达到阈值」的查询触发，避免全量增加延迟；
//   - 单次超时（默认 800ms）+ 失败回退原查询，不阻断检索；
//   - 结果按原查询做短 TTL 缓存，避免同一问题重复调用；
//   - 改写失败/超时计入 metrics stage=query_rewrite，便于观察收益与成本。
package service

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"woodpecker/internal/llm"
	"woodpecker/internal/metrics"
	"woodpecker/internal/model"
)

const (
	queryRewriteMaxOutputRunes = 200
	queryRewriteCacheMax       = 1024
)

// QueryRewriter 检索查询改写器（SearchService 消费；便于测试注入）。
type QueryRewriter interface {
	Rewrite(ctx context.Context, q string) (string, error)
}

// ChatTurn 一轮问答（追问改写参照的最近历史）。
type ChatTurn struct {
	Question string
	Answer   string
}

// ContextualQueryRewriter 可选能力：结合最近几轮对话把追问改写成独立问题
// （*QueryRewriteService 满足）。追问「那第二种呢」直接拿去向量化，检索结果不可控；
// 先改写成「方案二的适用场景是什么」再检索。
type ContextualQueryRewriter interface {
	RewriteWithContext(ctx context.Context, q string, history []ChatTurn) (string, error)
}

// QueryRewriteOptions 改写器配置。
type QueryRewriteOptions struct {
	Enabled  bool
	Timeout  time.Duration
	MinRunes int
	CacheTTL time.Duration
}

const (
	// contextualRewriteTurns 追问改写参照的历史轮数。
	contextualRewriteTurns = 2
	// contextualHistoryRunes 每条历史进入提示词的最大长度（回答只截开头）。
	contextualHistoryRunes = 200
)

// followUpMarkers 追问里常见的指代与省略词。命中任意一个即按追问处理：没有历史时不触发，
// 有历史而误判的代价只是一次可回退的改写调用。
var followUpMarkers = []string{
	"那", "这个", "那个", "这种", "那种", "这些", "那些", "它", "他们", "她们", "它们",
	"上述", "前面", "刚才", "上面", "第二种", "第一种", "第一个", "第二个", "另一种", "其他", "其余",
	"区别", "对比", "相比",
	"that one", "the other", "the second", "what about", "how about", "those", "these", "instead",
}

// isFollowUpQuery 问题是否带着对前文的指代。
func isFollowUpQuery(q string) bool {
	lower := strings.ToLower(q)
	for _, m := range followUpMarkers {
		if strings.Contains(lower, m) {
			return true
		}
	}
	// 「X 呢」「为什么呢」：以呢结尾的短问句几乎都是追问
	return utf8.RuneCountInString(strings.TrimSpace(q)) <= 12 && strings.HasSuffix(strings.TrimSpace(q), "呢")
}

const contextualRewriteSystem = "你是检索查询改写器。根据对话历史，把用户的最后一个问题改写成一个不依赖上下文、可独立理解的完整问题。" +
	"只输出一行改写后的问题，不要解释、不要引号、不要编号。保留专有名词、代码标识符与版本号。如果最后一个问题本身已经独立完整，原样输出。"

// recentTurns 取最近 n 轮问与答都齐全的问答（当前这一问尚无回答，自然被排除）。
func recentTurns(history []ChatTurn, n int) []ChatTurn {
	var complete []ChatTurn
	for _, t := range history {
		if strings.TrimSpace(t.Question) != "" && strings.TrimSpace(t.Answer) != "" {
			complete = append(complete, t)
		}
	}
	if len(complete) > n {
		complete = complete[len(complete)-n:]
	}
	return complete
}

// chatTurns 会话历史 → 问答轮；skipMessageID 用于重新生成时排除被替换的旧回答。
func chatTurns(history []model.Message, skipMessageID int64) []ChatTurn {
	var turns []ChatTurn
	for _, m := range history {
		if m.ID == skipMessageID {
			continue
		}
		if m.Role == model.MsgRoleUser {
			turns = append(turns, ChatTurn{Question: m.Content})
			continue
		}
		if m.Role == model.MsgRoleAssistant && len(turns) > 0 {
			turns[len(turns)-1].Answer = m.Content
		}
	}
	return turns
}

func buildContextualPrompt(q string, turns []ChatTurn) string {
	var b strings.Builder
	for i, t := range turns {
		b.WriteString("第 ")
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(" 轮\n用户：")
		b.WriteString(truncateRunes(t.Question, contextualHistoryRunes))
		b.WriteString("\n助手：")
		b.WriteString(truncateRunes(t.Answer, contextualHistoryRunes))
		b.WriteString("\n")
	}
	b.WriteString("最后一个问题：" + q + "\n请输出改写后的独立问题（不超过 120 字）。")
	return b.String()
}

// QueryRewriteService 基于默认 chat 模型的查询改写器。
type QueryRewriteService struct {
	resolver SearchConfigResolver
	chat     llm.ChatStream
	opts     QueryRewriteOptions
	now      func() time.Time

	mu    sync.Mutex
	cache map[string]rewriteEntry
}

type rewriteEntry struct {
	text    string
	expires time.Time
}

// NewQueryRewriteService 构造改写器；chat 为 nil 或未启用时 Rewrite 直接返回原查询。
func NewQueryRewriteService(resolver SearchConfigResolver, chat llm.ChatStream, opts QueryRewriteOptions) *QueryRewriteService {
	if opts.Timeout <= 0 {
		opts.Timeout = 800 * time.Millisecond
	}
	if opts.MinRunes <= 0 {
		opts.MinRunes = 10
	}
	return &QueryRewriteService{
		resolver: resolver,
		chat:     chat,
		opts:     opts,
		now:      time.Now,
		cache:    make(map[string]rewriteEntry),
	}
}

// SetClock 注入时钟（测试用）。
func (s *QueryRewriteService) SetClock(now func() time.Time) { s.now = now }

// RewriteWithContext 问答检索入口：有历史且当前问题是指代前文的追问时，结合最近几轮对话
// 改写成独立问题；其余情况与 Rewrite 相同。任何失败都回退原查询。
func (s *QueryRewriteService) RewriteWithContext(ctx context.Context, q string, history []ChatTurn) (string, error) {
	q = strings.TrimSpace(q)
	if !s.opts.Enabled || s.chat == nil {
		return q, nil
	}
	turns := recentTurns(history, contextualRewriteTurns)
	if len(turns) == 0 || !isFollowUpQuery(q) {
		return s.Rewrite(ctx, q)
	}

	// 缓存键带上最近一轮问答：同一句追问在不同对话里指的是不同的东西
	key := q + "\x00" + turns[len(turns)-1].Question + "\x00" + truncateRunes(turns[len(turns)-1].Answer, contextualHistoryRunes)
	if hit, ok := s.cacheGet(key); ok {
		return hit, nil
	}

	cfg, err := s.resolver.GetDefault(ctx, model.ModelPurposeChat)
	if err != nil {
		metrics.StageFailure("query_rewrite", "unconfigured")
		return q, err
	}

	start := time.Now()
	rctx, cancel := context.WithTimeout(ctx, s.opts.Timeout)
	defer cancel()
	ch, err := s.chat(llm.WithStageCallOwnedByCaller(rctx), cfg, llm.ChatRequest{System: contextualRewriteSystem, Prompt: buildContextualPrompt(q, turns)})
	if err != nil {
		metrics.StageFailure("query_rewrite", "error")
		metrics.StageCall(metrics.StageQueryRewrite, metrics.ClassifyStageOutcome(rctx, err))
		return q, err
	}
	out, err := s.drain(rctx, cancel, ch)
	if err != nil {
		// drain 内部已按 timeout/error 精确计量一次 stage_failures_total，这里不重复计 StageFailure，仅补 stage_calls_total。
		metrics.StageCall(metrics.StageQueryRewrite, metrics.ClassifyStageOutcome(rctx, err))
		return q, err
	}
	metrics.StageCall(metrics.StageQueryRewrite, metrics.StageOutcomeSuccess)
	metrics.ObserveStage("query_rewrite", time.Since(start))

	out = sanitizeRewrittenQuery(out, q)
	if out == "" {
		return q, nil
	}
	s.cachePut(key, out)
	return out, nil
}

// Rewrite 返回用于检索的查询。任何失败都回退原查询（错误同时返回给调用方计量）。
func (s *QueryRewriteService) Rewrite(ctx context.Context, q string) (string, error) {
	q = strings.TrimSpace(q)
	if !s.opts.Enabled || s.chat == nil || !shouldRewriteQuery(q, s.opts.MinRunes) {
		return q, nil
	}
	if hit, ok := s.cacheGet(q); ok {
		return hit, nil
	}

	cfg, err := s.resolver.GetDefault(ctx, model.ModelPurposeChat)
	if err != nil {
		metrics.StageFailure("query_rewrite", "unconfigured")
		return q, err
	}

	start := time.Now()
	rctx, cancel := context.WithTimeout(ctx, s.opts.Timeout)
	defer cancel()

	ch, err := s.chat(llm.WithStageCallOwnedByCaller(rctx), cfg, llm.ChatRequest{
		System: "你是检索查询改写器。只输出一行改写后的检索查询，不要解释、不要引号、不要编号。保留专有名词、代码标识符与版本号。",
		Prompt: "原始问题：" + q + "\n请输出更适合关键词与向量混合检索的查询（可做同义扩展，不超过 120 字）。",
	})
	if err != nil {
		metrics.StageFailure("query_rewrite", "error")
		metrics.StageCall(metrics.StageQueryRewrite, metrics.ClassifyStageOutcome(rctx, err))
		return q, err
	}
	out, err := s.drain(rctx, cancel, ch)
	if err != nil {
		metrics.StageCall(metrics.StageQueryRewrite, metrics.ClassifyStageOutcome(rctx, err))
		return q, err
	}
	metrics.StageCall(metrics.StageQueryRewrite, metrics.StageOutcomeSuccess)
	metrics.ObserveStage("query_rewrite", time.Since(start))
	out = sanitizeRewrittenQuery(out, q)
	if out == "" || out == q {
		return q, nil
	}
	s.cachePut(q, out)
	return out, nil
}

// drain 读完改写输出：上游通过 ChatDelta.Err 报错、超时按失败返回（调用方据此回退原查询且不写缓存）；
// 超过输出长度上限时截断提前收尾（已读到的内容照常使用）。
func (s *QueryRewriteService) drain(rctx context.Context, cancel context.CancelFunc, ch <-chan llm.ChatDelta) (string, error) {
	var sb strings.Builder
	runes := 0
	var streamErr error
	for {
		select {
		case <-rctx.Done():
			metrics.StageFailure("query_rewrite", "timeout")
			return sb.String(), rctx.Err()
		case d, ok := <-ch:
			if !ok {
				if streamErr != nil {
					metrics.StageFailure("query_rewrite", "error")
					return sb.String(), streamErr
				}
				return sb.String(), nil
			}
			if streamErr != nil {
				continue // 出错后继续排空通道至关闭，避免上游发送方阻塞；错误后的片段不再拼接
			}
			if d.Err != nil {
				// 契约（llm/provider.go）：ChatDelta.Err 表示上游流中断，不能当正常 EOF 处理半截内容。
				streamErr = d.Err
				continue
			}
			runes += utf8.RuneCountInString(d.Content)
			sb.WriteString(d.Content)
			if runes > queryRewriteMaxOutputRunes {
				cancel()
				return sb.String(), nil
			}
		}
	}
}

// shouldRewriteQuery 触发条件：长度达到阈值，且中文占可打印字符的 1/3 以上。
// 纯英文/代码查询通常关键词召回已足够，避免无谓的 LLM 调用。
func shouldRewriteQuery(q string, minRunes int) bool {
	if minRunes <= 0 {
		minRunes = 10
	}
	total := utf8.RuneCountInString(q)
	if total < minRunes {
		return false
	}
	han := 0
	for _, r := range q {
		if unicode.Is(unicode.Han, r) {
			han++
		}
	}
	return han*3 >= total
}

// sanitizeRewrittenQuery 清理模型输出：取首个非空行、去引号/反引号、限制长度。
func sanitizeRewrittenQuery(out, original string) string {
	out = strings.TrimSpace(out)
	if out == "" {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		line = strings.Trim(line, "\"'`“”‘’")
		line = strings.TrimSpace(strings.TrimPrefix(line, "改写："))
		line = strings.TrimSpace(strings.TrimPrefix(line, "改写:"))
		if line == "" {
			return ""
		}
		if r := []rune(line); len(r) > queryRewriteMaxOutputRunes {
			line = string(r[:queryRewriteMaxOutputRunes])
		}
		if line == original {
			return ""
		}
		return line
	}
	return ""
}

func (s *QueryRewriteService) cacheGet(q string) (string, bool) {
	if s.opts.CacheTTL <= 0 {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.cache[q]
	if !ok {
		return "", false
	}
	if s.now().After(e.expires) {
		delete(s.cache, q)
		return "", false
	}
	return e.text, true
}

func (s *QueryRewriteService) cachePut(q, text string) {
	if s.opts.CacheTTL <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.cache) >= queryRewriteCacheMax {
		for k, e := range s.cache {
			if s.now().After(e.expires) {
				delete(s.cache, k)
			}
		}
		// 仍满则淘汰一个（近似随机），避免缓存无界增长。
		if len(s.cache) >= queryRewriteCacheMax {
			for k := range s.cache {
				delete(s.cache, k)
				break
			}
		}
	}
	s.cache[q] = rewriteEntry{text: text, expires: s.now().Add(s.opts.CacheTTL)}
}
