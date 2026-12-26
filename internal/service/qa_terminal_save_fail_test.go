package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/llm"
	"woodpecker/internal/metrics"
	"woodpecker/internal/model"
	"woodpecker/internal/service"
)

type appliedOverrideStore struct {
	*fakeConvStore
	applied bool
	err     error
}

func (s *appliedOverrideStore) SaveGeneratedMessage(ctx context.Context, m *model.Message, genVersion int64, cs []model.MessageCitation, clearFeedbacks bool) (bool, error) {
	if s.err != nil {
		return false, s.err
	}
	if !s.applied {
		return false, nil
	}
	return s.fakeConvStore.SaveGeneratedMessage(ctx, m, genVersion, cs, clearFeedbacks)
}

// 补充回归 QA OBS-RISK-08：落库失败的 zero_hit / partial 绝不进入成功桶；persist applied=false 必须计 failed。
func TestQATerminalPersistFailureNotCountedAsSuccess(t *testing.T) {
	cases := []struct {
		name     string
		isZero   bool
		midErr   bool
		wantCode string
	}{
		{"zero_hit_save_error_falls_to_failed_internal", true, false, metrics.QACodeInternal},
		{"partial_save_error_not_partial", false, true, metrics.QACodeInternal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseStore := newFakeConvStore()
			conv := baseStore.conv(100)
			st := &appliedOverrideStore{fakeConvStore: baseStore, err: errors.New("pg: write failed")}
			var stream service.ChatStreamer = streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
				return deltaStream("正文[1]"), nil
			})
			if tc.midErr {
				stream = streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
					return midErrStream("半截[1]", errors.New("upstream broke")), nil
				})
			}
			var search service.ChatSearcher = &fakeChatSearch{}
			if tc.isZero {
				search = &fakeChatSearch{empty: true}
			}
			svc := newBasicChatSvc(st, stream, &fakeChatResolver{}, search)

			beforeC := counterSnapshot(t, "woodpecker_qa_terminal_total")
			beforeH := histogramCountSnapshot(t)
			ch, err := svc.Ask(context.Background(), conv.ID, 100, false, "问")
			require.NoError(t, err)
			events := drainChat(ch)

			afterC := counterSnapshot(t, "woodpecker_qa_terminal_total")
			afterH := histogramCountSnapshot(t)
			assertSingleQATerminal(t, beforeC, afterC, beforeH, afterH, metrics.QAOpAsk, metrics.QAOutcomeFailed, tc.wantCode)
			assert.InDelta(t, 0, counterDelta(beforeC, afterC, "outcome", metrics.QAOutcomeZeroHit), 0)
			assert.InDelta(t, 0, counterDelta(beforeC, afterC, "outcome", metrics.QAOutcomePartial), 0)
			for _, e := range events {
				assert.NotEqual(t, "done", e.Type, "落库失败绝不能发 done")
			}
		})
	}

	// 代际 fencing applied=false（gerr=nil）同样计 failed/INTERNAL。
	t.Run("persist_applied_false_fencing_failed", func(t *testing.T) {
		baseStore := newFakeConvStore()
		conv := baseStore.conv(100)
		st := &appliedOverrideStore{fakeConvStore: baseStore, applied: false}
		svc := newBasicChatSvc(st, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			return deltaStream("回答[1]"), nil
		}), &fakeChatResolver{}, &fakeChatSearch{})

		beforeC := counterSnapshot(t, "woodpecker_qa_terminal_total")
		beforeH := histogramCountSnapshot(t)
		// replaceMsgID=0 新插入分支在 repo 中 applied 恒 true，这里用 Regenerate（replaceMsgID>0）验证 applied=false 路径：
		_ = baseStore.message(conv.ID, model.MsgRoleUser, "原提问")
		am := baseStore.message(conv.ID, model.MsgRoleAssistant, "旧答案")
		ch, err := svc.Regenerate(context.Background(), am.ID, 100, false)
		require.NoError(t, err)
		events := drainChat(ch)
		assertSingleQATerminal(t, beforeC, counterSnapshot(t, "woodpecker_qa_terminal_total"), beforeH, histogramCountSnapshot(t),
			metrics.QAOpRegenerate, metrics.QAOutcomeFailed, metrics.QACodeInternal)
		for _, e := range events {
			assert.NotEqual(t, "done", e.Type)
		}
	})
}
