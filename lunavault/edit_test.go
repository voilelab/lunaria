package lunavault

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var png = []byte("\x89PNG\r\n\x1a\n0000")

func TestPatchCardKeepsRest(t *testing.T) {
	v, dir := openCopy(t)
	const p = "牌組/偉特塔羅/大阿卡納/08-力量.md"
	before := readFile(t, dir, p)
	must(t, v.PatchCard("rws-strength", "", CardPatch{Notes: new("我的\n\n## 想法"), Contemplation: new("走近獅子")}))
	want := strings.TrimRight(before, "\n") + "\n\n我的\n\n\\## 想法\n\n## 觀想\n\n走近獅子\n"
	if got := readFile(t, dir, p); got != want {
		t.Fatalf("得到：\n%q\n預期：\n%q", got, want)
	}
	must(t, v.PatchCard("rws-strength", "", CardPatch{Title: new("Lust"), CardKey: new(""), IsEnabled: new(false)}))
	c, err := v.Card("rws-strength")
	must(t, err)
	if c.Title != "Lust" || c.CardKey != "rws-strength" || c.Arcana != "other" || c.IsEnabled || c.Notes == "" || !strings.Contains(readFile(t, dir, p), "\n# Lust\n") {
		t.Fatalf("%+v", c)
	}
	if err := v.PatchCard("rws-strength", "舊版本", CardPatch{Notes: new("x")}); !errors.Is(err, ErrConflict) {
		t.Fatalf("得到 %v", err)
	}
}

func TestDeckFromImages(t *testing.T) {
	v, dir := openCopy(t)
	id, err := v.SaveDeck("", "", " 我的/牌組 ", "說明\n\n第二段", nil)
	must(t, err)
	if err := v.AddCards(id, []ImageFile{{"01 The Star.png", png}, {"壞.png", []byte("不是圖片")}}); !errors.Is(err, ErrInput) {
		t.Fatalf("得到 %v", err)
	}
	if cards, _ := v.Cards(id); len(cards) != 0 {
		t.Fatal("有圖片不合格時不該寫入任何牌")
	}
	must(t, v.AddCards(id, []ImageFile{{"01 The Star.png", png}, {"貓.JPG", []byte("\xff\xd8\xff\xe0")}}))
	must(t, v.AddCards(id, []ImageFile{{"貓.jpg", []byte("\xff\xd8\xff\xe1")}}))
	cards, err := v.Cards(id)
	must(t, err)
	if len(cards) != 3 || cards[0].CardKey != "star" || cards[0].Arcana != "major" || cards[1].CardKey != cards[1].ID || cards[2].Order != 2 || cards[2].Image != "牌組/我的-牌組/牌圖/貓 2.jpg" {
		t.Fatalf("%+v %+v", cards[0], cards[2])
	}
	for _, c := range cards {
		if _, _, _, err := v.Image(c.Image); err != nil || len(c.Problems) > 0 {
			t.Errorf("%s：%v %+v", c.Image, err, c.Problems)
		}
	}

	d, _ := v.Deck(id)
	_, err = v.SaveDeck(id, d.Version, "改名", "新說明", new(false))
	must(t, err)
	d, _ = v.Deck(id)
	if d.Title != "改名" || d.Description != "新說明" || d.Path != "牌組/我的-牌組/我的-牌組.md" || d.AllowReversed == nil || *d.AllowReversed {
		t.Fatalf("%+v", d)
	}
	_, err = v.SaveDeck(id, d.Version, d.Title, d.Description, nil)
	must(t, err)
	if d, _ = v.Deck(id); d.AllowReversed != nil || strings.Contains(readFile(t, dir, d.Path), "allow_reversed") {
		t.Fatal("未指定時應移除欄位")
	}
	if err := v.SetEnabledCards(id, nil); !errors.Is(err, ErrInput) {
		t.Fatalf("得到 %v", err)
	}
	must(t, v.SetEnabledCards(id, []string{cards[1].ID}))
	cards, _ = v.Cards(id)
	if cards[0].IsEnabled || !cards[1].IsEnabled {
		t.Fatal("啟用範圍錯誤")
	}

	copied, err := v.CopyDeck(id, "副本")
	must(t, err)
	again := openDir(t, dir)
	if p := again.Problems(); len(p) > 0 {
		t.Fatalf("複製後有問題：%+v", p)
	}
	twins, err := again.Cards(copied)
	must(t, err)
	if len(twins) != 3 || twins[1].CardKey != twins[1].ID || twins[0].IsEnabled || twins[2].Image != "牌組/副本/牌圖/貓 2.jpg" {
		t.Fatalf("%+v", twins)
	}
	must(t, again.TrashDeck(copied))
	if _, _, _, err := again.Image(twins[0].Image); err != nil {
		t.Errorf("牌圖應保留給舊日誌：%v", err)
	}
	if left, _ := again.Cards(copied); len(left) != 0 {
		t.Error("卡牌沒有移除")
	}
}

func TestSaveSpread(t *testing.T) {
	v, dir := openCopy(t)
	s, err := v.Spread("spread-6")
	must(t, err)
	const p = "牌陣/二選一牌陣.md"
	before := readFile(t, dir, p)
	in := SpreadEdit{ID: s.ID, Version: s.Version, Title: s.Title, AspectRatio: s.AspectRatio, CardWidthPct: s.CardWidthPct, Guide: s.Guide, Slots: s.Slots}
	_, err = v.SaveSpread(in)
	must(t, err)
	if readFile(t, dir, p) != before {
		t.Fatal("沒有修改時不該改動檔案")
	}
	in.Slots[1].X = 31.5
	_, err = v.SaveSpread(in)
	must(t, err)
	if got := readFile(t, dir, p); got != strings.Replace(before, "| 30 | 50 |", "| 31.5 | 50 |", 1) {
		t.Fatalf("得到：\n%s", got)
	}
	in.Version, in.Slots, in.Background = "", append(in.Slots, Slot{Name: "結論|果", X: 50, Y: 50, Rotation: 90}), "牌陣/背景/底.png"
	_, err = v.SaveSpread(in)
	must(t, err)
	s, _ = v.Spread(s.ID)
	if len(s.Slots) != 6 || s.Slots[5] != (Slot{6, "結論|果", 50, 50, 90}) || s.Background != in.Background || len(s.Problems) > 0 {
		t.Fatalf("%+v", s)
	}
	in.ID = ""
	in.Title = "新的"
	id, err := v.SaveSpread(in)
	must(t, err)
	if s, _ := v.Spread(id); s == nil || len(s.Slots) != 6 || s.Background != in.Background || len(s.Problems) > 0 {
		t.Fatalf("%+v", s)
	}
	in.Slots[0].Name = " "
	if _, err := v.SaveSpread(in); !errors.Is(err, ErrInput) {
		t.Fatalf("得到 %v", err)
	}
	used, err := v.UsedBy(Ref{KindSpread, "spread-1"})
	must(t, err)
	if !slices.ContainsFunc(used, func(u Usage) bool { return u.ID == "daily-card" }) {
		t.Errorf("引用：%+v", used)
	}
}

func TestSaveRuleAndPreference(t *testing.T) {
	v, dir := openCopy(t)
	r, _ := v.Rule("major-arcana")
	before := readFile(t, dir, r.Path)
	_, err := v.SaveRule(r.ID, r.Version, r.Title, r.IncludeKeys)
	must(t, err)
	if readFile(t, dir, r.Path) != before {
		t.Fatal("沒有修改時不該改動檔案")
	}
	id, err := v.SaveRule("", "", "日月星", []string{"sun", "moon", "star"})
	must(t, err)
	if r, _ := v.Rule(id); r == nil || !strings.HasSuffix(readFile(t, dir, r.Path), "## 可用牌張\n\n太陽、月亮、星星\n") {
		t.Fatalf("%+v", r)
	}

	must(t, v.SetPreference(ScopeGlobal, "all", "", Overrides{Bell: new(true)}))
	p, _ := v.PreferenceFor(ScopeGlobal, "")
	if !*p.Bell || p.Animate != nil || p.Details != nil {
		t.Fatalf("未指定的欄位應移除：%+v", p.Overrides)
	}
	must(t, v.SetPreference(ScopeRitual, "ritual-2", "x", Overrides{}))
	if p, _ := v.PreferenceFor(ScopeRitual, "ritual-2"); p != nil {
		t.Error("空白設定不該建立檔案")
	}
}

func editOf(r *Ritual) RitualEdit {
	in := RitualEdit{ID: r.ID, Version: r.Version, Title: r.Title, Intro: r.Intro, DeckID: r.DeckID}
	for i, s := range r.Steps {
		in.Steps = append(in.Steps, StepEdit{StepParams: s.StepParams, Source: i, Title: s.Title, Lead: s.Lead, Text: s.Text, PromptsText: s.PromptsText, Image: s.Image})
	}
	return in
}

func TestSaveRitualKeepsUntouchedSteps(t *testing.T) {
	v, dir := openCopy(t)
	for _, m := range v.List(KindRitual) { // 開啟後直接儲存不能改動任何檔案
		r, err := v.Ritual(m.ID)
		must(t, err)
		before := readFile(t, dir, m.Path)
		_, err = v.SaveRitual(editOf(r))
		must(t, err)
		if readFile(t, dir, m.Path) != before {
			t.Fatalf("%s 被改動", m.Path)
		}
	}

	r, _ := v.Ritual("daily-card")
	write(t, dir, r.Path, strings.Replace(strings.Replace(readFile(t, dir, r.Path), `"seconds":120,`, `"seconds":120,"我的":[1],`, 1), "\n## 2. 掃描身體", "\n%%私人筆記%%\n\n## 2. 掃描身體", 1))
	r, err := v.Ritual("daily-card")
	must(t, err)
	before := readFile(t, dir, r.Path)
	in := editOf(r)
	in.Steps[4].Seconds = 60
	_, err = v.SaveRitual(in)
	must(t, err)
	want := strings.Replace(before, `{"kind":"timer","seconds":120,"我的":[1],"action":"card","limit":true,"art":true} -->`+"\n\n倒數計時 · 120 秒", `{"kind":"timer","action":"card","seconds":60,"limit":true,"art":true,"我的":[1]} -->`+"\n\n倒數計時 · 60 秒", 1)
	if got := readFile(t, dir, r.Path); got != want {
		t.Fatalf("只該改第五步：\n%s", got)
	}

	// 交換前兩步、刪掉第三步、插入新步驟
	r, _ = v.Ritual("daily-card")
	in = editOf(r)
	added := StepEdit{Source: -1, StepParams: StepParams{Kind: StepBreath, Seconds: 90, Action: "breathing"}, Title: "新的 # 一步", Text: "第一行\n\n## 偽標題", PromptsText: "1:00 換氣\n- 50% 一半\n\n全程放鬆", Image: "儀式/圖片/a b.png"}
	in.Steps = []StepEdit{in.Steps[1], in.Steps[0], added, in.Steps[3], in.Steps[4], in.Steps[5]}
	_, err = v.SaveRitual(in)
	if err == nil {
		t.Fatal("內文含同層標題會切斷步驟，應被拒絕")
	}
	in.Steps[2].Text = "第一行"
	_, err = v.SaveRitual(in)
	must(t, err)
	r, _ = v.Ritual("daily-card")
	if len(r.Problems) > 0 || len(r.Steps) != 6 || r.Steps[0].Title != "掃描身體" || r.Steps[1].Title != "坐好" {
		t.Fatalf("%+v %+v", r.Problems, r.Steps)
	}
	if s := r.Steps[2]; s.Title != added.Title || s.Text != "第一行" || s.Image != added.Image || len(s.Prompts) != 3 || s.Prompts[0].Value != 60 || s.Prompts[2].From != PromptAlways {
		t.Fatalf("新步驟：%+v", s)
	}
	text := readFile(t, dir, r.Path)
	if !strings.Contains(text, "## 1. 掃描身體") || !strings.Contains(text, "## 2. 坐好") || !strings.Contains(text, "%%私人筆記%%") {
		t.Fatalf("編號或自由文字遺失：\n%s", text)
	}
}

func TestNewRitual(t *testing.T) {
	v, _ := openCopy(t)
	r, _ := v.Ritual("ritual-3") // 有方位的步驟
	in := editOf(r)
	in.ID, in.Title = "", "我的練習"
	id, err := v.SaveRitual(in)
	must(t, err)
	copied, err := v.Ritual(id)
	must(t, err)
	if len(copied.Problems) > 0 || len(copied.Steps) != len(r.Steps) || copied.Path != "儀式/自訂/我的練習.md" {
		t.Fatalf("%+v", copied.Problems)
	}
	for i, s := range copied.Steps {
		if s.Title != r.Steps[i].Title || s.Text != r.Steps[i].Text || s.Direction != r.Steps[i].Direction || s.Seconds != r.Steps[i].Seconds {
			t.Errorf("第 %d 步不同：%+v", i+1, s)
		}
	}
	r, _ = v.Ritual("daily-card")
	for name, change := range map[string]func(*RitualEdit){
		"沒有名稱": func(in *RitualEdit) { in.Title = " " },
		"沒有步驟": func(in *RitualEdit) { in.Steps = nil },
		"兩次抽牌": func(in *RitualEdit) {
			in.Steps = append(in.Steps, StepEdit{Source: -1, Title: "a", StepParams: StepParams{Kind: StepTarot}})
		},
		"計時沒有秒數": func(in *RitualEdit) {
			in.Steps = []StepEdit{{Source: -1, Title: "a", StepParams: StepParams{Kind: StepTimer}}}
		},
	} {
		in := editOf(r)
		in.ID = ""
		change(&in)
		if _, err := v.SaveRitual(in); !errors.Is(err, ErrInput) {
			t.Errorf("%s 得到 %v", name, err)
		}
	}
}

func TestAddEntryAndSearch(t *testing.T) {
	v, _ := openCopy(t)
	id, err := v.AddEntry(ManualEntry{Title: "散步冥想", StartedAt: startedAt, Minutes: 20, MoonPhase: "滿月", Patch: EntryPatch{Execution: new("沿著河邊 Walk 走"), MoodAfter: new("平靜")}})
	must(t, err)
	e, err := v.Entry(id)
	must(t, err)
	if e.Status != StatusCompleted || *e.DurationSeconds != 1200 || e.Execution != "沿著河邊 Walk 走" || len(e.Problems) > 0 || !e.StartedAt.Equal(startedAt) {
		t.Fatalf("%+v", e)
	}
	find := func(q string) []Hit {
		t.Helper()
		hits, err := v.Search(q, 50)
		must(t, err)
		return hits
	}
	if hits := find("walk 河邊"); len(hits) != 1 || hits[0].ID != id || hits[0].Snippet != "沿著河邊 Walk 走" {
		t.Fatalf("%+v", hits)
	}
	if hits := find("力量"); len(hits) < 3 || hits[0].Title != "力量" || hits[0].DeckID == "" {
		t.Fatalf("標題符合應在前：%+v", hits)
	}
	if len(find("  ")) != 0 || len(find("walk 沒有這個詞")) != 0 {
		t.Error("不該有結果")
	}

	// 未翻開的牌不能被搜尋到
	running := startEntry(t, v, "daily-card")
	draw(t, v, running, Slot{1, "秘密牌位", 50, 50, 0})
	for _, h := range append(find("秘密牌位 星星"), find("lunaria-hidden")...) {
		t.Errorf("洩漏未翻開的牌：%+v", h)
	}
	if len(find("秘密牌位")) != 1 {
		t.Error("牌位應可搜尋")
	}
}

func BenchmarkSearch(b *testing.B) {
	dir := b.TempDir()
	text := "---\nschema: 1\nkind: entry\nid: ID\ntitle: 日誌\nstarted_at: '2026-01-01T00:00:00Z'\n---\n\n" + strings.Repeat("今天的練習很平靜，注意到呼吸。\n\n", 40)
	for range 2000 {
		id := NewID()
		if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte(strings.Replace(text, "id: ID", "id: "+id, 1)), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	v, err := Open(dir)
	if err != nil {
		b.Fatal(err)
	}
	defer v.Close()
	for b.Loop() {
		if _, err := v.Search("找不到的詞", 50); err != nil {
			b.Fatal(err)
		}
	}
}
