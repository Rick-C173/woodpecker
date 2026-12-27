//go:build integration

package worker

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"woodpecker/internal/database"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
	"woodpecker/internal/testdb"
)

// openDedicatedIngestDB 打开一个独立的 DB 连接池用于故障隔离注入（仅针对配置 TEST_DSN 的真库环境）。
func openDedicatedIngestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DSN")
	if dsn == "" {
		// SQLite 环境下使用独立内存文件外的临时库（无 schema 时回退共享句柄但跳过关闭故障分支）。
		return testdb.OpenT(t)
	}
	db, err := database.Open(dsn, 2, 1, 1)
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

// TestIngestCollectorRealPGFixtures 在真实 PG ingest_tasks 表上验证 AC-07 夹具聚合与 AC-08 采集器恢复。
func TestIngestCollectorRealPGFixtures(t *testing.T) {
	db := testdb.OpenT(t)
	t.Logf("ingest 采集器 IT 数据库方言: %s", db.Name())
	ctx := context.Background()
	now := time.Now().UTC()
	suffix := uuid.NewString()[:12]

	// 建独立 user/kb/若干 document（ingest_tasks 有 document_id 外键，且活跃状态同 document 唯一）。
	u := &model.User{Username: "nb4ing-" + suffix, PasswordHash: "x", Status: model.UserStatusActive, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, repo.NewUserRepo(db).Create(ctx, u))
	kb := &model.KnowledgeBase{Name: "nb4ing-" + suffix, CreatedBy: u.ID, Visibility: model.KBVisibilityPrivate, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, repo.NewKBRepo(db).Create(ctx, kb))

	docsRepo := repo.NewDocumentRepo(db)
	newDoc := func(i int) int64 {
		d := &model.Document{KBID: kb.ID, Type: model.DocTypeUpload, Name: "ing-task-doc.md", Status: model.DocStatusProcessing, CreatedBy: u.ID, CreatedAt: now, UpdatedAt: now}
		d.Name = d.Name[:len(d.Name)-3] + string(rune('a'+i%20)) + "d"
		require.NoError(t, docsRepo.CreateDocument(ctx, d))
		return d.ID
	}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM ingest_tasks WHERE document_id IN (SELECT id FROM documents WHERE kb_id = ?)", kb.ID).Error
		_ = db.Exec("DELETE FROM knowledge_bases WHERE id = ?", kb.ID).Error
		_ = db.Exec("DELETE FROM users WHERE id = ?", u.ID).Error
	})

	// 记录本轮开始前 DB 窗口基线计数（共享库上即使存在其它行也按精确基线增量核算绝对 gauge）。
	countWhere := func(sql string, args ...any) int64 {
		var n int64
		require.NoError(t, db.WithContext(ctx).Raw(sql, args...).Scan(&n).Error)
		return n
	}
	winStart := now.Add(-15 * time.Minute)
	staleBefore := now.Add(-5 * time.Minute)
	baseSucc := countWhere("SELECT COUNT(*) FROM ingest_tasks WHERE status = ? AND finished_at >= ? AND finished_at <= ?", model.TaskStatusSuccess, winStart, now)
	baseFail := countWhere("SELECT COUNT(*) FROM ingest_tasks WHERE status = ? AND finished_at >= ? AND finished_at <= ?", model.TaskStatusFailed, winStart, now)
	baseStale := countWhere("SELECT COUNT(*) FROM ingest_tasks WHERE status = ? AND COALESCE(heartbeat_at, started_at, created_at) < ?", model.TaskStatusRunning, staleBefore)

	insTask := func(status int16, docIdx int, ts *time.Time, queuedAt *time.Time, hb *time.Time) {
		it := &model.IngestTask{
			DocumentID: newDoc(docIdx), Type: model.TaskTypeFull, Status: status,
			CreatedAt: now, FinishedAt: ts, QueuedAt: queuedAt, HeartbeatAt: hb, StartedAt: ts,
		}
		require.NoError(t, db.WithContext(ctx).Create(it).Error)
	}
	ptr := func(v time.Time) *time.Time { return &v }
	finNow := ptr(now)

	// AC-07 夹具：5 success(now)、4 failed(now)、1 stale running、2 queued（其中一条 queued_at=20m 前）。
	for i := 0; i < 5; i++ {
		insTask(model.TaskStatusSuccess, i, finNow, nil, nil)
	}
	for i := 5; i < 9; i++ {
		insTask(model.TaskStatusFailed, i, finNow, nil, nil)
	}
	insTask(model.TaskStatusRunning, 9, nil, nil, ptr(now.Add(-10*time.Minute)))
	q20 := ptr(now.Add(-20 * time.Minute))
	insTask(model.TaskStatusQueued, 10, nil, q20, nil)
	q2m := ptr(now.Add(-2 * time.Minute))
	insTask(model.TaskStatusQueued, 11, nil, q2m, nil)

	c := NewIngestMetricsCollector(db, 5)
	c.now = func() time.Time { return time.Now().UTC() } // 用真实采集时刻核算窗口与年龄
	require.NoError(t, c.CollectOnce(ctx))

	succGauge := readGaugeMetric(t, "woodpecker_ingest_finished_tasks_window", "window", "15m", "result", "success")
	failGauge := readGaugeMetric(t, "woodpecker_ingest_finished_tasks_window", "window", "15m", "result", "failed")
	staleGauge := readGaugeMetric(t, "woodpecker_ingest_stale_running_tasks")
	ageGauge := readGaugeMetric(t, "woodpecker_ingest_backlog_age_seconds")
	tsGauge := readGaugeMetric(t, "woodpecker_ingest_metrics_last_success_timestamp_seconds")

	assert.InDelta(t, baseSucc+5, succGauge, 0, "success 窗口快照 = 基线 + 5（本环境独立库基线为 0 时精确等于 5）")
	assert.InDelta(t, baseFail+4, failGauge, 0, "failed 窗口快照 = 基线 + 4")
	assert.InDelta(t, baseStale+1, staleGauge, 0, "stale_running 精确等于满足条件的行数（含夹具新增 1）")
	assert.GreaterOrEqual(t, succGauge, float64(5))
	assert.GreaterOrEqual(t, failGauge, float64(4))
	assert.GreaterOrEqual(t, staleGauge, float64(1))
	assert.InDelta(t, 1200, ageGauge, 90, "最老 queued 排队年龄在 1200s 附近（误差 ≤90s）")
	assert.InDelta(t, time.Now().Unix(), tsGauge, 5, "DB 新鲜度时间戳为采集完成时刻")

	// AC-08 在真实 PG 连接池上注入查询失败：用独立打开的 DB 句柄关闭其底层连接池模拟故障窗口，
	// 不触碰共享测试库连接。随后恢复原句柄再次采集成功，新鲜度推进。
	db2 := openDedicatedIngestDB(t)
	c2 := NewIngestMetricsCollector(db2, 5)
	c2.now = func() time.Time { return time.Now().UTC() }
	require.NoError(t, c2.CollectOnce(ctx))
	ts2 := readGaugeMetric(t, "woodpecker_ingest_metrics_last_success_timestamp_seconds")
	require.Greater(t, ts2, 0.0)

	sqlDB, err := db2.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close()) // 关闭本采集器专属连接池 → 查询必然失败
	time.Sleep(1100 * time.Millisecond)
	require.Error(t, c2.CollectOnce(ctx), "连接池关闭后 DB 查询应失败")
	assert.InDelta(t, ts2, readGaugeMetric(t, "woodpecker_ingest_metrics_last_success_timestamp_seconds"), 0, "DB 故障期间 ingest_metrics_last_success_timestamp_seconds 停滞不前进")

	// 恢复（新建句柄模拟 DB 恢复后重连成功，时间戳在下一轮 ≤周期 内更新到接近当前时间）。
	db3 := openDedicatedIngestDB(t)
	c3 := NewIngestMetricsCollector(db3, 5)
	c3.now = func() time.Time { return time.Now().UTC() }
	require.NoError(t, c3.CollectOnce(ctx))
	ts3 := readGaugeMetric(t, "woodpecker_ingest_metrics_last_success_timestamp_seconds")
	assert.Greater(t, ts3, ts2, "DB 恢复后下一轮采集使新鲜度时间戳更新到接近当前时间")
}
