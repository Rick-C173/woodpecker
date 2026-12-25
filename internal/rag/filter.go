// Package rag 摄取管道纯逻辑：格式过滤、切块（三策略）、拉取解析。
// 上游文档： 共享规则、。
package rag

import (
	"encoding/json"
	"path"
	"strings"
)

// supportedExts 支持格式清单（按扩展名识别）：
// Markdown、纯文本、常见代码/配置源文件。不在清单内：上传拒绝、仓库/网页静默跳过。
var supportedExts = map[string]bool{
	".md": true, ".markdown": true, ".txt": true,
	".go": true, ".py": true, ".java": true, ".js": true, ".ts": true,
	".tsx": true, ".jsx": true, ".c": true, ".h": true, ".cpp": true, ".hpp": true,
	".rs": true, ".rb": true, ".php": true, ".cs": true, ".swift": true, ".kt": true,
	".sql": true, ".sh": true, ".bash": true, ".yaml": true, ".yml": true,
	".json": true, ".toml": true, ".ini": true, ".xml": true, ".html": true,
	".css": true, ".proto": true, ".graphql": true, ".dockerfile": true, ".makefile": true,
}

// IsSupportedExt：扩展名是否受支持（小写比较；Dockerfile/Makefile 等无扩展名特判）。
func IsSupportedExt(p string) bool {
	base := strings.ToLower(path.Base(p))
	if base == "dockerfile" || base == "makefile" || base == "gnumakefile" {
		return true
	}
	return supportedExts[strings.ToLower(path.Ext(p))]
}

// defaultExcludeRules 默认敏感文件排除清单（glob，路径匹配用 /）。
var defaultExcludeRules = []string{
	".env*", "*.pem", "*.key", "id_rsa*", "credentials*", "*secret*", "*.p12", "secrets/",
}

// ExclusionRules 排除规则（settings 键 exclusion_rules 可由管理员覆盖）。
type ExclusionRules struct {
	Patterns []string `json:"patterns"`
}

// ParseExclusionRules 解析 settings 值。内置敏感文件规则始终生效，自定义规则只做追加；
// 空值或 JSON 损坏时回退为仅内置规则，避免错误配置意外放行密钥文件。
func ParseExclusionRules(raw string) ExclusionRules {
	patterns := append([]string(nil), defaultExcludeRules...)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ExclusionRules{Patterns: patterns}
	}
	var r ExclusionRules
	if err := json.Unmarshal([]byte(raw), &r); err == nil {
		patterns = append(patterns, r.Patterns...)
	}
	return ExclusionRules{Patterns: patterns}
}

// DefaultExcludeRules 返回不可被管理员自定义规则关闭的内置敏感文件清单副本。
func DefaultExcludeRules() []string {
	return append([]string(nil), defaultExcludeRules...)
}

// IsExcluded 判断相对路径是否命中排除规则（类 gitignore 语义）：
//   - 形如 secrets/ 的目录规则匹配该路径的任意层目录；
//   - 不含 / 的模式匹配任意层文件名（.env* 命中 a/b/.env）；
//   - 含 / 的模式从路径任意层级起始匹配，* 不跨 /、** 可跨任意目录层级：
//     docs/*.md 命中 docs/a.md 与 src/docs/a.md，但不命中 docs/sub/a.md；
//     docs/**/*.md 同时命中 docs/a.md、docs/sub/a.md 与 src/docs/sub/a.md；
//   - 命中父目录规则时其下所有内容一并排除。
func IsExcluded(relPath string, userRules []string, exclusion ExclusionRules) bool {
	relPath = strings.ReplaceAll(relPath, "\\", "/")
	relPath = strings.TrimPrefix(relPath, "./")
	relPath = strings.TrimSuffix(relPath, "/")
	if relPath == "" {
		return false
	}
	name := path.Base(relPath)
	for _, pat := range append(userRules, exclusion.Patterns...) {
		pat = strings.TrimSpace(pat)
		if pat == "" {
			continue
		}
		// 目录规则（以 / 结尾）：匹配任意层目录
		if strings.HasSuffix(pat, "/") {
			dir := strings.TrimSuffix(pat, "/")
			if strings.Contains(dir, "/") {
				if matchPathRule(relPath, dir) {
					return true
				}
			} else if matchSegment(relPath, dir) {
				return true
			}
			continue
		}
		if matchGlob(relPath, pat) || matchGlob(name, pat) {
			return true
		}
	}
	return false
}

// matchPathRule 含 / 的规则：匹配完整路径、任意祖先目录（父目录排除即整目录排除），
// 或路径后缀起点（使 docs/*.md 这类不带前导 / 的规则对 src/docs/a.md 同样生效）。
func matchPathRule(relPath, pattern string) bool {
	pattern = strings.TrimPrefix(pattern, "/")
	if pattern == "" {
		return false
	}
	for i := 0; i < len(relPath); i++ {
		if i != 0 && relPath[i-1] != '/' {
			continue
		}
		// 每个路径段起点（含 0 与 '/' 之后）：匹配该子串本身或其祖先目录前缀
		sub := relPath[i:]
		if globMatch(sub, pattern) {
			return true
		}
		for k := 0; k < len(sub); k++ {
			if sub[k] == '/' && globMatch(sub[:k], pattern) {
				return true
			}
		}
	}
	return false
}

// matchGlob 不含 / 的模式与任意层级段匹配；含 / 的模式按路径段规则匹配。
func matchGlob(s, pattern string) bool {
	if strings.Contains(pattern, "/") {
		return matchPathRule(s, pattern)
	}
	// 任意目录层下的文件名匹配：a/b.env 命中 .env*
	for i := 0; i < len(s); i++ {
		if s[i] == '/' && globMatch(s[i+1:], pattern) {
			return true
		}
	}
	return globMatch(s, pattern)
}

// matchSegment 目录名匹配路径中任意一段。
func matchSegment(relPath, dir string) bool {
	for _, seg := range strings.Split(relPath, "/") {
		if globMatch(seg, dir) {
			return true
		}
	}
	return false
}

// globMatch 路径感知通配：* 与 ? 不跨 /；** 跨任意层级（**\/ 可匹配零层目录）。
func globMatch(s, pattern string) bool {
	type state struct{ si, pi int }
	memo := make(map[state]bool, 64)
	var match func(si, pi int) bool
	match = func(si, pi int) bool {
		// 末尾 /** 表示目录及其全部内容：目录本身也视为命中（遍历时可整目录跳过）。
		if pi+3 == len(pattern) && pattern[pi:] == "/**" && si == len(s) {
			return true
		}
		key := state{si, pi}
		if v, ok := memo[key]; ok {
			return v
		}
		res := false
		switch {
		case pi == len(pattern):
			res = si == len(s)
		case pattern[pi] == '*':
			j := pi
			for j < len(pattern) && pattern[j] == '*' {
				j++
			}
			if j-pi >= 2 {
				// **：跨目录分隔符
				if j < len(pattern) && pattern[j] == '/' {
					// **/ 匹配零层目录，或直接吞掉 s 的下一段后继续匹配
					res = match(si, j+1)
					for k := si; !res && k < len(s); k++ {
						if s[k] == '/' {
							res = match(k+1, pi)
						}
					}
				} else if j == len(pattern) {
					res = true
				} else {
					for k := si; !res && k <= len(s); k++ {
						res = match(k, j)
					}
				}
			} else {
				// 单个 *：只匹配当前路径段内的字符
				end := si
				for end < len(s) && s[end] != '/' {
					end++
				}
				for k := si; !res && k <= end; k++ {
					res = match(k, pi+1)
				}
			}
		case pattern[pi] == '?':
			res = si < len(s) && s[si] != '/' && match(si+1, pi+1)
		default:
			res = si < len(s) && pattern[pi] == s[si] && match(si+1, pi+1)
		}
		memo[key] = res
		return res
	}
	return match(0, 0)
}
