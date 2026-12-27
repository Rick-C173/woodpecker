// Package testutil 测试替身与测试环境组装（仅测试使用，不参与生产路径）。
package testutil

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"woodpecker/internal/crypto"
	"woodpecker/internal/jwt"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
)

// ---- 用户存储替身 ----

type FakeUserRepo struct {
	mu                    sync.Mutex
	byName                map[string]*model.User
	nextID                int64
	ErrOnList             error // 注入 List 错误
	ErrOnSave             error // 注入 Save 错误
	ErrOnCreate           error // 注入 Create 错误
	ErrOnCount            error // 注入 Count 错误
	ErrOnCountAdmins      error // 注入 CountAdmins 错误
	ErrOnKBCount          error // 注入 CountKBMemberships 错误
	ErrOnUpdateLoginState error // 注入 UpdateLoginState 错误
	ErrOnUpdatePassword   error // 注入 UpdatePassword 错误
	// AcceptInviteHook 原子接受邀请回调（CreateUserWithInvite 用；由测试装配 fakeInviteRepo 注入）。
	AcceptInviteHook func(inviteID, userID int64) bool
}

func NewFakeUsers() *FakeUserRepo {
	return &FakeUserRepo{byName: map[string]*model.User{}, nextID: 1}
}

func (f *FakeUserRepo) Count(context.Context) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ErrOnCount != nil {
		return 0, f.ErrOnCount
	}
	return int64(len(f.byName)), nil
}

// CountAdmins 「可用管理员」计数，与 repo.UserRepo 同口径（is_admin=true 且 status=1）。
// 替身必须与真实现一致，否则「禁用 × 撤权」的组合态缺陷在单测里原理上不可测。
func (f *FakeUserRepo) CountAdmins(context.Context) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ErrOnCountAdmins != nil {
		return 0, f.ErrOnCountAdmins
	}
	var n int64
	for _, u := range f.byName {
		if model.IsManagementAdmin(u.EffectiveAdminRole()) && u.Status == model.UserStatusActive {
			n++
		}
	}
	return n, nil
}

// CountActiveByRole 指定角色可用人数（与 repo 同口径，兼容旧 is_admin）。
func (f *FakeUserRepo) CountActiveByRole(_ context.Context, role int16) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var n int64
	for _, u := range f.byName {
		if u.Status == model.UserStatusActive && u.EffectiveAdminRole() == role {
			n++
		}
	}
	return n, nil
}

func (f *FakeUserRepo) GetByUsername(_ context.Context, name string) (*model.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, ok := f.byName[name]; ok {
		cp := *u
		return &cp, nil
	}
	return nil, repo.ErrNotFound
}

// GetByEmail 按邮箱查找；邮箱统一小写比较。
func (f *FakeUserRepo) GetByEmail(_ context.Context, email string) (*model.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.byName {
		if u.Email != nil && strings.EqualFold(*u.Email, email) {
			cp := *u
			return &cp, nil
		}
	}
	return nil, repo.ErrNotFound
}

// GetByPhone 按手机号查找（登录身份之一）；精确匹配，与真实现一致。
func (f *FakeUserRepo) GetByPhone(_ context.Context, phone string) (*model.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.byName {
		if u.Phone != nil && *u.Phone == phone {
			cp := *u
			return &cp, nil
		}
	}
	return nil, repo.ErrNotFound
}

// CountByEmail 邮箱占用计数（FR-16 邀请查重）。
func (f *FakeUserRepo) CountByEmail(_ context.Context, email string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var n int64
	for _, u := range f.byName {
		if u.Email != nil && strings.EqualFold(*u.Email, email) {
			n++
		}
	}
	return n, nil
}

// CountByUsername 用户名占用计数（P1 邀请预校验）。
func (f *FakeUserRepo) CountByUsername(_ context.Context, username string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.byName[username]; ok {
		return 1, nil
	}
	return 0, nil
}

func (f *FakeUserRepo) GetByID(_ context.Context, id int64) (*model.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.byName {
		if u.ID == id {
			cp := *u
			return &cp, nil
		}
	}
	return nil, repo.ErrNotFound
}

func (f *FakeUserRepo) List(_ context.Context, q repo.UserListQuery) ([]model.User, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ErrOnList != nil {
		return nil, 0, f.ErrOnList
	}
	var all []model.User
	for _, u := range f.byName {
		if q.Keyword != "" && !contains(u.Username, q.Keyword) {
			continue
		}
		if q.Status != 0 && u.Status != q.Status {
			continue
		}
		all = append(all, *u)
	}
	total := int64(len(all))
	// 简单分页
	start := (q.Page - 1) * q.PerPage
	end := start + q.PerPage
	if start > len(all) {
		start = len(all)
	}
	if end > len(all) {
		end = len(all)
	}
	return all[start:end], total, nil
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func (f *FakeUserRepo) Create(_ context.Context, u *model.User) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ErrOnCreate != nil {
		return f.ErrOnCreate
	}
	if _, ok := f.byName[u.Username]; ok {
		return &repo.UniqueConflictError{Constraint: repo.UniqueUsername}
	}
	u.ID = f.nextID
	f.nextID++
	if u.AuthSource == 0 {
		u.AuthSource = model.AuthSourceLocal // 与 DB DEFAULT 1 / GORM default tag 一致
	}
	cp := *u
	f.byName[u.Username] = &cp
	u.ID = cp.ID
	return nil
}

// CreateUsers 事务语义替身：全部成功或全部失败（重复用户时不写入任何一条）。
func (f *FakeUserRepo) CreateUsers(_ context.Context, users []*model.User) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ErrOnCreate != nil {
		return f.ErrOnCreate
	}
	seen := make(map[string]bool, len(users))
	for _, u := range users {
		if _, ok := f.byName[u.Username]; ok || seen[u.Username] {
			return &repo.UniqueConflictError{Constraint: repo.UniqueUsername}
		}
		seen[u.Username] = true
	}
	for _, u := range users {
		u.ID = f.nextID
		f.nextID++
		if u.AuthSource == 0 {
			u.AuthSource = model.AuthSourceLocal
		}
		cp := *u
		f.byName[u.Username] = &cp
		u.ID = cp.ID
	}
	return nil
}

// CreateUsersIfEmpty 原子空库创建替身：互斥锁内检查并插入，与 UserRepo 的单事务语义一致。
func (f *FakeUserRepo) CreateUsersIfEmpty(_ context.Context, users []*model.User) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.byName) > 0 {
		return false, nil
	}
	if f.ErrOnCreate != nil {
		return false, f.ErrOnCreate
	}
	seen := make(map[string]bool, len(users))
	for _, u := range users {
		if _, ok := f.byName[u.Username]; ok || seen[u.Username] {
			return false, &repo.UniqueConflictError{Constraint: repo.UniqueUsername}
		}
		seen[u.Username] = true
	}
	for _, u := range users {
		u.ID = f.nextID
		f.nextID++
		if u.AuthSource == 0 {
			u.AuthSource = model.AuthSourceLocal
		}
		cp := *u
		f.byName[u.Username] = &cp
		u.ID = cp.ID
	}
	return true, nil
}

func (f *FakeUserRepo) Save(_ context.Context, u *model.User) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ErrOnSave != nil {
		return f.ErrOnSave
	}
	if _, ok := f.byName[u.Username]; !ok {
		return repo.ErrNotFound
	}
	cp := *u
	f.byName[u.Username] = &cp
	return nil
}

// SaveWithAdminGuard 与 repo 同口径：guardRole > 0 时校验该角色活跃管理员 >1 后原子应用列更新。
func (f *FakeUserRepo) SaveWithAdminGuard(_ context.Context, userID int64, cols map[string]any, guardRole int16) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ErrOnSave != nil {
		return false, f.ErrOnSave
	}
	var target *model.User
	var activeCount int
	for _, u := range f.byName {
		if u.ID == userID {
			target = u
		}
		if guardRole > 0 && u.Status == model.UserStatusActive {
			role := u.EffectiveAdminRole()
			legacySys := guardRole == model.UserRoleSysAdmin && u.AdminRole == 0 && u.IsAdmin
			if role == guardRole || legacySys {
				activeCount++
			}
		}
	}
	if target == nil {
		return false, nil
	}
	if guardRole > 0 && activeCount <= 1 {
		return false, nil
	}
	for k, v := range cols {
		switch k {
		case "status":
			target.Status = v.(int16)
		case "token_version":
			target.TokenVersion++ // 与真实现 SQL token_version + 1 同语义：忽略传入数值原子自增
		case "is_admin":
			target.IsAdmin = v.(bool)
		case "admin_role":
			target.AdminRole = v.(int16)
		case "failed_attempts":
			target.FailedAttempts = v.(int)
		case "locked_until":
			if v == nil {
				target.LockedUntil = nil
			} else {
				target.LockedUntil = v.(*time.Time)
			}
		case "updated_at":
			target.UpdatedAt = v.(time.Time)
		}
	}
	return true, nil
}

// CreateUserWithInvite 内存原子实现：先查重用户，再条件占用邀请，全部成功才落用户。
func (f *FakeUserRepo) CreateUserWithInvite(_ context.Context, u *model.User, inviteID int64, _ time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ErrOnCreate != nil {
		return false, f.ErrOnCreate
	}
	if _, ok := f.byName[u.Username]; ok {
		return false, &repo.UniqueConflictError{Constraint: repo.UniqueUsername}
	}
	for _, ex := range f.byName {
		if u.Email != nil && ex.Email != nil && strings.EqualFold(*ex.Email, *u.Email) {
			return false, &repo.UniqueConflictError{Constraint: repo.UniqueEmail}
		}
		if u.Phone != nil && ex.Phone != nil && *ex.Phone == *u.Phone {
			return false, &repo.UniqueConflictError{Constraint: repo.UniquePhone}
		}
	}
	if f.AcceptInviteHook != nil {
		if ok := f.AcceptInviteHook(inviteID, f.nextID); !ok {
			return false, nil
		}
	}
	u.ID = f.nextID
	f.nextID++
	if u.AuthSource == 0 {
		u.AuthSource = model.AuthSourceLocal
	}
	cp := *u
	f.byName[u.Username] = &cp
	return true, nil
}

func (f *FakeUserRepo) CountKBMemberships(_ context.Context, userID int64) (int64, error) {
	if f.ErrOnKBCount != nil {
		return 0, f.ErrOnKBCount
	}
	return 0, nil
}

// UpdateLoginState 登录链路按列写回失败计数与锁定时间（与真实现同语义，只动这两列）。
func (f *FakeUserRepo) UpdateLoginState(_ context.Context, userID int64, failedAttempts int, lockedUntil *time.Time) error {
	if f.ErrOnUpdateLoginState != nil {
		return f.ErrOnUpdateLoginState
	}
	return f.updateByID(userID, func(u *model.User) {
		u.FailedAttempts = failedAttempts
		u.LockedUntil = lockedUntil
	})
}

// UpdatePasswordCAS 与 repo 同口径：仅在 token_version == expectedVersion 时写密码并原子自增版本。
func (f *FakeUserRepo) UpdatePasswordCAS(_ context.Context, userID int64, expectedVersion int, passwordHash string, mustChange bool) (bool, error) {
	if f.ErrOnUpdatePassword != nil {
		return false, f.ErrOnUpdatePassword
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	applied := false
	err := f.updateByIDLocked(userID, func(u *model.User) {
		if u.TokenVersion != expectedVersion {
			return
		}
		u.PasswordHash = passwordHash
		u.MustChangePassword = mustChange
		u.TokenVersion++
		if mustChange {
			u.FailedAttempts = 0
			u.LockedUntil = nil
		}
		applied = true
	})
	return applied, err
}

// RecordLoginFailure 与真实现同口径：互斥锁内按最新计数自增、过期锁定窗口归零、达阈值写锁定时间。
func (f *FakeUserRepo) RecordLoginFailure(_ context.Context, userID int64, threshold int, lockDuration time.Duration, now time.Time) (*time.Time, error) {
	if f.ErrOnUpdateLoginState != nil {
		return nil, f.ErrOnUpdateLoginState
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var locked *time.Time
	err := f.updateByIDLocked(userID, func(u *model.User) {
		failed := u.FailedAttempts + 1
		if u.LockedUntil != nil && !u.LockedUntil.After(now) {
			failed = 1
		}
		if threshold > 0 && failed >= threshold {
			l := now.Add(lockDuration)
			locked = &l
		} else {
			locked = nil
		}
		u.FailedAttempts = failed
		u.LockedUntil = locked
	})
	if err != nil {
		return nil, err
	}
	return locked, nil
}

// UpdateFields 按列更新（个人资料用）：只允许资料列，username 恒不可改。
func (f *FakeUserRepo) UpdateFields(_ context.Context, userID int64, cols map[string]any) error {
	if _, ok := cols["username"]; ok {
		return errors.New("username 不可修改")
	}
	return f.updateByID(userID, func(u *model.User) { applyUserFields(u, cols) })
}

// SetPhone 设置/清除手机号；重复手机号按唯一冲突处理（模拟 uq_users_phone）。
func (f *FakeUserRepo) SetPhone(_ context.Context, userID int64, phone *string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if phone != nil {
		for _, u := range f.byName {
			if u.ID != userID && u.Phone != nil && *u.Phone == *phone {
				return &repo.UniqueConflictError{Constraint: repo.UniquePhone}
			}
		}
	}
	return f.updateByIDLocked(userID, func(u *model.User) { u.Phone = phone })
}

// StartEmailChange 原子检查冷却并记录待验证邮箱与验证码。
func (f *FakeUserRepo) StartEmailChange(_ context.Context, userID int64, email, codeHash string, expiresAt, sentAt, cooldownBefore time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.byName {
		if u.ID != userID {
			continue
		}
		if u.EmailCodeSentAt != nil && !u.EmailCodeSentAt.Before(cooldownBefore) {
			return false, nil
		}
		u.PendingEmail = &email
		u.EmailCodeHash = &codeHash
		u.EmailCodeExpiresAt = &expiresAt
		u.EmailCodeAttempts = 0
		u.EmailCodeSentAt = &sentAt
		return true, nil
	}
	return false, repo.ErrNotFound
}

// RestoreEmailChangeOnSendFailure 仅当当前哈希仍是本次新码时恢复旧流程状态。
func (f *FakeUserRepo) RestoreEmailChangeOnSendFailure(_ context.Context, userID int64, codeHash string, previous *model.User) error {
	return f.updateByID(userID, func(u *model.User) {
		if u.EmailCodeHash == nil || *u.EmailCodeHash != codeHash {
			return
		}
		u.PendingEmail = previous.PendingEmail
		u.EmailCodeHash = previous.EmailCodeHash
		u.EmailCodeExpiresAt = previous.EmailCodeExpiresAt
		u.EmailCodeAttempts = previous.EmailCodeAttempts
		u.EmailCodeSentAt = previous.EmailCodeSentAt
	})
}

// BumpEmailCodeAttempts 验证码错误一次。
func (f *FakeUserRepo) BumpEmailCodeAttempts(_ context.Context, userID int64) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.byName {
		if u.ID == userID && u.EmailCodeHash != nil {
			u.EmailCodeAttempts++
			return u.EmailCodeAttempts, nil
		}
	}
	return 0, repo.ErrNotFound
}

// ConfirmEmailChange 原子确认：哈希匹配且未过期才生效；目标邮箱被并发占用按唯一冲突处理。
func (f *FakeUserRepo) ConfirmEmailChange(_ context.Context, userID int64, codeHash string, now time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var target *model.User
	for _, u := range f.byName {
		if u.ID == userID {
			target = u
			break
		}
	}
	if target == nil || target.EmailCodeHash == nil || *target.EmailCodeHash != codeHash ||
		target.EmailCodeExpiresAt == nil || !now.Before(*target.EmailCodeExpiresAt) || target.PendingEmail == nil {
		return false, nil
	}
	// 另一账号已持有目标邮箱 → 模拟 uq_users_email 冲突
	for _, u := range f.byName {
		if u.ID != userID && u.Email != nil && *u.Email == *target.PendingEmail {
			return false, &repo.UniqueConflictError{Constraint: repo.UniqueEmail}
		}
	}
	email := *target.PendingEmail
	target.Email = &email
	target.PendingEmail, target.EmailCodeHash, target.EmailCodeExpiresAt, target.EmailCodeSentAt = nil, nil, nil, nil
	target.EmailCodeAttempts = 0
	cp := *target
	f.byName[target.Username] = &cp
	return true, nil
}

// ClearEmailChange 放弃改绑。
func (f *FakeUserRepo) ClearEmailChange(_ context.Context, userID int64) error {
	return f.updateByID(userID, func(u *model.User) {
		u.PendingEmail, u.EmailCodeHash, u.EmailCodeExpiresAt, u.EmailCodeSentAt = nil, nil, nil, nil
		u.EmailCodeAttempts = 0
	})
}

// updateByID 按主键原位修改（map 以 username 为键，先查 ID 定位再改副本）。
func (f *FakeUserRepo) updateByID(userID int64, fn func(u *model.User)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.updateByIDLocked(userID, fn)
}

func (f *FakeUserRepo) updateByIDLocked(userID int64, fn func(u *model.User)) error {
	for name, u := range f.byName {
		if u.ID == userID {
			fn(u)
			cp := *u
			f.byName[name] = &cp
			return nil
		}
	}
	return repo.ErrNotFound
}

// applyUserFields 把列名 → 值映射应用到用户（仅资料列）。
func applyUserFields(u *model.User, cols map[string]any) {
	for k, v := range cols {
		switch k {
		case "display_name":
			u.DisplayName = v.(string)
		case "phone":
			u.Phone = v.(*string)
		case "pending_email":
			u.PendingEmail = v.(*string)
		case "email_code_hash":
			u.EmailCodeHash = v.(*string)
		case "email_code_expires_at":
			u.EmailCodeExpiresAt = v.(*time.Time)
		case "email_code_attempts":
			u.EmailCodeAttempts = v.(int)
		case "email_code_sent_at":
			u.EmailCodeSentAt = v.(*time.Time)
		}
	}
}

// Snapshot 按用户名取副本（断言用）。
func (f *FakeUserRepo) Snapshot(name string) *model.User {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, ok := f.byName[name]; ok {
		cp := *u
		return &cp
	}
	return nil
}

// Mutate 原位修改用户字段（断言前置状态用）。
func (f *FakeUserRepo) Mutate(name string, fn func(u *model.User)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, ok := f.byName[name]; ok {
		fn(u)
	}
}

// MutateByID 按用户 ID 原位修改字段（断言前置状态用）。
func (f *FakeUserRepo) MutateByID(userID int64, fn func(u *model.User)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for name, u := range f.byName {
		if u.ID == userID {
			fn(u)
			cp := *u
			f.byName[name] = &cp
			return
		}
	}
}

// ---- 头像替身 ----

// FakeAvatarRepo 内存头像存储（满足 service.AvatarRepo）。
type FakeAvatarRepo struct {
	mu   sync.Mutex
	data map[int64][]byte
}

func NewFakeAvatars() *FakeAvatarRepo {
	return &FakeAvatarRepo{data: map[int64][]byte{}}
}

func (f *FakeAvatarRepo) Upsert(_ context.Context, userID int64, d []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := make([]byte, len(d))
	copy(cp, d)
	f.data[userID] = cp
	return nil
}

func (f *FakeAvatarRepo) Get(_ context.Context, userID int64) ([]byte, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.data[userID]
	if !ok {
		return nil, time.Time{}, repo.ErrNotFound
	}
	cp := make([]byte, len(d))
	copy(cp, d)
	return cp, time.Now(), nil
}

func (f *FakeAvatarRepo) Delete(_ context.Context, userID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.data, userID)
	return nil
}

func (f *FakeAvatarRepo) Exists(_ context.Context, userID int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.data[userID]
	return ok, nil
}

// ---- 设置与审计替身 ----

type FakeSettingRepo struct {
	Vals    map[string]bool
	StrVals map[string]string // Set 写入的字符串值（key → 原始 JSON）
	Err     error
}

func (f *FakeSettingRepo) GetBool(context.Context, string, bool) (bool, error) {
	if f.Err != nil {
		return false, f.Err
	}
	return f.Vals["self_register_enabled"], nil
}

// GetString 字符串设置（exclusion_rules 用；返回 def，可按需扩展）。
func (f *FakeSettingRepo) GetString(_ context.Context, key, def string) (string, error) {
	if f.Err != nil {
		return def, f.Err
	}
	if v, ok := f.StrVals[key]; ok {
		return v, nil
	}
	return def, nil
}

// Set 记录写入（settings 管理用）。
func (f *FakeSettingRepo) Set(_ context.Context, key string, value []byte, _ int64) error {
	if f.Err != nil {
		return f.Err
	}
	if f.StrVals == nil {
		f.StrVals = map[string]string{}
	}
	f.StrVals[key] = string(value)
	switch key {
	case "self_register_enabled":
		var b bool
		_ = json.Unmarshal(value, &b)
		if f.Vals == nil {
			f.Vals = map[string]bool{}
		}
		f.Vals["self_register_enabled"] = b
	}
	return nil
}

// FakeQueue 摄取任务入队替身（记录 task_id）。
type FakeQueue struct {
	IDs []int64
	Err error
}

func (f *FakeQueue) EnqueueIngest(_ context.Context, taskID int64) error {
	if f.Err != nil {
		return f.Err
	}
	f.IDs = append(f.IDs, taskID)
	return nil
}

type FakeAuditRepo struct {
	mu       sync.Mutex
	Entries  []model.AuditLog
	FailNext bool // 注入写入失败
}

func (f *FakeAuditRepo) Add(_ context.Context, a *model.AuditLog) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.FailNext {
		f.FailNext = false
		return errors.New("inject audit failure")
	}
	f.Entries = append(f.Entries, *a)
	return nil
}

func (f *FakeAuditRepo) Count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.Entries)
}

// CountAction 统计指定动作的审计条数（断言用）。
func (f *FakeAuditRepo) CountAction(action string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, e := range f.Entries {
		if e.Action == action {
			n++
		}
	}
	return n
}

// List 审计查询（筛选分页；from/to 语义为 [from, to)）。
func (f *FakeAuditRepo) List(_ context.Context, q repo.AuditQuery) ([]repo.AuditRow, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PerPage < 1 || q.PerPage > 100 {
		q.PerPage = 20
	}
	all := make([]repo.AuditRow, 0, len(f.Entries))
	for _, e := range f.Entries {
		if q.UserID > 0 && (e.UserID == nil || *e.UserID != q.UserID) {
			continue
		}
		if q.Action != "" && e.Action != q.Action {
			continue
		}
		if q.ObjectType != "" && e.ObjectType != q.ObjectType {
			continue
		}
		if q.From != nil && e.CreatedAt.Before(*q.From) {
			continue
		}
		if q.To != nil && !e.CreatedAt.Before(*q.To) {
			continue
		}
		row := repo.AuditRow{ID: e.ID, UserID: e.UserID, Action: e.Action, ObjectType: e.ObjectType,
			ObjectID: e.ObjectID, IP: e.IP, CreatedAt: e.CreatedAt}
		if len(e.Detail) > 0 {
			var d map[string]any
			_ = json.Unmarshal(e.Detail, &d)
			row.Detail = d
		}
		all = append(all, row)
	}
	// created_at DESC：倒序返回（Entries 为写入顺序）
	rev := make([]repo.AuditRow, 0, len(all))
	for i := len(all) - 1; i >= 0; i-- {
		rev = append(rev, all[i])
	}
	total := int64(len(rev))
	lo := (q.Page - 1) * q.PerPage
	if lo > len(rev) {
		lo = len(rev)
	}
	hi := lo + q.PerPage
	if hi > len(rev) {
		hi = len(rev)
	}
	return rev[lo:hi], total, nil
}

// Stats 返回注入的统计值（G5 FeedbackLookup 接口）；nil 时按 Rows 长度兜底零值。
type FakeFeedbackStats struct {
	Total      int64
	Last7Days  int64
	Last30Days int64
	ByReason   []repo.FeedbackReasonCount
	ByKB       []repo.FeedbackKBCount
}

// FakeFeedbackRepo 反馈查询替身（M7：管理端筛选分页；G5：统计）。
type FakeFeedbackRepo struct {
	Rows  []repo.FeedbackAdminRow
	Stats *FakeFeedbackStats
}

// FeedbackStats 统计替身：注入 Stats；未注入时按 Rows 长度给出最小一致结果。
func (f *FakeFeedbackRepo) FeedbackStats(_ context.Context) (*repo.FeedbackStats, error) {
	if f.Stats != nil {
		return &repo.FeedbackStats{
			Total: f.Stats.Total, Last7Days: f.Stats.Last7Days, Last30Days: f.Stats.Last30Days,
			ByReason: f.Stats.ByReason, ByKB: f.Stats.ByKB,
		}, nil
	}
	return &repo.FeedbackStats{Total: int64(len(f.Rows)), ByReason: []repo.FeedbackReasonCount{}, ByKB: []repo.FeedbackKBCount{}}, nil
}

func (f *FakeFeedbackRepo) ListFeedbacks(_ context.Context, q repo.FeedbackQuery) ([]repo.FeedbackAdminRow, int64, error) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PerPage < 1 || q.PerPage > 100 {
		q.PerPage = 20
	}
	all := make([]repo.FeedbackAdminRow, 0, len(f.Rows))
	for _, r := range f.Rows {
		if q.KBID > 0 && r.KBID != q.KBID {
			continue
		}
		if q.Reason > 0 && r.Reason != q.Reason {
			continue
		}
		if q.From != nil && r.CreatedAt.Before(*q.From) {
			continue
		}
		if q.To != nil && !r.CreatedAt.Before(*q.To) {
			continue
		}
		all = append(all, r)
	}
	total := int64(len(all))
	lo := (q.Page - 1) * q.PerPage
	if lo > len(all) {
		lo = len(all)
	}
	hi := lo + q.PerPage
	if hi > len(all) {
		hi = len(all)
	}
	return all[lo:hi], total, nil
}

// ---- API Token 替身----

type FakeAPITokenRepo struct {
	mu     sync.Mutex
	byID   map[int64]*model.APIToken
	nextID int64
	Err    error
}

func NewFakeAPITokens() *FakeAPITokenRepo {
	return &FakeAPITokenRepo{byID: map[int64]*model.APIToken{}, nextID: 1}
}

func (f *FakeAPITokenRepo) Create(_ context.Context, m *model.APIToken) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return f.Err
	}
	m.ID = f.nextID
	f.nextID++
	cp := *m
	f.byID[cp.ID] = &cp
	return nil
}

func (f *FakeAPITokenRepo) CountByUser(_ context.Context, userID int64) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return 0, f.Err
	}
	var n int64
	for _, t := range f.byID {
		if t.UserID == userID && t.RevokedAt == nil {
			n++
		}
	}
	return n, nil
}

// CreateWithinLimit 与真实现同口径：互斥锁内按未吊销且未过期计数，未达 limit 才插入。
func (f *FakeAPITokenRepo) CreateWithinLimit(_ context.Context, m *model.APIToken, limit int, now time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return false, f.Err
	}
	var n int
	for _, t := range f.byID {
		if t.UserID == m.UserID && t.RevokedAt == nil && (t.ExpiresAt == nil || !t.ExpiresAt.Before(now)) {
			n++
		}
	}
	if n >= limit {
		return false, nil
	}
	m.ID = f.nextID
	f.nextID++
	if m.CreatedAt.IsZero() {
		m.CreatedAt = now
	}
	cp := *m
	f.byID[cp.ID] = &cp
	return true, nil
}

func (f *FakeAPITokenRepo) ListByUser(_ context.Context, userID int64) ([]model.APIToken, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var rows []model.APIToken
	for _, t := range f.byID {
		if t.UserID == userID {
			rows = append(rows, *t)
		}
	}
	// created_at 倒序（与真实现一致）
	for i := 0; i < len(rows); i++ {
		for j := i + 1; j < len(rows); j++ {
			if rows[j].CreatedAt.After(rows[i].CreatedAt) {
				rows[i], rows[j] = rows[j], rows[i]
			}
		}
	}
	return rows, nil
}

func (f *FakeAPITokenRepo) GetByHash(_ context.Context, tokenHash string) (*model.APIToken, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, t := range f.byID {
		if t.TokenHash == tokenHash {
			cp := *t
			return &cp, nil
		}
	}
	return nil, repo.ErrNotFound
}

func (f *FakeAPITokenRepo) Revoke(_ context.Context, id, userID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return f.Err
	}
	t, ok := f.byID[id]
	if !ok || t.UserID != userID || t.RevokedAt != nil {
		return repo.ErrNotFound
	}
	now := time.Now()
	t.RevokedAt = &now
	return nil
}

func (f *FakeAPITokenRepo) TouchLastUsed(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t, ok := f.byID[id]; ok {
		now := time.Now()
		t.LastUsedAt = &now
	}
	return nil
}

// Snapshot 按 ID 取副本（断言用）。
func (f *FakeAPITokenRepo) Snapshot(id int64) *model.APIToken {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t, ok := f.byID[id]; ok {
		cp := *t
		return &cp
	}
	return nil
}

// Mutate 原位修改 token 字段（模拟过期时间流逝等场景）。
func (f *FakeAPITokenRepo) Mutate(id int64, fn func(t *model.APIToken)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t, ok := f.byID[id]; ok {
		fn(t)
	}
}

// ---- 环境组装 ----

type TestEnv struct {
	Users    *FakeUserRepo
	Audit    *FakeAuditRepo
	Settings *FakeSettingRepo
	KBs      *FakeKBRepo
	Issuer   *jwt.Issuer

	AuthSvc  *service.AuthService
	AdminSvc *service.UserAdminService
	KBSvc    *service.KBService
	AuditSvc *service.AuditService
	BaseTime time.Time
}

func NewTestEnv(t *testing.T, settings map[string]bool) *TestEnv {
	t.Helper()
	users := NewFakeUsers()
	audit := &FakeAuditRepo{}
	issuer := jwt.NewIssuer("test-secret", time.Hour)
	auditSvc := service.NewAuditService(audit)
	kbs := NewFakeKBs()
	kbs.Users = users
	env := &TestEnv{
		Users:    users,
		Audit:    audit,
		Settings: &FakeSettingRepo{Vals: settings},
		KBs:      kbs,
		Issuer:   issuer,
		AuditSvc: auditSvc,
		BaseTime: time.Now(),
	}
	env.AuthSvc = service.NewAuthService(users, env.Settings, auditSvc, issuer)
	env.AdminSvc = service.NewUserAdminService(users, auditSvc)
	env.KBSvc = service.NewKBService(kbs, auditSvc)
	env.AuthSvc.SetClock(func() time.Time { return env.BaseTime })
	env.AdminSvc.SetClock(func() time.Time { return env.BaseTime })
	env.KBSvc.SetClock(func() time.Time { return env.BaseTime })
	return env
}

func (e *TestEnv) SeedUser(t *testing.T, name, pw string, isAdmin bool) *model.User {
	t.Helper()
	hash, err := crypto.HashPassword(pw)
	require.NoError(t, err)
	u := &model.User{Username: name, PasswordHash: hash, IsAdmin: isAdmin, Status: model.UserStatusActive}
	require.NoError(t, e.Users.Create(context.Background(), u))
	return e.Users.Snapshot(name)
}
