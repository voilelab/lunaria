package mdnote

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

type frontmatter struct {
	end    int // 結尾分隔線的位置
	isFlow bool
	fields []field
}

type field struct {
	key        string
	value      *yaml.Node
	start, end int // 不含後方的空行與註解
}

var plainKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

func (n *Note) parseFrontmatter() error {
	offset := 0
	if strings.HasPrefix(n.raw, "\ufeff") {
		offset = len("\ufeff")
	}
	lines := splitLines(n.raw, offset, len(n.raw))
	isMark := func(l line) bool { return strings.TrimRight(n.raw[l.start:l.end], " \t") == "---" }
	if len(lines) == 0 || !isMark(lines[0]) {
		n.bodyStart = offset
		return nil
	}
	closing := slices.IndexFunc(lines[1:], isMark) + 1
	if closing == 0 {
		return fmt.Errorf("%w：缺少結尾的 ---", ErrFrontmatter)
	}
	block := lines[1:closing]
	n.bodyStart = lines[closing].next
	n.fm = &frontmatter{end: lines[closing].start}

	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(n.raw[lines[0].next:n.fm.end]), &doc); err != nil {
		return fmt.Errorf("%w：%v", ErrFrontmatter, err)
	}
	if len(doc.Content) == 0 {
		return nil
	}
	root := doc.Content[0]
	if root.Kind == yaml.ScalarNode && root.ShortTag() == "!!null" {
		return nil
	}
	if root.Kind != yaml.MappingNode {
		return fmt.Errorf("%w：最外層必須是欄位", ErrFrontmatter)
	}
	n.fm.isFlow = root.Style&yaml.FlowStyle != 0

	seen := map[string]bool{}
	for i := 0; i < len(root.Content); i += 2 {
		k, v := root.Content[i], root.Content[i+1]
		if seen[k.Value] {
			return fmt.Errorf("%w：欄位 %s 重複", ErrFrontmatter, k.Value)
		}
		seen[k.Value] = true

		first, last := k.Line-1, len(block)
		if i+2 < len(root.Content) {
			last = root.Content[i+2].Line - 1
		}
		if first < 0 || first >= len(block) || last > len(block) {
			return fmt.Errorf("%w：含有不支援的換行字元", ErrFrontmatter)
		}
		last = max(last, first+1)
		for last > first+1 {
			s := n.raw[block[last-1].start:block[last-1].end]
			if !isBlank(s) && !strings.HasPrefix(s, "#") {
				break
			}
			last--
		}
		n.fm.fields = append(n.fm.fields, field{k.Value, v, block[first].start, block[last-1].end})
	}
	return nil
}

func (n *Note) field(key string) *field {
	if n.fm == nil {
		return nil
	}
	for i := range n.fm.fields {
		if n.fm.fields[i].key == key {
			return &n.fm.fields[i]
		}
	}
	return nil
}

func resolve(v *yaml.Node) *yaml.Node {
	if v.Kind == yaml.AliasNode {
		return v.Alias
	}
	return v
}

// HasFrontmatter 判斷是否有 frontmatter。
func (n *Note) HasFrontmatter() bool { return n.fm != nil }

// Has 判斷欄位是否存在且有值。
func (n *Note) Has(key string) bool {
	f := n.field(key)
	return f != nil && resolve(f.value).ShortTag() != "!!null"
}

// String 讀取文字欄位。數字與日期也以原文回傳，不存在時為空字串。
func (n *Note) String(key string) (string, error) {
	if !n.Has(key) {
		return "", nil
	}
	v := resolve(n.field(key).value)
	if v.Kind != yaml.ScalarNode {
		return "", fmt.Errorf("欄位 %s 應為文字", key)
	}
	return v.Value, nil
}

// Float 讀取數字欄位，不存在時為 nil。
func (n *Note) Float(key string) (*float64, error) {
	return scalar[float64](n, key, "數字")
}

// Int 讀取整數欄位，不存在時為 nil。
func (n *Note) Int(key string) (*int, error) {
	return scalar[int](n, key, "整數")
}

// Bool 讀取布林欄位，不存在時為 nil。
func (n *Note) Bool(key string) (*bool, error) {
	return scalar[bool](n, key, "true 或 false")
}

func scalar[T any](n *Note, key, want string) (*T, error) {
	if !n.Has(key) {
		return nil, nil
	}
	var out T
	if err := n.field(key).value.Decode(&out); err != nil {
		return nil, fmt.Errorf("欄位 %s 應為%s", key, want)
	}
	return &out, nil
}

// Strings 讀取清單欄位。單一值視為一項。
func (n *Note) Strings(key string) ([]string, error) {
	if !n.Has(key) {
		return nil, nil
	}
	v := resolve(n.field(key).value)
	if v.Kind == yaml.ScalarNode {
		return []string{v.Value}, nil
	}
	if v.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("欄位 %s 應為清單", key)
	}
	out := make([]string, 0, len(v.Content))
	for _, c := range v.Content {
		c = resolve(c)
		if c.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("欄位 %s 的項目應為單一值", key)
		}
		out = append(out, c.Value)
	}
	return out, nil
}

// Set 寫入欄位。支援 string、bool、int、float64、[]string、[]int。
func (n *Note) Set(key string, value any) error {
	if n.fm == nil {
		return ErrNoFrontmatter
	}
	if n.fm.isFlow {
		return fmt.Errorf("%w：不支援單行 frontmatter", ErrUnsafeEdit)
	}
	f := n.field(key)
	if f != nil && matches(f.value, value) {
		return nil
	}
	check := func(next *Note) bool {
		g := next.field(key)
		return g != nil && matches(g.value, value) && next.sameExcept(n, key)
	}
	if f == nil {
		if !plainKey.MatchString(key) {
			return fmt.Errorf("欄位名稱不合法：%s", key)
		}
		text, err := encode(value, nil, "", n.eol)
		if err != nil {
			return err
		}
		return n.edit(n.fm.end, n.fm.end, key+":"+text+n.eol, check)
	}

	colon, ok := keyEnd(n.raw[f.start:f.end])
	if !ok {
		return fmt.Errorf("%w：無法定位欄位 %s", ErrUnsafeEdit, key)
	}
	start := f.start + colon
	lineEnd := f.end
	if i := strings.IndexByte(n.raw[start:f.end], '\n'); i >= 0 {
		lineEnd = start + i
		if n.raw[lineEnd-1] == '\r' {
			lineEnd--
		}
	}
	head := n.raw[start:lineEnd]
	valueEnd := len(head)
	if m := inlineEnd(head); m >= 0 {
		valueEnd = m
	}
	text, err := encode(value, f.value, n.itemIndent(lineEnd, f.end), n.eol)
	if err != nil {
		return err
	}
	comment := head[valueEnd:] // 含前方空白
	if first, rest, isBlock := strings.Cut(text, n.eol); isBlock {
		text = first + comment + n.eol + rest
	} else {
		text += comment
	}
	return n.edit(start, f.end, text, check)
}

// Delete 移除欄位，不存在時不做事。
func (n *Note) Delete(key string) error {
	f := n.field(key)
	if f == nil {
		return nil
	}
	if n.fm.isFlow {
		return fmt.Errorf("%w：不支援單行 frontmatter", ErrUnsafeEdit)
	}
	end := f.end
	if strings.HasPrefix(n.raw[end:], "\r\n") {
		end += 2
	} else if strings.HasPrefix(n.raw[end:], "\n") {
		end++
	}
	return n.edit(f.start, end, "", func(next *Note) bool {
		return next.field(key) == nil && next.sameExcept(n, key)
	})
}

// sameExcept 確認 key 以外的欄位、順序與正文都沒變。
func (n *Note) sameExcept(old *Note, key string) bool {
	if n.fm == nil || n.Body() != old.Body() {
		return false
	}
	list := func(x *Note) (out []string) {
		for _, f := range x.fm.fields {
			if f.key != key {
				out = append(out, strconv.Quote(f.key)+canon(f.value))
			}
		}
		return out
	}
	return slices.Equal(list(n), list(old))
}

func canon(v *yaml.Node) string {
	v = resolve(v)
	var b strings.Builder
	fmt.Fprintf(&b, "%d%s%q[", v.Kind, v.ShortTag(), v.Value)
	for _, c := range v.Content {
		if c.Kind == yaml.AliasNode {
			b.WriteString("*" + c.Value + ",") // 不展開，避免遞迴
			continue
		}
		b.WriteString(canon(c) + ",")
	}
	return b.String() + "]"
}

func matches(v *yaml.Node, want any) bool {
	v = resolve(v)
	is := func(tag, value string) bool {
		return v.Kind == yaml.ScalarNode && v.ShortTag() == tag && v.Value == value
	}
	switch w := want.(type) {
	case string:
		return is("!!str", w)
	case bool:
		var got bool
		return v.Kind == yaml.ScalarNode && v.ShortTag() == "!!bool" && v.Decode(&got) == nil && got == w
	case int:
		var got int
		return v.Kind == yaml.ScalarNode && v.ShortTag() == "!!int" && v.Decode(&got) == nil && got == w
	case float64:
		var got float64
		return v.Kind == yaml.ScalarNode && v.Decode(&got) == nil && got == w
	case []string:
		return matchList(v, w)
	case []int:
		return matchList(v, w)
	}
	return false
}

func matchList[T any](v *yaml.Node, want []T) bool {
	if v.Kind != yaml.SequenceNode || len(v.Content) != len(want) {
		return false
	}
	for i, w := range want {
		if !matches(v.Content[i], w) {
			return false
		}
	}
	return true
}

// encode 產生冒號後的文字，盡量沿用舊值的寫法。
func encode(value any, old *yaml.Node, indent, eol string) (string, error) {
	var items []string
	switch v := value.(type) {
	case string:
		return " " + quote(v, old, false), nil
	case bool:
		return " " + strconv.FormatBool(v), nil
	case int:
		return " " + strconv.Itoa(v), nil
	case float64:
		return " " + strconv.FormatFloat(v, 'f', -1, 64), nil
	case []string:
		isFlow := old != nil && old.Kind == yaml.SequenceNode && old.Style&yaml.FlowStyle != 0
		for _, s := range v {
			items = append(items, quote(s, nil, isFlow))
		}
	case []int:
		for _, i := range v {
			items = append(items, strconv.Itoa(i))
		}
	default:
		return "", fmt.Errorf("不支援的欄位型別 %T", value)
	}
	if len(items) == 0 {
		return " []", nil
	}
	if old != nil && old.Kind == yaml.SequenceNode && old.Style&yaml.FlowStyle != 0 && len(old.Content) > 0 {
		return " [" + strings.Join(items, ", ") + "]", nil
	}
	return eol + indent + "- " + strings.Join(items, eol+indent+"- "), nil
}

// YAML 1.1 會把這些字當成布林，加引號以免其他工具誤讀。
var ambiguous = regexp.MustCompile(`(?i)^(y|n|yes|no|on|off)$`)

func quote(s string, old *yaml.Node, isFlow bool) string {
	isSingleLine := !strings.ContainsFunc(s, func(r rune) bool {
		return r < ' ' || r == 0x7f || r == 0x85 || r == 0x2028 || r == 0x2029 || r == 0xfeff
	})
	if isSingleLine && old != nil && old.Style&yaml.SingleQuotedStyle != 0 {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	wasQuoted := old != nil && old.Style&yaml.DoubleQuotedStyle != 0
	if isSingleLine && !wasQuoted && !ambiguous.MatchString(s) && !(isFlow && strings.ContainsAny(s, ",[]{}")) {
		var doc yaml.Node
		if yaml.Unmarshal([]byte("k: "+s+" # c"), &doc) == nil && len(doc.Content) == 1 {
			if m := doc.Content[0]; m.Kind == yaml.MappingNode && len(m.Content) == 2 {
				if v := m.Content[1]; v.Style == 0 && v.Anchor == "" && matches(v, s) {
					return s
				}
			}
		}
	}
	if isSingleLine && !strings.ContainsAny(s, `'\`) && !wasQuoted {
		return "'" + s + "'"
	}
	var b strings.Builder
	enc := json.NewEncoder(&b) // JSON 字串也是合法的 YAML 雙引號字串
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.NewReplacer("\u007f", `\x7f`, "\u0085", `\x85`, "\ufeff", `\ufeff`).Replace(strings.TrimSpace(b.String()))
}

// keyEnd 回傳冒號之後的位置。
func keyEnd(s string) (int, bool) {
	i := 0
	if s != "" && (s[0] == '"' || s[0] == '\'') {
		if i = quotedEnd(s); i < 0 {
			return 0, false
		}
	} else if s != "" && strings.IndexByte(" \t?&*!|>%@`[{", s[0]) >= 0 {
		return 0, false
	}
	j := strings.IndexByte(s[i:], ':')
	if j < 0 {
		return 0, false
	}
	return i + j + 1, true
}

func quotedEnd(s string) int {
	q := s[0]
	for i := 1; i < len(s); i++ {
		switch {
		case q == '"' && s[i] == '\\':
			i++
		case s[i] == q && q == '\'' && i+1 < len(s) && s[i+1] == q:
			i++
		case s[i] == q:
			return i + 1
		}
	}
	return -1
}

// inlineEnd 回傳同行值的結尾，其後只剩空白與註解。值延續到下一行時為 -1。
func inlineEnd(s string) int {
	i := len(s) - len(strings.TrimLeft(s, " \t"))
	if i == len(s) || s[i] == '#' {
		return 0
	}
	last := i
	for depth := 0; i < len(s); {
		switch c := s[i]; {
		case (c == '"' || c == '\'') && (i == last || depth > 0):
			n := quotedEnd(s[i:])
			if n < 0 {
				return -1
			}
			i += n
			last = i
			continue
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			depth--
		case c == '#' && (s[i-1] == ' ' || s[i-1] == '\t'):
			return last
		}
		if s[i] != ' ' && s[i] != '\t' {
			last = i + 1
		}
		i++
	}
	return last
}

// itemIndent 沿用既有清單的縮排。
func (n *Note) itemIndent(start, end int) string {
	for _, l := range splitLines(n.raw, start, end) {
		s := n.raw[l.start:l.end]
		if t := strings.TrimLeft(s, " "); strings.HasPrefix(t, "-") {
			return s[:len(s)-len(t)]
		}
	}
	return ""
}
