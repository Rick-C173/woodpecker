package rag

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-enry/go-enry/v2"
	git "github.com/go-git/go-git/v5"
	gitconfig "github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	gitclient "github.com/go-git/go-git/v5/plumbing/transport/client"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	gitssh "github.com/go-git/go-git/v5/plumbing/transport/ssh"
	"github.com/go-git/go-git/v5/storage/memory"
	xssh "golang.org/x/crypto/ssh"

	"woodpecker/internal/netguard"
)

// 分类错误：service 层映射到 DOC_001/DOC_003 错误码。
var (
	ErrRepoUnreachable = errors.New("仓库地址不可达或凭证无效")
	ErrRepoTooLarge    = errors.New("仓库超过大小或文件数限制")
	ErrURLUnreachable  = errors.New("URL 无法访问")
	ErrURLNotHTML      = errors.New("URL 内容不是 HTML 页面")
	// ErrRepoBlocked / ErrURLBlocked 目标被出站策略拒绝：回环、内网、云元数据等地址默认不可访问，
	// 需要摄取内网页面或内网仓库时由管理员配置 FETCH_ALLOW_CIDRS 放行。
	ErrRepoBlocked = errors.New("仓库地址不允许访问")
	ErrURLBlocked  = errors.New("地址不允许访问")
	// ErrRepoURLUserInfo 仓库地址内嵌 userinfo 凭据：凭据必须走加密 credential 字段，禁止明文拼进 URL。
	ErrRepoURLUserInfo = errors.New("仓库地址不能包含用户名或密码")
	// ErrGitRefNotFound 指定的分支或标签不存在：配置类确定性错误，重试无意义（同时包装 ErrRepoUnreachable 兼容分类）。
	ErrGitRefNotFound = errors.New("指定的分支或标签不存在")
)

// 拉取过程限制。
const (
	maxSingleFileBytes = 5 << 20 // 单文件 5MB（超出跳过并标记）
	gitTimeout         = 10 * time.Minute
	urlTimeout         = 30 * time.Second
	maxURLRedirects    = 5
)

// skipDirs 跳过的目录（依赖目录、版本控制、构建产物）。
var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "dist": true,
	"target": true, "build": true, "__pycache__": true, ".venv": true, "venv": true,
}

// SourceFile 拉取到的源文件（仅受支持且未排除的文件带内容）。
type SourceFile struct {
	Path    string // 相对路径（分隔）
	Content []byte
}

// FetchResult 拉取结果。
type FetchResult struct {
	Files     []SourceFile
	Excluded  []string // / ignore_rules 命中的相对路径（文件清单标"已排除"）
	Oversized []string // 超过单文件上限的路径（文件清单标"失败"）
	Commit    string   // git HEAD hash；URL 为空
	TotalSize int64    // 受支持文件总大小
	RepoSize  int64    // 遍历到的全部文件大小（上限判定）
	FileSeen  int      // 遍历到的全部文件数（上限判定）
}

// gitTokenUsername 私有仓库 token 认证的用户名位取值（可用 GIT_TOKEN_USERNAME 覆盖）。
// GitLab PAT 要求 `oauth2:<token>`；GitHub / Bitbucket 同样接受该组合，
// 故默认用它覆盖三类平台的 HTTPS 认证。
const defaultGitTokenUsername = "oauth2"

// 凭证类型（与 service.CredentialKind* 保持一致，落库为 {"kind","secret"}）。
const (
	CredentialKindToken = "token" // HTTPS 访问令牌（BasicAuth 密码位）
	CredentialKindSSH   = "ssh"   // SSH 私钥（PEM），PublicKeys 认证
)

// Credential Git 仓库凭证（解密后的明文结构）。
// 零值表示匿名访问；kind 缺省但 secret 非空时按 token 处理（旧客户端/旧数据兼容）。
type Credential struct {
	Kind   string `json:"kind"`
	Secret string `json:"secret"`
}

// ParseCredential 解析解密后的凭证明文：
// - 新数据：{"kind":"token|ssh","secret":"..."}
// - 旧数据：裸 token 字符串（kind 信息在落库前即丢失）→ 按 kind=token 兼容处理
func ParseCredential(plain []byte) Credential {
	s := strings.TrimSpace(string(plain))
	if s == "" {
		return Credential{}
	}
	var c Credential
	if err := json.Unmarshal([]byte(s), &c); err == nil {
		c.Kind = strings.ToLower(strings.TrimSpace(c.Kind))
		if c.Secret != "" && (c.Kind == CredentialKindToken || c.Kind == CredentialKindSSH) {
			return c
		}
	}
	return Credential{Kind: CredentialKindToken, Secret: s}
}

// gitTokenUsername token 认证的用户名位（GIT_TOKEN_USERNAME 可覆盖，默认 oauth2）。
func gitTokenUsername() string {
	if v := strings.TrimSpace(os.Getenv("GIT_TOKEN_USERNAME")); v != "" {
		return v
	}
	return defaultGitTokenUsername
}

// IsSSHURL 地址是否走 SSH 传输层：ssh:// 前缀，或 scp 形式 user@host:path。
func IsSSHURL(repoURL string) bool {
	if strings.HasPrefix(repoURL, "ssh://") {
		return true
	}
	if strings.Contains(repoURL, "://") {
		return false // http(s)/file 等显式 scheme 不走 SSH
	}
	at := strings.Index(repoURL, "@")
	if at <= 0 {
		return false
	}
	return strings.Contains(repoURL[at+1:], ":")
}

// sshUserFromURL 解析 SSH 地址中的用户名（scp 形式 git@host:path / ssh://git@host/path）。
func sshUserFromURL(repoURL string) string {
	if u, err := url.Parse(repoURL); err == nil && u.User != nil {
		if name := u.User.Username(); name != "" {
			return name
		}
	}
	if at := strings.Index(repoURL, "@"); at > 0 {
		return repoURL[:at]
	}
	return gitssh.DefaultUsername // "git"
}

// knownHostsCallback 强制使用 known_hosts 校验主机指纹。找不到有效文件时拒绝 SSH，
// 不再静默降级为 InsecureIgnoreHostKey；运维应配置 ~/.ssh/known_hosts 或 SSH_KNOWN_HOSTS。
func knownHostsCallback() (xssh.HostKeyCallback, error) {
	cb, err := gitssh.NewKnownHostsCallback()
	if err != nil {
		return nil, fmt.Errorf("SSH 主机指纹校验不可用，请配置 SSH_KNOWN_HOSTS 或 ~/.ssh/known_hosts: %w", err)
	}
	return cb, nil
}

// authFor 按凭证 kind 与地址前缀选择传输层认证（审计 P1-11/P1-12）。
// 返回 nil 表示匿名访问。hostForKnownHosts 是原始仓库主机名：即使连接 URL 为固定 IP，
// known_hosts 仍按用户配置的仓库主机名匹配，避免改写目标后指纹校验失效。
func authFor(repoURL string, cred Credential, hostForKnownHosts ...string) (transport.AuthMethod, error) {
	kind := strings.ToLower(strings.TrimSpace(cred.Kind))
	secret := strings.TrimSpace(cred.Secret)
	if kind == "" && secret != "" {
		kind = CredentialKindToken // 兼容旧客户端：未带 kind 时按 token
	}
	if secret == "" {
		if IsSSHURL(repoURL) {
			// SSH 必须提供私钥；否则问题会被误报成「仓库不可达」（要求凭证）
			return nil, fmt.Errorf("%w: SSH 仓库必须提供 credential{kind:\"ssh\",secret:<PEM 私钥>}",
				ErrRepoUnreachable)
		}
		return nil, nil // HTTPS 匿名
	}
	switch kind {
	case CredentialKindToken:
		// token 必须放**密码位**：GitLab PAT 只认 oauth2:<token>
		return &githttp.BasicAuth{Username: gitTokenUsername(), Password: secret}, nil
	case CredentialKindSSH:
		pub, err := gitssh.NewPublicKeys(sshUserFromURL(repoURL), []byte(secret), "")
		if err != nil {
			return nil, fmt.Errorf("%w: 解析 SSH 私钥失败（需要未加密的 PEM 私钥）: %s",
				ErrRepoUnreachable, err.Error())
		}
		cb, err := knownHostsCallback()
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrRepoUnreachable, err.Error())
		}
		originalHost := GitHost(repoURL)
		if len(hostForKnownHosts) > 0 && strings.TrimSpace(hostForKnownHosts[0]) != "" {
			originalHost = strings.TrimSpace(hostForKnownHosts[0])
		}
		// known_hosts 按原始主机名匹配；callback 的 hostname 参数由 SSH 客户端传入固定 IP，
		// 这里替换为原始主机名。端口优先取原始 URL 的显式端口（scp 形式无端口，默认 22），
		// 不能使用回调地址的端口：若 known_hosts 含非标准端口条目，IP:port 与 host:port
		// 经 knownhosts.Normalize 后可能不一致。
		originalPort := "22"
		if u, uerr := url.Parse(repoURL); uerr == nil && u.Port() != "" {
			originalPort = u.Port()
		}
		pub.HostKeyCallback = func(_ string, remote net.Addr, key xssh.PublicKey) error {
			return cb(net.JoinHostPort(originalHost, originalPort), remote, key)
		}
		return pub, nil
	default:
		return nil, fmt.Errorf("%w: 不支持的凭证类型 %q（token|ssh）", ErrRepoUnreachable, kind)
	}
}

func init() {
	// go-git 默认读取 ~/.ssh/config 的 Hostname/Port。地址已被替换为校验通过的 IP 后，
	// 「Host *」等配置仍可能把连接改写成另一个主机名，导致二次 DNS 解析绕过出站策略。
	// 摄取场景只使用仓库 URL 与显式凭证，忽略 ssh_config 的 Hostname/Port 改写。
	gitssh.DefaultSSHConfig = nil
}

// defaultFetchPolicy 未指定出站策略时的缺省值：不访问任何非公网地址。
var defaultFetchPolicy = netguard.DefaultPolicy()

// fetchPolicy 归一化出站策略参数：nil 表示默认策略。
func fetchPolicy(p *netguard.Policy) *netguard.Policy {
	if p == nil {
		return defaultFetchPolicy
	}
	return p
}

// sshURLWithHost 保留用户名、端口和路径，仅把 SSH 仓库地址的主机替换为已校验 IP。
// 支持 ssh://user@host:port/path 与 scp 形式 user@host:path。
func sshURLWithHost(raw, host string) (string, error) {
	if strings.HasPrefix(raw, "ssh://") {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" {
			return "", fmt.Errorf("非法 SSH 地址")
		}
		port := u.Port()
		if port == "" {
			u.Host = host
		} else {
			u.Host = net.JoinHostPort(host, port)
		}
		return u.String(), nil
	}
	at := strings.LastIndex(raw, "@")
	if at < 0 {
		return "", fmt.Errorf("scp 形式 SSH 地址缺少用户名")
	}
	rest := raw[at+1:]
	colon := strings.Index(rest, ":")
	if colon <= 0 {
		return "", fmt.Errorf("非法 scp 形式 SSH 地址")
	}
	return raw[:at+1] + host + rest[colon:], nil
}

// GitHost 提取仓库地址的主机名（https://host/x、ssh://user@host:22/x、git@host:x）。
func GitHost(repoURL string) string {
	if u, err := url.Parse(repoURL); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	// scp 形式 git@host:path：取 @ 之后、第一个 : 或 / 之前
	rest := repoURL
	if at := strings.Index(rest, "@"); at >= 0 {
		rest = rest[at+1:]
	}
	if i := strings.IndexAny(rest, ":/"); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

var (
	gitTransportMu sync.Mutex
	gitTransport   *netguard.Policy
)

// InstallGitTransport 把 go-git 的 HTTP(S) 协议客户端换成按出站策略拨号的版本：
// 连接固定到校验通过的 IP，重定向的每一跳同样经过拨号校验。进程级生效，按策略对象幂等。
func InstallGitTransport(policy *netguard.Policy) {
	gitTransportMu.Lock()
	defer gitTransportMu.Unlock()
	if gitTransport == policy {
		return
	}
	hc := &http.Client{Transport: policy.Transport()}
	gitclient.InstallProtocol("http", githttp.NewClient(hc))
	gitclient.InstallProtocol("https", githttp.NewClient(hc))
	gitTransport = policy
}

// ValidateGitURLUserInfo 校验仓库 URL 不内嵌明文密码/令牌：
//   - http(s):// 一律禁止 userinfo（令牌走加密 credential）；
//   - ssh:// 允许无密码用户名（如 ssh://git@host/repo.git），但禁止携带密码；
//   - scp 形式 git@host:path 的 user 只是 SSH 登录名，不含密码位，允许。
func ValidateGitURLUserInfo(repoURL string) error {
	raw := strings.TrimSpace(repoURL)
	if u, err := url.Parse(raw); err == nil && u.Scheme != "" {
		switch strings.ToLower(u.Scheme) {
		case "http", "https":
			if u.User != nil {
				return ErrRepoURLUserInfo
			}
		case "ssh":
			if u.User != nil {
				if _, hasPw := u.User.Password(); hasPw {
					return ErrRepoURLUserInfo
				}
			}
		}
		return nil
	}
	// url.Parse 失败时兜底检查显式 scheme://user:pass@ 形态，防止畸形地址绕过校验。
	if idx := strings.Index(raw, "://"); idx >= 0 {
		rest := raw[idx+3:]
		if at := strings.IndexByte(rest, '@'); at > 0 {
			slash := strings.IndexByte(rest, '/')
			if slash < 0 || at < slash {
				if strings.HasPrefix(strings.ToLower(raw[:idx]), "ssh") {
					if !strings.Contains(rest[:at], ":") {
						return nil
					}
				}
				return ErrRepoURLUserInfo
			}
		}
	}
	return nil
}

// userInfoRe 匹配 URL 内嵌 userinfo（用于日志/错误信息脱敏）。
// 字符类不排除 @ 使其贪婪吃到路径/查询/片段分隔符前的最后一个 @：密码内含未编码 @ 时也不残留 ss@ 尾段。
var userInfoRe = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^/?#\s]+@`)

// RedactURLUserInfo 去除字符串中 URL 的 userinfo 部分，避免凭据写入日志、错误信息或接口响应。
func RedactURLUserInfo(raw string) string {
	return userInfoRe.ReplaceAllString(raw, "${1}")
}

// redactErrorText 从错误文本中抹掉仓库地址 userinfo（go-git 报错常回显完整 URL）。
func redactErrorText(msg string, urls ...string) string {
	for _, raw := range urls {
		if raw == "" {
			continue
		}
		if safe := RedactURLUserInfo(raw); safe != raw {
			msg = strings.ReplaceAll(msg, raw, safe)
		}
	}
	return RedactURLUserInfo(msg)
}

// GitRepoName 从仓库地址提取短显示名（去目录与 .git 后缀，不含任何凭据/host 路径参数）。
func GitRepoName(repoURL string) string {
	raw := strings.TrimSpace(repoURL)
	p := ""
	if u, err := url.Parse(raw); err == nil && u.Path != "" {
		p = u.Path
	} else if colon := strings.Index(raw, ":"); colon >= 0 {
		p = raw[colon+1:]
	}
	p = strings.Trim(p, "/")
	seg := p
	if idx := strings.LastIndex(seg, "/"); idx >= 0 {
		seg = seg[idx+1:]
	}
	seg = strings.TrimSuffix(seg, ".git")
	seg = strings.TrimSpace(seg)
	if seg == "" {
		seg = GitHost(raw)
	}
	return TruncateRunes(seg, 100)
}

// TruncateRunes 截断到至多 n 个 rune。
func TruncateRunes(s string, n int) string {
	r := []rune(s)
	if n <= 0 {
		return ""
	}
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// TruncateWithHash 超长字符串截断并附内容短哈希后缀，保证截断后仍不撞唯一索引且长度可控。
func TruncateWithHash(s string, maxRunes int) string {
	r := []rune(s)
	if maxRunes <= 0 {
		return ""
	}
	if len(r) <= maxRunes {
		return s
	}
	sum := sha256.Sum256([]byte(s))
	suffix := "-" + hex.EncodeToString(sum[:5]) // 11 个字符
	keep := maxRunes - len(suffix)
	if keep < 1 {
		keep = 1
	}
	return string(r[:keep]) + suffix
}

// URLDisplayName 生成网页文档的短显示名（host + 路径摘要，不含 userinfo/query/fragment，≤120 rune）。
func URLDisplayName(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return TruncateWithHash(RedactURLUserInfo(rawURL), 120)
	}
	p := strings.Trim(u.Path, "/")
	s := u.Hostname()
	if p != "" {
		s += "/" + p
	}
	return TruncateWithHash(s, 120)
}

// ValidateGitRef 校验分支/标签入参格式（允许短名 main / v1.0 或完整 refs/heads/... refs/tags/...）。
func ValidateGitRef(gitRef string) error {
	gitRef = strings.TrimSpace(gitRef)
	if gitRef == "" {
		return nil
	}
	if len(gitRef) > 200 {
		return errors.New("git_ref 不超过 200 字符")
	}
	candidate := gitRef
	if !strings.HasPrefix(candidate, "refs/") {
		candidate = "refs/heads/" + candidate
	}
	if err := plumbing.ReferenceName(candidate).Validate(); err != nil {
		return fmt.Errorf("git_ref 不是合法的分支或标签名: %w", err)
	}
	return nil
}

// resolveGitRef 把 git_ref 解析为远端真实存在的分支或标签引用。
// 支持 refs/heads/x、refs/tags/v1 完整引用，或短名先匹配分支、再匹配同名标签。
func resolveGitRef(ctx context.Context, cloneURL, gitRef string, auth transport.AuthMethod) (plumbing.ReferenceName, error) {
	gitRef = strings.TrimSpace(gitRef)
	if err := ValidateGitRef(gitRef); err != nil {
		return "", fmt.Errorf("%w: %s", ErrRepoUnreachable, err.Error())
	}
	if gitRef == "" {
		return "", nil
	}
	if strings.HasPrefix(gitRef, "refs/") {
		refName := plumbing.ReferenceName(gitRef)
		if refName.IsBranch() || refName.IsTag() {
			return refName, nil
		}
	}
	listCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	rem := git.NewRemote(memory.NewStorage(), &gitconfig.RemoteConfig{Name: "origin", URLs: []string{cloneURL}})
	refs, err := rem.ListContext(listCtx, &git.ListOptions{Auth: auth})
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrRepoUnreachable, redactErrorText(err.Error(), cloneURL, gitRef))
	}
	branchName := plumbing.NewBranchReferenceName(gitRef)
	tagName := plumbing.NewTagReferenceName(gitRef)
	foundBranch, foundTag := false, false
	for _, r := range refs {
		switch r.Name() {
		case branchName:
			foundBranch = true
		case tagName:
			foundTag = true
		}
	}
	if foundBranch {
		return branchName, nil
	}
	if foundTag {
		return tagName, nil
	}
	return "", fmt.Errorf("%w: %w: 分支或标签 %q 不存在", ErrRepoUnreachable, ErrGitRefNotFound, gitRef)
}

// FetchGit 克隆仓库（浅克隆）并读取受支持文件。
// cred 为零值时匿名拉取；kind=token 走 HTTPS BasicAuth（token 放密码位），
// kind=ssh 走 PublicKeys（私钥 PEM + 强制 known_hosts 主机指纹校验）。
// gitRef 支持分支名、标签名或完整 refs/heads/... refs/tags/...。
// policy 为出站策略（nil = 默认策略）：回环、内网、云元数据地址默认拒绝。
// HTTP(S) 通过自定义 Transport 固定 IP；SSH 不支持注入 DialContext，因此解析校验后
// 将连接 URL 的主机替换为本次校验通过的 IP，避免二次 DNS 解析绕过。
func FetchGit(ctx context.Context, repoURL, gitRef string, cred Credential, maxRepoBytes int64, maxFiles int, ignoreRules []string, excl ExclusionRules, policy *netguard.Policy) (*FetchResult, error) {
	// 防御性拒绝内嵌 userinfo 凭据（防止历史存量数据或绕过 service 的调用把明文 PAT 发给远端/写进错误日志）。
	if err := ValidateGitURLUserInfo(repoURL); err != nil {
		return nil, err
	}
	policy = fetchPolicy(policy)
	originalHost := GitHost(repoURL)
	checkCtx, cancelCheck := context.WithTimeout(ctx, 3*time.Second)
	ips, err := policy.ResolveHost(checkCtx, originalHost)
	cancelCheck()
	if err != nil {
		if errors.Is(err, netguard.ErrBlocked) {
			return nil, fmt.Errorf("%w: %w", ErrRepoBlocked, err)
		}
		// DNS 解析失败（超时/SERVFAIL/临时解析异常）属可达性故障，不能归为策略拒绝导致 0 重试。
		return nil, fmt.Errorf("%w: %w", ErrRepoUnreachable, err)
	}
	cloneURL := repoURL
	if IsSSHURL(repoURL) {
		cloneURL, err = sshURLWithHost(repoURL, ips[0].String())
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrRepoUnreachable, redactErrorText(err.Error(), repoURL, cloneURL))
		}
	} else {
		InstallGitTransport(policy)
	}

	auth, aerr := authFor(repoURL, cred, originalHost)
	if aerr != nil {
		return nil, errors.New(redactErrorText(aerr.Error(), repoURL, cloneURL))
	}
	var refName plumbing.ReferenceName
	if gitRef != "" {
		refName, err = resolveGitRef(ctx, cloneURL, gitRef, auth)
		if err != nil {
			return nil, err
		}
	}

	tmp, err := os.MkdirTemp("", "wp-clone-*")
	if err != nil {
		return nil, fmt.Errorf("创建临时目录: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	cloneOpts := &git.CloneOptions{URL: cloneURL, Depth: 1, SingleBranch: true}
	if refName != "" {
		cloneOpts.ReferenceName = refName
	}
	cloneOpts.Auth = auth
	cloneCtx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	repo, err := git.PlainCloneContext(cloneCtx, tmp, false, cloneOpts)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrRepoUnreachable, redactErrorText(err.Error(), repoURL, cloneURL))
	}
	res := &FetchResult{}
	if head, herr := repo.Head(); herr == nil {
		res.Commit = head.Hash().String()
	}

	err = filepath.WalkDir(tmp, func(abs string, d os.DirEntry, werr error) error {
		if werr != nil {
			return nil //nolint:nilerr // 容错跳过：单个条目失败不中断遍历
		}
		rel, rerr := filepath.Rel(tmp, abs)
		if rerr != nil {
			return nil //nolint:nilerr // 容错跳过：单个条目失败不中断遍历
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if skipDirs[d.Name()] || IsExcluded(rel+"/", ignoreRules, excl) {
				return filepath.SkipDir
			}
			return nil
		}
		// 仓库里的符号链接及其他非常规文件一律跳过：os.ReadFile 会跟随链接，
		// 一个指向 /proc/self/environ 的 .md 链接就能把 worker 的密钥读进知识库。
		// 仓库里的符号链接一律跳过：go-git 在 Linux 上会把带 .. 的相对路径链接原样检出到工作区
		// （绝对路径目标会被它改写进克隆目录，相对路径不会），os.ReadFile 跟随链接就会读到
		// worker 所在机器的文件——一个指向 ../../../../proc/self/environ 的 .md 链接
		// 就能把进程密钥读进知识库。管道、设备等其他非常规文件同理不读。
		if !d.Type().IsRegular() {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil //nolint:nilerr // 容错跳过：单个条目失败不中断遍历
		}
		if IsExcluded(rel, ignoreRules, excl) {
			res.Excluded = append(res.Excluded, rel)
			return nil
		}
		res.FileSeen++
		res.RepoSize += info.Size()
		if res.RepoSize > maxRepoBytes || res.FileSeen > maxFiles {
			return ErrRepoTooLarge
		}
		if !IsSupportedExt(rel) {
			return nil // 不支持的格式静默跳过（不进清单）
		}
		if info.Size() > maxSingleFileBytes {
			res.Oversized = append(res.Oversized, rel)
			return nil
		}
		content, rerr := os.ReadFile(abs)
		if rerr != nil {
			return nil //nolint:nilerr // 容错跳过：单个条目失败不中断遍历
		}
		res.Files = append(res.Files, SourceFile{Path: rel, Content: content})
		res.TotalSize += int64(len(content))
		return nil
	})
	if errors.Is(err, ErrRepoTooLarge) {
		return nil, ErrRepoTooLarge
	}
	if err != nil {
		return nil, fmt.Errorf("遍历仓库: %w", err)
	}
	return res, nil
}

// FetchLocalDir 遍历本地目录（上传文件落地目录的 reindex 用）。
func FetchLocalDir(ctx context.Context, root string, maxRepoBytes int64, maxFiles int, ignoreRules []string, excl ExclusionRules) (*FetchResult, error) {
	res := &FetchResult{}
	err := filepath.WalkDir(root, func(abs string, d os.DirEntry, werr error) error {
		if werr != nil {
			return nil //nolint:nilerr // 容错跳过：单个条目失败不中断遍历
		}
		rel, rerr := filepath.Rel(root, abs)
		if rerr != nil {
			return nil //nolint:nilerr // 容错跳过：单个条目失败不中断遍历
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if skipDirs[d.Name()] || IsExcluded(rel+"/", ignoreRules, excl) {
				return filepath.SkipDir
			}
			return nil
		}
		// 与 FetchGit 相同：符号链接指向的内容不属于上传文件，不读取
		if !d.Type().IsRegular() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil //nolint:nilerr // 容错跳过：单个条目失败不中断遍历
		}
		if IsExcluded(rel, ignoreRules, excl) {
			res.Excluded = append(res.Excluded, rel)
			return nil
		}
		res.FileSeen++
		res.RepoSize += info.Size()
		if res.RepoSize > maxRepoBytes || res.FileSeen > maxFiles {
			return ErrRepoTooLarge
		}
		if !IsSupportedExt(rel) {
			return nil
		}
		if info.Size() > maxSingleFileBytes {
			res.Oversized = append(res.Oversized, rel)
			return nil
		}
		content, rerr := os.ReadFile(abs)
		if rerr != nil {
			return nil //nolint:nilerr // 容错跳过：单个条目失败不中断遍历
		}
		res.Files = append(res.Files, SourceFile{Path: rel, Content: content})
		res.TotalSize += int64(len(content))
		return nil
	})
	if errors.Is(err, ErrRepoTooLarge) {
		return nil, ErrRepoTooLarge
	}
	if err != nil {
		return nil, err
	}
	return res, nil
}

// FetchURL 抓取单个页面并提取正文文本（MVP：单页，去导航/脚本/样式）。
//
// 出站策略（nil = 默认策略）：回环、内网、云元数据地址默认拒绝；连接固定到校验通过的 IP，
// 重定向的每一跳都重新校验。需要摄取内网页面时由管理员配置 FETCH_ALLOW_CIDRS 放行。
func FetchURL(ctx context.Context, rawURL string, policy *netguard.Policy) (body []byte, title string, err error) {
	policy = fetchPolicy(policy)
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, "", fmt.Errorf("%w: 非法地址", ErrURLUnreachable)
	}
	if u.User != nil {
		return nil, "", fmt.Errorf("%w: 地址不能包含用户名或密码", ErrURLUnreachable)
	}
	reqCtx, cancel := context.WithTimeout(ctx, urlTimeout)
	defer cancel()
	if err := policy.CheckHost(reqCtx, u.Hostname()); err != nil {
		if errors.Is(err, netguard.ErrBlocked) {
			return nil, "", fmt.Errorf("%w: %w", ErrURLBlocked, err)
		}
		// DNS 解析失败不是地址被策略拦截：归入可达性错误走递增重试，并避免误导配置 FETCH_ALLOW_CIDRS。
		return nil, "", fmt.Errorf("%w: %w", ErrURLUnreachable, err)
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %s", ErrURLUnreachable, err.Error())
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Woodpecker/0.1)")
	client := &http.Client{
		Transport: policy.Transport(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxURLRedirects {
				return fmt.Errorf("%w: 重定向次数过多", ErrURLUnreachable)
			}
			if err := policy.CheckHost(req.Context(), req.URL.Hostname()); err != nil {
				return fmt.Errorf("%w: 重定向目标 %w", ErrURLBlocked, err)
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, ErrURLBlocked) {
			return nil, "", fmt.Errorf("%w: %s", ErrURLBlocked, err.Error())
		}
		return nil, "", fmt.Errorf("%w: %s", ErrURLUnreachable, err.Error())
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%w: HTTP %d", ErrURLUnreachable, resp.StatusCode)
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if ct != "" && !strings.Contains(ct, "html") && !strings.Contains(ct, "text") {
		return nil, "", ErrURLNotHTML
	}
	raw, rerr := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if rerr != nil {
		return nil, "", fmt.Errorf("%w: %s", ErrURLUnreachable, rerr.Error())
	}
	_, params, _ := mime.ParseMediaType(ct)
	htmlText := decodeTextToUTF8(raw, params["charset"])
	doc, derr := goquery.NewDocumentFromReader(strings.NewReader(htmlText))
	if derr != nil {
		return nil, "", fmt.Errorf("%w: HTML 解析失败", ErrURLNotHTML)
	}
	title = strings.TrimSpace(doc.Find("title").First().Text())
	doc.Find("script,style,nav,header,footer,aside,noscript").Each(func(_ int, s *goquery.Selection) { _ = s.Remove() })
	// goquery 的 .Text() 直接拼接文本节点，块级标签/换行必须先补换行，否则段落、列表项首尾粘连（HelloWorld）。
	doc.Find("br").Each(func(_ int, s *goquery.Selection) { s.BeforeHtml("\n").AfterHtml("\n") })
	doc.Find("p, div, li, tr, h1, h2, h3, h4, h5, h6, pre, blockquote, section, article").Each(func(_ int, s *goquery.Selection) {
		s.BeforeHtml("\n").AfterHtml("\n")
	})
	text := normalizeExtractedLines(doc.Find("body").Text())
	if text == "" {
		return nil, title, ErrURLNotHTML
	}
	body = []byte(text)
	return body, title, nil
}

// ContentKind 按扩展名与内容判定切块策略。
func ContentKind(p string) string {
	ext := strings.ToLower(filepath.Ext(p))
	switch ext {
	case ".md", ".markdown":
		return "markdown"
	case ".html", ".htm":
		return "text"
	}
	if ext == "" && looksLikeCode(p) {
		return "code"
	}
	if IsCodeExt(ext) {
		return "code"
	}
	return "text"
}

// IsCodeExt 代码扩展名（与 IsSupportedExt 区分：md/txt/yaml 等非代码走文本策略）。
func IsCodeExt(ext string) bool {
	switch ext {
	case ".go", ".py", ".java", ".js", ".ts", ".tsx", ".jsx", ".c", ".h", ".cpp", ".hpp",
		".rs", ".rb", ".php", ".cs", ".swift", ".kt", ".sql", ".sh", ".bash",
		".proto", ".graphql":
		return true
	}
	return false
}

func looksLikeCode(p string) bool {
	name := strings.ToLower(filepath.Base(p))
	return name == "dockerfile" || name == "makefile" || strings.HasSuffix(name, ".dockerfile") || strings.HasSuffix(name, ".makefile")
}

// DetectLanguage go-enry 语言识别（文件清单展示用；无法识别返回空）。
func DetectLanguage(p string) string {
	lang := enry.GetLanguage(p, nil)
	return lang
}
