package lunavault

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/voilelab/lunaria/util/mdnote"
)

// StepEdit 是步驟的編輯內容。
type StepEdit struct {
	StepParams
	// Source 是原本的步驟序號（從 0 起算），新增的步驟為 -1。
	Source      int    `json:"source"`
	Title       string `json:"title"`
	Lead        string `json:"lead"`
	Text        string `json:"text"`
	PromptsText string `json:"promptsText"` // 每行一則，可在開頭寫時間
	Image       string `json:"image"`       // Vault 內的路徑
}

// RitualEdit 是儀式的編輯內容，ID 為空時建立新儀式。
type RitualEdit struct {
	ID       string     `json:"id"`
	Version  Version    `json:"version"`
	Title    string     `json:"title"`
	Intro    string     `json:"intro"`
	DeckID   string     `json:"deckId"`
	SeriesID string     `json:"seriesId"` // 只在建立時使用
	Source   string     `json:"source"`   // 只在建立時使用
	Steps    []StepEdit `json:"steps"`
}

func (in RitualEdit) check() error {
	if singleLine(in.Title) == "" {
		return inputError("請填寫儀式名稱")
	}
	if len(in.Steps) == 0 {
		return inputError("至少要有一個步驟")
	}
	tarots := 0
	seen := map[int]bool{}
	for i, s := range in.Steps {
		if singleLine(s.Title) == "" {
			return inputError("請填寫第 %d 步的標題", i+1)
		}
		if s.Source >= 0 && seen[s.Source] {
			return inputError("第 %d 步的來源重複", i+1)
		}
		seen[s.Source] = true
		if s.Kind == StepTarot {
			tarots++
		}
		if (s.Kind == StepTimer || s.Kind == StepBreath) && (s.Seconds < 1 || s.Seconds > 86400) {
			return inputError("「%s」的時間應為 1 到 86400 秒", s.Title)
		}
		if s.Kind == StepImage && s.Image == "" {
			return inputError("請替「%s」選一張圖片", s.Title)
		}
	}
	if tarots > 1 {
		return inputError("一個儀式最多抽一次牌")
	}
	return nil
}

// SaveRitual 儲存儀式並回傳 ID。沒改過的步驟保留原文。
func (v *Vault) SaveRitual(in RitualEdit) (string, error) {
	if err := in.check(); err != nil {
		return "", err
	}
	if in.ID != "" {
		m, err := v.Find(Ref{KindRitual, in.ID})
		if err != nil {
			return "", err
		}
		_, err = v.Update(m.Ref, in.Version, func(n *mdnote.Note) error {
			if err := errors.Join(rename(n, in.Title), setOrDelete(n, "deck_id", in.DeckID)); err != nil {
				return err
			}
			if h1 := n.Sections(1); len(h1) > 0 && n.OwnText(h1[0]) != strings.TrimSpace(in.Intro) {
				if err := setIntro(n, strings.TrimSpace(in.Intro)); err != nil {
					return err
				}
			}
			return writeSteps(n, m.Path, in.Steps)
		})
		return in.ID, err
	}

	title, id := singleLine(in.Title), NewID()
	n, err := newNote(KindRitual, id, title, "")
	if err != nil {
		return "", err
	}
	if err := errors.Join(setIntro(n, strings.TrimSpace(in.Intro)), setOrDelete(n, "series_id", in.SeriesID), setOrDelete(n, "deck_id", in.DeckID), setOrDelete(n, "source", in.Source)); err != nil {
		return "", err
	}
	for i := range in.Steps {
		in.Steps[i].Source = -1
	}
	const folder = "儀式/自訂"
	if err := writeSteps(n, folder+"/x.md", in.Steps); err != nil {
		return "", err
	}
	_, err = v.create(folder, SafeName(title), id, n)
	return id, err
}

func writeSteps(n *mdnote.Note, at string, steps []StepEdit) error {
	old := parseRitual(Meta{Path: at}, n)
	sections := n.Sections(2)
	chunks := make([]string, len(steps))
	isSame := len(steps) == len(sections)
	for i, s := range steps {
		if s.Source >= len(sections) {
			return fmt.Errorf("%w：第 %d 步的來源不存在", ErrConflict, i+1)
		}
		if s.Source < 0 || !s.equal(old.Steps[s.Source]) {
			chunk, err := s.chunk(i, at, s.unknownParams(n, sections))
			if err != nil {
				return err
			}
			chunks[i], isSame = chunk, false
			continue
		}
		// 內容沒改，只在順序不同時更新編號
		chunk := n.Raw(sections[s.Source])
		if number := stepNumber.FindString(sections[s.Source].Title); number != "" && s.Source != i {
			chunk = strings.Replace(chunk, number, strconv.Itoa(i+1)+". ", 1)
		}
		chunks[i] = chunk
		isSame = isSame && s.Source == i
	}
	if isSame {
		return nil
	}
	return n.ReplaceSections(2, chunks)
}

func (s StepEdit) equal(old Step) bool {
	a, _ := json.Marshal(s.StepParams)
	b, _ := json.Marshal(old.StepParams)
	return string(a) == string(b) && singleLine(s.Title) == old.Title && strings.TrimSpace(s.Text) == strings.TrimSpace(old.Text) &&
		strings.TrimSpace(s.PromptsText) == strings.TrimSpace(old.PromptsText) && s.Image == old.Image
}

// unknownParams 取出原註解中 App 不認得的參數，改寫時一併保留。
func (s StepEdit) unknownParams(n *mdnote.Note, sections []mdnote.Section) map[string]json.RawMessage {
	if s.Source < 0 {
		return nil
	}
	d, err := n.Directive(sections[s.Source], stepDirective)
	if err != nil || d == nil {
		return nil
	}
	var all map[string]json.RawMessage
	if json.Unmarshal([]byte(d.JSON), &all) != nil {
		return nil
	}
	for _, key := range []string{"kind", "action", "seconds", "limit", "art", "rule_id", "spread_id", "allow_reversed", "direction", "point", "setting", "hex"} {
		delete(all, key)
	}
	return all
}

// chunk 產生步驟的 Markdown。
func (s StepEdit) chunk(index int, at string, unknown map[string]json.RawMessage) (string, error) {
	p := s.StepParams
	p.Hex = nil // 改用 direction
	if p.Kind != StepTimer && p.Kind != StepBreath {
		p.Seconds, p.Limit = 0, false
	}
	if p.Kind != StepTarot {
		p.RuleID, p.SpreadID, p.AllowReversed = "", "", nil
	}
	if p.Action != "star" && p.Action != "hex" {
		p.Direction = ""
	}
	if p.Action != "axis" {
		p.Point = ""
	}
	params, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	text := string(params)
	for _, key := range slices.Sorted(maps.Keys(unknown)) {
		name, _ := json.Marshal(key)
		text = strings.TrimSuffix(text, "}") + "," + string(name) + ":" + string(unknown[key]) + "}"
	}
	label := stepSummaries[p.Kind]
	if label == "" {
		return "", inputError("無法辨識的步驟種類 %q", p.Kind)
	}
	if p.Seconds > 0 {
		label += fmt.Sprintf(" · %d 秒", p.Seconds)
	}
	title := singleLine(s.Title)
	parts := []string{fmt.Sprintf("## %d. %s", index+1, title), "<!-- " + stepDirective + " " + text + " -->", label}
	if s.Lead != "" {
		parts = slices.Insert(parts, 1, s.Lead)
	}
	if s.Image != "" {
		parts = append(parts, fmt.Sprintf("![%s](%s)", title, mdnote.EscapeTarget(relativeLink(at, s.Image))))
	}
	if body := strings.TrimSpace(s.Text); body != "" {
		parts = append(parts, body)
	}
	if prompts := promptLines(s.PromptsText); prompts != "" {
		parts = append(parts, "### "+sectionPrompts, prompts)
	}
	return strings.Join(parts, "\n\n"), nil
}

// promptLines 把每行一則的提示整理成清單，縮排的續行保留。
func promptLines(text string) string {
	var out []string
	for l := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		switch {
		case strings.TrimSpace(l) == "":
		case listItem.MatchString(l) || l[0] == ' ' && len(out) > 0:
			out = append(out, strings.TrimRight(l, " "))
		default:
			out = append(out, "- "+strings.TrimSpace(l))
		}
	}
	return strings.Join(out, "\n")
}
