//go:build integration

// P2-A 真库集成：继续生成占位的原子抢占/释放（防并发重复续写）。
package repo

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
)

func TestContinuationClaimIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	users := NewUserRepo(itDB)
	kbs := NewKBRepo(itDB)
	convs := NewConversationRepo(itDB)
	u := itSeedUser(t, users, "cont", true)

	kb := &model.KnowledgeBase{Name: "继续生成库", CreatedBy: u.ID}
	require.NoError(t, kbs.Create(ctx, kb))
	conv := &model.Conversation{KBID: kb.ID, UserID: u.ID, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	require.NoError(t, convs.CreateConversation(ctx, conv))
	msg := &model.Message{ConversationID: conv.ID, Role: model.MsgRoleAssistant, Content: "前半段", Interrupted: true, CreatedAt: time.Now()}
	require.NoError(t, convs.CreateMessage(ctx, msg))

	ok, err := convs.ClaimMessageForContinuation(ctx, msg.ID, 30)
	require.NoError(t, err)
	assert.True(t, ok, "interrupted 且未占位 → 抢占成功")

	ok, err = convs.ClaimMessageForContinuation(ctx, msg.ID, 30)
	require.NoError(t, err)
	assert.False(t, ok, "并发第二次抢占失败")

	// 释放后可再次抢占
	require.NoError(t, convs.ReleaseContinuation(ctx, msg.ID))
	ok, err = convs.ClaimMessageForContinuation(ctx, msg.ID, 30)
	require.NoError(t, err)
	assert.True(t, ok)

	// 超时占位可被重新抢占，心跳后恢复不可抢占
	staleAt := time.Now().Add(-2 * time.Hour)
	require.NoError(t, itDB.Model(&model.Message{}).Where("id = ?", msg.ID).
		Updates(map[string]any{"continuing": true, "continuing_at": staleAt}).Error)
	ok, err = convs.ClaimMessageForContinuation(ctx, msg.ID, 30)
	require.NoError(t, err)
	assert.True(t, ok, "陈旧占位允许抢占")
	require.NoError(t, convs.HeartbeatContinuation(ctx, msg.ID))
	ok, err = convs.ClaimMessageForContinuation(ctx, msg.ID, 30)
	require.NoError(t, err)
	assert.False(t, ok, "心跳后不再超时")

	n, err := convs.ReleaseStaleContinuations(ctx, 30)
	require.NoError(t, err)
	assert.Zero(t, n, "刚心跳的占位不应被清扫")

	// 未中断消息不可抢占
	normal := &model.Message{ConversationID: conv.ID, Role: model.MsgRoleAssistant, Content: "完整回答", CreatedAt: time.Now()}
	require.NoError(t, convs.CreateMessage(ctx, normal))
	ok, err = convs.ClaimMessageForContinuation(ctx, normal.ID, 30)
	require.NoError(t, err)
	assert.False(t, ok)
}
