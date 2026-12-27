//go:build integration

package repo

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
)

// TestSaveGeneratedMessageMissingModelEntryIT 生成期间所用模型条目被管理员删除（ON DELETE SET NULL 只处理已存在行），
// 收尾写入不得因 model_entry_id 外键失败丢掉整篇回答，应降级为 model_entry_id=NULL 保住正文。
func TestSaveGeneratedMessageMissingModelEntryIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	_, kb, docs := itSeedDocKB(t, "doc.md")
	cr := NewConversationRepo(itDB)

	conv := &model.Conversation{KBID: kb.ID, UserID: docs[0].CreatedBy}
	require.NoError(t, cr.CreateConversation(ctx, conv))

	missingEntryID := int64(987654321) // 模拟生成期间已被删除的条目 ID（库中不存在）
	m := &model.Message{
		ConversationID: conv.ID, Role: model.MsgRoleAssistant, Content: "完整回答正文不能丢",
		ModelEntryID: &missingEntryID,
	}
	applied, err := cr.SaveGeneratedMessage(ctx, m, 0, nil, false)
	require.NoError(t, err, "溯源模型条目已被删除不应导致整篇回答外键失败")
	assert.True(t, applied)

	got, err := cr.GetMessageByID(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, "完整回答正文不能丢", got.Content)
	assert.Nil(t, got.ModelEntryID, "已不存在的模型条目应落 NULL")
}
