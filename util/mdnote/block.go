package mdnote

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

func isNotFound(err error) bool { return errors.Is(err, ErrNotFound) }

// Table 是段落中的第一個表格。
type Table struct {
	Columns []string
	Rows    [][]string
	cells   [][]line // 各儲存格去除空白後的範圍

	start, end int
}

// Cell 依欄名取值，沒有時為空字串。
func (t *Table) Cell(row int, column string) string {
	for i, c := range t.Columns {
		if c == column && i < len(t.Rows[row]) {
			return t.Rows[row][i]
		}
	}
	return ""
}

var delimiterRow = regexp.MustCompile(`^ {0,3}\|?[ \t]*:?-+:?[ \t]*(\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$`)

// Table 讀取段落中的第一個表格，沒有時為 nil。
func (n *Note) Table(s Section) *Table {
	var lines []line
	proseLines(n.raw, s.bodyStart, s.ownEnd, func(l line, _ string) { lines = append(lines, l) })
	text := func(l line) string { return n.raw[l.start:l.end] }
	for i := 0; i+1 < len(lines); i++ {
		if !strings.Contains(text(lines[i]), "|") || !strings.Contains(text(lines[i+1]), "|") ||
			!delimiterRow.MatchString(text(lines[i+1])) || lines[i].next != lines[i+1].start {
			continue
		}
		t := &Table{start: lines[i].start, end: lines[i+1].end}
		t.Columns, _ = n.splitRow(lines[i])
		for j := i + 2; j < len(lines); j++ {
			if lines[j].start != lines[j-1].next || !strings.Contains(text(lines[j]), "|") {
				break
			}
			values, cells := n.splitRow(lines[j])
			t.Rows = append(t.Rows, values)
			t.cells = append(t.cells, cells)
			t.end = lines[j].end
		}
		return t
	}
	return nil
}

func (n *Note) splitRow(l line) (values []string, cells []line) {
	s := n.raw[l.start:l.end]
	add := func(a, b int) {
		part := s[a:b]
		start := a + len(part) - len(strings.TrimLeft(part, " \t"))
		end := start + len(strings.TrimSpace(part))
		if start == b && b > a { // 空儲存格保留左側一格空白
			start, end = a+1, a+1
		}
		values = append(values, strings.ReplaceAll(s[start:end], `\|`, "|"))
		cells = append(cells, line{l.start + start, l.start + end, l.start + b})
	}
	start := 0
	if i := strings.IndexByte(s, '|'); i >= 0 && isBlank(s[:i]) {
		start = i + 1
	}
	for i := start; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '|':
			add(start, i)
			start = i + 1
		}
	}
	if !isBlank(s[start:]) {
		add(start, len(s))
	}
	return values, cells
}

// SetCells 修改段落表格的一列，只動指定欄位。row 從 0 起算，不含標題列。
func (n *Note) SetCells(level int, title string, row int, values map[string]string) error {
	next := *n
	for column, value := range values {
		s, err := next.Section(level, title)
		if err != nil {
			return err
		}
		t := next.Table(s)
		if t == nil || row < 0 || row >= len(t.Rows) {
			return fmt.Errorf("%w：%s 的第 %d 列", ErrNotFound, title, row+1)
		}
		i := -1
		for j, c := range t.Columns {
			if c == column && j < len(t.cells[row]) {
				i = j
			}
		}
		if i < 0 {
			return fmt.Errorf("%w：欄位 %s", ErrNotFound, column)
		}
		if t.Rows[row][i] == value {
			continue
		}
		if strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("%w：儲存格不能換行", ErrUnsafeEdit)
		}
		c := t.cells[row][i]
		text := strings.ReplaceAll(value, "|", `\|`)
		if c.start == c.end && c.end < len(next.raw) && next.raw[c.end] == '|' {
			text += " "
		}
		err = next.edit(c.start, c.end, text, func(after *Note) bool {
			s, err := after.Section(level, title)
			if err != nil {
				return false
			}
			got := after.Table(s)
			if got == nil || len(got.Rows) != len(t.Rows) {
				return false
			}
			t.Rows[row][i] = value
			for r := range t.Rows {
				if strings.Join(got.Rows[r], "\x00") != strings.Join(t.Rows[r], "\x00") {
					return false
				}
			}
			return true
		})
		if err != nil {
			return err
		}
	}
	*n = next
	return nil
}

// SetTable 更新段落中的表格。列數相同時只改有變動的儲存格，保留其他欄位；否則整個取代。
// 沒有表格時加在段落自身內容的最後。
func (n *Note) SetTable(level int, title string, columns []string, rows [][]string) error {
	s, err := n.Section(level, title)
	if err != nil {
		return err
	}
	t := n.Table(s)
	if t == nil {
		return n.SetOwnText(level, title, strings.TrimSpace(n.OwnText(s)+"\n\n"+TableText(columns, rows)))
	}
	if len(t.Rows) == len(rows) {
		next := *n
		for i, row := range rows {
			cells := map[string]string{}
			for j, c := range columns {
				cells[c] = row[j]
			}
			if err := next.SetCells(level, title, i, cells); err != nil {
				return err
			}
		}
		*n = next
		return nil
	}
	return n.edit(t.start, t.end, n.native(TableText(columns, rows)), func(next *Note) bool {
		got, err := next.Section(level, title)
		if err != nil || !next.sameOutline(n, len(n.headings)) {
			return false
		}
		table := next.Table(got)
		return table != nil && len(table.Rows) == len(rows)
	})
}

// TableText 產生 Markdown 表格。
func TableText(columns []string, rows [][]string) string {
	line := func(cells []string) string {
		out := make([]string, len(cells))
		for i, c := range cells {
			out[i] = strings.ReplaceAll(c, "|", `\|`)
		}
		return "| " + strings.Join(out, " | ") + " |"
	}
	lines := []string{line(columns), "|" + strings.Repeat("---|", len(columns))}
	for _, r := range rows {
		lines = append(lines, line(r))
	}
	return strings.Join(lines, "\n")
}

var directiveLine = regexp.MustCompile(`^ {0,3}<!--[ \t]*([a-z][a-z0-9-]*)[ \t]+(.*?)[ \t]*-->[ \t]*$`)

// Directive 是單行 HTML 註解，內容為「名稱 JSON」。
type Directive struct {
	JSON   string
	Before string // 註解之前的段落內容
	After  string // 註解之後、子標題之前的內容
	line
}

// Directive 讀取段落中的註解，沒有時為 nil，重複時回傳錯誤。
func (n *Note) Directive(s Section, name string) (*Directive, error) {
	var found []Directive
	proseLines(n.raw, s.bodyStart, s.ownEnd, func(l line, text string) {
		if m := directiveLine.FindStringSubmatch(text); m != nil && m[1] == name {
			found = append(found, Directive{JSON: m[2], line: l})
		}
	})
	switch len(found) {
	case 0:
		return nil, nil
	case 1:
		d := &found[0]
		clean := func(a, b int) string {
			a, b = n.trim(a, b)
			return strings.ReplaceAll(n.raw[a:b], "\r\n", "\n")
		}
		d.Before, d.After = clean(s.bodyStart, d.start), clean(d.next, s.ownEnd)
		return d, nil
	}
	return nil, fmt.Errorf("%w：%s 的 %s 註解", ErrDuplicateSection, s.Title, name)
}

// SetDirective 取代段落中既有的註解。json 為空時移除該行。
func (n *Note) SetDirective(s Section, name, json string) error {
	d, err := n.Directive(s, name)
	if err != nil {
		return err
	}
	if d == nil {
		return fmt.Errorf("%w：%s 註解", ErrNotFound, name)
	}
	if strings.Contains(json, "-->") || strings.ContainsAny(json, "\r\n") {
		return fmt.Errorf("%w：註解內容不合法", ErrUnsafeEdit)
	}
	if json == "" {
		return n.edit(d.start, d.next, "", func(next *Note) bool {
			return len(next.headings) == len(n.headings) && next.sameOutline(n, len(n.headings))
		})
	}
	return n.edit(d.start, d.end, "<!-- "+name+" "+json+" -->", func(next *Note) bool {
		return len(next.headings) == len(n.headings) && next.sameOutline(n, len(n.headings))
	})
}

var mdLink = regexp.MustCompile(`(!?)\[((?:\\.|[^\]\\])*)\]\((?:<([^>]*)>|((?:\\.|[^()\s\\]|\([^()\s]*\))*))(?:[ \t]+"[^"]*")?\)`)

// Link 是標準 Markdown 連結，Target 已解碼。
type Link struct {
	Text, Target string
	IsImage      bool
}

// Links 依順序列出文字中的連結與圖片。
func Links(text string) []Link {
	var out []Link
	for _, m := range mdLink.FindAllStringSubmatch(text, -1) {
		target := m[3] + m[4]
		if t, err := url.PathUnescape(target); err == nil {
			target = t
		}
		out = append(out, Link{unescape(m[2]), target, m[1] == "!"})
	}
	return out
}

var escaped = regexp.MustCompile("\\\\([!-/:-@\\[-`{-~])")

func unescape(s string) string { return escaped.ReplaceAllString(s, "$1") }

// EscapeTarget 編碼連結路徑，保留中文方便閱讀。
func EscapeTarget(p string) string {
	return strings.NewReplacer("%", "%25", " ", "%20", "(", "%28", ")", "%29", "#", "%23", "?", "%3F", "<", "%3C", ">", "%3E", "\\", "%5C").Replace(p)
}
