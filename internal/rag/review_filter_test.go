package rag

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"woodpecker/internal/netguard"
)

func TestRedactURLUserInfoKeepsQueryAtSign(t *testing.T) {
	assert.Equal(t, "https://a.com?e=x@b.com#frag@x", RedactURLUserInfo("https://a.com?e=x@b.com#frag@x"))
	assert.Equal(t, "https://gitlab.example.com/g/repo.git", RedactURLUserInfo("https://oauth2:secret-token@gitlab.example.com/g/repo.git"))
}

func TestFetchURLQueryContainingAtNotRewritten(t *testing.T) {
	gotRawQuery := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRawQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html><head><title>q</title></head><body>ok body content</body></html>"))
	}))
	defer srv.Close()

	policy, err := netguard.NewPolicy("127.0.0.0/8,::1/128")
	require.NoError(t, err)
	_, _, err = FetchURL(context.Background(), srv.URL+"/page?e=x@b.com", policy)
	require.NoError(t, err)
	assert.Equal(t, "e=x@b.com", gotRawQuery, "query 中的 @ 不得被当作 userinfo 正则改写成另一个主机")
}

// P3-9：glob 语义 * 不跨 /、** 跨目录，docs/*.md 可从任意层起始匹配但不命中更深层子目录。
func TestGlobSemanticsStarVsDoubleStar(t *testing.T) {
	cases := []struct {
		pat  string
		path string
		want bool
	}{
		{"docs/*.md", "docs/a.md", true},
		{"docs/*.md", "src/docs/a.md", true},    // 不带前导 / 的含路径规则在任意层起始匹配
		{"docs/*.md", "docs/sub/a.md", false},   // * 不跨 /
		{"docs/**/*.md", "docs/a.md", true},     // **/ 匹配零层目录
		{"docs/**/*.md", "docs/sub/b.md", true}, // ** 跨目录
		{"docs/**/*.md", "src/docs/sub/b.md", true},
		{"docs/**", "docs", true}, // 目录本身匹配以便 SkipDir 整目录跳过
		{"docs/**", "docs/sub/deep/a.md", true},
		{"*.tmp", "a/b/c.tmp", true}, // 无 / 规则匹配任意层文件名
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, IsExcluded(tc.path, []string{tc.pat}, ExclusionRules{}), "pat=%q path=%q", tc.pat, tc.path)
	}
}

// P3-9：被排除规则命中的大文件不再计入 RepoSize / FileSeen 限额统计。
func TestFetchLocalDirExcludedBeforeRepoSizeLimit(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "small.md"), []byte("ok"), 0o600)) // 2 字节
	require.NoError(t, os.WriteFile(filepath.Join(dir, "big.md"), make([]byte, 5000), 0o600))

	// maxRepoBytes=10：未排除时 big.md(5000B) 必触发 ErrRepoTooLarge；
	// 排除 big.md 后仅 small.md 计入（2B < 10B），应成功摄取。
	res, err := FetchLocalDir(context.Background(), dir, 10, 10, []string{"big.md"}, ExclusionRules{})
	require.NoError(t, err, "被排除文件体积不应计入仓库上限统计")
	require.Len(t, res.Files, 1)
	assert.Equal(t, "small.md", res.Files[0].Path)
}

func TestGitUserInfoAndDisplayHelpers(t *testing.T) {
	require.ErrorIs(t, ValidateGitURLUserInfo("https://oauth2:tok@host/r.git"), ErrRepoURLUserInfo)
	require.ErrorIs(t, ValidateGitURLUserInfo("ssh://git:pw@host/r.git"), ErrRepoURLUserInfo)
	require.NoError(t, ValidateGitURLUserInfo("ssh://git@host/r.git"))
	require.NoError(t, ValidateGitURLUserInfo("git@host:r.git"))
	assert.Equal(t, "https://host/r.git", RedactURLUserInfo("https://user:pass@host/r.git"))

	// P2-1：分支/标签引用格式校验
	require.NoError(t, ValidateGitRef("main"))
	require.NoError(t, ValidateGitRef("v1.2.0"))
	require.NoError(t, ValidateGitRef("release/1.2"))
	require.NoError(t, ValidateGitRef("refs/tags/v1.0"))
	require.Error(t, ValidateGitRef("bad..ref"))
	require.Error(t, ValidateGitRef("bad ref with space"))

	// P2-14：超长 title/URL 截断附哈希后缀，不撞唯一且长度受控
	s1 := strings.Repeat("长", 1000) + "A"
	s2 := strings.Repeat("长", 1000) + "B"
	t1 := TruncateWithHash(s1, 200)
	t2 := TruncateWithHash(s2, 200)
	assert.LessOrEqual(t, len([]rune(t1)), 200)
	assert.NotEqual(t, t1, t2, "仅尾部不同的长标题截断后仍保持唯一")

	name := URLDisplayName("https://user:pw@docs.example.com/guide/intro?token=secret#top")
	assert.NotContains(t, name, "user")
	assert.NotContains(t, name, "secret", "显示名不携带 query 中的 token")
	assert.Contains(t, name, "docs.example.com/guide/intro")
}
