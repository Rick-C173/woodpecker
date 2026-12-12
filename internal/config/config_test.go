package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"APP_ENV", "APP_PORT", "DATABASE_URL", "REDIS_ADDR", "REDIS_PASSWORD", "REDIS_DB", "JWT_SECRET", "ENCRYPTION_KEY", "LOG_LEVEL", "CORS_ORIGINS",
		"RATE_LIMIT_PER_MIN", "PUBLIC_RATE_LIMIT_PER_MIN", "RATE_LIMIT_BACKEND", "METRICS_ALLOW_CIDRS",
		"QUERY_REWRITE_ENABLED", "QUERY_REWRITE_TIMEOUT_MS", "QUERY_REWRITE_MIN_RUNES", "QUERY_REWRITE_CACHE_TTL_MINUTES",
		"PASSWORD_MIN_LEN", "PASSWORD_LOCK_THRESHOLD", "PASSWORD_LOCK_MINUTES", "INITIAL_PASSWORD_LEN",
		"DB_MAX_OPEN_CONNS", "DB_MAX_IDLE_CONNS", "DB_CONN_MAX_LIFETIME_MINUTES",
		"BANNER_ENABLED", "LOG_TO_FILE", "LOG_FILE_PATH", "UPLOAD_DIR",
		"FETCH_ALLOW_CIDRS", "TRUSTED_PROXIES", "MIGRATIONS_TRUST_UNCHECKSUMMED",
		"BOOTSTRAP_MODE", "BOOTSTRAP_TOKEN", "BLOB_BACKEND",
		"WORKER_QUEUED_TIMEOUT_MINUTES", "WORKER_ZOMBIE_TIMEOUT_MINUTES", "WORKER_ZOMBIE_SWEEP_MINUTES"} {
		t.Setenv(k, "")
		osUnset(k)
	}
}

func TestLoadDefaults(t *testing.T) {
	clearEnv(t)
	cfg := Load()
	assert.Equal(t, 8080, cfg.Port)
	assert.Contains(t, cfg.DatabaseURL, "postgres://")
	assert.Equal(t, "127.0.0.1:6379", cfg.RedisAddr)
	// Redis 认证缺省：不设即无密码、库 0
	assert.Empty(t, cfg.RedisPassword, "REDIS_PASSWORD 缺省为空（不认证）")
	assert.Equal(t, 0, cfg.RedisDB, "REDIS_DB 缺省为 0")
	assert.Equal(t, "info", cfg.LogLevel)
	// 未注入密钥时给出占位值而非空串
	assert.NotEmpty(t, cfg.JWTSecret)
	assert.NotEmpty(t, cfg.EncryptionKey)
	// 限流 / 密码策略 / 连接池默认值
	assert.Equal(t, 100, cfg.RateLimitPerMin)
	assert.Equal(t, 60, cfg.PublicRateLimitPerMin, "公开认证端点 IP 限流缺省 60/min")
	assert.Empty(t, cfg.MetricsAllowCIDRs, "开发环境指标端点缺省不限制来源")
	assert.False(t, cfg.QueryRewriteEnabled, "查询改写缺省关闭")
	assert.Equal(t, 800, cfg.QueryRewriteTimeoutMS)
	assert.Equal(t, 10, cfg.QueryRewriteMinRunes)
	assert.Equal(t, 10, cfg.QueryRewriteCacheTTLMinutes)
	assert.Equal(t, 8, cfg.PasswordMinLen)
	assert.Equal(t, 5, cfg.PasswordLockThreshold)
	assert.Equal(t, 10, cfg.PasswordLockMinutes)
	assert.Equal(t, 12, cfg.InitialPasswordLen)
	assert.Equal(t, 20, cfg.DBMaxOpenConns)
	assert.Equal(t, 5, cfg.DBMaxIdleConns)
	assert.Equal(t, 30, cfg.DBConnMaxLifetimeMinutes)
	assert.Equal(t, DefaultWorkerQueuedTimeoutMinutes, cfg.WorkerQueuedTimeoutMinutes)
	assert.Equal(t, 120, cfg.WorkerQueuedTimeoutMinutes)
	// banner / 日志文件 / 上传目录默认值
	assert.True(t, cfg.BannerEnabled, "banner 缺省开启")
	assert.False(t, cfg.LogToFile, "日志写文件缺省关闭")
	assert.Equal(t, "logs/app.log", cfg.LogFilePath)
	assert.Equal(t, "data/uploads", cfg.UploadDir)
}

func TestLoadWorkerQueuedTimeoutFromEnv(t *testing.T) {
	clearEnv(t)
	t.Setenv("WORKER_QUEUED_TIMEOUT_MINUTES", "45")
	assert.Equal(t, 45, Load().WorkerQueuedTimeoutMinutes)

	t.Setenv("WORKER_QUEUED_TIMEOUT_MINUTES", "0")
	assert.Equal(t, 0, Load().WorkerQueuedTimeoutMinutes, "<=0 关闭排队超时清扫")

	t.Setenv("WORKER_QUEUED_TIMEOUT_MINUTES", "not-a-number")
	assert.Equal(t, DefaultWorkerQueuedTimeoutMinutes, Load().WorkerQueuedTimeoutMinutes)
}

// TestLoadDefaults 之外的环境读取用例见各专项测试。
func TestValidateListConfigs(t *testing.T) {
	// 两份安全边界清单（拉取放行 / 可信代理）写错必须在启动期暴露，不能静默忽略或放开
	clearEnv(t)
	cfg := Load()
	cfg.FetchAllowCIDRs = "10.0.0.0/8, 192.168.1.5"
	cfg.TrustedProxies = "127.0.0.0/8,::1, 10.0.0.0/8"
	require.NoError(t, cfg.Validate(), "合法清单（含裸 IP、空白）通过；开发环境同样校验")

	cfg.FetchAllowCIDRs = "10.0.0.0/999"
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "FETCH_ALLOW_CIDRS")

	cfg.FetchAllowCIDRs = ""
	cfg.TrustedProxies = "not-an-ip"
	err = cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "TRUSTED_PROXIES")
}

func TestLoadPolicyFromEnv(t *testing.T) {
	clearEnv(t)
	t.Setenv("RATE_LIMIT_PER_MIN", "0") // 0 = 关闭限流
	t.Setenv("PUBLIC_RATE_LIMIT_PER_MIN", "30")
	t.Setenv("METRICS_ALLOW_CIDRS", "10.0.0.0/8")
	t.Setenv("QUERY_REWRITE_ENABLED", "true")
	t.Setenv("QUERY_REWRITE_TIMEOUT_MS", "500")
	t.Setenv("QUERY_REWRITE_MIN_RUNES", "12")
	t.Setenv("QUERY_REWRITE_CACHE_TTL_MINUTES", "5")
	t.Setenv("PASSWORD_MIN_LEN", "12")
	t.Setenv("PASSWORD_LOCK_THRESHOLD", "3")
	t.Setenv("PASSWORD_LOCK_MINUTES", "15")
	t.Setenv("INITIAL_PASSWORD_LEN", "16")
	t.Setenv("DB_MAX_OPEN_CONNS", "40")
	t.Setenv("DB_CONN_MAX_LIFETIME_MINUTES", "60")
	cfg := Load()
	assert.Equal(t, 0, cfg.RateLimitPerMin)
	assert.Equal(t, 30, cfg.PublicRateLimitPerMin)
	assert.Equal(t, "10.0.0.0/8", cfg.MetricsAllowCIDRs)
	assert.True(t, cfg.QueryRewriteEnabled)
	assert.Equal(t, 500, cfg.QueryRewriteTimeoutMS)
	assert.Equal(t, 12, cfg.QueryRewriteMinRunes)
	assert.Equal(t, 5, cfg.QueryRewriteCacheTTLMinutes)
	assert.Equal(t, 12, cfg.PasswordMinLen)
	assert.Equal(t, 3, cfg.PasswordLockThreshold)
	assert.Equal(t, 15, cfg.PasswordLockMinutes)
	assert.Equal(t, 16, cfg.InitialPasswordLen)
	assert.Equal(t, 40, cfg.DBMaxOpenConns)
	assert.Equal(t, 60, cfg.DBConnMaxLifetimeMinutes)
}

func TestLoadInvalidPolicyFallsBack(t *testing.T) {
	clearEnv(t)
	t.Setenv("RATE_LIMIT_PER_MIN", "abc")
	t.Setenv("PASSWORD_MIN_LEN", "xyz")
	cfg := Load()
	assert.Equal(t, 100, cfg.RateLimitPerMin, "非法数值应回退默认值")
	assert.Equal(t, 8, cfg.PasswordMinLen)
}

func TestLoadPortFromEnv(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_PORT", "9000")
	cfg := Load()
	assert.Equal(t, 9000, cfg.Port)
}

// TestLoadRedisAuth REDIS_PASSWORD / REDIS_DB 读取与回退：不用时留空或不设即为缺省（无密码、库 0）。
func TestLoadRedisAuth(t *testing.T) {
	clearEnv(t)
	t.Setenv("REDIS_PASSWORD", "s3cret")
	t.Setenv("REDIS_DB", "3")
	cfg := Load()
	assert.Equal(t, "s3cret", cfg.RedisPassword)
	assert.Equal(t, 3, cfg.RedisDB)

	// 密码留空 = 不认证（与不设等价）
	clearEnv(t)
	t.Setenv("REDIS_PASSWORD", "")
	assert.Empty(t, Load().RedisPassword)

	// 库号留空 / 非整数 / 负数：回退缺省 0
	for _, v := range []string{"", "abc", "-1"} {
		clearEnv(t)
		t.Setenv("REDIS_DB", v)
		assert.Equal(t, 0, Load().RedisDB, "REDIS_DB=%q 应回退 0", v)
	}
}

func TestLoadInvalidPortFallsBack(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_PORT", "not-a-number")
	cfg := Load()
	assert.Equal(t, 8080, cfg.Port, "非法端口应回退默认值")
}

func TestLoadEnvFileOverride(t *testing.T) {
	// godotenv 不覆盖已存在的环境变量：显式设置应优先于 .env
	clearEnv(t)
	t.Setenv("DATABASE_URL", "postgres://explicit@127.0.0.1:5432/x?sslmode=disable")
	cfg := Load()
	assert.Contains(t, cfg.DatabaseURL, "explicit")
}

func TestLoadEnvFilePrecedence(t *testing.T) {
	clearEnv(t)
	wd, err := os.Getwd()
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".env"), []byte(
		"APP_ENV=development\nAPP_PORT=1111\nDATABASE_URL=postgres://common\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".env.development"), []byte(
		"APP_PORT=2222\nDATABASE_URL=postgres://dev\n"), 0o600))
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(wd) })

	cfg := Load()
	assert.Equal(t, 2222, cfg.Port, "环境专属文件覆盖公共 .env")
	assert.Contains(t, cfg.DatabaseURL, "dev")

	clearEnv(t)
	t.Setenv("APP_PORT", "3333")
	cfg = Load()
	assert.Equal(t, 3333, cfg.Port, "进程环境变量优先于环境专属文件")
	assert.Contains(t, cfg.DatabaseURL, "dev", "未显式注入的变量仍来自文件")
}

func TestLoadEnvFileBackfillsSelectedAppEnv(t *testing.T) {
	clearEnv(t)
	wd, err := os.Getwd()
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".env"), []byte("APP_ENV=development\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".env.development"), []byte("APP_ENV=production\n"), 0o600))
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(wd) })

	cfg := Load()
	assert.Equal(t, EnvDevelopment, cfg.Env)
	assert.Equal(t, EnvDevelopment, os.Getenv("APP_ENV"),
		"cfg.Env 必须与本次实际选择的环境文件一致；专属文件中的 APP_ENV 不得造成二次切换")
}

func TestLoadBannerAndLogSwitches(t *testing.T) {
	clearEnv(t)
	t.Setenv("BANNER_ENABLED", "false")
	t.Setenv("LOG_TO_FILE", "true")
	t.Setenv("LOG_FILE_PATH", "var/log/wp.log")
	cfg := Load()
	assert.False(t, cfg.BannerEnabled)
	assert.True(t, cfg.LogToFile)
	assert.Equal(t, "var/log/wp.log", cfg.LogFilePath)

	// 非法布尔值回退默认
	clearEnv(t)
	t.Setenv("BANNER_ENABLED", "not-bool")
	t.Setenv("LOG_TO_FILE", "yes!")
	cfg = Load()
	assert.True(t, cfg.BannerEnabled, "非法布尔应回退默认（开）")
	assert.False(t, cfg.LogToFile, "非法布尔应回退默认（关）")
}

// TestEnvDefaultsAndIsProduction 运行环境读取与判定（审计 P1-5）。
func TestEnvDefaultsAndIsProduction(t *testing.T) {
	clearEnv(t)
	cfg := Load()
	assert.Equal(t, EnvDevelopment, cfg.Env, "APP_ENV 缺省 development")
	assert.False(t, cfg.IsProduction())
	require.NoError(t, cfg.Validate(), "开发环境不做密钥强校验")

	for _, env := range []string{"production", "PROD", " production "} {
		clearEnv(t)
		t.Setenv("APP_ENV", env)
		cfg = Load()
		assert.True(t, cfg.IsProduction(), "APP_ENV=%q 应判定为生产", env)
		assert.Empty(t, cfg.CORSOrigins, "生产默认不开放跨域")
		assert.Equal(t, "127.0.0.1/32,::1/128", cfg.MetricsAllowCIDRs, "生产指标默认仅本机")
	}

	clearEnv(t)
	t.Setenv("APP_ENV", "staging")
	assert.False(t, Load().IsProduction(), "非 production/prod 不算生产")
}

// TestValidateProductionRequiresSecrets 生产缺密钥必须拒绝启动（修复前仅 Warn 后继续跑）。
func TestValidateProductionRequiresSecrets(t *testing.T) {
	cases := []struct {
		name string
		jwt  string
		enc  string
		want string
	}{
		{name: "两者皆空", jwt: "", enc: "", want: "JWT_SECRET"},
		{name: "缺加密密钥", jwt: "a-strong-jwt-secret-value-32bytes!", enc: "", want: "ENCRYPTION_KEY"},
		{name: "缺签名密钥", jwt: "", enc: "0123456789abcdef0123456789abcdef", want: "JWT_SECRET"},
		{name: "加密密钥过弱", jwt: "a-strong-jwt-secret-value-32bytes!", enc: "short-key", want: "不得短于"},
		{name: "签名密钥过弱", jwt: "short-jwt", enc: "0123456789abcdef0123456789abcdef", want: "JWT_SECRET"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("APP_ENV", "production")
			cfg := Load()
			// Load 生产环境不回落占位密钥
			cfg.JWTSecret, cfg.EncryptionKey = tc.jwt, tc.enc
			err := cfg.Validate()
			if tc.want == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}

	// 合规配置：通过
	clearEnv(t)
	t.Setenv("APP_ENV", "production")
	cfg := Load()
	cfg.JWTSecret = "a-strong-jwt-secret-value-32bytes!"
	cfg.EncryptionKey = "0123456789abcdef0123456789abcdef"
	require.NoError(t, cfg.Validate())
}

// TestValidateProductionRejectsPlaceholders 生产模板的 CHANGE_ME 占位值必须替换：它们的长度足以通过
// 非空与长度校验，修复前会带着仓库里人人可见的"密钥"启动。
func TestValidateProductionRejectsPlaceholders(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(c *Config)
		key    string
	}{
		{"签名密钥", func(c *Config) { c.JWTSecret = "CHANGE_ME_openssl_rand_base64_48" }, "JWT_SECRET"},
		{"加密密钥", func(c *Config) { c.EncryptionKey = "CHANGE_ME_openssl_rand_base64_32" }, "ENCRYPTION_KEY"},
		{"web 引导口令", func(c *Config) { c.BootstrapMode = "web"; c.BootstrapToken = "CHANGE_ME_at_least_16_chars" }, "BOOTSTRAP_TOKEN"},
		{"后台管理员密码", func(c *Config) { c.BootstrapSysAdminPassword = "CHANGE_ME_strong_sysadmin_password" }, "BOOTSTRAP_SYSADMIN_PASSWORD"},
		{"平台管理员密码", func(c *Config) { c.BootstrapTenantAdminPassword = "CHANGE_ME_strong_tenant_password" }, "BOOTSTRAP_TENANT_ADMIN_PASSWORD"},
		{"占位标记不区分大小写", func(c *Config) { c.JWTSecret = "change_me_please_make_it_long" }, "JWT_SECRET"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("APP_ENV", "production")
			cfg := Load()
			cfg.JWTSecret = "a-strong-jwt-secret-value-32bytes!"
			cfg.EncryptionKey = "0123456789abcdef0123456789abcdef"
			tc.mutate(cfg)
			err := cfg.Validate()
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.key, "报错指出是哪个变量")
			assert.Contains(t, err.Error(), "CHANGE_ME")
		})
	}

	// 开发环境不做限制：模板原样拷到本地也能起服务调试
	clearEnv(t)
	t.Setenv("APP_ENV", "development")
	cfg := Load()
	cfg.JWTSecret = "CHANGE_ME_openssl_rand_base64_48"
	cfg.EncryptionKey = "CHANGE_ME_openssl_rand_base64_32"
	require.NoError(t, cfg.Validate())
}

// TestLoadProductionDoesNotFallbackSecrets 生产环境不得回落硬编码占位密钥。
func TestLoadProductionDoesNotFallbackSecrets(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", "production")
	cfg := Load()
	assert.Empty(t, cfg.JWTSecret, "生产缺失 JWT_SECRET 不得回落占位值")
	assert.Empty(t, cfg.EncryptionKey, "生产缺失 ENCRYPTION_KEY 不得回落占位值")
	require.Error(t, cfg.Validate(), "生产缺密钥必须在启动校验阶段失败")

	// 开发环境保留占位密钥（便于本地起服务）
	clearEnv(t)
	dev := Load()
	assert.Equal(t, devJWTSecret, dev.JWTSecret)
	assert.Equal(t, devEncryptionKey, dev.EncryptionKey)
}
