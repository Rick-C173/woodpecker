//go:build integration

package repo

// 用户资料扩展的仓储集成测试：增量迁移生效、登录身份唯一约束、邮箱改绑原子性、头像存取。

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestUserProfilePatchIT 增量迁移在已有库上生效：新列与新唯一索引都存在。
func TestUserProfilePatchIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	var n int64
	if isSQLiteDB(itDB) {
		require.NoError(t, itDB.WithContext(ctx).Raw(`
			SELECT count(*) FROM pragma_table_info('users')
			WHERE name IN ('display_name','phone','pending_email','email_code_hash',
			               'email_code_expires_at','email_code_attempts','email_code_sent_at')`).Scan(&n).Error)
		assert.Equal(t, int64(7), n, "users 表应新增 7 个资料列")

		require.NoError(t, itDB.WithContext(ctx).Raw(`
			SELECT count(*) FROM sqlite_master
			WHERE type = 'index' AND name = 'uq_users_phone'`).Scan(&n).Error)
		assert.Equal(t, int64(1), n, "uq_users_phone 部分唯一索引应存在")

		require.NoError(t, itDB.WithContext(ctx).Raw(`
			SELECT count(*) FROM sqlite_master
			WHERE type = 'table' AND name = 'user_avatars'`).Scan(&n).Error)
		assert.Equal(t, int64(1), n, "user_avatars 表应存在")
	} else {
		require.NoError(t, itDB.WithContext(ctx).Raw(`
			SELECT count(*) FROM information_schema.columns
			WHERE table_name = 'users'
			  AND column_name IN ('display_name','phone','pending_email','email_code_hash',
			                      'email_code_expires_at','email_code_attempts','email_code_sent_at')`).Scan(&n).Error)
		assert.Equal(t, int64(7), n, "users 表应新增 7 个资料列")

		require.NoError(t, itDB.WithContext(ctx).Raw(`
			SELECT count(*) FROM pg_indexes
			WHERE tablename = 'users' AND indexname = 'uq_users_phone'`).Scan(&n).Error)
		assert.Equal(t, int64(1), n, "uq_users_phone 部分唯一索引应存在")

		require.NoError(t, itDB.WithContext(ctx).Raw(`
			SELECT count(*) FROM information_schema.tables WHERE table_name = 'user_avatars'`).Scan(&n).Error)
		assert.Equal(t, int64(1), n, "user_avatars 表应存在")
	}

	// 存量行：新列取默认值（display_name 空串、phone NULL）
	var count int64
	require.NoError(t, itDB.WithContext(context.Background()).Raw(
		`SELECT count(*) FROM users WHERE display_name = '' AND phone IS NULL`).Scan(&count).Error)
	itSeedUser(t, NewUserRepo(itDB), "migrated-alice", false)
	require.NoError(t, itDB.WithContext(context.Background()).Raw(
		`SELECT count(*) FROM users WHERE username = 'migrated-alice' AND display_name = '' AND phone IS NULL`).Scan(&count).Error)
	assert.Equal(t, int64(1), count)
}

// TestUserPhoneUniqueConflictIT 手机号全局唯一：部分唯一索引 + 哨兵错误。
func TestUserPhoneUniqueConflictIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	phone := "13800138000"

	a := itSeedUser(t, NewUserRepo(itDB), "alice", false)
	r := NewUserRepo(itDB)
	p := phone
	require.NoError(t, r.SetPhone(ctx, a.ID, &p))

	// 另一用户绑定同号 → 唯一冲突哨兵
	b := itSeedUser(t, NewUserRepo(itDB), "bob", false)
	err := r.SetPhone(ctx, b.ID, &p)
	var uc *UniqueConflictError
	require.ErrorAs(t, err, &uc)
	assert.Equal(t, UniquePhone, uc.Constraint)

	// 清除后可复用（空值不参与唯一性）
	require.NoError(t, r.SetPhone(ctx, a.ID, nil))
	require.NoError(t, r.SetPhone(ctx, b.ID, &p))

	// 手机号可作为登录身份查询
	u, err := r.GetByPhone(ctx, phone)
	require.NoError(t, err)
	assert.Equal(t, b.ID, u.ID)
}

// TestEmailChangeRepoIT 邮箱改绑的条件更新与原子性。
func TestEmailChangeRepoIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	id := itSeedUser(t, NewUserRepo(itDB), "alice", false).ID
	r := NewUserRepo(itDB)
	now := time.Now()

	codeHash := "aaaa"
	started, err := r.StartEmailChange(ctx, id, "new@corp.com", codeHash, now.Add(10*time.Minute), now, now.Add(-time.Minute))
	require.NoError(t, err)
	require.True(t, started)
	started, err = r.StartEmailChange(ctx, id, "other@corp.com", "bbbb", now.Add(10*time.Minute), now, now.Add(-time.Minute))
	require.NoError(t, err)
	assert.False(t, started, "同一用户的并发/重复请求不能越过 60 秒原子冷却")

	// 错误哈希 → false，且不改变任何状态
	ok, err := r.ConfirmEmailChange(ctx, id, "bbbb", now)
	require.NoError(t, err)
	assert.False(t, ok)
	u, err := r.GetByID(ctx, id)
	require.NoError(t, err)
	require.NotNil(t, u.PendingEmail)
	assert.Equal(t, "new@corp.com", *u.PendingEmail)
	// 种子用户无邮箱（NULL）→ 验证前 email 保持 NULL，不提前生效
	assert.Nil(t, u.Email, "验证通过前生效邮箱不应变化")

	// 正确哈希 → 邮箱生效、流程字段清空
	ok, err = r.ConfirmEmailChange(ctx, id, codeHash, now)
	require.NoError(t, err)
	assert.True(t, ok)
	u, err = r.GetByID(ctx, id)
	require.NoError(t, err)
	require.NotNil(t, u.Email)
	assert.Equal(t, "new@corp.com", *u.Email)
	assert.Nil(t, u.PendingEmail)
	assert.Nil(t, u.EmailCodeHash)

	// 目标邮箱被另一账号持有 → 唯一冲突
	other := itSeedUser(t, NewUserRepo(itDB), "bob", false).ID
	newHash := "cccc"
	started, err = r.StartEmailChange(ctx, other, "new@corp.com", newHash, now.Add(10*time.Minute), now, now.Add(-time.Minute))
	require.NoError(t, err)
	require.True(t, started)
	_, err = r.ConfirmEmailChange(ctx, other, newHash, now)
	var uc *UniqueConflictError
	require.ErrorAs(t, err, &uc)
	assert.Equal(t, UniqueEmail, uc.Constraint)
	// bob 的账号状态不受影响（验证码流程字段仍在）
	bu, err := r.GetByID(ctx, other)
	require.NoError(t, err)
	require.NotNil(t, bu.PendingEmail)
	assert.Equal(t, "new@corp.com", *bu.PendingEmail)
}

// TestUserAvatarRepoIT 头像的写入 / 读取 / 删除 / 存在性。
func TestUserAvatarRepoIT(t *testing.T) {
	itTruncate(t)
	ctx := context.Background()
	id := itSeedUser(t, NewUserRepo(itDB), "alice", false).ID
	r := NewUserAvatarRepo(itDB)

	exists, err := r.Exists(ctx, id)
	require.NoError(t, err)
	assert.False(t, exists)

	payload := []byte("fake-png-bytes")
	require.NoError(t, r.Upsert(ctx, id, payload))
	// 覆盖写入（替换旧头像）
	require.NoError(t, r.Upsert(ctx, id, []byte("new-png-bytes")))

	data, updatedAt, err := r.Get(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, []byte("new-png-bytes"), data)
	assert.False(t, updatedAt.IsZero())

	exists, err = r.Exists(ctx, id)
	require.NoError(t, err)
	assert.True(t, exists)

	// 删除用户级联删除头像（FK ON DELETE CASCADE）
	require.NoError(t, itDB.WithContext(ctx).Exec("DELETE FROM users WHERE id = ?", id).Error)
	var n int64
	require.NoError(t, itDB.WithContext(ctx).Raw("SELECT count(*) FROM user_avatars WHERE user_id = ?", id).Scan(&n).Error)
	assert.Equal(t, int64(0), n)

	require.NoError(t, r.Delete(ctx, id), "删除不存在的头像应幂等成功")
}
