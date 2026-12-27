package lunavault

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/voilelab/lunaria/util/mdnote"
	"github.com/voilelab/lunaria/util/safefs"
)

// 日誌的段落名稱。
const (
	SectionIntention = "意圖"
	SectionExecution = "執行紀錄"
	SectionDraw      = "抽牌結果"
	SectionFeeling   = "當下感受"
	SectionReview    = "後續回顧"
	SectionSteps     = "執行快照"
)

const hiddenDirective = "lunaria-hidden"

// Status 是執行狀態。
type Status string

const (
	StatusDraft      Status = "draft"
	StatusInProgress Status = "in_progress"
	StatusCompleted  Status = "completed"
	StatusEndedEarly Status = "ended_early"
)

// Entry 是一次執行。指標欄位為 nil 表示當時沒有記錄。
type Entry struct {
	Meta
	StartedAt       time.Time  `json:"startedAt"` // 保留原本的時區
	EndedAt         *time.Time `json:"endedAt"`
	RitualID        string     `json:"ritualId"`
	DeckID          string     `json:"deckId"`
	Status          Status     `json:"status"`
	IsExample       bool       `json:"isExample"`
	Tags            []string   `json:"tags"`
	DurationSeconds *int       `json:"durationSeconds"`
	IsPaused        bool       `json:"isPaused"`    // 過程中曾暫停
	CurrentStep     int        `json:"currentStep"` // 進行中的步驟，從 1 起算
	MoonPercent     *int       `json:"moonPercent"`
	Weather         string     `json:"weather"`
	MoonPhase       string     `json:"moonPhase"`
	MoodBefore      string     `json:"moodBefore"`
	MoodAfter       string     `json:"moodAfter"`

	Draw *Draw `json:"draw"` // 沒有抽牌時為 nil
	// Settings 是執行當時的設定快照。
	Settings Overrides `json:"settings"`

	Intention string       `json:"intention"`
	Execution string       `json:"execution"`
	Feeling   string       `json:"feeling"`
	Review    string       `json:"review"`
	Steps     []StepRecord `json:"steps"`
	Problems  []Problem    `json:"problems"`
}

// Draw 是抽牌當時的快照。
type Draw struct {
	DeckID        string      `json:"deckId"`
	DeckName      string      `json:"deckName"`
	RuleID        string      `json:"ruleId"`
	EligibleKeys  []string    `json:"eligibleKeys"`
	SpreadID      string      `json:"spreadId"`
	SpreadName    string      `json:"spreadName"`
	SpreadRatio   float64     `json:"spreadRatio"`
	CardWidthPct  float64     `json:"cardWidthPct"`
	Guide         string      `json:"guide"`
	Background    string      `json:"background"`
	AllowReversed *bool       `json:"allowReversed"`
	Slots         []Slot      `json:"slots"`
	Cards         []DrawnCard `json:"cards"`

	// Hidden 是未翻開的牌，不輸出給畫面。
	Hidden []HiddenCard `json:"-"`
}

// DrawnCard 是抽牌結果的一列。未翻開時只有牌位。
type DrawnCard struct {
	Slot       int    `json:"slot"`
	Position   string `json:"position"`
	IsRevealed bool   `json:"isRevealed"`
	CardKey    string `json:"cardKey"`
	Name       string `json:"name"` // 當時的牌名
	Path       string `json:"path"` // 卡牌筆記，可能已搬移
	IsReversed bool   `json:"isReversed"`
}

// HiddenCard 是已抽出但未翻開的牌。
type HiddenCard struct {
	Slot       int    `json:"slot"`
	CardKey    string `json:"card_key"`
	IsReversed bool   `json:"reversed"`
	Name       string `json:"name,omitempty"`
	CardID     string `json:"card_id,omitempty"`
}

// StepStatus 是步驟的完成狀態。
type StepStatus string

const (
	StepPending    StepStatus = ""
	StepDone       StepStatus = "完成"
	StepEndedEarly StepStatus = "提前結束"
)

// StepRecord 是執行快照的一列。
type StepRecord struct {
	Title   string     `json:"title"`
	Seconds *int       `json:"seconds"` // 實際花費
	Status  StepStatus `json:"status"`
	Note    string     `json:"note"`
}

// Entry 讀取日誌。
func (v *Vault) Entry(id string) (*Entry, error) {
	m, n, err := v.read(Ref{KindEntry, id})
	if err != nil {
		return nil, err
	}
	return parseEntry(m, n), nil
}

func parseEntry(m Meta, n *mdnote.Note) *Entry {
	r := &reader{note: n, path: m.Path}
	e := &Entry{
		Meta: m, RitualID: r.str("ritual_id"), DeckID: r.str("deck_id"), Status: Status(r.str("status")),
		IsExample: deref(r.boolean("example"), false), Tags: r.list("tags"),
		DurationSeconds: r.integer("duration_seconds"), IsPaused: deref(r.boolean("paused"), false),
		CurrentStep: deref(r.integer("current_step"), 0), MoonPercent: r.integer("moon_illumination_pct"),
		Settings: r.overrides(),
		Weather:  r.str("weather"), MoonPhase: r.str("moon_phase"),
		MoodBefore: r.str("mood_before"), MoodAfter: r.str("mood_after"),
		Intention: r.text(SectionIntention), Execution: r.text(SectionExecution),
		Feeling: r.text(SectionFeeling), Review: r.text(SectionReview),
	}
	r.require("started_at")
	if t := r.time("started_at"); t != nil {
		e.StartedAt = *t
	}
	e.EndedAt = r.time("ended_at")
	switch e.Status {
	case "":
		e.Status = StatusDraft
	case StatusDraft, StatusInProgress, StatusCompleted, StatusEndedEarly:
	default:
		r.add(ProblemInvalidField, "無法辨識的 status：%s", e.Status)
		e.Status = StatusDraft
	}
	e.Draw = r.draw()
	if t := r.table(SectionSteps); t != nil {
		for i := range t.Rows {
			s := StepRecord{Title: t.Cell(i, "步驟"), Status: StepStatus(t.Cell(i, "狀態")), Note: strings.ReplaceAll(t.Cell(i, "觀察"), "<br>", "\n")}
			if text := t.Cell(i, "秒數"); text != "" {
				if sec, err := strconv.Atoi(text); err == nil {
					s.Seconds = &sec
				} else {
					r.add(ProblemInvalidField, "執行快照第 %d 列的秒數不是整數", i+1)
				}
			}
			e.Steps = append(e.Steps, s)
		}
	}
	e.Problems = r.problems
	return e
}

func (r *reader) time(key string) *time.Time {
	s := r.str(key)
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		r.add(ProblemInvalidField, "%s 應為含時區的日期時間", key)
		return nil
	}
	return &t
}

func (r *reader) draw() *Draw {
	s, ok := r.section(SectionDraw)
	if !r.note.Has("spread_slots") && (!ok || r.note.Table(s) == nil) { // 有段落但還沒抽牌
		return nil
	}
	d := &Draw{
		DeckID: r.str("deck_id"), DeckName: r.str("deck_name"), RuleID: r.str("rule_id"),
		EligibleKeys: r.list("eligible_keys"), SpreadID: r.str("spread_id"), SpreadName: r.str("spread_name"),
		SpreadRatio: r.number("spread_ratio"), CardWidthPct: r.number("card_width_pct"),
		Guide: r.str("spread_guide"), Background: resolveLink(r.path, r.str("spread_background")), AllowReversed: r.boolean("allow_reversed"),
	}
	for _, text := range r.list("spread_slots") {
		slot, err := parseSlot(text)
		if err != nil {
			r.add(ProblemInvalidField, "spread_slots 格式錯誤：%s", text)
			continue
		}
		d.Slots = append(d.Slots, slot)
	}
	if !ok {
		return d
	}

	comment, err := r.note.Directive(s, hiddenDirective)
	if err != nil {
		r.add(ProblemDuplicateBlock, "%v", err)
	} else if comment != nil {
		if err := json.Unmarshal([]byte(comment.JSON), &d.Hidden); err != nil {
			r.add(ProblemInvalidField, "未翻開的牌無法讀取")
		}
	}
	t := r.note.Table(s)
	if t == nil {
		return d
	}
	for i := range t.Rows {
		c := DrawnCard{Slot: i + 1, Position: t.Cell(i, "牌位")}
		if text := t.Cell(i, "順序"); text != "" {
			if c.Slot, err = strconv.Atoi(text); err != nil {
				r.add(ProblemInvalidField, "抽牌結果第 %d 列的順序不是整數", i+1)
				c.Slot = i + 1
			}
		}
		isHidden := slices.ContainsFunc(d.Hidden, func(h HiddenCard) bool { return h.Slot == c.Slot })
		if name := t.Cell(i, "卡牌"); !isHidden && name != "" && name != "牌背" {
			c.IsRevealed, c.Name, c.CardKey = true, name, t.Cell(i, "牌身分")
			if links := mdnote.Links(name); len(links) > 0 {
				c.Name, c.Path = links[0].Text, resolveLink(r.path, links[0].Target)
			}
			switch dir := t.Cell(i, "方向"); dir {
			case "逆位":
				c.IsReversed = true
			case "正位":
			default:
				r.add(ProblemInvalidField, "抽牌結果第 %d 列的方向應為正位或逆位", i+1)
			}
		}
		d.Cards = append(d.Cards, c)
	}
	return d
}

// EntryPatch 是可事後修改的日誌欄位，nil 表示不變。
type EntryPatch struct {
	Weather    *string `json:"weather"`
	MoodBefore *string `json:"moodBefore"`
	MoodAfter  *string `json:"moodAfter"`
	Intention  *string `json:"intention"`
	Execution  *string `json:"execution"`
	Feeling    *string `json:"feeling"`
	Review     *string `json:"review"`
}

// PatchEntry 只改指定的欄位與段落。
func (v *Vault) PatchEntry(id string, base safefs.Version, p EntryPatch) (Meta, error) {
	return v.Update(Ref{KindEntry, id}, base, p.writeTo)
}

func (p EntryPatch) writeTo(n *mdnote.Note) error {
	for _, f := range []struct {
		key   string
		value *string
	}{{"weather", p.Weather}, {"mood_before", p.MoodBefore}, {"mood_after", p.MoodAfter}} {
		if f.value == nil {
			continue
		}
		value := strings.TrimSpace(*f.value)
		if value == "" { // 未知值省略
			if err := n.Delete(f.key); err != nil {
				return err
			}
			continue
		}
		if err := n.Set(f.key, value); err != nil {
			return err
		}
	}
	for _, s := range []struct {
		title string
		text  *string
	}{{SectionIntention, p.Intention}, {SectionExecution, p.Execution}, {SectionFeeling, p.Feeling}, {SectionReview, p.Review}} {
		if s.text == nil {
			continue
		}
		if err := n.SetSection(2, s.title, strings.TrimSpace(*s.text)); err != nil {
			return err
		}
	}
	return nil
}

// AppendReview 追加一則有時間的回顧，保留既有內容。
func (v *Vault) AppendReview(id string, at time.Time, text string) (Meta, error) {
	return v.Update(Ref{KindEntry, id}, "", func(n *mdnote.Note) error {
		if strings.TrimSpace(text) == "" {
			return nil
		}
		return n.AppendSection(2, SectionReview, "### "+at.Format("2006-01-02 15:04")+"\n\n"+strings.TrimSpace(text))
	})
}
