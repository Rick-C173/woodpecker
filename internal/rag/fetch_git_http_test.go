package rag

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/format/index"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// symlinkTarget 符号链接的目标，必须是带 .. 的相对路径。
// go-git（billy ChrootHelper.Symlink）会把绝对路径目标改写进克隆目录（/etc/passwd → <克隆目录>/etc/passwd），
// 带 .. 的相对路径目标则原样落盘——只有这种形态能逃出克隆目录，读到 worker 所在机器的文件。
const symlinkTarget = "../../../../../../../etc/passwd"

// initSymlinkRepo 在 dir 初始化一个仓库：README.md 普通文件 + notes.md 指向 /etc/passwd 的符号链接。
// 符号链接直接写进索引，不依赖文件系统能否创建链接（Windows 非管理员创建不了）。
func initSymlinkRepo(t *testing.T, dir string) {
	t.Helper()
	// Git loose object 文件带只读位，Windows 上 t.TempDir 的 RemoveAll 无法直接删除。
	// 该 cleanup 先于 TempDir 清理执行，递归清除仓库内文件/目录的只读属性。
	t.Cleanup(func() {
		_ = filepath.Walk(dir, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return nil
			}
			mode := info.Mode().Perm() | 0o600
			if info.IsDir() {
				mode |= 0o700
			}
			_ = os.Chmod(path, mode)
			return nil
		})
	})
	r, err := git.PlainInit(dir, false)
	require.NoError(t, err)
	wt, err := r.Worktree()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("# 仓库说明\n"), 0o600))
	_, err = wt.Add("README.md")
	require.NoError(t, err)

	blob := &plumbing.MemoryObject{}
	blob.SetType(plumbing.BlobObject)
	_, err = blob.Write([]byte(symlinkTarget))
	require.NoError(t, err)
	hash, err := r.Storer.SetEncodedObject(blob)
	require.NoError(t, err)
	idx, err := r.Storer.Index()
	require.NoError(t, err)
	now := time.Now()
	idx.Entries = append(idx.Entries, &index.Entry{
		Name: "notes.md", Mode: filemode.Symlink, Hash: hash, Size: uint32(len(symlinkTarget)),
		CreatedAt: now, ModifiedAt: now,
	})
	require.NoError(t, r.Storer.SetIndex(idx))

	_, err = wt.Commit("init", &git.CommitOptions{
		Author: &object.Signature{Name: "test", Email: "test@example.com", When: now},
	})
	require.NoError(t, err)
}

// newGitSmartHTTP 用系统 git 的 upload-pack 起一个最小的 smart HTTP 服务端（仅测试用）。
// 返回服务与"已收到的请求数"。没有 git 可执行文件时跳过用例。
func newGitSmartHTTP(t *testing.T, repoDir string) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("未找到 git 可执行文件，跳过需要真实 git 服务端的用例")
	}

	var hits atomic.Int64
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		// safe.directory=*：仓库由 go-git 创建，CI 上属主与运行用户可能不同
		base := []string{"-c", "safe.directory=*", "upload-pack", "--stateless-rpc"}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repo.git/info/refs":
			w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")
			w.Header().Set("Cache-Control", "no-cache")
			// smart HTTP 的服务声明行（http-backend 负责写，这里手工补上）
			_, _ = w.Write([]byte("001e# service=git-upload-pack\n0000"))
			cmd := exec.Command(gitBin, append(base, "--advertise-refs", repoDir)...)
			cmd.Stdout = w
			_ = cmd.Run()
		case r.Method == http.MethodPost && r.URL.Path == "/repo.git/git-upload-pack":
			w.Header().Set("Content-Type", "application/x-git-upload-pack-result")
			w.Header().Set("Cache-Control", "no-cache")
			cmd := exec.Command(gitBin, append(base, repoDir)...)
			cmd.Stdin = r.Body
			cmd.Stdout = w
			_ = cmd.Run()
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ts.Close)
	return ts, &hits
}

// TestFetchGitHTTPCloneSkipsSymlink 经真实 smart HTTP 服务端克隆，端到端确认两件事：
//   - 连接按出站策略拨号：默认策略拒绝回环地址，请求不会到达服务端；
//   - 符号链接条目不读取：go-git 在 Linux 上会把仓库里带 .. 的相对路径符号链接原样检出到工作区，
//     notes.md -> ../../../../../../../etc/passwd 这种条目若被跟随读取，worker 所在机器的文件
//     （如 /proc/self/environ 里的密钥）就会被切块入库。
//
// Linux CI 必须跑这个用例：Windows 上读不到目标文件，复现不出来。
func TestFetchGitHTTPCloneSkipsSymlink(t *testing.T) {
	repoDir := filepath.Join(t.TempDir(), "srv")
	initSymlinkRepo(t, repoDir)
	ts, hits := newGitSmartHTTP(t, repoDir)
	repoURL := ts.URL + "/repo.git"

	_, err := FetchGit(context.Background(), repoURL, "", Credential{}, 1<<30, 1000, nil, ExclusionRules{}, nil)
	require.ErrorIs(t, err, ErrRepoBlocked)
	assert.Zero(t, hits.Load(), "被拒绝的请求不应到达服务端")

	res, err := FetchGit(context.Background(), repoURL, "", Credential{}, 1<<30, 1000, nil, ExclusionRules{}, loopbackPolicy(t))
	require.NoError(t, err)
	assert.NotEmpty(t, res.Commit, "返回 HEAD 提交")
	assert.Positive(t, hits.Load())

	got := map[string]string{}
	for _, f := range res.Files {
		got[f.Path] = string(f.Content)
	}
	assert.Equal(t, "# 仓库说明\n", got["README.md"])
	for path, content := range got {
		assert.NotContains(t, content, "root:", "%s 不应包含符号链接目标的内容", path)
	}
	if runtime.GOOS != "windows" {
		assert.NotContains(t, got, "notes.md", "符号链接条目跳过")
	} else if content, ok := got["notes.md"]; ok {
		// Windows 非管理员下 go-git 创建不了链接，按 Git 行为把目标路径写成普通文件
		assert.Equal(t, symlinkTarget, content)
	}
}
