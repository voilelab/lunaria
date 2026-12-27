package lunavault

import (
	"path"
	"strings"
	"unicode"
)

// SafeName 把標題轉成各平台與 Obsidian 連結都能用的檔名。
func SafeName(title string) string {
	s := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|#^[]`, r) {
			return '-'
		}
		return r
	}, title)
	if runes := []rune(s); len(runes) > 80 {
		s = string(runes[:80])
	}
	s = strings.TrimLeft(strings.TrimRight(s, ". "), ". ")
	if s == "" {
		return "未命名"
	}
	return s
}

func singleLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// relativeLink 產生由 from 筆記指向 to 的相對路徑。
func relativeLink(from, to string) string {
	a, b := strings.Split(path.Dir(from), "/"), strings.Split(to, "/")
	for len(a) > 0 && len(b) > 1 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}
	if len(a) == 1 && a[0] == "." {
		a = nil
	}
	return strings.Repeat("../", len(a)) + strings.Join(b, "/")
}
