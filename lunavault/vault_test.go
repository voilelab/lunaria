package lunavault

import (
	"bytes"
	"encoding/json"
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/voilelab/lunaria/util/mdnote"
)

const cardEntry = "日誌/2026/12/2026-12-26 073000 一日一牌.md"

var cardEntryRef = Ref{KindEntry, "928aaa81-20ea-5594-8897-12a85d821b79"}

// starterDir 預設用內建 Vault，也可指定另一版範例 Vault。
func starterDir() string {
	if dir := os.Getenv("LUNARIA_TEST_VAULT"); dir != "" {
		return dir
	}
	return filepath.Join("..", "starter", "Lunaria-Vault")
}

func openCopy(t *testing.T) (*Vault, string) {
	t.Helper()
	dir := t.TempDir()
	src := os.DirFS(starterDir())
	must(t, fs.WalkDir(src, ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || filepath.Ext(p) != ".md" {
			return err
		}
		data, err := fs.ReadFile(src, p)
		if err == nil {
			write(t, dir, p, string(data))
		}
		return err
	}))
	return openDir(t, dir), dir
}

func openDir(t *testing.T, dir string) *Vault {
	t.Helper()
	v, err := Open(dir)
	must(t, err)
	t.Cleanup(func() { v.Close() })
	return v
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	must(t, os.MkdirAll(filepath.Dir(p), 0o755))
	must(t, os.WriteFile(p, []byte(text), 0o644))
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	must(t, err)
	return string(data)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func codes(list []Problem) []ProblemCode {
	var out []ProblemCode
	for _, p := range list {
		out = append(out, p.Code)
	}
	return out
}

func TestStarterVault(t *testing.T) {
	v, dir := openCopy(t)
	if p := v.Problems(); len(p) > 0 {
		t.Fatalf("掃描問題：%+v", p)
	}
	check := func(m Meta, problems []Problem, err error) {
		t.Helper()
		must(t, err)
		if len(problems) > 0 {
			t.Errorf("%s：%+v", m.Path, problems)
		}
		// 原樣寫回
		data := readFile(t, dir, m.Path)
		n, err := mdnote.Parse([]byte(data))
		must(t, err)
		if !bytes.Equal(n.Bytes(), []byte(data)) {
			t.Errorf("%s 無法原樣寫回", m.Path)
		}
	}
	for _, kind := range kinds {
		if kind != KindTemplate && kind != KindIndex && len(v.List(kind)) == 0 {
			t.Errorf("沒有任何 %s", kind)
		}
	}
	for _, m := range v.List(KindEntry) {
		e, err := v.Entry(m.ID)
		check(m, e.Problems, err)
	}
	for _, m := range v.List(KindRitual) {
		r, err := v.Ritual(m.ID)
		check(m, r.Problems, err)
		if r.DeckID != "" {
			if _, err := v.Find(Ref{KindDeck, r.DeckID}); err != nil {
				t.Errorf("%s 綁定的牌組：%v", m.Path, err)
			}
		}
		for _, s := range r.Steps {
			if s.Text == "" {
				t.Errorf("%s 的步驟「%s」沒有內容", m.Path, s.Title)
			}
		}
	}
	for _, m := range v.List(KindSpread) {
		s, err := v.Spread(m.ID)
		check(m, s.Problems, err)
	}
	for _, m := range v.List(KindRule) {
		r, err := v.Rule(m.ID)
		check(m, r.Problems, err)
	}
	for _, m := range v.List(KindPreference) {
		p, err := v.Preference(m.ID)
		check(m, p.Problems, err)
	}
	for _, m := range v.List(KindDeck) {
		cards, err := v.Cards(m.ID)
		must(t, err)
		for i, c := range cards {
			check(c.Meta, c.Problems, nil)
			if c.Order != i || c.Upright == "" || c.Reversed == "" {
				t.Errorf("%s 內容不完整：%+v", c.Path, c)
			}
			if !strings.HasPrefix(c.Image, "牌組/"+m.Title+"/牌圖/") {
				t.Errorf("%s 的牌圖路徑：%q", c.Path, c.Image)
			}
		}
	}
}

func TestEntry(t *testing.T) {
	v, _ := openCopy(t)
	e, err := v.Entry(cardEntryRef.ID)
	must(t, err)
	if e.Status != StatusCompleted || !e.IsExample || *e.DurationSeconds != 270 || e.MoodBefore != "分心" {
		t.Errorf("基本欄位錯誤：%+v", e)
	}
	if e.StartedAt.Format("2006-01-02 15:04 -07:00") != "2026-12-26 07:30 +08:00" {
		t.Errorf("時區未保留：%v", e.StartedAt)
	}
	d := e.Draw
	if d == nil || d.DeckID != "rws" || *d.AllowReversed || !slices.Contains(d.EligibleKeys, "star") ||
		!slices.Equal(d.Slots, []Slot{{1, "指引", 50, 44, 0}}) {
		t.Fatalf("抽牌快照錯誤：%+v", d)
	}
	want := DrawnCard{1, "指引", true, "star", "星星", "牌組/偉特塔羅/大阿卡納/17-星星.md", false}
	if !slices.Equal(d.Cards, []DrawnCard{want}) {
		t.Errorf("抽牌結果：%+v", d.Cards)
	}
	if len(e.Steps) == 0 || e.Steps[0].Title != "坐好" || *e.Steps[0].Seconds != 30 {
		t.Errorf("執行快照：%+v", e.Steps)
	}
	meditation, err := v.Entry("83eeab49-5125-528f-be20-a8275eb2cd45")
	must(t, err)
	if meditation.Draw != nil {
		t.Error("冥想不該有抽牌資料")
	}
}

func TestHiddenCardsStayHidden(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.md", `---
schema: 1
kind: entry
id: a
title: 三牌
started_at: '2026-12-27T21:10:00+08:00'
status: in_progress
---

## 抽牌結果

| 順序 | 牌位 | 卡牌 | 方向 | 牌身分 |
|---:|---|---|---|---|
| 1 | 過去 | 力量 | 逆位 | strength |
| 2 | 現在 | 牌背 |  |  |

<!-- lunaria-hidden [{"slot":2,"card_key":"star","reversed":true}] -->
`)
	e, err := openDir(t, dir).Entry("a")
	must(t, err)
	if len(e.Problems) > 0 || e.Draw.AllowReversed != nil {
		t.Errorf("問題 %+v，逆位設定 %v", e.Problems, e.Draw.AllowReversed)
	}
	if !e.Draw.Cards[0].IsRevealed || !e.Draw.Cards[0].IsReversed || e.Draw.Cards[1].IsRevealed {
		t.Errorf("翻牌狀態：%+v", e.Draw.Cards)
	}
	if !slices.Equal(e.Draw.Hidden, []HiddenCard{{Slot: 2, CardKey: "star", IsReversed: true}}) {
		t.Errorf("未翻開的牌：%+v", e.Draw.Hidden)
	}
	out, err := json.Marshal(e)
	must(t, err)
	if bytes.Contains(out, []byte("star\"")) {
		t.Error("未翻開的牌洩漏到輸出")
	}
}

func TestPatchTouchesOnlyMood(t *testing.T) {
	v, dir := openCopy(t)
	// 模擬使用者在 Obsidian 加入的內容
	custom := strings.Replace(readFile(t, dir, cardEntry), "tags:\n", "# 我的註解\n自訂: {a: [1, 2]}\ntags:\n", 1) + "\n## 我的段落\n\n[[星星]] %%筆記%%\n"
	write(t, dir, cardEntry, custom)

	mood := "很平靜"
	_, err := v.PatchEntry(cardEntryRef.ID, "", EntryPatch{MoodAfter: &mood})
	must(t, err)
	if want := strings.Replace(custom, "mood_after: 平靜", "mood_after: 很平靜", 1); readFile(t, dir, cardEntry) != want {
		t.Fatal("改到心情以外的內容")
	}

	before := readFile(t, dir, cardEntry)
	_, err = v.AppendReview(cardEntryRef.ID, time.Date(2026, 12, 28, 19, 30, 0, 0, time.UTC), "回看時注意到樹。")
	must(t, err)
	want := strings.Replace(before, "河面上的反光。\n", "河面上的反光。\n\n### 2026-12-28 19:30\n\n回看時注意到樹。\n", 1)
	if readFile(t, dir, cardEntry) != want {
		t.Fatalf("回顧位置錯誤：\n%s", readFile(t, dir, cardEntry))
	}
}

func TestExternalChanges(t *testing.T) {
	v, dir := openCopy(t)
	e, err := v.Entry(cardEntryRef.ID)
	must(t, err)

	// 外部修改後，舊版本不能覆蓋
	write(t, dir, cardEntry, readFile(t, dir, cardEntry)+"\n外部新增\n")
	mood := "x"
	if _, err := v.PatchEntry(e.ID, e.Version, EntryPatch{MoodAfter: &mood}); !errors.Is(err, ErrConflict) {
		t.Fatalf("得到 %v", err)
	}

	// 改名搬移後仍以 ID 找到
	moved := "日誌/整理/改名.md"
	must(t, os.MkdirAll(filepath.Join(dir, "日誌/整理"), 0o755))
	must(t, os.Rename(filepath.Join(dir, cardEntry), filepath.Join(dir, moved)))
	m, err := v.PatchEntry(e.ID, "", EntryPatch{MoodAfter: &mood})
	must(t, err)
	if m.Path != moved || !strings.Contains(readFile(t, dir, moved), "外部新增") {
		t.Fatalf("搬移後的路徑：%s", m.Path)
	}

	// 原位置換成別的筆記時，不能寫錯檔案
	write(t, dir, cardEntry, readFile(t, dir, moved))
	must(t, v.Rescan())
	if _, err := v.Entry(e.ID); !errors.Is(err, ErrDuplicateID) {
		t.Fatalf("得到 %v", err)
	}
	if got := codes(v.Problems()); !slices.Equal(got, []ProblemCode{ProblemDuplicateID, ProblemDuplicateID}) {
		t.Fatalf("診斷：%v", got)
	}
}

func TestScanProblems(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "bad.md", "---\nkind: [\n---\n")
	write(t, dir, "newer.md", "---\nschema: 2\nkind: entry\nid: n\ntitle: 新\n---\n")
	write(t, dir, "noid.md", "---\nkind: entry\ntitle: 手寫\nstarted_at: 2026-12-26T07:30:00+08:00\n---\n內文\n")
	write(t, dir, "plain.md", "# 一般筆記\n")
	write(t, dir, "other.md", "---\nkind: recipe\nid: r\n---\n")
	write(t, dir, ".obsidian/x.md", "---\nkind: entry\nid: hidden\ntitle: x\n---\n")
	write(t, dir, ".trash/x.md", "---\nkind: entry\nid: n\ntitle: x\n---\n")
	v := openDir(t, dir)

	want := []ProblemCode{ProblemInvalidNote, ProblemNewerSchema, ProblemMissingID}
	if got := codes(v.Problems()); !slices.Equal(got, want) {
		t.Fatalf("診斷：%+v", v.Problems())
	}
	if _, err := v.Update(Ref{KindEntry, "n"}, "", func(n *mdnote.Note) error { return n.Set("title", "x") }); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("得到 %v", err)
	}

	m, err := v.Claim("noid.md")
	must(t, err)
	e, err := v.Entry(m.ID)
	must(t, err)
	if e.Status != StatusDraft || e.StartedAt.IsZero() || !strings.HasSuffix(readFile(t, dir, "noid.md"), "---\n內文\n") {
		t.Fatalf("認領結果：%+v", e)
	}
	if _, err := v.Claim("noid.md"); !errors.Is(err, ErrIdentity) {
		t.Fatalf("得到 %v", err)
	}
}

func TestUpdateKeepsIdentity(t *testing.T) {
	v, dir := openCopy(t)
	before := readFile(t, dir, cardEntry)
	for _, key := range []string{"id", "kind"} {
		if _, err := v.Update(cardEntryRef, "", func(n *mdnote.Note) error { return n.Set(key, "deck") }); !errors.Is(err, ErrIdentity) {
			t.Errorf("修改 %s 得到 %v", key, err)
		}
	}
	if _, err := v.Update(cardEntryRef, "", func(n *mdnote.Note) error { return n.Set("schema", 2) }); !errors.Is(err, ErrIdentity) {
		t.Errorf("修改 schema 得到 %v", err)
	}
	if readFile(t, dir, cardEntry) != before {
		t.Fatal("失敗時檔案被改動")
	}
}

func ritual(t *testing.T, body string) *Ritual {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, "r.md", "---\nschema: 1\nkind: ritual\nid: r\ntitle: 測試\n---\n\n# 測試\n\n"+body)
	r, err := openDir(t, dir).Ritual("r")
	must(t, err)
	return r
}

func TestRitualSteps(t *testing.T) {
	r := ritual(t, `## 1. 手寫步驟

照著做。

## 2. 五芒星 · 南

<!-- lunaria-step {"kind":"star","action":"star"} -->

驅逐五芒星

描繪。

## 改過的標題

<!-- lunaria-step {"kind":"text","action":"hex","hex":2} -->

## 3. 中柱 · 太陽神經叢

<!-- lunaria-step {"kind":"text","action":"axis"} -->

## 4. 冥想

[連結](a.md)

<!-- lunaria-step {"kind":"breath","seconds":600,"action":"breathing"} -->

呼吸引導 · 600 秒

呼吸。

### 補充

細節

### 觀想提示

- 0:00 開始
- 1:02:03 很久以後
- 50% 一半
- -0:30 準備結束
- 一直顯示
  的續行
`)
	if len(r.Problems) > 0 {
		t.Fatalf("問題：%+v", r.Problems)
	}
	s := r.Steps
	if s[0].Title != "手寫步驟" || s[0].Kind != StepText || s[0].Text != "照著做。" {
		t.Errorf("手寫步驟：%+v", s[0])
	}
	if s[1].Direction != "south" || s[1].Text != "描繪。" || s[2].Direction != "west" || s[3].Point != "solar" {
		t.Errorf("舊資料的方位：%q %q %q", s[1].Direction, s[2].Direction, s[3].Point)
	}
	if s[4].Lead != "[連結](a.md)" || s[4].Text != "呼吸。\n\n### 補充\n\n細節" {
		t.Errorf("內容：%q / %q", s[4].Lead, s[4].Text)
	}
	want := []Prompt{{"開始", PromptStart, 0}, {"很久以後", PromptStart, 3723}, {"一半", PromptPercent, 50}, {"準備結束", PromptEnd, 30}, {"一直顯示\n的續行", PromptAlways, 0}}
	if !slices.Equal(s[4].Prompts, want) {
		t.Errorf("提示：%+v", s[4].Prompts)
	}
	for i, at := range []float64{0, -1, 150, 270, 0} {
		if got, ok := want[i].At(300); ok != (at >= 0) || ok && got != at {
			t.Errorf("%s 在 300 秒內的時間：%v %v", want[i].Text, got, ok)
		}
	}
}

func TestRitualProblems(t *testing.T) {
	tests := map[string]struct {
		body string
		want ProblemCode
	}{
		"標題沒有方位":  {"## 第二個方位\n\n<!-- lunaria-step {\"kind\":\"star\",\"action\":\"star\"} -->\n", ProblemInvalidStep},
		"摘要不符":    {"## 凝視\n\n<!-- lunaria-step {\"kind\":\"timer\",\"seconds\":120} -->\n\n倒數計時 · 180 秒\n", ProblemSummaryMismatch},
		"未知動畫":    {"## 一\n\n<!-- lunaria-step {\"kind\":\"text\",\"action\":\"javascript\"} -->\n", ProblemInvalidStep},
		"JSON 錯誤": {"## 一\n\n<!-- lunaria-step {kind} -->\n", ProblemInvalidStep},
		"計時沒有秒數":  {"## 一\n\n<!-- lunaria-step {\"kind\":\"timer\"} -->\n", ProblemInvalidStep},
		"兩次抽牌":    {strings.Repeat("## 抽\n\n<!-- lunaria-step {\"kind\":\"tarot\"} -->\n\n", 2), ProblemInvalidStep},
	}
	for name, tt := range tests {
		if got := codes(ritual(t, tt.body).Problems); !slices.Equal(got, []ProblemCode{tt.want}) {
			t.Errorf("%s：%v", name, got)
		}
	}
}

func TestSlotRoundTrip(t *testing.T) {
	for _, s := range []Slot{{1, "是/否 100%2F", 33.5, 44, 90}, {2, "指引", 0, 0, -45}} {
		got, err := parseSlot(s.String())
		if err != nil || got != s {
			t.Errorf("%q → %+v %v", s, got, err)
		}
	}
}

func TestResolveLink(t *testing.T) {
	for target, want := range map[string]string{
		"../牌圖/a.webp": "牌組/牌圖/a.webp", "b.md#段落": "牌組/大/b.md",
		"../../../x": "", "https://x.y/z": "", "/etc/passwd": "", "#a": "",
	} {
		if got := resolveLink("牌組/大/a.md", target); got != want {
			t.Errorf("%q → %q，預期 %q", target, got, want)
		}
	}
}

// 檢查依賴方向：lunavault 可用 motion 與 util，motion 只用標準函式庫，util 不依賴其他套件。
func TestDependencies(t *testing.T) {
	const module = "github.com/voilelab/lunaria/"
	allowed := map[string][]string{
		".":                           {module + "lunavault", module + "motion", module + "util"},
		filepath.Join("..", "motion"): {},
		filepath.Join("..", "util"):   {module + "util"},
	}
	for root, prefixes := range allowed {
		must(t, filepath.WalkDir(root, func(p string, _ fs.DirEntry, err error) error {
			if err != nil || filepath.Ext(p) != ".go" {
				return err
			}
			f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, i := range f.Imports {
				name := strings.Trim(i.Path.Value, `"`)
				host, _, _ := strings.Cut(name, "/")
				isStandard := !strings.Contains(host, ".")
				isAllowed := slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(name, prefix) })
				if !isStandard && !isAllowed && name != "go.yaml.in/yaml/v3" {
					t.Errorf("%s 不能 import %s", p, name)
				}
			}
			return nil
		}))
	}
}
