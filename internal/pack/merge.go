package pack

import (
	"regexp"
	"slices"
	"strings"

	"github.com/voilelab/lunaria/lunavault"
)

// unit 是合併的單位：frontmatter 的一個欄位，或一個標題到下一個標題之間的內容。
type unit struct {
	key  string
	text string
}

var (
	fieldStart   = regexp.MustCompile(`^([^\s#:-][^:]*):(\s|$)`)
	headingStart = regexp.MustCompile(`^#{1,6} `)
)

// mergeCard 合併兩邊對同一張卡牌的修改，改到同一段或無法確定時回傳 nil。
func mergeCard(p string, ref lunavault.Ref, base, mine, theirs []byte) []byte {
	var fields, sections [3][]unit
	for i, data := range [][]byte{base, mine, theirs} {
		var ok bool
		if fields[i], sections[i], ok = splitUnits(string(data)); !ok {
			return nil
		}
	}
	head, ok := mergeUnits(fields[0], fields[1], fields[2])
	if !ok {
		return nil
	}
	body, ok := mergeUnits(sections[0], sections[1], sections[2])
	if !ok {
		return nil
	}
	var b strings.Builder
	b.WriteString("---\n")
	for _, u := range head {
		b.WriteString(u.text)
	}
	b.WriteString("---\n")
	for i, u := range body {
		text := strings.TrimRight(u.text, "\n")
		switch {
		case i == len(body)-1:
			text += "\n"
		case isLast(u, sections): // 原本在檔尾，現在後面還有內容
			text += "\n\n"
		default:
			text = u.text
		}
		b.WriteString(text)
	}
	out := []byte(b.String())
	if m, problems := lunavault.Inspect(p, out); m == nil || m.Ref != ref || len(problems) > 0 || lunavault.CardDeck(out) != lunavault.CardDeck(mine) {
		return nil
	}
	return out
}

func isLast(u unit, sides [3][]unit) bool {
	return slices.ContainsFunc(sides[:], func(list []unit) bool { return len(list) > 0 && list[len(list)-1] == u })
}

func splitUnits(s string) (fields, sections []unit, ok bool) {
	rest, ok := strings.CutPrefix(s, "---\n")
	if !ok || strings.Contains(s, "\r") {
		return nil, nil, false
	}
	seen := map[string]int{}
	start := func(list []unit, key string) []unit { // 同名的依出現順序對應
		seen[key]++
		return append(list, unit{key: strings.Repeat("\x00", seen[key]-1) + key})
	}
	isBody := false
	for line := range strings.Lines(rest) {
		switch {
		case !isBody && strings.TrimRight(line, "\n") == "---":
			isBody = true
			clear(seen)
			sections = start(sections, "") // 第一個標題之前
			continue
		case !isBody:
			if m := fieldStart.FindStringSubmatch(line); m != nil {
				fields = start(fields, m[1])
			}
			if len(fields) == 0 {
				return nil, nil, false
			}
			fields[len(fields)-1].text += line
		default:
			if headingStart.MatchString(line) {
				sections = start(sections, strings.TrimSpace(line))
			}
			sections[len(sections)-1].text += line
		}
	}
	return fields, sections, isBody
}

func find(list []unit, key string) (unit, bool) {
	i := slices.IndexFunc(list, func(u unit) bool { return u.key == key })
	if i < 0 {
		return unit{}, false
	}
	return list[i], true
}

// mergeUnits 逐段合併：只有一邊改過就採用那一邊，兩邊改得不同則失敗。
func mergeUnits(base, mine, theirs []unit) ([]unit, bool) {
	common := func(list []unit) []string {
		var out []string
		for _, u := range list {
			_, inBase := find(base, u.key)
			_, inMine := find(mine, u.key)
			_, inTheirs := find(theirs, u.key)
			if inBase && inMine && inTheirs {
				out = append(out, u.key)
			}
		}
		return out
	}
	first, second := theirs, mine
	switch order := common(base); {
	case slices.Equal(common(mine), order):
	case slices.Equal(common(theirs), order):
		first, second = mine, theirs
	default: // 兩邊都換過順序
		return nil, false
	}
	keys := make([]string, 0, len(first)+len(second))
	for _, u := range first {
		keys = append(keys, u.key)
	}
	for i, u := range second { // 只有一邊有的，接在它原本的前一段之後
		if slices.Contains(keys, u.key) {
			continue
		}
		at := 0
		if i > 0 {
			at = slices.Index(keys, second[i-1].key) + 1
		}
		keys = slices.Insert(keys, at, u.key)
	}

	var out []unit
	for _, key := range keys {
		b, inBase := find(base, key)
		m, inMine := find(mine, key)
		t, inTheirs := find(theirs, key)
		same := func(x unit, inX bool, y unit, inY bool) bool {
			return inX == inY && strings.TrimRight(x.text, "\n") == strings.TrimRight(y.text, "\n")
		}
		var chosen unit
		var exists bool
		switch {
		case same(m, inMine, t, inTheirs), same(t, inTheirs, b, inBase):
			chosen, exists = m, inMine
		case same(m, inMine, b, inBase):
			chosen, exists = t, inTheirs
		default:
			return nil, false
		}
		if exists {
			out = append(out, chosen)
		}
	}
	return out, true
}
