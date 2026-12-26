package rag

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/encoding/simplifiedchinese"

	"woodpecker/internal/netguard"
)

// TestFetchURLGBKCharsetNormalizedToUTF8 GBK/GB2312 网页必须解码为合法 UTF-8，不能把原始字节写进后续 PG TEXT。
func TestFetchURLGBKCharsetNormalizedToUTF8(t *testing.T) {
	utf8HTML := `<html><head><meta charset="gb2312"><title>测试标题</title></head><body><p>中文正文</p><p>第二段</p></body></html>`
	gbkBytes, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(utf8HTML))
	require.NoError(t, err)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=gb2312")
		_, _ = w.Write(gbkBytes)
	}))
	defer ts.Close()

	policy, err := netguard.NewPolicy("127.0.0.1")
	require.NoError(t, err)
	body, title, err := FetchURL(context.Background(), ts.URL, policy)
	require.NoError(t, err)
	assert.True(t, utf8.ValidString(title), "title 必须是合法 UTF-8，实际 %q", title)
	assert.True(t, utf8.Valid(body), "body 必须是合法 UTF-8，实际 %q", string(body))
	assert.Equal(t, "测试标题", title)
	assert.Contains(t, string(body), "中文正文")
	assert.True(t, strings.Contains(string(body), "中文正文\n第二段") || strings.Contains(string(body), "中文正文\n\n第二段"),
		"HTML 块级段落之间必须保留分隔，不能粘成 中文正文第二段（实际 %q）", string(body))
}

func TestFetchURLBlockTagsSeparated(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html><body><p>Hello</p><p>World</p></body></html>"))
	}))
	defer ts.Close()

	policy, err := netguard.NewPolicy("127.0.0.1")
	require.NoError(t, err)
	body, _, err := FetchURL(context.Background(), ts.URL, policy)
	require.NoError(t, err)
	assert.NotContains(t, string(body), "HelloWorld", "相邻块级标签文本不得直接粘连")
	assert.Contains(t, string(body), "World")
}

func TestFetchURLDNSFailureIsNotPolicyBlocked(t *testing.T) {
	// .invalid 为 RFC 2606 保留域，稳定返回解析失败；DNS 抖动/解析失败属可重试网络错误而非 SSRF 策略拒绝。
	policy, err := netguard.NewPolicy("")
	require.NoError(t, err)
	_, _, err = FetchURL(context.Background(), "http://woodpecker-dns-probe-nonexistent.invalid/page", policy)
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrURLBlocked, "DNS 解析失败不能归类为 ErrURLBlocked（会触发不可重试与错误的 FETCH_ALLOW_CIDRS 指引）")
	assert.ErrorIs(t, err, ErrURLUnreachable, "DNS 解析失败应归为可达性类错误以便走递增重试，实际 err=%v", err)
}

func TestFetchGitDNSFailureIsNotPolicyBlocked(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := FetchGit(ctx, "https://woodpecker-dns-probe-nonexistent.invalid/repo.git", "", Credential{}, 1<<20, 100, nil, ExclusionRules{}, nil)
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrRepoBlocked, "Git 域名解析失败不得归为 ErrRepoBlocked，实际 err=%v", err)
}
