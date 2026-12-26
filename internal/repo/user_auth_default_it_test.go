//go:build integration

package repo

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/model"
)

// TestLocalUserAuthSourceDBDefaultIT 未显式设置 AuthSource 的本地建号必须落 1（DB DEFAULT 1），OIDC 显式 2 仍落 2。
func TestLocalUserAuthSourceDBDefaultIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	r := NewUserRepo(itDB)

	u := &model.User{Username: "local-default", PasswordHash: "h", Status: model.UserStatusActive}
	require.NoError(t, r.Create(ctx, u))
	got, err := r.GetByID(ctx, u.ID)
	require.NoError(t, err)
	assert.Equal(t, model.AuthSourceLocal, got.AuthSource, "UserRepo.Create 未填 AuthSource 时 GORM 不得把 0 写库覆盖 DB DEFAULT 1")

	batch := []*model.User{
		{Username: "batch-1", PasswordHash: "h", Status: model.UserStatusActive},
		{Username: "batch-2", PasswordHash: "h", Status: model.UserStatusActive, AuthSource: model.AuthSourceOIDC},
	}
	require.NoError(t, r.CreateUsers(ctx, batch))
	for _, b := range batch {
		g, err := r.GetByID(ctx, b.ID)
		require.NoError(t, err)
		if b.Username == "batch-1" {
			assert.Equal(t, model.AuthSourceLocal, g.AuthSource)
		} else {
			assert.Equal(t, model.AuthSourceOIDC, g.AuthSource)
		}
	}
}
