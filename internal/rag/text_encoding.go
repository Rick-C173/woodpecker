package rag

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

// ToUTF8Text 将文件原始字节归一为合法 UTF-8 文本（无显式 charset 场景）：
// 去 BOM / UTF-16 BOM 解码，非 UTF-8 字节优先尝试 GB18030（GBK/GB2312）解码，再兜底替换非法序列并剥离 NUL（PG 22 类编码错误防线）。
func ToUTF8Text(b []byte) string {
	return decodeTextToUTF8(b, "")
}

func decodeTextToUTF8(b []byte, charset string) string {
	cs := strings.ToLower(strings.TrimSpace(charset))
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		b = b[3:]
	} else if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE && (cs == "" || strings.HasPrefix(cs, "utf-16")) {
		return cleanUTF8String(decodeUTF16Bytes(b[2:], true))
	} else if len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF {
		return cleanUTF8String(decodeUTF16Bytes(b[2:], false))
	}

	switch {
	case cs == "utf-16" || cs == "utf-16le":
		return cleanUTF8String(decodeUTF16Bytes(b, true))
	case cs == "utf-16be":
		return cleanUTF8String(decodeUTF16Bytes(b, false))
	case strings.Contains(cs, "gb") || cs == "gb18030" || cs == "gbk" || cs == "gb2312":
		if out, _, err := transform.Bytes(simplifiedchinese.GB18030.NewDecoder(), b); err == nil {
			return cleanUTF8String(string(out))
		}
		return cleanUTF8String(string(b))
	}

	if utf8.Valid(b) {
		return cleanUTF8String(string(b))
	}
	// 无 charset 声明的中文 Windows 文本/网页常是 GBK：UTF-8 校验失败时优先尝试 GB18030。
	if out, _, err := transform.Bytes(simplifiedchinese.GB18030.NewDecoder(), b); err == nil && utf8.Valid(out) {
		return cleanUTF8String(string(out))
	}
	return cleanUTF8String(string(b))
}

func decodeUTF16Bytes(b []byte, littleEndian bool) string {
	if len(b)%2 == 1 {
		b = b[:len(b)-1]
	}
	if len(b) == 0 {
		return ""
	}
	enc := unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM)
	if !littleEndian {
		enc = unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM)
	}
	out, _, err := transform.Bytes(enc.NewDecoder(), b)
	if err != nil {
		return ""
	}
	return string(out)
}

func cleanUTF8String(s string) string {
	s = strings.ReplaceAll(s, "\x00", "")
	return strings.ToValidUTF8(s, "\uFFFD")
}

// normalizeExtractedLines 将按块级换行提取出的文本规整为「非空行以单个 \n 连接」，保留段落/列表分隔。
func normalizeExtractedLines(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	keep := make([]string, 0, len(lines))
	for _, line := range lines {
		if t := strings.TrimSpace(line); t != "" {
			keep = append(keep, t)
		}
	}
	return strings.Join(keep, "\n")
}
