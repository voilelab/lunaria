package lunavault

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/voilelab/lunaria/util/mdnote"
)

var startedAt = time.Date(2026, 12, 31, 23, 59, 30, 0, time.FixedZone("", 8*3600))

func startEntry(t *testing.T, v *Vault, ritualID string) string {
	t.Helper()
	r, err := v.Ritual(ritualID)
	must(t, err)
	titles := []string{}
	for _, s := range r.Steps {
		titles = append(titles, s.Title)
	}
	m, err := v.CreateEntry(NewEntry{
		Ritual: r, StartedAt: startedAt, DeckID: r.DeckID, Settings: Overrides{Animate: new(false), ObserveSeconds: new(90)},
		Weather: "多雲", MoonPhase: "滿月", MoonPercent: new(99), MoodBefore: " 分心 ", Intention: "## 不是標題\n第二行",
		StepTitles: titles, HasDraw: true,
	})
	must(t, err)
	return m.ID
}

func draw(t *testing.T, v *Vault, id string, slots ...Slot) []HiddenCard {
	t.Helper()
	deck, err := v.Deck("rws")
	must(t, err)
	cards := []HiddenCard{}
	for i, s := range slots {
		cards = append(cards, HiddenCard{Slot: s.Order, CardKey: []string{"star", "strength"}[i], IsReversed: i == 1, Name: []string{"星星", "力量-->"}[i], CardID: []string{"rws-star", "missing"}[i]})
	}
	must(t, v.RecordDraw(id, DrawRecord{Deck: deck, RuleID: "major-arcana", EligibleKeys: []string{"star", "strength"}, AllowReversed: true, Cards: cards,
		Spread: &Spread{Meta: Meta{Ref: Ref{KindSpread, "s"}, Title: "兩張"}, AspectRatio: 2, CardWidthPct: 24, Guide: "choice", Slots: slots}}))
	return cards
}

func TestEntryLifecycle(t *testing.T) {
	v, dir := openCopy(t)
	id := startEntry(t, v, "daily-card")
	e, err := v.Entry(id)
	must(t, err)
	if e.Path != "日誌/2026/12/2026-12-31 235930 一日一牌.md" || e.Status != StatusInProgress || e.CurrentStep != 1 || e.Draw != nil || len(e.Problems) > 0 {
		t.Fatalf("開始：%+v", e)
	}
	if e.MoodBefore != "分心" || *e.Settings.ObserveSeconds != 90 || *e.Settings.Animate || !strings.Contains(e.Intention, "不是標題") {
		t.Fatalf("內容：%+v", e)
	}
	if again, err := v.Entry(startEntry(t, v, "daily-card")); err != nil || again.Path == e.Path {
		t.Fatalf("同一秒開始兩次應使用不同檔名：%v", err)
	}

	slots := []Slot{{1, "是/否", 21, 44, 0}, {2, "結果|x", 50, 44, 90}}
	hidden := draw(t, v, id, slots...)
	if err := v.RecordDraw(id, DrawRecord{Deck: &Deck{}, Spread: &Spread{}}); !errors.Is(err, ErrAlreadyDrawn) {
		t.Fatalf("重抽應被拒絕：%v", err)
	}
	// 重新開啟後仍讀得到
	v = openDir(t, dir)
	e, err = v.Entry(id)
	must(t, err)
	if len(e.Problems) > 0 || !slices.Equal(e.Draw.Hidden, hidden) || !slices.Equal(e.Draw.Slots, slots) || e.Draw.Guide != "choice" || e.Draw.Cards[0].IsRevealed {
		t.Fatalf("抽牌後：%+v %+v", e.Problems, e.Draw)
	}

	must(t, v.Reveal(id, []int{2}))
	must(t, v.Reveal(id, []int{2})) // 重複翻牌不影響
	e, _ = v.Entry(id)
	if c := e.Draw.Cards[1]; !c.IsRevealed || c.Name != "力量-->" || !c.IsReversed || c.CardKey != "strength" || len(e.Draw.Hidden) != 1 {
		t.Fatalf("翻第二張：%+v", e.Draw)
	}
	must(t, v.Reveal(id, []int{1}))
	e, _ = v.Entry(id)
	if c := e.Draw.Cards[0]; c.Path != "牌組/偉特塔羅/大阿卡納/17-星星.md" || c.Position != "是/否" || len(e.Draw.Hidden) != 0 {
		t.Fatalf("翻第一張：%+v", e.Draw)
	}
	if text := readFile(t, dir, e.Path); strings.Contains(text, "lunaria-hidden") {
		t.Fatalf("註解沒有清除：\n%s", text)
	}

	// 使用者在練習途中加的內容要保留
	write(t, dir, e.Path, readFile(t, dir, e.Path)+"\n途中自己寫的\n")
	steps := e.Steps
	steps[0] = StepRecord{Title: steps[0].Title, Seconds: new(61), Status: StepDone, Note: "一|二\n三"}
	must(t, v.SaveProgress(id, Progress{CurrentStep: 2, IsPaused: true, Steps: steps}))
	e, _ = v.Entry(id)
	if e.CurrentStep != 2 || !e.IsPaused || *e.DurationSeconds != 61 || e.Steps[0].Note != "一|二\n三" || e.Steps[0].Status != StepDone || e.Steps[1].Seconds != nil {
		t.Fatalf("進度：%+v", e)
	}

	steps[1].Status = StepEndedEarly
	must(t, v.FinishEntry(id, Progress{CurrentStep: 2, Steps: steps}, false, startedAt.Add(time.Hour), EntryPatch{MoodAfter: new("平靜"), Feeling: new("很好")}))
	e, _ = v.Entry(id)
	if e.Status != StatusEndedEarly || e.CurrentStep != 0 || e.EndedAt == nil || e.MoodAfter != "平靜" || e.Feeling != "很好" || len(e.Problems) > 0 {
		t.Fatalf("結束：%+v", e)
	}
	if !strings.HasSuffix(readFile(t, dir, e.Path), "\n途中自己寫的\n") {
		t.Error("途中加入的內容不見了")
	}
	if err := v.SaveProgress(id, Progress{Steps: steps}); !errors.Is(err, ErrFinished) {
		t.Fatalf("結束後不能再更新：%v", err)
	}
	if p := v.Problems(); len(p) > 0 {
		t.Fatalf("產生的日誌有問題：%+v", p)
	}
}

func TestTrash(t *testing.T) {
	v, dir := openCopy(t)
	id := startEntry(t, v, "daily-card")
	m, err := v.Find(Ref{KindEntry, id})
	must(t, err)
	must(t, v.Trash(m.Ref))
	if _, err := v.Entry(id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("得到 %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".trash", "日誌/2026/12/*.md")); len(left) != 1 {
		t.Fatalf("回收區：%v", left)
	}
}

func TestSavePreference(t *testing.T) {
	v, dir := openCopy(t)
	must(t, v.SavePreference(ScopeRitual, "daily-card", "不會用到", Overrides{ObserveSeconds: new(30)}))
	if text := readFile(t, dir, "設定/一日一牌 偏好.md"); !strings.Contains(text, "observe_seconds: 30\n") || !strings.Contains(text, "# 一日一牌 偏好") {
		t.Fatalf("更新既有偏好：\n%s", text)
	}
	must(t, v.SavePreference(ScopeRitual, "ritual-2", "冥想: 偏好", Overrides{MeditateSeconds: new(300)}))
	p, err := v.PreferenceFor(ScopeRitual, "ritual-2")
	must(t, err)
	if p == nil || *p.MeditateSeconds != 300 || p.Path != "設定/冥想- 偏好.md" || len(p.Problems) > 0 || p.Bell != nil {
		t.Fatalf("新偏好：%+v", p)
	}
}

func TestMotionProblems(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "動畫/壞.json", `{`)
	write(t, dir, "動畫/新.json", `{"schema":2,"kind":"motion"}`)
	if got := codes(openDir(t, dir).Problems()); !slices.Equal(got, []ProblemCode{ProblemInvalidNote, ProblemNewerSchema}) {
		t.Fatalf("診斷：%v", got)
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{"a/b:c?": "a-b-c-", " ..": "未命名", "結尾. ": "結尾", "過去・現在": "過去・現在", strings.Repeat("長", 100): strings.Repeat("長", 80)} {
		if got := SafeName(in); got != want {
			t.Errorf("%q → %q", in, got)
		}
	}
	for _, c := range [][3]string{{"日誌/2026/12/a.md", "牌組/x/b.md", "../../../牌組/x/b.md"}, {"牌組/x/a.md", "牌組/x/b.md", "b.md"}, {"a.md", "牌組/b.md", "牌組/b.md"}} {
		if got := relativeLink(c[0], c[1]); got != c[2] || resolveLink(c[0], mdnote.Links("[x](" + mdnote.EscapeTarget(got) + ")")[0].Target) != c[1] {
			t.Errorf("%v → %q", c, got)
		}
	}
}
