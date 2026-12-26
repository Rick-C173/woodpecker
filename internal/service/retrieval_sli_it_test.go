//go:build integration

package service_test

import (
	"context"
	"fmt"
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

type staticQueryEmbedder struct {
	vec []float32
}

func (s staticQueryEmbedder) Embed(context.Context, llm.ResolvedConfig, []string) ([][]float32, error) {
	return [][]float32{s.vec}, nil
}

type constScoreReranker struct {
	score float64
}

func (c constScoreReranker) Rerank(_ context.Context, _ llm.ResolvedConfig, _ string, docs []string) ([]float64, error) {
	out := make([]float64, len(docs))
	for i := range out {
		out[i] = c.score
	}
	return out, nil
}

type fixedStoreError struct {
	err error
}

func (f fixedStoreError) HybridSearch(context.Context, int64, []float32, string, int, int64, repo.SearchThresholds) ([]repo.SearchHit, error) {
	return nil, f.err
}

// seedRetrievalKB 在测试库创建独立用户/知识库/文档/分块，测试结束仅按主键清理自建数据（不 TRUNCATE 共享库）。
func seedRetrievalKB(t *testing.T, db *gorm.DB, contents []string, vec []float32) int64 {
	t.Helper()
	ctx := context.Background()
	now := time.Now()
	suffix := uuid.NewString()[:12]

	u := &model.User{Username: "nb4obs-" + suffix, PasswordHash: "x", Status: model.UserStatusActive, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, repo.NewUserRepo(db).Create(ctx, u))
	kb := &model.KnowledgeBase{Name: "nb4obs-" + suffix, CreatedBy: u.ID, Visibility: model.KBVisibilityPrivate, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, repo.NewKBRepo(db).Create(ctx, kb))
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM knowledge_bases WHERE id = ?", kb.ID).Error
		_ = db.Exec("DELETE FROM users WHERE id = ?", u.ID).Error
	})

	d := &model.Document{KBID: kb.ID, Type: model.DocTypeUpload, Name: "obs-doc.md", Status: model.DocStatusReady, CreatedBy: u.ID, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, repo.NewDocumentRepo(db).CreateDocument(ctx, d))

	isSQLite := db.Name() == "sqlite"
	for i, content := range contents {
		fp := fmt.Sprintf("dir/f%d.md", i)
		if isSQLite {
			require.NoError(t, db.Exec(`INSERT INTO chunks
				(document_id, kb_id, file_id, content, chunk_index, file_path, embedding, embedding_dim, created_at, updated_at)
				VALUES (?, ?, NULL, ?, ?, ?, ?, ?, ?, ?)`,
				d.ID, kb.ID, content, i, fp, model.EncodeVector(vec), len(vec), now, now).Error)
		} else {
			require.NoError(t, db.Exec(`INSERT INTO chunks
				(document_id, kb_id, file_id, content, chunk_index, file_path, embedding, embedding_dim, created_at, updated_at)
				VALUES (?, ?, NULL, ?, ?, ?, ?::vector, ?, ?, ?)`,
				d.ID, kb.ID, content, i, fp, pgvector.NewVector(vec).String(), len(vec), now, now).Error)
		}
	}
	return kb.ID
}

func TestRetrievalSLIRealDB(t *testing.T) {
	db := testdb.OpenT(t)
	t.Logf("retrieval IT 数据库方言: %s", db.Name())

	kbID := seedRetrievalKB(t, db, []string{
		"苹果香蕉橘子检索精排资料甲",
		"苹果香蕉橘子检索精排资料乙",
	}, []float32{1, 0, 0, 0})

	// 先用真实仓储制造一次真实 SQL 错误（表名不存在），用于 error 桶注入，不改动任何表结构。
	var dummy []map[string]any
	realSQLErr := db.Raw("SELECT * FROM woodpecker_nb4_obs_missing_table").Scan(&dummy).Error
	require.Error(t, realSQLErr, "应取得真实数据库 SQL 错误")

	searchRepo := repo.NewSearchRepo(db)
	resolver := &fakeSearchResolver{}

	for _, source := range []string{metrics.RetrievalSourceSearchPage, metrics.RetrievalSourceChat} {
		t.Run("source_"+source, func(t *testing.T) {
			beforeRet := counterSnapshot(t, "woodpecker_retrieval_requests_total")
			beforeStage := counterSnapshot(t, "woodpecker_stage_calls_total")
			beforeRerank := counterSnapshot(t, "woodpecker_rerank_step_total")

			// nonzero ×3：真实 HybridSearch 返回 >0 候选，reranker 给有效分数 -> 最终 items > 0。
			svcNonzero := service.NewSearchService(searchRepo, resolver, staticQueryEmbedder{vec: []float32{1, 0, 0, 0}}, constScoreReranker{score: 0.9})
			for i := 0; i < 3; i++ {
				if source == metrics.RetrievalSourceSearchPage {
					res, err := svcNonzero.Search(context.Background(), kbID, "苹果", 1, 20)
					require.NoError(t, err)
					require.NotEmpty(t, res.Items)
				} else {
					items, err := svcNonzero.SearchTopN(context.Background(), kbID, "苹果", 5)
					require.NoError(t, err)
					require.NotEmpty(t, items)
				}
			}

			// zero_raw_candidates ×3：正交向量（距离 1.0 > 0.85）+ 无交集关键词 -> HybridSearch 0 行，不进 tryRerank。
			svcZeroRaw := service.NewSearchService(searchRepo, resolver, staticQueryEmbedder{vec: []float32{0, 1, 0, 0}}, &fakeSearchReranker{scores: []float64{0.9}})
			for i := 0; i < 3; i++ {
				if source == metrics.RetrievalSourceSearchPage {
					res, err := svcZeroRaw.Search(context.Background(), kbID, "zzqvwx", 1, 20)
					require.NoError(t, err)
					require.Empty(t, res.Items)
					assert.False(t, res.Reranked)
				} else {
					items, err := svcZeroRaw.SearchTopN(context.Background(), kbID, "zzqvwx", 5)
					require.NoError(t, err)
					require.Empty(t, items)
				}
			}

			// zero_after_rerank_filter ×3：原始候选 >0，min_relevance=0.99 高于 fake 分数 -> 最终 items == 0。
			svcZeroFiltered := service.NewSearchService(searchRepo, &fakeSearchResolver{rerankParams: `{"min_relevance":0.99}`}, staticQueryEmbedder{vec: []float32{1, 0, 0, 0}}, constScoreReranker{score: 0.1})
			for i := 0; i < 3; i++ {
				if source == metrics.RetrievalSourceSearchPage {
					res, err := svcZeroFiltered.Search(context.Background(), kbID, "苹果", 1, 20)
					require.NoError(t, err)
					require.Empty(t, res.Items)
					assert.True(t, res.Reranked, "已执行精排但因阈值截空")
				} else {
					items, err := svcZeroFiltered.SearchTopN(context.Background(), kbID, "苹果", 5)
					require.NoError(t, err)
					require.Empty(t, items)
				}
			}

			// error ×3：混合检索 SQL 真实报错 -> result=error，search_hybrid stage_calls error +1。
			svcErr := service.NewSearchService(fixedStoreError{err: realSQLErr}, resolver, staticQueryEmbedder{vec: []float32{1, 0, 0, 0}}, nil)
			for i := 0; i < 3; i++ {
				if source == metrics.RetrievalSourceSearchPage {
					_, err := svcErr.Search(context.Background(), kbID, "苹果", 1, 20)
					require.ErrorIs(t, err, realSQLErr)
				} else {
					_, err := svcErr.SearchTopN(context.Background(), kbID, "苹果", 5)
					require.ErrorIs(t, err, realSQLErr)
				}
			}

			afterRet := counterSnapshot(t, "woodpecker_retrieval_requests_total")
			afterStage := counterSnapshot(t, "woodpecker_stage_calls_total")
			afterRerank := counterSnapshot(t, "woodpecker_rerank_step_total")

			var total float64
			for _, r := range []string{
				metrics.RetrievalNonzero, metrics.RetrievalZeroRawCandidates,
				metrics.RetrievalZeroAfterRerankFilter, metrics.RetrievalError,
			} {
				d := counterDelta(beforeRet, afterRet, "source", source, "result", r)
				total += d
				assert.InDelta(t, 3, d, 0, "source=%s result=%s 增量应为 3", source, r)
			}
			assert.InDelta(t, 12, total, 0, "四桶增量之和恰为 12")
			assert.InDelta(t, 12, sumLabelCounterDelta(beforeRet, afterRet, "source", source), 0)

			// 正交验证：search_hybrid 9 次 SQL 成功（含 3 次 0 行）+ 3 次 error；rerank 6 次 applied（nonzero + 截空各 3）。
			assert.InDelta(t, 9, counterDelta(beforeStage, afterStage, "stage", metrics.StageSearchHybrid, "outcome", metrics.StageOutcomeSuccess), 0)
			assert.InDelta(t, 3, counterDelta(beforeStage, afterStage, "stage", metrics.StageSearchHybrid, "outcome", metrics.StageOutcomeError), 0)
			assert.InDelta(t, 6, counterDelta(beforeRerank, afterRerank, "outcome", metrics.RerankApplied), 0)
			assert.InDelta(t, 0, counterDelta(beforeRerank, afterRerank, "outcome", metrics.RerankUnconfigured), 0)
			assert.InDelta(t, 0, counterDelta(beforeRerank, afterRerank, "outcome", metrics.RerankFailed), 0)
		})
	}
}
