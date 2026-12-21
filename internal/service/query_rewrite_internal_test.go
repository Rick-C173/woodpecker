package service

// 包内测试：多轮追问改写用到未导出的判定与历史转换（isFollowUpQuery / chatTurns）。

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// 内部测试用替身：解析固定 chat 配置、回放固定输出、记录提示词。
type ctxResolver struct{ err error }

func (r *ctxResolver) GetDefault(context.Context, int16) (llm.ResolvedConfig, error) {
	if r.err != nil {
		return llm.ResolvedConfig{}, r.err
	}
	return llm.ResolvedConfig{ModelName: "qwen"}, nil
}

func replyStream(calls *int, got *string, reply string) llm.ChatStream {
	return func(_ context.Context, _ llm.ResolvedConfig, req llm.ChatRequest) (<-chan llm.ChatDelta, error) {
		if calls != nil {
			*calls++
		}
		if got != nil {
			*got = req.System + "\n" + req.Prompt
		}
		ch := make(chan llm.ChatDelta, 1)
		ch <- llm.ChatDelta{Content: reply}
		close(ch)
		return ch, nil
	}
}

func ctxRewriteSvc(enabled bool, chat llm.ChatStream) *QueryRewriteService {
	return NewQueryRewriteService(&ctxResolver{}, chat, QueryRewriteOptions{
		Enabled: enabled, Timeout: time.Second, MinRunes: 10, CacheTTL: time.Hour,
	})
}

// 追问判定：指代词、省略式短问句按追问处理；独立完整的问题不触发。
func TestIsFollowUpQuery(t *testing.T) {
	for _, q := range []string{
		"那第二种呢", "这个怎么配置", "上述方案的区别", "它们的区别是什么",
		"第二种的适用场景", "what about the second one", "为什么呢",
	} {
		assert.True(t, isFollowUpQuery(q), "应判定为追问：%s", q)
	}
	for _, q := range []string{
		"数据库连接池的默认参数是多少", "如何配置 OIDC", "Redis 有哪些高可用方案",
	} {
		assert.False(t, isFollowUpQuery(q), "不应判定为追问：%s", q)
	}
}

// 追问结合最近两轮问答改写成独立问题；提示词带历史；带上下文的缓存键互不串。
func TestRewriteWithContext(t *testing.T) {
	calls := 0
	var prompt string
	svc := ctxRewriteSvc(true, replyStream(&calls, &prompt, "方案二的适用场景与限制是什么"))

	history := []ChatTurn{
		{Question: "知识库检索有哪两种方案", Answer: "方案一：纯向量；方案二：向量与关键词混合。"},
		{Question: "方案一有什么问题", Answer: "关键词类查询召回不足。"},
	}
	out, err := svc.RewriteWithContext(context.Background(), "那第二种呢", history)
	require.NoError(t, err)
	assert.Equal(t, "方案二的适用场景与限制是什么", out)
	assert.Equal(t, 1, calls)
	assert.Contains(t, prompt, "知识库检索有哪两种方案", "提示词带上历史问题")
	assert.Contains(t, prompt, "关键词类查询召回不足", "提示词带上历史回答")
	assert.Contains(t, prompt, "那第二种呢")

	// 命中缓存：同一追问 + 同一最近一轮不再调用
	out, err = svc.RewriteWithContext(context.Background(), "那第二种呢", history)
	require.NoError(t, err)
	assert.Equal(t, "方案二的适用场景与限制是什么", out)
	assert.Equal(t, 1, calls)

	// 最近一轮不同 → 缓存不串（同一句追问在别的对话里指代不同）
	_, err = svc.RewriteWithContext(context.Background(), "那第二种呢", []ChatTurn{
		{Question: "部署方式有哪两种", Answer: "二进制与容器。"},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, calls)
}

// 非追问 / 无完整历史 / 未启用 / 模型失败 的退化路径。
func TestRewriteWithContextFallbacks(t *testing.T) {
	history := []ChatTurn{{Question: "上一问", Answer: "上一答"}}

	// 非追问：走单句改写，提示词不带历史
	calls := 0
	var prompt string
	svc := ctxRewriteSvc(true, replyStream(&calls, &prompt, "数据库 连接池 参数"))
	out, err := svc.RewriteWithContext(context.Background(), "数据库连接池的默认参数是多少", history)
	require.NoError(t, err)
	assert.Equal(t, "数据库 连接池 参数", out)
	assert.NotContains(t, prompt, "上一问", "非追问不把历史塞进提示词")

	// 没有完整历史：原样返回（指代无处可解，不浪费一次调用）
	calls = 0
	svc = ctxRewriteSvc(true, replyStream(&calls, nil, "不该被调用"))
	out, err = svc.RewriteWithContext(context.Background(), "那第二种呢", []ChatTurn{{Question: "只有问题没有回答"}})
	require.NoError(t, err)
	assert.Equal(t, "那第二种呢", out)
	assert.Zero(t, calls)

	// 未启用
	svc = ctxRewriteSvc(false, replyStream(&calls, nil, "x"))
	out, err = svc.RewriteWithContext(context.Background(), "那第二种呢", history)
	require.NoError(t, err)
	assert.Equal(t, "那第二种呢", out)
	assert.Zero(t, calls)

	// 模型未配置：回退原查询并返回错误（调用方只记指标）
	svc = NewQueryRewriteService(&ctxResolver{err: errors.New("MODEL_001")}, replyStream(nil, nil, "x"),
		QueryRewriteOptions{Enabled: true, Timeout: time.Second, MinRunes: 10})
	out, err = svc.RewriteWithContext(context.Background(), "那第二种呢", history)
	require.Error(t, err)
	assert.Equal(t, "那第二种呢", out)
}

// 会话历史 → 问答轮：孤立的回答忽略；重新生成时被替换的旧回答排除。
func TestChatTurns(t *testing.T) {
	history := []model.Message{
		{ID: 1, Role: model.MsgRoleUser, Content: "Q1"},
		{ID: 2, Role: model.MsgRoleAssistant, Content: "A1"},
		{ID: 3, Role: model.MsgRoleUser, Content: "Q2"},
		{ID: 4, Role: model.MsgRoleAssistant, Content: "A2"},
		{ID: 5, Role: model.MsgRoleUser, Content: "Q3"},
	}
	turns := chatTurns(history, 0)
	require.Len(t, turns, 3)
	assert.Equal(t, ChatTurn{Question: "Q1", Answer: "A1"}, turns[0])
	assert.Equal(t, ChatTurn{Question: "Q2", Answer: "A2"}, turns[1])
	assert.Empty(t, turns[2].Answer, "当前提问尚无回答")

	// 重新生成（替换 ID=4 的 A2）：A2 被排除，Q2 变孤立
	turns = chatTurns(history, 4)
	require.Len(t, turns, 3)
	assert.Empty(t, turns[1].Answer)
	assert.Equal(t, "Q1", turns[0].Question)
}

// ---- 检索侧：追问带历史时把改写结果用于检索与 rerank ----

type ctxFakeStore struct {
	gotKW string
}

func (f *ctxFakeStore) HybridSearch(_ context.Context, _ int64, _ []float32, keyword string, _ int,
	_ int64, _ repo.SearchThresholds) ([]repo.SearchHit, error) {
	f.gotKW = keyword
	return []repo.SearchHit{{ChunkID: 1, DocumentID: 1, Content: "资料"}}, nil
}

type ctxFakeEmbedder struct{}

func (ctxFakeEmbedder) Embed(_ context.Context, _ llm.ResolvedConfig, _ []string) ([][]float32, error) {
	return [][]float32{{1, 0}}, nil
}

type ctxFakeReranker struct{ gotQuery string }

func (f *ctxFakeReranker) Rerank(_ context.Context, _ llm.ResolvedConfig, query string, docs []string) ([]float64, error) {
	f.gotQuery = query
	out := make([]float64, len(docs))
	for i := range out {
		out[i] = 0.9
	}
	return out, nil
}

// 同时实现单句与带历史两个入口，记录走了哪个。
type ctxFakeRewriter struct {
	out      string
	ctxCalls int
	plain    int
}

func (f *ctxFakeRewriter) Rewrite(context.Context, string) (string, error) {
	f.plain++
	return f.out, nil
}

func (f *ctxFakeRewriter) RewriteWithContext(_ context.Context, _ string, _ []ChatTurn) (string, error) {
	f.ctxCalls++
	return f.out, nil
}

func TestSearchUsesHistoryForFollowUp(t *testing.T) {
	store := &ctxFakeStore{}
	rerank := &ctxFakeReranker{}
	rewriter := &ctxFakeRewriter{out: "方案二的适用场景"}
	svc := NewSearchService(store, &ctxResolver{}, ctxFakeEmbedder{}, rerank)
	svc.SetQueryRewriter(rewriter)

	_, err := svc.SearchTopNWithHistory(context.Background(), 10, "那第二种呢",
		[]ChatTurn{{Question: "有哪两种方案", Answer: "方案一与方案二"}}, 5)
	require.NoError(t, err)
	assert.Equal(t, 1, rewriter.ctxCalls, "有历史时走带历史的改写入口")
	assert.Zero(t, rewriter.plain)
	assert.Equal(t, "方案二的适用场景", store.gotKW, "改写结果用于关键词与向量两路")
	assert.Equal(t, "方案二的适用场景", rerank.gotQuery, "追问的 rerank 也用独立问题")

	// 检索引擎（无历史）：走单句改写，rerank 用原问句
	rewriter = &ctxFakeRewriter{out: "数据库 连接池 默认参数"}
	svc = NewSearchService(store, &ctxResolver{}, ctxFakeEmbedder{}, rerank)
	svc.SetQueryRewriter(rewriter)
	_, err = svc.Search(context.Background(), 10, "数据库连接池的默认参数是多少", 1, 20)
	require.NoError(t, err)
	assert.Equal(t, 1, rewriter.plain)
	assert.Zero(t, rewriter.ctxCalls)
	assert.Equal(t, "数据库 连接池 默认参数", store.gotKW)
	assert.Equal(t, "数据库连接池的默认参数是多少", rerank.gotQuery, "单句改写后 rerank 仍用原问句")
}
