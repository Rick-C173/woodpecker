// adminctl 管理员恢复工具（仅服务器文件权限可用，不暴露 HTTP）：
//
//	adminctl list
//	adminctl set-role --username <u> --role user|sysadmin|tenant_admin|ops_viewer
//	adminctl reset-password --username <u>
//	adminctl bootstrap            # 按 BOOTSTRAP_MODE=env 的配置补齐缺失管理员
//
// 用于双管理员互斥、无超级管理员时的 break-glass 恢复。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"woodpecker/internal/config"
	"woodpecker/internal/crypto"
	"woodpecker/internal/database"
	"woodpecker/internal/model"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
)

func main() {
	os.Exit(run())
}

// run 返回进程退出码；defer 在 main 调用 os.Exit 之前执行完毕。
func run() int {
	if len(os.Args) < 2 {
		usage()
		return 2
	}
	cfg := config.Load()
	db, err := database.Open(cfg.DatabaseURL, cfg.DBMaxOpenConns, cfg.DBMaxIdleConns, cfg.DBConnMaxLifetimeMinutes)
	if err != nil {
		fatal("连接数据库失败", err)
	}
	defer func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}()
	if err := database.MigrateWithOptions(cfg.DatabaseURL, database.Options{
		TrustUncheckedsummed: cfg.MigrationsTrustUncheckedsummed,
	}); err != nil {
		fatal("执行迁移失败", err)
	}
	users := repo.NewUserRepo(db)
	auditSvc := service.NewAuditService(repo.NewAuditRepo(db))

	switch os.Args[1] {
	case "list":
		list(users)
	case "set-role":
		setRole(cfg, users, auditSvc, os.Args[2:])
	case "reset-password":
		resetPassword(cfg, users, auditSvc, os.Args[2:])
	case "bootstrap":
		bootstrap(cfg, users, auditSvc)
	default:
		usage()
		return 2
	}
	return 0
}

func usage() {
	fmt.Fprintln(os.Stderr, `用法:
  adminctl list
  adminctl set-role --username <u> --role user|sysadmin|tenant_admin|ops_viewer
  adminctl reset-password --username <u>
  adminctl bootstrap`)
}

func fatal(msg string, err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n", msg, err)
	os.Exit(1)
}

func list(users *repo.UserRepo) {
	rows, _, err := users.List(context.Background(), repo.UserListQuery{Page: 1, PerPage: 1000})
	if err != nil {
		fatal("查询用户失败", err)
	}
	for _, u := range rows {
		fmt.Printf("%d\t%s\t%s\n", u.ID, u.Username, roleName(u.EffectiveAdminRole()))
	}
}

func setRole(cfg *config.Config, users *repo.UserRepo, audit *service.AuditService, args []string) {
	fs := flag.NewFlagSet("set-role", flag.ExitOnError)
	username := fs.String("username", "", "登录名")
	role := fs.String("role", "", "user|sysadmin|tenant_admin|ops_viewer")
	_ = fs.Parse(args)
	if *username == "" || *role == "" {
		fs.Usage()
		os.Exit(2)
	}
	var r int16
	switch *role {
	case "user":
		r = model.UserRoleUser
	case "sysadmin":
		r = model.UserRoleSysAdmin
	case "tenant_admin":
		r = model.UserRoleTenantAdmin
	case "ops_viewer":
		r = model.UserRoleOpsViewer
	default:
		fatal("角色非法", fmt.Errorf("%s", *role))
	}
	u, err := users.GetByUsername(context.Background(), *username)
	if err != nil {
		fatal("用户不存在", err)
	}
	ok, err := users.SaveWithAdminGuard(context.Background(), u.ID, map[string]any{
		"admin_role": r, "is_admin": model.IsManagementAdmin(r), "token_version": u.TokenVersion + 1,
	}, 0)
	if err != nil || !ok {
		fatal("更新角色失败", err)
	}
	audit.Record(context.Background(), nil, "adminctl.set_role", "user", &u.ID,
		map[string]any{"username": u.Username, "role": roleName(r)}, "")
	_ = cfg
	fmt.Printf("已设置 %s 角色为 %s（旧 token 已失效）\n", u.Username, roleName(r))
}

func resetPassword(cfg *config.Config, users *repo.UserRepo, audit *service.AuditService, args []string) {
	fs := flag.NewFlagSet("reset-password", flag.ExitOnError)
	username := fs.String("username", "", "登录名")
	_ = fs.Parse(args)
	if *username == "" {
		fs.Usage()
		os.Exit(2)
	}
	u, err := users.GetByUsername(context.Background(), *username)
	if err != nil {
		fatal("用户不存在", err)
	}
	pw, err := crypto.RandomPassword(cfg.InitialPasswordLen)
	if err != nil {
		fatal("生成密码失败", err)
	}
	hash, err := crypto.HashPassword(pw)
	if err != nil {
		fatal("哈希密码失败", err)
	}
	applied, err := users.UpdatePasswordCAS(context.Background(), u.ID, u.TokenVersion, hash, true)
	if err != nil || !applied {
		fatal("重置密码失败（账号状态并发变更或存储错误）", err)
	}
	audit.Record(context.Background(), nil, "adminctl.reset_password", "user", &u.ID,
		map[string]any{"username": u.Username}, "")
	fmt.Printf("用户 %s 的新初始密码：%s（首次登录必须改密）\n", u.Username, pw)
}

func bootstrap(cfg *config.Config, users *repo.UserRepo, audit *service.AuditService) {
	svc := service.NewBootstrapService(users, audit, service.BootstrapConfig{
		Mode:                cfg.BootstrapMode,
		Token:               cfg.BootstrapToken,
		SysAdmin:            service.BootstrapAccount{Username: cfg.BootstrapSysAdminUsername, Email: cfg.BootstrapSysAdminEmail, Password: cfg.BootstrapSysAdminPassword},
		TenantAdmin:         service.BootstrapAccount{Username: cfg.BootstrapTenantAdminUsername, Email: cfg.BootstrapTenantAdminEmail, Password: cfg.BootstrapTenantAdminPassword},
		ForcePasswordChange: cfg.BootstrapForcePasswordChange,
	})
	svc.SetPolicy(service.PasswordPolicy{
		MinLen:        cfg.PasswordMinLen,
		LockThreshold: cfg.PasswordLockThreshold,
		InitialLen:    cfg.InitialPasswordLen})
	if err := svc.EnsureFromEnv(context.Background()); err != nil {
		fatal("引导失败", err)
	}
	fmt.Println("引导完成（已存在角色未覆盖）")
}

func roleName(r int16) string {
	switch r {
	case model.UserRoleSysAdmin:
		return "sysadmin"
	case model.UserRoleTenantAdmin:
		return "tenant_admin"
	case model.UserRoleOpsViewer:
		return "ops_viewer"
	default:
		return "user"
	}
}
