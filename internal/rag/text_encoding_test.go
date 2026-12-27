package rag

import (
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestToUTF8TextGBKUTF16AndNUL(t *testing.T) {
	gbk, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("中文GBK正文"))
	require.NoError(t, err)
	assert.Equal(t, "中文GBK正文", ToUTF8Text(gbk))

	// UTF-16LE BOM + "中\000A"（含嵌入 NUL，PG TEXT 禁止 NUL）。
	utf16le := []byte{0xFF, 0xFE, 0x2D, 0x4E, 0x41, 0x00, 0x42}
	got := ToUTF8Text(utf16le)
	assert.True(t, utf8.ValidString(got))
	assert.NotContains(t, got, "\x00")
	assert.Contains(t, got, "中")

	// 纯 UTF-8 原文保持字节不变，只去 BOM。
	assert.Equal(t, "plain 中文", ToUTF8Text(append([]byte{0xEF, 0xBB, 0xBF}, []byte("plain 中文")...)))
}

func TestRedactURLUserInfoUnencodedAtInPassword(t *testing.T) {
	got := RedactURLUserInfo("https://alice:p@ssword99@example.com/page2")
	assert.Equal(t, "https://example.com/page2", got)
	assert.Equal(t, "https://example.com/a?b=1", RedactURLUserInfo("https://u:p@w@example.com/a?b=1"))
}
