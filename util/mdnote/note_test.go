package mdnote

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func parse(t testing.TB, s string) *Note {
	t.Helper()
	n, err := Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestSetKeepsRest(t *testing.T) {
	const doc = `---
# 開頭註解
title: "晚間" # 標題
自訂欄位: {a: 1, b: [x, y]}
mood: '分心'   # 執行前
weather:
note: |
  第一行
  # 不是註解
tags: [塔羅, "a,b"] # 標籤
keys:
  - fool # 愚者
  - star

# 結尾註解
last: 1
---

# 內文
`
	tests := []struct {
		key      string
		value    any
		old, new string
	}{
		{"mood", "平靜", "'分心'   # 執行前", "'平靜'   # 執行前"},
		{"mood", "it's", "'分心'", "'it''s'"},
		{"title", `他說"好"`, `"晚間" # 標題`, `"他說\"好\"" # 標題`},
		{"weather", "多雲", "weather:\n", "weather: 多雲\n"},
		{"note", "一行", "note: |\n  第一行\n  # 不是註解\n", "note: 一行\n"},
		{"note", "a\nb", "|\n  第一行\n  # 不是註解\n", `"a\nb"` + "\n"},
		{"tags", []string{"月", "x]y"}, `[塔羅, "a,b"] # 標籤`, `[月, 'x]y'] # 標籤`},
		{"keys", []string{"sun"}, "  - fool # 愚者\n  - star\n", "  - sun\n"},
		{"keys", []string{}, "keys:\n  - fool # 愚者\n  - star\n", "keys: []\n"},
		{"last", 2.5, "last: 1\n", "last: 2.5\n"},
		{"last", []int{1, 2}, "last: 1\n", "last:\n- 1\n- 2\n"},
		{"added", "true", "last: 1\n", "last: 1\nadded: 'true'\n"},
		{"added", "2026-12-26T07:30:00+08:00", "last: 1\n", "last: 1\nadded: '2026-12-26T07:30:00+08:00'\n"},
		{"added", "", "last: 1\n", "last: 1\nadded: ''\n"},
		{"added", "a # b", "last: 1\n", "last: 1\nadded: 'a # b'\n"},
		{"added", "no", "last: 1\n", "last: 1\nadded: 'no'\n"},
		{"added", false, "last: 1\n", "last: 1\nadded: false\n"},
	}
	for _, tt := range tests {
		n := parse(t, doc)
		must(t, n.Set(tt.key, tt.value))
		if want := strings.Replace(doc, tt.old, tt.new, 1); string(n.Bytes()) != want {
			t.Errorf("Set(%s, %v)\n得到：\n%s\n預期：\n%s", tt.key, tt.value, n.Bytes(), want)
		}
	}

	n := parse(t, doc)
	must(t, n.Delete("keys"))
	if want := strings.Replace(doc, "keys:\n  - fool # 愚者\n  - star\n", "", 1); string(n.Bytes()) != want {
		t.Errorf("Delete：\n%s", n.Bytes())
	}
}

func TestSetSameValueIsNoop(t *testing.T) {
	const doc = "---\na: \"x\"\nb: [1, 2]\nc: 1.0\nd: 0x10\n---\n"
	n := parse(t, doc)
	must(t, n.Set("a", "x"))
	must(t, n.Set("b", []int{1, 2}))
	must(t, n.Set("c", 1.0))
	must(t, n.Set("d", 16))
	if string(n.Bytes()) != doc {
		t.Fatalf("不該改動：\n%s", n.Bytes())
	}
}

func TestLineEndings(t *testing.T) {
	doc := strings.ReplaceAll("\ufeff---\na: 1\nk:\n- x\n---\n# T\n\n## 回顧\n\n一\n\n## 後\n", "\n", "\r\n")
	n := parse(t, doc)
	must(t, n.Set("k", []string{"p", "q"}))
	must(t, n.AppendSection(2, "回顧", "二\n三"))
	want := strings.ReplaceAll("\ufeff---\na: 1\nk:\n- p\n- q\n---\n# T\n\n## 回顧\n\n一\n\n二\n三\n\n## 後\n", "\n", "\r\n")
	if string(n.Bytes()) != want {
		t.Fatalf("%q", n.Bytes())
	}
}

func TestRejectsBadFrontmatter(t *testing.T) {
	for _, s := range []string{"---\na: 1\n", "---\na: [\n---\n", "---\na: 1\na: 2\n---\n", "---\n- x\n---\n", "---\na: 1\n b: 2\n---\n"} {
		if _, err := Parse([]byte(s)); !errors.Is(err, ErrFrontmatter) {
			t.Errorf("Parse(%q) = %v", s, err)
		}
	}
	if _, err := Parse([]byte("\xff")); !errors.Is(err, ErrEncoding) {
		t.Errorf("得到 %v", err)
	}
	// 移除錨點會弄壞別名，要放棄修改
	n := parse(t, "---\na: &x 1\nb: *x\n---\n")
	if err := n.Set("a", 2); !errors.Is(err, ErrUnsafeEdit) || string(n.Bytes()) != "---\na: &x 1\nb: *x\n---\n" {
		t.Errorf("得到 %v\n%s", err, n.Bytes())
	}
}

func TestSections(t *testing.T) {
	const doc = "# T\n\n## 甲 ##\n\n一\n\n```md\n## 假的\n```\n\n<!--\n## 也是假的\n-->\n\n### 子\n\n二\n\n## 乙\n## 丙\n尾"
	n := parse(t, doc)
	var titles []string
	for _, s := range n.Sections(2) {
		titles = append(titles, s.Title)
	}
	if !slices.Equal(titles, []string{"甲", "乙", "丙"}) {
		t.Fatalf("標題 = %q", titles)
	}
	s, err := n.Section(2, "甲")
	must(t, err)
	if own := n.OwnText(s); strings.Contains(own, "子") || !strings.Contains(own, "也是假的") {
		t.Errorf("OwnText = %q", own)
	}
	must(t, n.SetSection(2, "乙", "新"))
	must(t, n.SetSection(2, "丙", "換"))
	must(t, n.SetSection(2, "丁", "末"))
	want := strings.Replace(doc, "## 乙\n## 丙\n尾", "## 乙\n\n新\n\n## 丙\n換\n\n## 丁\n\n末\n", 1)
	if string(n.Bytes()) != want {
		t.Fatalf("得到：\n%s", n.Bytes())
	}
}

func TestSectionTextCannotBreakOutline(t *testing.T) {
	n := parse(t, "## 回顧\n\n## 後\n\n保留\n")
	must(t, n.SetSection(2, "回顧", "# 大標\n### 小標"))
	if got := string(n.Bytes()); got != "## 回顧\n\n\\# 大標\n### 小標\n\n## 後\n\n保留\n" {
		t.Fatalf("得到：\n%s", got)
	}
	before := string(n.Bytes())
	if err := n.AppendSection(2, "回顧", "```\n沒有結尾"); !errors.Is(err, ErrUnsafeEdit) {
		t.Fatalf("得到 %v", err)
	}
	if string(n.Bytes()) != before {
		t.Fatal("失敗時內容改變")
	}
	d := parse(t, "## 回顧\n\n## 回顧\n")
	if err := d.SetSection(2, "回顧", "x"); !errors.Is(err, ErrDuplicateSection) {
		t.Fatalf("得到 %v", err)
	}
}

func TestTable(t *testing.T) {
	const doc = "## 抽牌\n\n說明 | 不是表格\n\n| 順序 | 卡牌 | 方向 |\n|---:|---|---|\n| 1 | [[星\\|★]] | 正位 |\n| 2 | 牌背 |  |\n\n後文\n"
	n := parse(t, doc)
	s, err := n.Section(2, "抽牌")
	must(t, err)
	tb := n.Table(s)
	if tb == nil || len(tb.Rows) != 2 || tb.Cell(0, "卡牌") != "[[星|★]]" || tb.Cell(1, "方向") != "" {
		t.Fatalf("表格 = %+v", tb)
	}
	must(t, n.SetCells(2, "抽牌", 1, map[string]string{"卡牌": "a|b", "方向": "逆位"}))
	if want := strings.Replace(doc, "| 2 | 牌背 |  |", `| 2 | a\|b | 逆位 |`, 1); string(n.Bytes()) != want {
		t.Fatalf("得到：\n%s", n.Bytes())
	}
	if err := n.SetCells(2, "抽牌", 5, map[string]string{"卡牌": "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("得到 %v", err)
	}
}

func TestStructureEdits(t *testing.T) {
	const doc = "---\na: 1\n---\n\n# 主題\n\n說明\n\n| a | b | 自訂 |\n|---|---|---|\n| 1 | 2 | 留 |\n\n## 甲\n\n一\n\n### 子\n\n## 乙\n\n二"
	n := parse(t, doc)
	must(t, n.SetTable(1, "主題", []string{"a", "b"}, [][]string{{"1", "3|4"}}))
	if want := strings.Replace(doc, "| 1 | 2 | 留 |", `| 1 | 3\|4 | 留 |`, 1); string(n.Bytes()) != want {
		t.Fatalf("只改一格：\n%s", n.Bytes())
	}
	must(t, n.SetTable(1, "主題", []string{"a"}, [][]string{{"1"}, {"2"}}))
	must(t, n.RenameSection(2, "甲", "丙"))
	s := n.Sections(2)
	must(t, n.ReplaceSections(2, []string{n.Raw(s[1]), "## 新\n\n內容", n.Raw(s[0])}))
	want := "---\na: 1\n---\n\n# 主題\n\n說明\n\n| a |\n|---|\n| 1 |\n| 2 |\n\n## 乙\n\n二\n\n## 新\n\n內容\n\n## 丙\n\n一\n\n### 子\n"
	if string(n.Bytes()) != want {
		t.Fatalf("重排：\n%s", n.Bytes())
	}
	must(t, n.SetOwnText(1, "主題", "換\n## 不是標題"))
	if got := string(n.Bytes()); got != strings.Replace(want, "說明\n\n| a |\n|---|\n| 1 |\n| 2 |", "換\n\\## 不是標題", 1) {
		t.Fatalf("說明：\n%s", got)
	}
	before := string(n.Bytes())
	for _, chunk := range []string{"## 一\n\n## 二", "沒有標題", "# 高層"} {
		if err := n.ReplaceSections(2, []string{chunk}); !errors.Is(err, ErrUnsafeEdit) || string(n.Bytes()) != before {
			t.Errorf("%q 應被拒絕：%v", chunk, err)
		}
	}
	must(t, n.ReplaceSections(2, nil))
	if len(n.Sections(2)) != 0 {
		t.Error("沒有清空")
	}
}

func TestDirective(t *testing.T) {
	const doc = "## 步驟\n\n[連結](a.md)\n\n<!-- lunaria-step {\"kind\":\"text\"} -->\n\n內容\n\n### 子\n\n<!-- lunaria-step {} -->\n"
	n := parse(t, doc)
	s, _ := n.Section(2, "步驟")
	d, err := n.Directive(s, "lunaria-step")
	must(t, err)
	if d == nil || d.JSON != `{"kind":"text"}` || d.Before != "[連結](a.md)" || d.After != "內容" {
		t.Fatalf("得到 %+v", d)
	}
	must(t, n.SetDirective(s, "lunaria-step", `{"kind":"timer"}`))
	if want := strings.Replace(doc, "text\"}", "timer\"}", 1); string(n.Bytes()) != want {
		t.Fatalf("得到：\n%s", n.Bytes())
	}
	if err := n.SetDirective(s, "lunaria-step", `{"x":"-->"}`); !errors.Is(err, ErrUnsafeEdit) {
		t.Fatalf("得到 %v", err)
	}
}

func TestLinks(t *testing.T) {
	got := Links(`[晨間](../My%20Notes/a%20(1).md) ![星星](<牌圖/17 星.webp>) [a\]b](x.md "標題")`)
	want := []Link{{"晨間", "../My Notes/a (1).md", false}, {"星星", "牌圖/17 星.webp", true}, {"a]b", "x.md", false}}
	if !slices.Equal(got, want) {
		t.Fatalf("得到 %+v", got)
	}
}

func FuzzEdit(f *testing.F) {
	f.Add("---\na: 1 # c\nb: [x]\n---\n\n## 回顧\n\n一\n", "值", "內文")
	f.Add("---\na: |\n  x\nb:\n- y\n---\n## 回顧", "# x", "```")
	f.Add("---\r\n'a': 'b'\r\n---\r\n<!--\r\n## 回顧", "a: b", "## 標題")
	f.Fuzz(func(t *testing.T, doc, value, text string) {
		n, err := Parse([]byte(doc))
		if err != nil {
			return
		}
		if string(n.Bytes()) != doc {
			t.Fatal("解析後內容改變")
		}
		before := string(n.Bytes())
		for _, v := range []any{value, []string{value, "x"}, 3} {
			if err := n.Set("a", v); err != nil {
				if string(n.Bytes()) != before {
					t.Fatal("失敗時內容改變")
				}
				continue
			}
			if !matches(n.field("a").value, v) {
				t.Fatalf("寫入 %q 讀回不同", v)
			}
			before = string(n.Bytes())
		}
		if n.AppendSection(2, "回顧", text) != nil && string(n.Bytes()) != before {
			t.Fatal("失敗時內容改變")
		}
		for _, s := range n.Sections(2) {
			n.Table(s)
			n.Directive(s, "lunaria-step")
		}
	})
}
