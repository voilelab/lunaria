// Package practice 處理執行儀式的規則：設定繼承、選牌、抽牌與步驟調整。
package practice

import (
	"github.com/voilelab/lunaria/lunavault"
)

// RuleEnabled 是內建規則，使用牌組中所有啟用的牌。
const RuleEnabled = "enabled"

// Settings 是逐層套用後的結果。秒數為 nil 表示依儀式步驟。
type Settings struct {
	RuleID          string `json:"ruleId"`
	SpreadID        string `json:"spreadId"`
	AllowReversed   bool   `json:"allowReversed"`
	ReversedByDeck  bool   `json:"reversedByDeck"` // 儀式與偏好都沒指定逆位，由牌組決定
	Animate         bool   `json:"animate"`
	Details         bool   `json:"details"`
	Bell            bool   `json:"bell"`
	ShowClock       bool   `json:"showClock"`
	AutoAdvance     bool   `json:"autoAdvance"`
	ShowPrompts     bool   `json:"showPrompts"`
	PromptBell      bool   `json:"promptBell"`
	RelaxSeconds    *int   `json:"relaxSeconds"`
	ObserveSeconds  *int   `json:"observeSeconds"`
	MeditateSeconds *int   `json:"meditateSeconds"`
}

// Defaults 是流程內建值，抽牌設定取自儀式步驟。步驟沒指定逆位時依牌組，d 可為 nil。
func Defaults(r *lunavault.Ritual, d *lunavault.Deck) Settings {
	s := Settings{RuleID: RuleEnabled, AllowReversed: true, ReversedByDeck: true, Animate: true, Details: true, ShowClock: true, ShowPrompts: true}
	if d != nil {
		set(&s.AllowReversed, d.AllowReversed)
	}
	if t := tarotStep(r); t != nil {
		if t.RuleID != "" {
			s.RuleID = t.RuleID
		}
		s.SpreadID = t.SpreadID
		if t.AllowReversed != nil {
			s.AllowReversed, s.ReversedByDeck = *t.AllowReversed, false
		}
	}
	return s
}

func tarotStep(r *lunavault.Ritual) *lunavault.Step {
	for i := range r.Steps {
		if r.Steps[i].Kind == lunavault.StepTarot {
			return &r.Steps[i]
		}
	}
	return nil
}

// HasDraw 判斷儀式是否需要抽牌。
func HasDraw(r *lunavault.Ritual) bool { return tarotStep(r) != nil }

// Apply 以有指定的欄位覆寫。
func (s Settings) Apply(o lunavault.Overrides) Settings {
	set(&s.RuleID, o.RuleID)
	set(&s.SpreadID, o.SpreadID)
	if o.AllowReversed != nil {
		s.AllowReversed, s.ReversedByDeck = *o.AllowReversed, false
	}
	set(&s.Animate, o.Animate)
	set(&s.Details, o.Details)
	set(&s.Bell, o.Bell)
	set(&s.ShowClock, o.ShowClock)
	set(&s.AutoAdvance, o.AutoAdvance)
	set(&s.ShowPrompts, o.ShowPrompts)
	set(&s.PromptBell, o.PromptBell)
	for _, f := range []struct{ to, from **int }{
		{&s.RelaxSeconds, &o.RelaxSeconds}, {&s.ObserveSeconds, &o.ObserveSeconds}, {&s.MeditateSeconds, &o.MeditateSeconds},
	} {
		if *f.from != nil {
			*f.to = *f.from
		}
	}
	return s
}

func set[T any](to, from *T) {
	if from != nil {
		*to = *from
	}
}

// Resolve 依全域、系列、個別儀式、本次的順序套用。
func Resolve(v *lunavault.Vault, r *lunavault.Ritual, d *lunavault.Deck, once lunavault.Overrides) (Settings, error) {
	s, err := applyLayers(v, r, d, []layer{{lunavault.ScopeGlobal, ""}, {lunavault.ScopeSeries, r.SeriesID}, {lunavault.ScopeRitual, r.ID}})
	return s.Apply(once), err
}

// Inherited 是個別儀式的偏好會繼承到的設定。
func Inherited(v *lunavault.Vault, r *lunavault.Ritual, d *lunavault.Deck) (Settings, error) {
	return applyLayers(v, r, d, []layer{{lunavault.ScopeGlobal, ""}, {lunavault.ScopeSeries, r.SeriesID}})
}

type layer struct {
	scope  lunavault.Scope
	target string
}

func applyLayers(v *lunavault.Vault, r *lunavault.Ritual, d *lunavault.Deck, layers []layer) (Settings, error) {
	s := Defaults(r, d)
	for _, l := range layers {
		if l.scope == lunavault.ScopeSeries && l.target == "" {
			continue
		}
		p, err := v.PreferenceFor(l.scope, l.target)
		if err != nil {
			return s, err
		}
		if p != nil {
			s = s.Apply(p.Overrides)
		}
	}
	return s, nil
}

// Snapshot 轉成寫進日誌的欄位。抽牌設定在抽牌時才寫入。
func (s Settings) Snapshot(r *lunavault.Ritual) lunavault.Overrides {
	o := lunavault.Overrides{
		Animate: &s.Animate, Details: &s.Details, Bell: &s.Bell, ShowClock: &s.ShowClock,
		AutoAdvance: &s.AutoAdvance, ShowPrompts: &s.ShowPrompts, PromptBell: &s.PromptBell,
	}
	if HasDraw(r) {
		o.RuleID, o.SpreadID, o.AllowReversed = &s.RuleID, &s.SpreadID, &s.AllowReversed
	}
	for _, step := range r.Steps {
		switch durationOf(step) {
		case relax:
			o.RelaxSeconds = s.RelaxSeconds
		case observe:
			o.ObserveSeconds = s.ObserveSeconds
		case meditate:
			o.MeditateSeconds = s.MeditateSeconds
		}
	}
	return o
}

type durationKind int

const (
	fixed durationKind = iota
	relax
	observe
	meditate
)

func durationOf(s lunavault.Step) durationKind {
	switch {
	case s.Setting == lunavault.SettingRelax:
		return relax
	case s.Art:
		return observe
	case s.Kind == lunavault.StepBreath:
		return meditate
	}
	return fixed
}

// Uses 列出儀式用得到的可調整秒數，供設定畫面顯示。
type Uses struct {
	Draw     bool `json:"draw"`
	Relax    bool `json:"relax"`
	Observe  bool `json:"observe"`
	Meditate bool `json:"meditate"`
	Timer    bool `json:"timer"`
	Prompts  bool `json:"prompts"`
}

// UsesOf 檢查儀式的步驟。
func UsesOf(r *lunavault.Ritual) Uses {
	u := Uses{Draw: HasDraw(r)}
	for _, s := range r.Steps {
		switch durationOf(s) {
		case relax:
			u.Relax = true
		case observe:
			u.Observe = true
		case meditate:
			u.Meditate = true
		}
		u.Prompts = u.Prompts || len(s.Prompts) > 0 || s.Art
		u.Timer = u.Timer || s.Seconds > 0
	}
	u.Timer = u.Timer || u.Relax || u.Observe
	return u
}

// Steps 依設定調整步驟。放鬆與觀想設為 0 秒時改為手動結束。
func (s Settings) Steps(r *lunavault.Ritual) []lunavault.Step {
	out := make([]lunavault.Step, len(r.Steps))
	copy(out, r.Steps)
	for i := range out {
		step := &out[i]
		switch durationOf(*step) {
		case relax:
			setLimit(step, s.RelaxSeconds)
		case observe:
			setLimit(step, s.ObserveSeconds)
		case meditate:
			if s.MeditateSeconds != nil && *s.MeditateSeconds > 0 {
				step.Seconds = *s.MeditateSeconds
			}
		}
		if !s.Animate {
			step.Action = "off"
			if step.Kind == lunavault.StepBreath {
				step.Kind = lunavault.StepTimer
			}
		}
		if !s.ShowPrompts {
			step.Prompts = nil
		}
	}
	return out
}

func setLimit(step *lunavault.Step, seconds *int) {
	if seconds == nil {
		return
	}
	step.Kind, step.Seconds, step.Limit = lunavault.StepText, 0, false
	if *seconds > 0 {
		step.Kind, step.Seconds, step.Limit = lunavault.StepTimer, *seconds, true
	}
}
