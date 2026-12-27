package lunavault

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/voilelab/lunaria/util/mdnote"
)

// Scope 是偏好的套用範圍。
type Scope string

const (
	ScopeGlobal Scope = "global"
	ScopeSeries Scope = "series"
	ScopeRitual Scope = "ritual"
)

// Overrides 是可逐層覆寫的設定，nil 表示繼承上層。
type Overrides struct {
	RuleID          *string `json:"ruleId"`
	SpreadID        *string `json:"spreadId"`
	AllowReversed   *bool   `json:"allowReversed"`
	Animate         *bool   `json:"animate"`
	Details         *bool   `json:"details"`
	Bell            *bool   `json:"bell"`
	ShowClock       *bool   `json:"showClock"`
	AutoAdvance     *bool   `json:"autoAdvance"`
	ShowPrompts     *bool   `json:"showPrompts"`
	PromptBell      *bool   `json:"promptBell"`
	RelaxSeconds    *int    `json:"relaxSeconds"`
	ObserveSeconds  *int    `json:"observeSeconds"`
	MeditateSeconds *int    `json:"meditateSeconds"`
}

func (r *reader) overrides() Overrides {
	text := func(key string) *string {
		if !r.note.Has(key) {
			return nil
		}
		s := r.str(key)
		return &s
	}
	return Overrides{
		RuleID: text("rule_id"), SpreadID: text("spread_id"), AllowReversed: r.boolean("allow_reversed"),
		Animate: r.boolean("animate"), Details: r.boolean("details"), Bell: r.boolean("bell"),
		ShowClock: r.boolean("show_clock"), AutoAdvance: r.boolean("auto_advance"),
		ShowPrompts: r.boolean("show_prompts"), PromptBell: r.boolean("prompt_bell"),
		RelaxSeconds: r.integer("relax_seconds"), ObserveSeconds: r.integer("observe_seconds"),
		MeditateSeconds: r.integer("meditate_seconds"),
	}
}

// writeTo 寫入有指定的欄位，其餘不動。
func (o Overrides) writeTo(n *mdnote.Note) error {
	return errors.Join(
		setIf(n, "rule_id", o.RuleID), setIf(n, "spread_id", o.SpreadID), setIf(n, "allow_reversed", o.AllowReversed),
		setIf(n, "animate", o.Animate), setIf(n, "details", o.Details), setIf(n, "bell", o.Bell),
		setIf(n, "show_clock", o.ShowClock), setIf(n, "auto_advance", o.AutoAdvance),
		setIf(n, "show_prompts", o.ShowPrompts), setIf(n, "prompt_bell", o.PromptBell),
		setIf(n, "relax_seconds", o.RelaxSeconds), setIf(n, "observe_seconds", o.ObserveSeconds),
		setIf(n, "meditate_seconds", o.MeditateSeconds),
	)
}

func setIf[T any](n *mdnote.Note, key string, value *T) error {
	if value == nil {
		return nil
	}
	return n.Set(key, *value)
}

// PreferenceFor 找出某範圍的偏好，沒有時為 nil。同一範圍有多篇時採用路徑在前的。
func (v *Vault) PreferenceFor(scope Scope, targetID string) (*Preference, error) {
	for _, m := range v.List(KindPreference) {
		p, err := v.Preference(m.ID)
		if err != nil {
			return nil, err
		}
		if p.Scope == scope && (scope == ScopeGlobal || p.TargetID == targetID) {
			return p, nil
		}
	}
	return nil, nil
}

// SavePreference 更新某範圍的偏好，沒有時建立一篇。只寫入有指定的欄位。
func (v *Vault) SavePreference(scope Scope, targetID, title string, o Overrides) error {
	p, err := v.PreferenceFor(scope, targetID)
	if err != nil {
		return err
	}
	if p != nil {
		_, err = v.Update(p.Ref, "", o.writeTo)
		return err
	}
	id := NewID()
	n, err := newNote(KindPreference, id, title, "")
	if err != nil {
		return err
	}
	if err := errors.Join(n.Set("scope", string(scope)), n.Set("target_id", targetID), o.writeTo(n)); err != nil {
		return err
	}
	_, err = v.create("設定", SafeName(title), id, n)
	return err
}

// newNote 建立只有標頭與標題的筆記。
func newNote(kind Kind, id, title, intro string) (*mdnote.Note, error) {
	n, err := mdnote.Parse([]byte("---\n---\n"))
	if err != nil {
		return nil, err
	}
	err = errors.Join(n.Set("schema", SchemaVersion), n.Set("kind", string(kind)), n.Set("id", id), n.Set("title", title))
	if err != nil {
		return nil, err
	}
	body := "\n# " + singleLine(title) + "\n"
	if intro != "" {
		body += "\n" + intro + "\n"
	}
	return mdnote.Parse(append(n.Bytes(), body...))
}

// create 寫入新筆記並加入索引，撞名時在檔名後加上短 ID。
func (v *Vault) create(folder, name, id string, n *mdnote.Note) (Meta, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, p := range []string{folder + "/" + name + ".md", folder + "/" + name + " " + id[:8] + ".md"} {
		version, err := v.dir.Create(p, n.Bytes())
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return Meta{}, err
		}
		m, _ := inspect(p, n.Bytes(), version)
		v.objects[m.Ref] = append(v.objects[m.Ref], *m)
		return *m, nil
	}
	return Meta{}, fmt.Errorf("%s/%s：%w", folder, name, fs.ErrExist)
}
