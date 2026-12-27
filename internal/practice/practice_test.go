package practice

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/voilelab/lunaria/lunavault"
	"github.com/voilelab/lunaria/starter"
)

func vault(t *testing.T) (*lunavault.Vault, string) {
	t.Helper()
	dir, err := starter.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	v, err := lunavault.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { v.Close() })
	return v, dir
}

func ritual(t *testing.T, v *lunavault.Vault, id string) *lunavault.Ritual {
	t.Helper()
	r, err := v.Ritual(id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func edit(t *testing.T, v *lunavault.Vault, dir, name, old, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	data, err := os.ReadFile(p)
	if err != nil || !strings.Contains(string(data), old) {
		t.Fatalf("%s 沒有 %q：%v", name, old, err)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(data), old, text, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := v.Rescan(); err != nil {
		t.Fatal(err)
	}
}

func TestResolveOrder(t *testing.T) {
	v, dir := vault(t)
	edit(t, v, dir, "設定/全域偏好.md", "bell: false", "bell: true\nobserve_seconds: 10\nrelax_seconds: 20\nallow_reversed: true")
	edit(t, v, dir, "設定/日常練習 系列.md", "scope: series", "scope: series\nbell: false\nrelax_seconds: 0")
	r := ritual(t, v, "daily-card") // 個別偏好為觀想 60 秒
	s, err := Resolve(v, r, nil, lunavault.Overrides{ShowClock: new(false)})
	if err != nil {
		t.Fatal(err)
	}
	if s.Bell || *s.ObserveSeconds != 60 || *s.RelaxSeconds != 0 || s.ShowClock || !s.AllowReversed || s.RuleID != "major-arcana" || s.SpreadID != "spread-1" {
		t.Fatalf("%+v", s)
	}
	steps := s.Steps(r)
	if steps[2].Kind != lunavault.StepText || steps[4].Seconds != 60 || steps[4].Kind != lunavault.StepTimer {
		t.Fatalf("步驟：%+v %+v", steps[2], steps[4])
	}
	if r.Steps[4].Seconds != 120 {
		t.Fatal("不該改到原本的儀式")
	}

	other := ritual(t, v, "ritual-2") // 不屬於系列
	s, _ = Resolve(v, other, nil, lunavault.Overrides{MeditateSeconds: new(300), Animate: new(false)})
	if !s.Bell {
		t.Fatal("系列設定套到其他儀式")
	}
	if got := s.Steps(other)[0]; got.Seconds != 300 || got.Kind != lunavault.StepTimer || got.Action != "off" {
		t.Fatalf("冥想：%+v", got)
	}
}

// 牌組的逆位預設只在儀式與偏好都沒指定時採用。
func TestReversedByDeck(t *testing.T) {
	v, dir := vault(t)
	free := ritual(t, v, "ritual-1") // 抽牌步驟沒指定逆位
	upright := &lunavault.Deck{AllowReversed: new(false)}
	check := func(name string, r *lunavault.Ritual, d *lunavault.Deck, once lunavault.Overrides, want, byDeck bool) {
		t.Helper()
		s, err := Resolve(v, r, d, once)
		if err != nil || s.AllowReversed != want || s.ReversedByDeck != byDeck {
			t.Errorf("%s：%v，依牌組 %v，%v", name, s.AllowReversed, s.ReversedByDeck, err)
		}
	}
	check("沒有牌組", free, nil, lunavault.Overrides{}, true, true)
	check("牌組未指定", free, &lunavault.Deck{}, lunavault.Overrides{}, true, true)
	check("牌組僅正位", free, upright, lunavault.Overrides{}, false, true)
	check("本次優先", free, upright, lunavault.Overrides{AllowReversed: new(true)}, true, false)
	check("步驟優先", ritual(t, v, "daily-card"), &lunavault.Deck{AllowReversed: new(true)}, lunavault.Overrides{}, false, false)
	edit(t, v, dir, "設定/全域偏好.md", "bell: false", "bell: false\nallow_reversed: true")
	check("偏好優先", free, upright, lunavault.Overrides{}, true, false)
}

func TestPlanProblems(t *testing.T) {
	v, dir := vault(t)
	s := Defaults(ritual(t, v, "daily-card"), nil)
	plan := func(deck string, s Settings) *Plan {
		t.Helper()
		p, err := NewPlan(v, deck, s)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := plan("rws", s)
	rule, _ := v.Rule("major-arcana")
	if len(p.Problems) > 0 || len(p.Cards) != len(rule.IncludeKeys) {
		t.Fatalf("%v，%d 張", p.Problems, len(p.Cards))
	}
	for _, c := range []struct {
		deck, want string
		change     func(*Settings)
	}{
		{"", "請選擇牌組", func(*Settings) {}},
		{"x", "找不到綁定的牌組", func(*Settings) {}},
		{"rws", "找不到選牌規則", func(s *Settings) { s.RuleID = "x" }},
		{"rws", "找不到牌陣", func(s *Settings) { s.SpreadID = "x" }},
	} {
		s := s
		c.change(&s)
		if p := plan(c.deck, s); !strings.Contains(strings.Join(p.Problems, "；"), c.want) {
			t.Errorf("預期 %s，得到 %v", c.want, p.Problems)
		}
	}

	edit(t, v, dir, "牌組/偉特塔羅/大阿卡納/17-星星.md", "enabled: true", "enabled: false")
	edit(t, v, dir, "牌組/偉特塔羅/大阿卡納/19-太陽.md", "card_key: sun", "card_key: world")
	text := strings.Join(plan("rws", s).Problems, "；")
	for _, want := range []string{"已停用：星星", "牌組缺少：sun", "重複對應："} {
		if !strings.Contains(text, want) {
			t.Errorf("缺少 %q：%s", want, text)
		}
	}
	if _, err := plan("rws", s).Draw(); err == nil {
		t.Error("有問題時不該能抽牌")
	}
}

func TestDraw(t *testing.T) {
	v, _ := vault(t)
	s := Settings{RuleID: RuleEnabled, SpreadID: "spread-3", AllowReversed: true}
	p, err := NewPlan(v, "rws", s)
	if err != nil {
		t.Fatal(err)
	}
	reversed := 0
	for range 50 {
		r, err := p.Draw()
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for i, c := range r.Cards {
			if seen[c.CardID] || c.Slot != r.Spread.Slots[i].Order {
				t.Fatalf("重複或牌位錯誤：%+v", r.Cards)
			}
			seen[c.CardID] = true
			if c.IsReversed {
				reversed++
			}
		}
		if len(r.Cards) != len(r.Spread.Slots) || len(r.EligibleKeys) != len(p.Cards) {
			t.Fatalf("%d 張", len(r.Cards))
		}
	}
	if reversed < 150 || reversed > 350 { // 500 張中約一半
		t.Errorf("逆位 %d 張", reversed)
	}
	p.allowReversed = false
	r, _ := p.draw(func(n int) (int, error) { return n - 1, nil })
	for _, c := range r.Cards {
		if c.IsReversed {
			t.Fatal("禁用逆位時不該出現逆位")
		}
	}

	// 沒有指定牌陣時用牌位最少的
	s.SpreadID = ""
	if p, _ := NewPlan(v, "rws", s); p.Spread.ID != "spread-1" {
		t.Errorf("預設牌陣：%s", p.Spread.ID)
	}
}
