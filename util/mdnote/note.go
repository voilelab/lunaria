// Package mdnote 以局部替換修改 Markdown 筆記，未修改的位元組原樣保留。
package mdnote

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

var (
	// ErrEncoding 表示內容不是 UTF-8。
	ErrEncoding = errors.New("檔案不是 UTF-8")
	// ErrFrontmatter 表示 frontmatter 無法解析。
	ErrFrontmatter = errors.New("frontmatter 格式錯誤")
	// ErrNoFrontmatter 表示筆記沒有 frontmatter。
	ErrNoFrontmatter = errors.New("沒有 frontmatter")
	// ErrDuplicateSection 表示同名段落不只一個，無法判斷要改哪個。
	ErrDuplicateSection = errors.New("同名段落重複")
	// ErrNotFound 表示找不到指定的段落、表格或欄位。
	ErrNotFound = errors.New("找不到指定內容")
	// ErrUnsafeEdit 表示修改會影響其他內容，已放棄。
	ErrUnsafeEdit = errors.New("修改會影響其他內容")
)

// Note 是一篇筆記。所有修改失敗時內容不變。
type Note struct {
	raw       string
	eol       string
	fm        *frontmatter
	bodyStart int
	headings  []heading
}

// Parse 解析筆記。沒有 frontmatter 也能解析。
func Parse(data []byte) (*Note, error) {
	if !utf8.Valid(data) {
		return nil, ErrEncoding
	}
	n := &Note{raw: string(data), eol: "\n"}
	if i := strings.IndexByte(n.raw, '\n'); i > 0 && n.raw[i-1] == '\r' {
		n.eol = "\r\n"
	}
	if err := n.parseFrontmatter(); err != nil {
		return nil, err
	}
	n.headings = scanHeadings(n.raw, n.bodyStart)
	return n, nil
}

// Bytes 回傳完整內容。
func (n *Note) Bytes() []byte { return []byte(n.raw) }

// Body 回傳 frontmatter 之後的內容。
func (n *Note) Body() string { return n.raw[n.bodyStart:] }

// edit 套用替換並重新解析，check 通過才生效。
func (n *Note) edit(start, end int, text string, check func(next *Note) bool) error {
	next, err := Parse([]byte(n.raw[:start] + text + n.raw[end:]))
	if err != nil {
		return fmt.Errorf("%w：%w", ErrUnsafeEdit, err)
	}
	if !check(next) {
		return ErrUnsafeEdit
	}
	*n = *next
	return nil
}

// native 把換行轉成檔案使用的格式。
func (n *Note) native(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(text, "\n", n.eol)
}

type line struct{ start, end, next int } // end 不含換行

func splitLines(s string, start, end int) []line {
	var out []line
	for start < end {
		l := line{start, end, end}
		if i := strings.IndexByte(s[start:end], '\n'); i >= 0 {
			l.end, l.next = start+i, start+i+1
			if l.end > start && s[l.end-1] == '\r' {
				l.end--
			}
		}
		out = append(out, l)
		start = l.next
	}
	return out
}

func isBlank(s string) bool { return strings.TrimSpace(s) == "" }
