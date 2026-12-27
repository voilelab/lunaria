package practice

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/voilelab/lunaria/lunavault"
)

// Count 是一項次數統計。
type Count struct {
	Name    string `json:"name"`
	Count   int    `json:"count"`
	Seconds int    `json:"seconds"` // 只有儀式分布使用
}

// Stats 是一段期間的練習統計，日期以紀錄當時的時區計算。
type Stats struct {
	From         string  `json:"from"`
	To           string  `json:"to"`
	Count        int     `json:"count"`
	Seconds      int     `json:"seconds"`
	TimedCount   int     `json:"timedCount"` // 有記錄時間的筆數
	Days         []Count `json:"days"`       // 有練習的日期，由早到晚
	Streak       int     `json:"streak"`     // 到期間最後一天為止的連續天數
	Longest      int     `json:"longest"`
	Rituals      []Count `json:"rituals"`
	Phases       []Count `json:"phases"`
	Moods        []Count `json:"moods"`
	Draws        int     `json:"draws"`
	Upright      int     `json:"upright"`
	Reversed     int     `json:"reversed"`
	Hidden       int     `json:"hidden"`
	Cards        []Count `json:"cards"`
	CanReverse   int     `json:"canReverse"` // 允許逆位的次數
	OnlyUpright  int     `json:"onlyUpright"`
	UnknownSides int     `json:"unknownSides"` // 沒有記錄逆位設定的次數
}

var moonPhases = []string{"新月", "娥眉月", "上弦月", "盈凸月", "滿月", "虧凸月", "下弦月", "殘月"}

// Summarize 統計 from 到 to（含）的紀錄，空字串表示不限。範例、草稿與進行中的紀錄不計。
func Summarize(entries []*lunavault.Entry, rituals map[string]string, from, to string) Stats {
	s := Stats{From: from, To: to}
	days, byRitual, phases, moods, cards := tally{}, tally{}, tally{}, tally{}, tally{}
	for _, name := range moonPhases {
		phases[name] = &Count{Name: name}
	}
	for _, e := range entries {
		day := e.StartedAt.Format(time.DateOnly)
		if e.IsExample || e.StartedAt.IsZero() || e.Status != lunavault.StatusCompleted && e.Status != lunavault.StatusEndedEarly ||
			from != "" && day < from || to != "" && day > to {
			continue
		}
		s.Count++
		days.add(day, 0)
		seconds := 0
		if e.DurationSeconds != nil {
			seconds = max(0, *e.DurationSeconds)
			s.TimedCount++
			s.Seconds += seconds
		}
		name := rituals[e.RitualID]
		if name == "" {
			name = e.Title
		}
		byRitual.add(name, seconds)
		if e.MoonPhase != "" {
			phases.add(e.MoonPhase, 0)
		}
		if before, after := strings.TrimSpace(e.MoodBefore), strings.TrimSpace(e.MoodAfter); before != "" && after != "" {
			moods.add(before+" → "+after, 0)
		}
		if e.Draw == nil {
			continue
		}
		s.Draws++
		switch {
		case e.Draw.AllowReversed == nil:
			s.UnknownSides++
		case *e.Draw.AllowReversed:
			s.CanReverse++
		default:
			s.OnlyUpright++
		}
		for _, c := range e.Draw.Cards {
			switch {
			case !c.IsRevealed:
				s.Hidden++
				continue
			case c.IsReversed:
				s.Reversed++
			default:
				s.Upright++
			}
			cards.add(c.Name, 0)
		}
	}
	s.Rituals, s.Moods, s.Cards = byRitual.ranked(), moods.ranked(), cards.ranked()
	for _, name := range moonPhases { // 固定依月相順序
		s.Phases = append(s.Phases, *phases[name])
		delete(phases, name)
	}
	s.Phases = append(s.Phases, phases.ranked()...)
	s.Days = days.ranked()
	slices.SortFunc(s.Days, func(a, b Count) int { return strings.Compare(a.Name, b.Name) })
	if s.From == "" && len(s.Days) > 0 {
		s.From = s.Days[0].Name
	}
	if s.To == "" && len(s.Days) > 0 {
		s.To = s.Days[len(s.Days)-1].Name
	}
	s.streaks()
	return s
}

func (s *Stats) streaks() {
	run, last := 0, ""
	for _, d := range s.Days {
		if last != "" && nextDay(last) == d.Name {
			run++
		} else {
			run = 1
		}
		s.Longest = max(s.Longest, run)
		last = d.Name
	}
	// 今天還沒練習時，連續天數算到昨天
	if last != "" && (last == s.To || nextDay(last) == s.To) {
		s.Streak = run
	}
}

func nextDay(day string) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, 1).Format(time.DateOnly)
}

type tally map[string]*Count

func (t tally) add(name string, seconds int) {
	if t[name] == nil {
		t[name] = &Count{Name: name}
	}
	t[name].Count++
	t[name].Seconds += seconds
}

// ranked 由多到少排列，同次數時依名稱。
func (t tally) ranked() []Count {
	out := make([]Count, 0, len(t))
	for _, c := range t {
		out = append(out, *c)
	}
	slices.SortFunc(out, func(a, b Count) int { return cmp.Or(cmp.Compare(b.Count, a.Count), strings.Compare(a.Name, b.Name)) })
	return out
}
