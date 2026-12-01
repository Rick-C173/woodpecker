// Package service 查询改写（P1-E）：对中文长问句用一次 LLM 调用生成更适合
// 混合检索的查询。设计约束：
//   - 默认关闭；启用后仅对「足够长且中文占比达到阈值」的查询触发，避免全量增加延迟；
//   - 单次超时（默认 800ms）+ 失败回退原查询，不阻断检索；
//   - 结果按原查询做短 TTL 缓存，避免同一问题重复调用；
//   - 改写失败/超时计入 metrics stage=query_rewrite，便于观察收益与成本。
package service

import (
	"context"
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

// QueryRewriteOptions 改写器配置。
type QueryRewriteOptions struct {
	Enabled  bool
	Timeout  time.Duration
	MinRunes int
	CacheTTL time.Duration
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

	ch, err := s.chat(rctx, cfg, llm.ChatRequest{
		System: "你是检索查询改写器。只输出一行改写后的检索查询，不要解释、不要引号、不要编号。保留专有名词、代码标识符与版本号。",
		Prompt: "原始问题：" + q + "\n请输出更适合关键词与向量混合检索的查询（可做同义扩展，不超过 120 字）。",
	})
	if err != nil {
		metrics.StageFailure("query_rewrite", "error")
		return q, err
	}

	var sb strings.Builder
	runes := 0
	for {
		select {
		case <-rctx.Done():
			metrics.StageFailure("query_rewrite", "timeout")
			return q, rctx.Err()
		case d, ok := <-ch:
			if !ok {
				goto done
			}
			runes += utf8.RuneCountInString(d.Content)
			sb.WriteString(d.Content)
			if runes > queryRewriteMaxOutputRunes {
				cancel()
				goto done
			}
		}
	}

done:
	metrics.ObserveStage("query_rewrite", time.Since(start))
	out := sanitizeRewrittenQuery(sb.String(), q)
	if out == "" || out == q {
		return q, nil
	}
	s.cachePut(q, out)
	return out, nil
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
