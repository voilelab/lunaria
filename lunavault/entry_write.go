package lunavault

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/voilelab/lunaria/util/mdnote"
)

var (
	// ErrAlreadyDrawn 表示這次執行已抽過牌。
	ErrAlreadyDrawn = errors.New("這次已經抽過牌")
	// ErrFinished 表示日誌已結束，不能再更新進度。
	ErrFinished = errors.New("這次練習已經結束")
)

const cardBack = "牌背"

var (
	drawColumns = []string{"順序", "牌位", "卡牌", "方向", "牌身分"}
	stepColumns = []string{"步驟", "秒數", "狀態", "觀察"}
)

// NewEntry 是開始練習時寫入的資料。
type NewEntry struct {
	Ritual      *Ritual
	StartedAt   time.Time
	DeckID      string // 預定使用的牌組
	Settings    Overrides
	Weather     string
	MoonPhase   string
	MoonPercent *int
	MoodBefore  string
	Intention   string
	StepTitles  []string
	HasDraw     bool
}

// CreateEntry 建立進行中的日誌。
func (v *Vault) CreateEntry(e NewEntry) (Meta, error) {
	at := e.StartedAt
	folder := "日誌/" + at.Format("2006/01")
	name := at.Format("2006-01-02 150405 ") + SafeName(e.Ritual.Title)
	link := fmt.Sprintf("[%s](%s)", singleLine(e.Ritual.Title), mdnote.EscapeTarget(relativeLink(folder+"/"+name+".md", e.Ritual.Path)))

	id := NewID()
	n, err := newNote(KindEntry, id, e.Ritual.Title, link)
	if err != nil {
		return Meta{}, err
	}
	for _, f := range []struct{ key, value string }{
		{"started_at", at.Format(time.RFC3339)}, {"ritual_id", e.Ritual.ID}, {"status", string(StatusInProgress)},
		{"deck_id", e.DeckID}, {"mood_before", strings.TrimSpace(e.MoodBefore)}, {"weather", e.Weather}, {"moon_phase", e.MoonPhase},
	} {
		if f.value == "" { // 未知值省略
			continue
		}
		if err := n.Set(f.key, f.value); err != nil {
			return Meta{}, err
		}
	}
	if err := errors.Join(setIf(n, "moon_illumination_pct", e.MoonPercent), n.Set("current_step", 1), e.Settings.writeTo(n)); err != nil {
		return Meta{}, err
	}

	rows := make([][]string, len(e.StepTitles))
	for i, t := range e.StepTitles {
		rows[i] = []string{singleLine(t), "", "", ""}
	}
	// 先放好所有段落，日後補寫時順序才一致
	body := "\n"
	for _, title := range []string{SectionIntention, SectionDraw, SectionExecution, SectionFeeling, SectionReview, SectionSteps} {
		if title != SectionDraw || e.HasDraw {
			body += "## " + title + "\n\n"
		}
	}
	if n, err = mdnote.Parse(append(n.Bytes(), body...)); err != nil {
		return Meta{}, err
	}
	if err := errors.Join(n.SetSection(2, SectionIntention, strings.TrimSpace(e.Intention)), n.SetSection(2, SectionSteps, mdnote.TableText(stepColumns, rows))); err != nil {
		return Meta{}, err
	}
	return v.create(folder, name, id, n)
}

// ManualEntry 是補登的紀錄。
type ManualEntry struct {
	Title       string
	RitualID    string // 可為空
	StartedAt   time.Time
	Minutes     int
	MoonPhase   string
	MoonPercent *int
	Patch       EntryPatch
}

// AddEntry 補登一篇已完成的日誌並回傳 ID。
func (v *Vault) AddEntry(e ManualEntry) (string, error) {
	title := singleLine(e.Title)
	if title == "" {
		return "", inputError("請填寫名稱")
	}
	if e.Minutes < 0 || e.Minutes > 24*60 {
		return "", inputError("時間應為 0 到 1440 分鐘")
	}
	at := e.StartedAt
	folder, name, id := "日誌/"+at.Format("2006/01"), at.Format("2006-01-02 150405 ")+SafeName(title), NewID()
	n, err := newNote(KindEntry, id, title, "")
	if err != nil {
		return "", err
	}
	if n, err = mdnote.Parse(append(n.Bytes(), "\n## "+SectionIntention+"\n\n## "+SectionExecution+"\n\n## "+SectionFeeling+"\n\n## "+SectionReview+"\n"...)); err != nil {
		return "", err
	}
	if err := errors.Join(n.Set("started_at", at.Format(time.RFC3339)), setIf(n, "ritual_id", nonEmpty(e.RitualID)), n.Set("status", string(StatusCompleted)),
		setIf(n, "moon_phase", nonEmpty(e.MoonPhase)), setIf(n, "moon_illumination_pct", e.MoonPercent), e.Patch.writeTo(n)); err != nil {
		return "", err
	}
	if e.Minutes > 0 {
		if err := n.Set("duration_seconds", e.Minutes*60); err != nil {
			return "", err
		}
	}
	_, err = v.create(folder, name, id, n)
	return id, err
}

func (v *Vault) updateRunning(id string, change func(e *Entry, n *mdnote.Note) error) error {
	_, err := v.Update(Ref{KindEntry, id}, "", func(n *mdnote.Note) error {
		e := parseEntry(Meta{}, n)
		if e.Status != StatusInProgress {
			return ErrFinished
		}
		return change(e, n)
	})
	return err
}

// DrawRecord 是抽牌當時要固定下來的內容。
type DrawRecord struct {
	Deck          *Deck
	RuleID        string
	EligibleKeys  []string
	Spread        *Spread
	AllowReversed bool
	Cards         []HiddenCard
}

// RecordDraw 寫入抽牌快照，所有牌都未翻開。
func (v *Vault) RecordDraw(id string, d DrawRecord) error {
	m, err := v.Find(Ref{KindEntry, id})
	if err != nil {
		return err
	}
	background := ""
	if d.Spread.Background != "" {
		background = relativeLink(m.Path, d.Spread.Background)
	}
	return v.updateRunning(id, func(e *Entry, n *mdnote.Note) error {
		if e.Draw != nil {
			return ErrAlreadyDrawn
		}
		slots, rows := make([]string, len(d.Spread.Slots)), make([][]string, len(d.Spread.Slots))
		for i, s := range d.Spread.Slots {
			slots[i] = s.String()
			rows[i] = []string{strconv.Itoa(s.Order), singleLine(s.Name), cardBack, "", ""}
		}
		hidden, err := json.Marshal(d.Cards) // 預設會轉義 >，不會截斷註解
		if err != nil {
			return err
		}
		return errors.Join(
			n.Set("deck_id", d.Deck.ID), n.Set("deck_name", d.Deck.Title),
			n.Set("rule_id", d.RuleID), n.Set("eligible_keys", d.EligibleKeys),
			n.Set("spread_id", d.Spread.ID), n.Set("spread_name", d.Spread.Title), n.Set("spread_slots", slots),
			n.Set("spread_ratio", d.Spread.AspectRatio), n.Set("card_width_pct", d.Spread.CardWidthPct),
			setIf(n, "spread_guide", nonEmpty(d.Spread.Guide)), setIf(n, "spread_background", nonEmpty(background)), n.Set("allow_reversed", d.AllowReversed),
			n.SetSection(2, SectionDraw, mdnote.TableText(drawColumns, rows)+"\n\n<!-- "+hiddenDirective+" "+string(hidden)+" -->"),
		)
	})
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Reveal 翻開指定牌位，把結果從註解移進表格。已翻開的略過，結束後的日誌也能翻。
func (v *Vault) Reveal(id string, slots []int) error {
	entry, err := v.Find(Ref{KindEntry, id})
	if err != nil {
		return err
	}
	cards := map[string]Meta{}
	for _, m := range v.List(KindCard) {
		cards[m.ID] = m
	}
	_, err = v.Update(entry.Ref, "", func(n *mdnote.Note) error {
		e := parseEntry(entry, n)
		if e.Draw == nil {
			return fmt.Errorf("%w：這篇日誌沒有抽牌", ErrNotFound)
		}
		rest := []HiddenCard{}
		for _, h := range e.Draw.Hidden {
			row := slices.IndexFunc(e.Draw.Cards, func(c DrawnCard) bool { return c.Slot == h.Slot })
			if !slices.Contains(slots, h.Slot) || row < 0 {
				rest = append(rest, h)
				continue
			}
			name := h.Name
			if name == "" {
				name = h.CardKey
			}
			if m, ok := cards[h.CardID]; ok {
				name = fmt.Sprintf("[%s](%s)", singleLine(name), mdnote.EscapeTarget(relativeLink(entry.Path, m.Path)))
			}
			direction := "正位"
			if h.IsReversed {
				direction = "逆位"
			}
			if err := n.SetCells(2, SectionDraw, row, map[string]string{"卡牌": name, "方向": direction, "牌身分": h.CardKey}); err != nil {
				return err
			}
		}
		if len(rest) == len(e.Draw.Hidden) {
			return nil
		}
		s, err := n.Section(2, SectionDraw)
		if err != nil {
			return err
		}
		if len(rest) == 0 {
			return n.SetDirective(s, hiddenDirective, "")
		}
		data, err := json.Marshal(rest)
		if err != nil {
			return err
		}
		return n.SetDirective(s, hiddenDirective, string(data))
	})
	return err
}

// Progress 是執行中的進度。
type Progress struct {
	CurrentStep int          `json:"currentStep"` // 從 1 起算
	IsPaused    bool         `json:"isPaused"`    // 過程中曾暫停
	Steps       []StepRecord `json:"steps"`
}

// SaveProgress 更新進行中的步驟與觀察。
func (v *Vault) SaveProgress(id string, p Progress) error {
	return v.updateRunning(id, func(e *Entry, n *mdnote.Note) error { return p.writeTo(e, n) })
}

func (p Progress) writeTo(e *Entry, n *mdnote.Note) error {
	if len(p.Steps) != len(e.Steps) {
		return fmt.Errorf("%w：執行快照的步驟數不符", ErrNotFound)
	}
	total := 0
	for i, s := range p.Steps {
		if s.Seconds != nil {
			total += *s.Seconds
		}
		if old := e.Steps[i]; s.Note == old.Note && s.Status == old.Status && deref(s.Seconds, -1) == deref(old.Seconds, -1) {
			continue
		}
		cells := map[string]string{"觀察": strings.ReplaceAll(strings.TrimSpace(strings.ReplaceAll(s.Note, "\r\n", "\n")), "\n", "<br>"), "狀態": string(s.Status)}
		if s.Seconds != nil {
			cells["秒數"] = strconv.Itoa(*s.Seconds)
		}
		if err := n.SetCells(2, SectionSteps, i, cells); err != nil {
			return err
		}
	}
	err := errors.Join(n.Set("current_step", p.CurrentStep), n.Set("duration_seconds", total))
	if p.IsPaused {
		err = errors.Join(err, n.Set("paused", true))
	}
	return err
}

// FinishEntry 結束執行並寫入感受。
func (v *Vault) FinishEntry(id string, p Progress, isEarly bool, at time.Time, patch EntryPatch) error {
	return v.updateRunning(id, func(e *Entry, n *mdnote.Note) error {
		status := StatusCompleted
		if isEarly || slices.ContainsFunc(p.Steps, func(s StepRecord) bool { return s.Status == StepEndedEarly }) {
			status = StatusEndedEarly
		}
		return errors.Join(
			p.writeTo(e, n), n.Delete("current_step"),
			n.Set("status", string(status)), n.Set("ended_at", at.Format(time.RFC3339)), patch.writeTo(n),
		)
	})
}

// Trash 把物件移到 Vault 的 .trash 資料夾，可由使用者自行復原。
func (v *Vault) Trash(ref Ref) error { return v.TrashVersion(ref, "") }

// TrashVersion 與 Trash 相同，但檔案已不是 base 版本時回傳 ErrConflict。空字串表示不核對。
func (v *Vault) TrashVersion(ref Ref, base Version) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	m, _, err := v.load(ref)
	if err != nil {
		return err
	}
	if base != "" && base != m.Version {
		return fmt.Errorf("%w：%s", ErrConflict, m.Path)
	}
	if err := v.dir.Move(m.Path, trashPath(m.Path)); err != nil {
		return err
	}
	delete(v.objects, ref)
	return nil
}
