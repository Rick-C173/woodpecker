//go:build integration

package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"woodpecker/internal/llm"
	"woodpecker/internal/metrics"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
	"woodpecker/internal/testdb"
)

type itRealChatResolver struct{}

func (r *itRealChatResolver) GetDefault(context.Context, int16) (llm.ResolvedConfig, error) {
	return llm.ResolvedConfig{ModelName: "it-model"}, nil // EntryID=0 → messages.model_entry_id 写 NULL，无外键依赖
}

type fencingChatStore struct {
	*repo.ConversationRepo
	onBeforeSave func(m *model.Message)
}

func (f *fencingChatStore) SaveGeneratedMessage(ctx context.Context, m *model.Message, genVersion int64, cs []model.MessageCitation, clearFeedbacks bool) (bool, error) {
	if f.onBeforeSave != nil && m.ID > 0 {
		f.onBeforeSave(m)
	}
	return f.ConversationRepo.SaveGeneratedMessage(ctx, m, genVersion, cs, clearFeedbacks)
}

type itQAWorld struct {
	kbID   int64
	userID int64
	convID int64
	store  *repo.ConversationRepo
}

// seedITQAWorld 建独立用户/知识库/文档（可选带向量分块）/会话，t.Cleanup 仅按主键删除自建数据。
func seedITQAWorld(t *testing.T, db *gorm.DB, withChunks bool) *itQAWorld {
	t.Helper()
	ctx := context.Background()
	now := time.Now()
	suffix := uuid.NewString()[:12]
	u := &model.User{Username: "nb4qa-" + suffix, PasswordHash: "x", Status: model.UserStatusActive, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, repo.NewUserRepo(db).Create(ctx, u))
	kb := &model.KnowledgeBase{Name: "nb4qa-" + suffix, CreatedBy: u.ID, Visibility: model.KBVisibilityPrivate, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, repo.NewKBRepo(db).Create(ctx, kb))
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM knowledge_bases WHERE id = ?", kb.ID).Error
		_ = db.Exec("DELETE FROM users WHERE id = ?", u.ID).Error
	})

	d := &model.Document{KBID: kb.ID, Type: model.DocTypeUpload, Name: "qa-fixture.md", Status: model.DocStatusReady, CreatedBy: u.ID, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, repo.NewDocumentRepo(db).CreateDocument(ctx, d))
	if withChunks {
		for i, content := range []string{"苹果香蕉橘子检索精排资料甲", "苹果香蕉橘子检索精排资料乙"} {
			fp := "docs/f" + string(rune('0'+i)) + ".md"
			vec := []float32{1, 0, 0, 0}
			if db.Name() == "sqlite" {
				require.NoError(t, db.Exec(`INSERT INTO chunks (document_id, kb_id, content, chunk_index, file_path, embedding, embedding_dim, created_at, updated_at)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, d.ID, kb.ID, content, i, fp, model.EncodeVector(vec), len(vec), now, now).Error)
			} else {
				require.NoError(t, db.Exec(`INSERT INTO chunks (document_id, kb_id, content, chunk_index, file_path, embedding, embedding_dim, created_at, updated_at)
					VALUES (?, ?, ?, ?, ?, ?::vector, ?, ?, ?)`, d.ID, kb.ID, content, i, fp, pgvector.NewVector(vec).String(), len(vec), now, now).Error)
			}
		}
	}

	store := repo.NewConversationRepo(db)
	conv := &model.Conversation{KBID: kb.ID, UserID: u.ID, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, store.CreateConversation(ctx, conv))
	return &itQAWorld{kbID: kb.ID, userID: u.ID, convID: conv.ID, store: store}
}

func assistantRows(t *testing.T, db *gorm.DB, convID int64) []repo.MessageRow {
	t.Helper()
	rows, err := repo.NewConversationRepo(db).ListMessages(context.Background(), convID)
	require.NoError(t, err)
	var out []repo.MessageRow
	for _, r := range rows {
		if r.Role == model.MsgRoleAssistant {
			out = append(out, r)
		}
	}
	return out
}

func TestQATerminalRealPGPersistenceAndFencing(t *testing.T) {
	db := testdb.OpenT(t)
	t.Logf("qa_terminal IT 数据库方言: %s", db.Name())

	execWithDeltas := func(t *testing.T, opWant, outWant, codeWant string, buildCh func() <-chan service.ChatEvent) map[string]bool {
		t.Helper()
		beforeC := counterSnapshot(t, "woodpecker_qa_terminal_total")
		beforeH := histogramCountSnapshot(t)
		events := drainChat(buildCh())
		assertSingleQATerminal(t, beforeC, counterSnapshot(t, "woodpecker_qa_terminal_total"), beforeH, histogramCountSnapshot(t),
			opWant, outWant, codeWant)
		typeSet := map[string]bool{}
		for _, e := range events {
			typeSet[e.Type] = true
		}
		return typeSet
	}

	newSearch := func(store service.SearchStore, resolver *fakeSearchResolver, reranker service.SearchReranker, vec []float32) *service.SearchService {
		return service.NewSearchService(store, resolver, staticQueryEmbedder{vec: vec}, reranker)
	}

	// 1) grounded_done（code=OK）：真实检索有命中 + 模型写 [1] + 真 PG 落库 done。
	t.Run("grounded_done", func(t *testing.T) {
		w := seedITQAWorld(t, db, true)
		search := newSearch(repo.NewSearchRepo(db), &fakeSearchResolver{}, constScoreReranker{score: 0.9}, []float32{1, 0, 0, 0})
		svc := service.NewChatService(w.store, &fakeChatMembers{role: 1}, &itRealChatResolver{}, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			return deltaStream("苹果富含维生素[1]。"), nil
		}), search)

		types := execWithDeltas(t, metrics.QAOpAsk, metrics.QAOutcomeGroundedDone, metrics.QACodeOK, func() <-chan service.ChatEvent {
			ch, err := svc.Ask(context.Background(), w.convID, w.userID, false, "苹果")
			require.NoError(t, err)
			return ch
		})
		assert.True(t, types["done"] && types["citations"] && !types["error"])
		rows := assistantRows(t, db, w.convID)
		require.Len(t, rows, 1)
		assert.False(t, rows[0].Interrupted)
		require.NotEmpty(t, rows[0].Citations, "有效引用行已随消息落库")
	})

	// 2) uncited_done（code=NO_CITATION）：检索有命中但模型不写 [n]。
	t.Run("uncited_done", func(t *testing.T) {
		w := seedITQAWorld(t, db, true)
		search := newSearch(repo.NewSearchRepo(db), &fakeSearchResolver{}, constScoreReranker{score: 0.9}, []float32{1, 0, 0, 0})
		svc := service.NewChatService(w.store, &fakeChatMembers{role: 1}, &itRealChatResolver{}, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			return deltaStream("没有标注引用编号的回答。"), nil
		}), search)

		types := execWithDeltas(t, metrics.QAOpAsk, metrics.QAOutcomeUncitedDone, metrics.QACodeNoCitation, func() <-chan service.ChatEvent {
			ch, err := svc.Ask(context.Background(), w.convID, w.userID, false, "苹果")
			require.NoError(t, err)
			return ch
		})
		assert.True(t, types["done"] && !types["citations"])
		rows := assistantRows(t, db, w.convID)
		require.Len(t, rows, 1)
		assert.False(t, rows[0].Interrupted)
		assert.Empty(t, rows[0].Citations)
	})

	// 3) zero_hit（code=ZERO_HIT）：真实检索 0 原始候选，固定文案 done 落库，上游 chat 调用 0 次，llm_chat stage_calls 0 增量，retrieval source=chat。
	t.Run("zero_hit_real_search_no_llm_call", func(t *testing.T) {
		w := seedITQAWorld(t, db, true)
		search := newSearch(repo.NewSearchRepo(db), &fakeSearchResolver{}, constScoreReranker{score: 0.9}, []float32{0, 1, 0, 0})
		chatCalls := 0
		stream := streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			chatCalls++
			return deltaStream("不该调用"), nil
		})
		svc := service.NewChatService(w.store, &fakeChatMembers{role: 1}, &itRealChatResolver{}, stream, search)

		beforeStage := counterSnapshot(t, "woodpecker_stage_calls_total")
		beforeRet := counterSnapshot(t, "woodpecker_retrieval_requests_total")
		types := execWithDeltas(t, metrics.QAOpAsk, metrics.QAOutcomeZeroHit, metrics.QACodeZeroHit, func() <-chan service.ChatEvent {
			ch, err := svc.Ask(context.Background(), w.convID, w.userID, false, "zzqvwx")
			require.NoError(t, err)
			return ch
		})
		afterStage := counterSnapshot(t, "woodpecker_stage_calls_total")
		afterRet := counterSnapshot(t, "woodpecker_retrieval_requests_total")
		assert.True(t, types["done"] && !types["error"])
		assert.Equal(t, 0, chatCalls, "zero_hit 不调用上游 chat 模型")
		assert.InDelta(t, 0, sumLabelCounterDelta(beforeStage, afterStage, "stage", metrics.StageLLMChat), 0)
		assert.InDelta(t, 1, counterDelta(beforeRet, afterRet, "source", metrics.RetrievalSourceChat, "result", metrics.RetrievalZeroRawCandidates), 0,
			"真实问答入口检索 source=chat 标签验证")
		rows := assistantRows(t, db, w.convID)
		require.Len(t, rows, 1)
		assert.Contains(t, rows[0].Content, "没有找到")
	})

	// 4) partial（code=LLM_001 / CLIENT_CANCEL）真 PG 落库 interrupted=true，断连无人读 channel 不漏记。
	t.Run("partial_midstream_error", func(t *testing.T) {
		w := seedITQAWorld(t, db, false)
		svc := service.NewChatService(w.store, &fakeChatMembers{role: 1}, &itRealChatResolver{}, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			return midErrStream("中断前已生成文字[1]", errors.New("midstream-error")), nil
		}), &fakeChatSearch{})
		types := execWithDeltas(t, metrics.QAOpAsk, metrics.QAOutcomePartial, metrics.QACodeLLM001, func() <-chan service.ChatEvent {
			ch, err := svc.Ask(context.Background(), w.convID, w.userID, false, "问")
			require.NoError(t, err)
			return ch
		})
		assert.True(t, types["error"] && !types["done"])
		rows := assistantRows(t, db, w.convID)
		require.Len(t, rows, 1)
		assert.True(t, rows[0].Interrupted)
		assert.Equal(t, "中断前已生成文字[1]", rows[0].Content)
	})

	t.Run("partial_client_disconnect_unread_channel", func(t *testing.T) {
		w := seedITQAWorld(t, db, false)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		svc := service.NewChatService(w.store, &fakeChatMembers{role: 1}, &itRealChatResolver{}, streamerFunc(func(sctx context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			ch := make(chan llm.ChatDelta, 4)
			go func() {
				defer close(ch)
				ch <- llm.ChatDelta{Content: "客户端关闭前的残段"}
				cancel()
				<-sctx.Done()
			}()
			return ch, nil
		}), &fakeChatSearch{})

		beforeC := counterSnapshot(t, "woodpecker_qa_terminal_total")
		beforeH := histogramCountSnapshot(t)
		ch, err := svc.Ask(ctx, w.convID, w.userID, false, "问")
		require.NoError(t, err)
		// 在完全不读取 ch 的情况下，指标与落库已由服务端独立完成。
		require.Eventually(t, func() bool {
			return counterDelta(beforeC, counterSnapshot(t, "woodpecker_qa_terminal_total"),
				"operation", metrics.QAOpAsk, "outcome", metrics.QAOutcomePartial, "code", metrics.QACodeClientCancel) >= 1
		}, 2*time.Second, 10*time.Millisecond, "不读取 channel 时服务端也必须完成 partial 终态观测")
		drainChat(ch) // 完成屏障后再次精确核对无重复
		assertSingleQATerminal(t, beforeC, counterSnapshot(t, "woodpecker_qa_terminal_total"), beforeH, histogramCountSnapshot(t),
			metrics.QAOpAsk, metrics.QAOutcomePartial, metrics.QACodeClientCancel)
		rows := assistantRows(t, db, w.convID)
		require.Len(t, rows, 1)
		assert.True(t, rows[0].Interrupted)
		assert.Contains(t, rows[0].Content, "残段")
	})

	// 5) failed：建流 500 / 检索 SQL 失败 / 空流 / 代际 fencing 拒绝（真 PG gen_version 守卫）。
	t.Run("failed_create_stream_500", func(t *testing.T) {
		w := seedITQAWorld(t, db, false)
		svc := service.NewChatService(w.store, &fakeChatMembers{role: 1}, &itRealChatResolver{}, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			return nil, errors.New("upstream HTTP 500")
		}), &fakeChatSearch{})
		types := execWithDeltas(t, metrics.QAOpAsk, metrics.QAOutcomeFailed, metrics.QACodeLLM001, func() <-chan service.ChatEvent {
			ch, err := svc.Ask(context.Background(), w.convID, w.userID, false, "问")
			require.NoError(t, err)
			return ch
		})
		assert.True(t, types["error"])
		assert.Empty(t, assistantRows(t, db, w.convID))
	})

	t.Run("failed_retrieval_sql_error_real", func(t *testing.T) {
		w := seedITQAWorld(t, db, true)
		var dummy []map[string]any
		realErr := db.Raw("SELECT broken_sql_token FROM woodpecker_no_such_tbl_nb4").Scan(&dummy).Error
		require.Error(t, realErr)
		searchSvc := service.NewSearchService(fixedStoreError{err: realErr}, &fakeSearchResolver{}, staticQueryEmbedder{vec: []float32{1, 0, 0, 0}}, nil)
		svc := service.NewChatService(w.store, &fakeChatMembers{role: 1}, &itRealChatResolver{}, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			return deltaStream("不该调用"), nil
		}), searchSvc)
		types := execWithDeltas(t, metrics.QAOpAsk, metrics.QAOutcomeFailed, metrics.QACodeRetrieval001, func() <-chan service.ChatEvent {
			ch, err := svc.Ask(context.Background(), w.convID, w.userID, false, "苹果")
			require.NoError(t, err)
			return ch
		})
		assert.True(t, types["error"])
		assert.Empty(t, assistantRows(t, db, w.convID))
	})

	t.Run("failed_empty_stream", func(t *testing.T) {
		w := seedITQAWorld(t, db, false)
		svc := service.NewChatService(w.store, &fakeChatMembers{role: 1}, &itRealChatResolver{}, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			return deltaStream(), nil
		}), &fakeChatSearch{})
		types := execWithDeltas(t, metrics.QAOpAsk, metrics.QAOutcomeFailed, metrics.QACodeLLM002, func() <-chan service.ChatEvent {
			ch, err := svc.Ask(context.Background(), w.convID, w.userID, false, "问")
			require.NoError(t, err)
			return ch
		})
		assert.True(t, types["error"])
		assert.Empty(t, assistantRows(t, db, w.convID))
	})

	t.Run("failed_fencing_rejected_real_gen_version", func(t *testing.T) {
		w := seedITQAWorld(t, db, false)
		ctx := context.Background()
		um := &model.Message{ConversationID: w.convID, Role: model.MsgRoleUser, Content: "原提问", CreatedAt: time.Now().Add(-time.Second)}
		require.NoError(t, w.store.CreateMessage(ctx, um))
		m := &model.Message{ConversationID: w.convID, Role: model.MsgRoleAssistant, Content: "旧的好答案", Interrupted: false, CreatedAt: time.Now()}
		require.NoError(t, w.store.CreateMessage(ctx, m))
		wrapped := &fencingChatStore{ConversationRepo: w.store}
		wrapped.onBeforeSave = func(target *model.Message) {
			require.NoError(t, db.Exec("UPDATE messages SET gen_version = gen_version + 1, continuing = true WHERE id = ?", target.ID).Error)
		}
		svc := service.NewChatService(wrapped, &fakeChatMembers{role: 1}, &itRealChatResolver{}, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			return deltaStream("旧代际迟到正文[1]"), nil
		}), &fakeChatSearch{})
		types := execWithDeltas(t, metrics.QAOpRegenerate, metrics.QAOutcomeFailed, metrics.QACodeInternal, func() <-chan service.ChatEvent {
			ch, err := svc.Regenerate(ctx, m.ID, w.userID, false)
			require.NoError(t, err)
			return ch
		})
		assert.True(t, types["error"])
		assert.False(t, types["done"], "代际 fencing 拒绝绝不发 done")
		var content string
		require.NoError(t, db.Raw("SELECT content FROM messages WHERE id = ?", m.ID).Scan(&content).Error)
		assert.Equal(t, "旧的好答案", content)
	})

	// 6) cancelled（code=CLIENT_CANCEL）：首 token 前客户端主动取消且无 partial 落库，无人读 channel 不漏记。
	t.Run("cancelled_before_first_token_real_db", func(t *testing.T) {
		w := seedITQAWorld(t, db, false)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		svc := service.NewChatService(w.store, &fakeChatMembers{role: 1}, &itRealChatResolver{}, streamerFunc(func(sctx context.Context, _ llm.ResolvedConfig, _ llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			ch := make(chan llm.ChatDelta)
			go func() {
				defer close(ch)
				<-sctx.Done()
			}()
			return ch, nil
		}), &fakeChatSearch{})

		beforeC := counterSnapshot(t, "woodpecker_qa_terminal_total")
		beforeH := histogramCountSnapshot(t)
		ch, err := svc.Ask(ctx, w.convID, w.userID, false, "问")
		require.NoError(t, err)
		cancel()
		require.Eventually(t, func() bool {
			return counterDelta(beforeC, counterSnapshot(t, "woodpecker_qa_terminal_total"),
				"operation", metrics.QAOpAsk, "outcome", metrics.QAOutcomeCancelled, "code", metrics.QACodeClientCancel) >= 1
		}, 2*time.Second, 10*time.Millisecond, "不读取 channel 时也必须计 cancelled")
		drainChat(ch)
		assertSingleQATerminal(t, beforeC, counterSnapshot(t, "woodpecker_qa_terminal_total"), beforeH, histogramCountSnapshot(t),
			metrics.QAOpAsk, metrics.QAOutcomeCancelled, metrics.QACodeClientCancel)
		assert.Empty(t, assistantRows(t, db, w.convID), "首 token 前取消不落占位 assistant 消息")
	})

	// 7) citation_retry：内部决策点计数 +1，SSE reset 与落库正文/引用 source_index 不变。
	t.Run("citation_retry_real_db", func(t *testing.T) {
		w := seedITQAWorld(t, db, true)
		search := newSearch(repo.NewSearchRepo(db), &fakeSearchResolver{}, constScoreReranker{score: 0.9}, []float32{1, 0, 0, 0})
		calls := 0
		svc := service.NewChatService(w.store, &fakeChatMembers{role: 1}, &itRealChatResolver{}, streamerFunc(func(context.Context, llm.ResolvedConfig, llm.ChatRequest) (<-chan llm.ChatDelta, error) {
			calls++
			if calls == 1 {
				return deltaStream("首次越界[77]"), nil
			}
			return deltaStream("修正后带有效引用[1]"), nil
		}), search)

		beforeRetry := testutilToFloat64QACitationRetry(t)
		types := execWithDeltas(t, metrics.QAOpAsk, metrics.QAOutcomeGroundedDone, metrics.QACodeOK, func() <-chan service.ChatEvent {
			ch, err := svc.Ask(context.Background(), w.convID, w.userID, false, "苹果营养")
			require.NoError(t, err)
			return ch
		})
		assert.True(t, types["reset"], "SSE reset 帧序列保持不变")
		assert.InDelta(t, 1, testutilToFloat64QACitationRetry(t)-beforeRetry, 0, "内部决策点 citation_retry +1")
		rows := assistantRows(t, db, w.convID)
		require.Len(t, rows, 1)
		require.NotEmpty(t, rows[0].Citations)
		assert.Equal(t, 1, rows[0].Citations[0].SourceIndex)
		assert.NotContains(t, rows[0].Content, "[77]")
	})

	body := scrapeMetricsText(t)
	qaFam := parsePrometheusText(t, body)["woodpecker_qa_terminal_total"]
	require.NotNil(t, qaFam)
	assert.LessOrEqual(t, len(qaFam.GetMetric()), 60)
}
