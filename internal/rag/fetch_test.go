package rag

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/netguard"
)

// ---- FetchLocalDir（上传文件落地目录的 reindex 拉取路径） ----

func TestFetchLocalDir(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	}
	write("docs/readme.md", "# 指南")
	write("main.go", "package main")
	write("data.bin", "unsupported")      // R1 之外：静默跳过，不进清单
	write(".env", "SECRET=1")             // R1b 默认排除
	write("secrets/key.pem", "key")       // R1b 默认排除（目录规则）
	write("docs/drafts/wip.md", "草稿")     // 用户 ignore_rules 命中
	write("node_modules/dep.js", "var x") // skipDirs 跳过

	excl := ParseExclusionRules("")
	res, err := FetchLocalDir(context.Background(), dir, 1<<20, 100,
		[]string{"docs/drafts/**"}, excl)
	require.NoError(t, err)

	paths := make([]string, 0, len(res.Files))
	for _, f := range res.Files {
		paths = append(paths, f.Path)
	}
	assert.ElementsMatch(t, []string{"docs/readme.md", "main.go"}, paths, "仅受支持且未排除的文件带内容")
	// 目录级命中（secrets/、docs/drafts/**）走 SkipDir 整体跳过，不进清单；
	// 仅文件级命中才记录 Excluded。
	assert.Equal(t, []string{".env"}, res.Excluded)
	assert.Empty(t, res.Commit, "本地目录无 commit")
	assert.Positive(t, res.TotalSize)
	assert.Positive(t, res.FileSeen)
	assert.Empty(t, res.Oversized)
}

// 单文件超限 → Oversized 标记；仓库总量超限 → ErrRepoTooLarge。
func TestFetchLocalDirLimits(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "big.md")
	require.NoError(t, os.WriteFile(big, make([]byte, maxSingleFileBytes+1), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("ok"), 0o600))

	excl := ParseExclusionRules("")
	res, err := FetchLocalDir(context.Background(), dir, 1<<30, 100, nil, excl)
	require.NoError(t, err)
	assert.Equal(t, []string{"big.md"}, res.Oversized, "超限文件进清单标记而非报错")
	require.Len(t, res.Files, 1)
	assert.Equal(t, "a.txt", res.Files[0].Path)

	// 仓库大小上限触发
	_, err = FetchLocalDir(context.Background(), dir, 4, 100, nil, excl)
	require.ErrorIs(t, err, ErrRepoTooLarge)
}

func TestFetchLocalDirTooManyFiles(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 3; i++ {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "f"+string(rune('a'+i))+".md"), []byte("x"), 0o600))
	}
	_, err := FetchLocalDir(context.Background(), dir, 1<<30, 2, nil, ParseExclusionRules(""))
	require.ErrorIs(t, err, ErrRepoTooLarge)
}

// ctx 取消 → 中止遍历。
func TestFetchLocalDirCtxCancel(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.md"), []byte("x"), 0o600))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := FetchLocalDir(ctx, dir, 1<<20, 100, nil, ParseExclusionRules(""))
	require.ErrorIs(t, err, context.Canceled)
}

// ---- FetchURL（httptest 本地服务，无外部网络） ----

func TestFetchURL(t *testing.T) {
	page := `<!doctype html><html><head><title>部署指南</title></head><body>
		<nav>导航</nav><script>alert(1)</script>
		<article>正文第一步第二步</article>
		<footer>页脚</footer></body></html>`
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	}))
	defer ts.Close()

	body, title, err := FetchURL(context.Background(), ts.URL, loopbackPolicy(t))
	require.NoError(t, err)
	assert.Equal(t, "部署指南", title)
	text := string(body)
	assert.Contains(t, text, "正文第一步第二步")
	assert.NotContains(t, text, "alert")
	assert.NotContains(t, text, "导航", "nav 元素应被移除")
}

func TestFetchURLFailures(t *testing.T) {
	// 非法地址
	_, _, err := FetchURL(context.Background(), "ftp://example.com/x", nil)
	require.ErrorIs(t, err, ErrURLUnreachable)
	// 地址里带用户名密码
	_, _, err = FetchURL(context.Background(), "http://user:pass@example.com/", nil)
	require.ErrorIs(t, err, ErrURLUnreachable)

	// 非 HTML 内容类型
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
	}))
	defer ts.Close()
	_, _, err = FetchURL(context.Background(), ts.URL, loopbackPolicy(t))
	require.ErrorIs(t, err, ErrURLNotHTML)

	// HTTP 404
	ts404 := httptest.NewServer(http.NotFoundHandler())
	defer ts404.Close()
	_, _, err = FetchURL(context.Background(), ts404.URL, loopbackPolicy(t))
	require.ErrorIs(t, err, ErrURLUnreachable)
}

// loopbackPolicy 放行回环地址的出站策略（httptest 服务监听在 127.0.0.1）。
func loopbackPolicy(t *testing.T) *netguard.Policy {
	t.Helper()
	policy, err := netguard.NewPolicy("127.0.0.0/8,::1/128")
	require.NoError(t, err)
	return policy
}

// TestFetchURLBlockedByDefault 默认策略拒绝回环地址，请求不会发出；管理员显式放行后可访问。
func TestFetchURLBlockedByDefault(t *testing.T) {
	var hits atomic.Int64
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("<html><body>正文</body></html>"))
	}))
	defer ts.Close()

	_, _, err := FetchURL(context.Background(), ts.URL, nil)
	require.ErrorIs(t, err, ErrURLBlocked)
	assert.Zero(t, hits.Load(), "被拒绝的请求不应到达服务端")

	_, _, err = FetchURL(context.Background(), ts.URL, loopbackPolicy(t))
	require.NoError(t, err)
	assert.Equal(t, int64(1), hits.Load())
}

// TestFetchURLRedirectToBlockedTarget 重定向的每一跳都重新校验：只放行 127.0.0.1 的部署，
// 不能借重定向访问 localhost / [::1] / 云元数据地址。
func TestFetchURLRedirectToBlockedTarget(t *testing.T) {
	var targetHits atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		targetHits.Add(1)
		_, _ = w.Write([]byte("<html><body>目标</body></html>"))
	}))
	defer target.Close()
	targetPort := strings.TrimPrefix(target.URL, "http://127.0.0.1:")

	entry := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("to") {
		case "localhost":
			http.Redirect(w, r, "http://localhost:"+targetPort+"/", http.StatusFound)
		case "v6":
			http.Redirect(w, r, "http://[::1]:"+targetPort+"/", http.StatusFound)
		case "metadata":
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
		default:
			http.Redirect(w, r, target.URL+"/", http.StatusFound)
		}
	}))
	defer entry.Close()

	onlyV4, err := netguard.NewPolicy("127.0.0.1/32")
	require.NoError(t, err)
	for _, to := range []string{"localhost", "v6", "metadata"} {
		_, _, err := FetchURL(context.Background(), entry.URL+"?to="+to, onlyV4)
		require.ErrorIs(t, err, ErrURLBlocked, "重定向到 %s", to)
	}
	assert.Zero(t, targetHits.Load(), "被拒绝的重定向目标不应被访问")

	// 同在放行网段内的正常重定向不受影响
	_, _, err = FetchURL(context.Background(), entry.URL, onlyV4)
	require.NoError(t, err)
	assert.Equal(t, int64(1), targetHits.Load())
}

// TestFetchURLRedirectLoop 重定向次数超过上限时报错，不会无限跟随。
func TestFetchURLRedirectLoop(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/next", http.StatusFound)
	}))
	defer ts.Close()

	_, _, err := FetchURL(context.Background(), ts.URL, loopbackPolicy(t))
	require.ErrorIs(t, err, ErrURLUnreachable)
}

// TestGitHost 仓库地址的主机名提取（URL 形式与 scp 形式）。
func TestGitHost(t *testing.T) {
	cases := map[string]string{
		"https://github.com/o/r.git":         "github.com",
		"http://10.0.0.5:3000/o/r.git":       "10.0.0.5",
		"https://user@host.example.com/o/r":  "host.example.com",
		"ssh://git@git.example.com:2222/o/r": "git.example.com",
		"git@git.example.com:o/r.git":        "git.example.com",
		"https://[::1]/o/r.git":              "::1",
		"ssh://git@127.0.0.1/o/r.git":        "127.0.0.1",
	}
	for repoURL, want := range cases {
		assert.Equal(t, want, GitHost(repoURL), repoURL)
	}
}

// TestFetchLocalDirSkipsSymlinks 目录里的符号链接不读取：os.ReadFile 会跟随链接，
// 指向目录外文件的链接会把无关内容带进索引。
func TestFetchLocalDirSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.md")
	require.NoError(t, os.WriteFile(outside, []byte("OUTSIDE-SECRET"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "readme.md"), []byte("# 正常文件"), 0o600))
	if err := os.Symlink(outside, filepath.Join(root, "link.md")); err != nil {
		t.Skipf("当前环境无法创建符号链接: %v", err)
	}

	res, err := FetchLocalDir(context.Background(), root, 1<<20, 100, nil, ParseExclusionRules(""))
	require.NoError(t, err)
	require.Len(t, res.Files, 1, "只读取普通文件")
	assert.Equal(t, "readme.md", res.Files[0].Path)
	assert.Empty(t, res.Excluded, "符号链接既不读取也不记为已排除")
}

// ---- IsCodeExt / looksLikeCode ----

func TestIsCodeExt(t *testing.T) {
	for _, ext := range []string{".go", ".py", ".ts", ".rs", ".sql", ".sh", ".proto"} {
		assert.True(t, IsCodeExt(ext), ext)
	}
	for _, ext := range []string{".md", ".txt", ".yaml", ".json", ""} {
		assert.False(t, IsCodeExt(ext), ext)
	}
}
