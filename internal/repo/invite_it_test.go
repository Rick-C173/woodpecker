//go:build integration

package repo

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
)

func TestInviteUpsertDoesNotBackfillIDAndSentStatusIsTokenScopedIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	r := NewInviteRepo(itDB)
	actor := itSeedUser(t, NewUserRepo(itDB), "inviter", true)
	m := &model.Invite{
		Email: "p3-invite@example.com", TokenHash: "token-a", Status: model.InviteStatusPending,
		ExpiresAt: time.Now().Add(time.Hour), SendStatus: model.InviteSentNotSent, CreatedBy: actor.ID,
	}
	require.NoError(t, r.Upsert(ctx, m))
	assert.Zero(t, m.ID, "原生 ON CONFLICT Upsert 不应被假设回填 ID")

	saved, err := r.GetByEmail(ctx, m.Email)
	require.NoError(t, err)
	require.NotZero(t, saved.ID)
	require.NoError(t, r.MarkSentIfUnchanged(ctx, saved.ID, "token-a", 1, ""))
	saved, err = r.GetByID(ctx, saved.ID)
	require.NoError(t, err)
	assert.Equal(t, int16(1), saved.SendStatus)
	assert.Equal(t, 1, saved.SendCount)

	// 模拟管理员已重发：旧 token 的迟到发送结果不得覆盖新状态或增加计数。
	require.NoError(t, r.MarkSentIfUnchanged(ctx, saved.ID, "token-old", model.InviteSentFailed, "late"))
	saved, err = r.GetByID(ctx, saved.ID)
	require.NoError(t, err)
	assert.Equal(t, int16(1), saved.SendStatus)
	assert.Nil(t, saved.SendError)
	assert.Equal(t, 1, saved.SendCount)
}
