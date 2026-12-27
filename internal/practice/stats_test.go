package practice

import (
	"slices"
	"testing"
	"time"

	"github.com/voilelab/lunaria/lunavault"
)

func entry(at string, change func(*lunavault.Entry)) *lunavault.Entry {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		panic(err)
	}
	e := &lunavault.Entry{StartedAt: t, Status: lunavault.StatusCompleted, RitualID: "r", MoonPhase: "滿月"}
	if change != nil {
		change(e)
	}
	return e
}

func TestSummarize(t *testing.T) {
	list := []*lunavault.Entry{
		entry("2026-12-20T23:30:00+08:00", func(e *lunavault.Entry) { e.DurationSeconds = new(60) }), // UTC 仍是同一天的紀錄以當地日期計
		entry("2026-12-21T00:10:00+08:00", func(e *lunavault.Entry) { e.DurationSeconds = new(120); e.MoodBefore, e.MoodAfter = "分心", "平靜" }),
		entry("2026-12-21T09:00:00+08:00", func(e *lunavault.Entry) { e.RitualID, e.Title, e.MoonPhase = "", "散步", "自訂" }),
		entry("2026-12-22T09:00:00+08:00", func(e *lunavault.Entry) {
			e.Status = lunavault.StatusEndedEarly
			e.Draw = &lunavault.Draw{AllowReversed: new(true), Cards: []lunavault.DrawnCard{{Name: "星星", IsRevealed: true}, {Name: "月亮", IsRevealed: true, IsReversed: true}, {}}}
		}),
		entry("2026-12-25T09:00:00+08:00", nil),
		entry("2026-12-26T09:00:00+08:00", func(e *lunavault.Entry) { e.IsExample = true }),
		entry("2026-12-26T09:00:00+08:00", func(e *lunavault.Entry) { e.Status = lunavault.StatusInProgress }),
		{},
	}
	names := map[string]string{"r": "冥想"}
	s := Summarize(list, names, "", "")
	if s.Count != 5 || s.Seconds != 180 || s.TimedCount != 2 || s.Longest != 3 || s.Streak != 1 || s.From != "2026-12-20" || s.To != "2026-12-25" {
		t.Fatalf("%+v", s)
	}
	if !slices.Equal(s.Rituals, []Count{{"冥想", 4, 180}, {"散步", 1, 0}}) || s.Days[1].Count != 2 || s.Moods[0].Name != "分心 → 平靜" {
		t.Fatalf("%+v %+v %+v", s.Rituals, s.Days, s.Moods)
	}
	if s.Phases[4] != (Count{"滿月", 4, 0}) || s.Phases[8].Name != "自訂" || s.Draws != 1 || s.Upright != 1 || s.Reversed != 1 || s.Hidden != 1 || s.CanReverse != 1 || len(s.Cards) != 2 {
		t.Fatalf("%+v", s)
	}
	if s := Summarize(list, names, "2026-12-21", "2026-12-23"); s.Count != 3 || s.Streak != 2 {
		t.Fatalf("昨天有練習時應保留連續天數：%+v", s)
	}
	if s := Summarize(list, names, "2026-12-01", "2026-12-24"); s.Streak != 0 || s.Longest != 3 {
		t.Fatalf("%+v", s)
	}
	if s := Summarize(nil, nil, "", ""); s.Count != 0 || len(s.Phases) != 8 {
		t.Fatalf("%+v", s)
	}
}
