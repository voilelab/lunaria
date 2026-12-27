package mdnote

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type heading struct {
	level            int
	title            string
	start, bodyStart int
	ownEnd, end      int // ownEnd 到下一個標題，end 含子段落
}

// Section 是一個標題與其內容。修改筆記後要重新取得。
type Section struct {
	Level int
	Title string
	heading
}

var (
	headingLine = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?[ \t]*$`)
	closingHash = regexp.MustCompile(`(^|[ \t]+)#+$`)
	fenceLine   = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	commentOpen = regexp.MustCompile(`^ {0,3}<!--`)
)

// proseLines 走訪程式碼區塊與多行註解以外的行。
func proseLines(s string, start, end int, visit func(l line, text string)) {
	fence, inComment := "", false
	for _, l := range splitLines(s, start, end) {
		text := s[l.start:l.end]
		if inComment {
			inComment = !strings.Contains(text, "-->")
			continue
		}
		if m := fenceLine.FindStringSubmatch(text); m != nil {
			if fence == "" && !(m[1][0] == '`' && strings.Contains(m[2], "`")) {
				fence = m[1]
				continue
			}
			if fence != "" && m[1][0] == fence[0] && len(m[1]) >= len(fence) && isBlank(m[2]) {
				fence = ""
				continue
			}
		}
		if fence != "" {
			continue
		}
		if commentOpen.MatchString(text) && !strings.Contains(text, "-->") {
			inComment = true
			continue
		}
		visit(l, text)
	}
}

func scanHeadings(s string, start int) []heading {
	var out []heading
	proseLines(s, start, len(s), func(l line, text string) {
		if m := headingLine.FindStringSubmatch(text); m != nil {
			title := strings.TrimSpace(closingHash.ReplaceAllString(m[2], ""))
			out = append(out, heading{level: len(m[1]), title: title, start: l.start, bodyStart: l.next, ownEnd: len(s), end: len(s)})
		}
	})
	for i := range out {
		if i+1 < len(out) {
			out[i].ownEnd = out[i+1].start
		}
		for _, h := range out[i+1:] {
			if h.level <= out[i].level {
				out[i].end = h.start
				break
			}
		}
	}
	return out
}

// Sections 依文件順序列出指定層級的段落。
func (n *Note) Sections(level int) []Section {
	return n.sections(level, 0, len(n.raw))
}

// Children 列出段落內下一層的子段落。
func (n *Note) Children(s Section) []Section {
	return n.sections(s.Level+1, s.bodyStart, s.heading.end)
}

func (n *Note) sections(level, start, end int) []Section {
	var out []Section
	for _, h := range n.headings {
		if h.level == level && h.start >= start && h.start < end {
			out = append(out, Section{h.level, h.title, h})
		}
	}
	return out
}

// Section 依標題找段落。沒有時回傳 ErrNotFound，重複時回傳 ErrDuplicateSection。
func (n *Note) Section(level int, title string) (Section, error) {
	return pick(n.Sections(level), title)
}

// Child 依標題找子段落。
func (n *Note) Child(s Section, title string) (Section, error) {
	return pick(n.Children(s), title)
}

func pick(list []Section, title string) (Section, error) {
	list = slices.DeleteFunc(list, func(s Section) bool { return s.Title != title })
	switch len(list) {
	case 0:
		return Section{}, fmt.Errorf("%w：%s", ErrNotFound, title)
	case 1:
		return list[0], nil
	}
	return Section{}, fmt.Errorf("%w：%s", ErrDuplicateSection, title)
}

// Text 回傳段落內容，含子段落，去除前後空行。
func (n *Note) Text(s Section) string {
	a, b := n.trim(s.bodyStart, s.heading.end)
	return strings.ReplaceAll(n.raw[a:b], "\r\n", "\n")
}

// OwnText 回傳第一個子標題之前的內容。
func (n *Note) OwnText(s Section) string {
	a, b := n.trim(s.bodyStart, s.ownEnd)
	return strings.ReplaceAll(n.raw[a:b], "\r\n", "\n")
}

// trim 去除範圍前後的空行，保留首行縮排。
func (n *Note) trim(start, end int) (int, int) {
	lines := splitLines(n.raw, start, end)
	for len(lines) > 0 && isBlank(n.raw[lines[0].start:lines[0].end]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && isBlank(n.raw[lines[len(lines)-1].start:lines[len(lines)-1].end]) {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return start, start
	}
	return lines[0].start, lines[len(lines)-1].end
}

// SetSection 取代段落內容，段落不存在時加在文末。
func (n *Note) SetSection(level int, title, text string) error {
	return n.writeSection(level, title, text, false)
}

// AppendSection 在段落內容後追加一段，段落不存在時加在文末。
func (n *Note) AppendSection(level int, title, text string) error {
	return n.writeSection(level, title, text, true)
}

func (n *Note) writeSection(level int, title, text string, isAppend bool) error {
	text = escapeHeadings(strings.Trim(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), level)
	s, err := n.Section(level, title)
	if err != nil && !isNotFound(err) {
		return err
	}
	if err != nil {
		if text == "" {
			return nil
		}
		// 補成剛好一個空行
		sep := "\n\n"
		switch body := strings.ReplaceAll(n.raw, "\r\n", "\n"); {
		case body == "" || strings.HasSuffix(body, "\n\n"):
			sep = ""
		case strings.HasSuffix(body, "\n"):
			sep = "\n"
		}
		block := sep + strings.Repeat("#", level) + " " + title + "\n\n" + text + "\n"
		return n.edit(len(n.raw), len(n.raw), n.native(block), func(next *Note) bool {
			got, err := next.Section(level, title)
			return err == nil && next.Text(got) == text && strings.HasPrefix(next.raw, n.raw) && next.sameOutline(n, len(n.headings))
		})
	}

	a, b := n.trim(s.bodyStart, s.heading.end)
	want := text
	insert := n.native(text)
	if a == b { // 空段落：整理標題後的空白
		if text == "" {
			return nil
		}
		b = s.heading.end
		insert = n.native("\n" + text + "\n")
		if s.bodyStart > 0 && n.raw[s.bodyStart-1] != '\n' {
			insert = n.eol + insert
		}
		if s.heading.end < len(n.raw) {
			insert += n.eol
		}
	} else if isAppend {
		if text == "" {
			return nil
		}
		want = n.Text(s) + "\n\n" + text
		insert = n.native("\n\n" + text)
		a = b
	} else if n.Text(s) == text {
		return nil
	}
	index := slices.IndexFunc(n.headings, func(h heading) bool { return h.start == s.start })
	return n.edit(a, b, insert, func(next *Note) bool {
		got, err := next.Section(level, title)
		return err == nil && next.Text(got) == want && next.sameOutline(n, index+1) &&
			next.raw[got.heading.end:] == n.raw[s.heading.end:]
	})
}

// sameOutline 確認前 count 個標題沒變。
func (n *Note) sameOutline(old *Note, count int) bool {
	if len(n.headings) < count {
		return false
	}
	for i := range count {
		if n.headings[i].level != old.headings[i].level || n.headings[i].title != old.headings[i].title {
			return false
		}
	}
	return true
}

// escapeHeadings 避免內文裡的標題切斷段落。
func escapeHeadings(text string, level int) string {
	hs := scanHeadings(text, 0)
	for _, h := range slices.Backward(hs) {
		if h.level <= level {
			i := h.start + strings.IndexByte(text[h.start:], '#')
			text = text[:i] + `\` + text[i:]
		}
	}
	return text
}

// Raw 回傳段落原文，含標題與子段落。
func (n *Note) Raw(s Section) string { return n.raw[s.start:s.heading.end] }

// RenameSection 修改標題文字，內容不動。
func (n *Note) RenameSection(level int, title, to string) error {
	s, err := n.Section(level, title)
	if err != nil {
		return err
	}
	if title == to {
		return nil
	}
	line := splitLines(n.raw, s.start, s.bodyStart)[0]
	return n.edit(line.start, line.end, strings.Repeat("#", level)+" "+to, func(next *Note) bool {
		_, err := next.Section(level, to)
		return err == nil && len(next.headings) == len(n.headings)
	})
}

// SetOwnText 取代標題到第一個子標題之間的內容。
func (n *Note) SetOwnText(level int, title, text string) error {
	s, err := n.Section(level, title)
	if err != nil {
		return err
	}
	text = escapeHeadings(strings.Trim(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), 6)
	if n.OwnText(s) == text {
		return nil
	}
	insert := "\n" + text + "\n"
	if text == "" {
		insert = ""
	}
	if s.bodyStart > 0 && n.raw[s.bodyStart-1] != '\n' {
		insert = "\n" + insert
	}
	if s.ownEnd < len(n.raw) {
		insert += "\n"
	}
	return n.edit(s.bodyStart, s.ownEnd, n.native(insert), func(next *Note) bool {
		got, err := next.Section(level, title)
		return err == nil && next.OwnText(got) == text && len(next.headings) == len(n.headings) && next.sameOutline(n, len(n.headings)) &&
			next.raw[got.ownEnd:] == n.raw[s.ownEnd:]
	})
}

// ReplaceSections 以 chunks 取代某一層的所有段落，可用來增刪與重新排序。
// 每個 chunk 是一個完整段落。段落之間夾有更高層標題時會拒絕。
func (n *Note) ReplaceSections(level int, chunks []string) error {
	old := n.Sections(level)
	start, end := len(n.raw), len(n.raw)
	if len(old) > 0 {
		start, end = old[0].start, old[len(old)-1].heading.end
		for i := 1; i < len(old); i++ {
			if old[i].start != old[i-1].heading.end {
				return ErrUnsafeEdit
			}
		}
	}
	var b strings.Builder
	if start > 0 && !strings.HasSuffix(strings.ReplaceAll(n.raw[:start], "\r\n", "\n"), "\n\n") {
		b.WriteString("\n")
	}
	for i, c := range chunks {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(strings.TrimRight(strings.ReplaceAll(c, "\r\n", "\n"), "\n") + "\n")
	}
	if end < len(n.raw) {
		b.WriteString("\n")
	}
	before := len(n.headings)
	for _, s := range old {
		before -= 1 + n.count(s)
	}
	return n.edit(start, end, n.native(b.String()), func(next *Note) bool {
		got := next.Sections(level)
		after := len(next.headings)
		for _, s := range got {
			after -= 1 + next.count(s)
		}
		return len(got) == len(chunks) && after == before
	})
}

// count 計算段落內所有層級的子標題數。
func (n *Note) count(s Section) int {
	total := 0
	for _, h := range n.headings {
		if h.start > s.start && h.start < s.heading.end {
			total++
		}
	}
	return total
}
