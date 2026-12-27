package lunavault

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/voilelab/lunaria/util/mdnote"
)

const (
	stepDirective  = "lunaria-step"
	sectionPrompts = "觀想提示"
)

// StepKind 是步驟種類。
type StepKind string

const (
	StepText   StepKind = "text"
	StepTimer  StepKind = "timer"
	StepBreath StepKind = "breath"
	StepImage  StepKind = "image"
	StepTarot  StepKind = "tarot"
	StepInput  StepKind = "input"
	StepManual StepKind = "manual"
	StepStar   StepKind = "star"
)

// 註解後那行給人看的摘要，由參數產生。
var stepSummaries = map[StepKind]string{
	StepText: "文字引導", StepTimer: "倒數計時", StepBreath: "呼吸引導", StepImage: "圖片",
	StepTarot: "塔羅抽牌", StepInput: "觀察筆記", StepManual: "自由執行", StepStar: "驅逐五芒星",
}

// SettingRelax 是放鬆步驟的設定名稱。
const SettingRelax = "relax"

// 允許的講解動畫。檔案只能指定名稱，不能帶程式。
var actions = strings.Fields("rest scan breathing cross star hex angel arms lvx light axis fade lr fb spiral deal card ink off")

// MotionActions 列出步驟可使用的講解動畫 ID，不含 off。
func MotionActions() []string {
	return slices.DeleteFunc(slices.Clone(actions), func(a string) bool { return a == "off" })
}

var (
	directions = []string{"east", "south", "west", "north"}
	points     = []string{"crown", "neck", "solar", "pelvis", "feet"}
	pointNames = []string{"頭頂", "頸後", "太陽神經叢", "骨盆中央", "雙腳"}
)

// Ritual 是一份可重複使用的引導。
type Ritual struct {
	Meta
	SeriesID string    `json:"seriesId"`
	DeckID   string    `json:"deckId"` // 綁定的牌組，空白表示開始時才選
	Source   string    `json:"source"`
	Intro    string    `json:"intro"`
	Steps    []Step    `json:"steps"`
	Problems []Problem `json:"problems"`
}

// StepParams 是步驟註解中的機器參數。
type StepParams struct {
	Kind          StepKind `json:"kind"`
	Action        string   `json:"action,omitempty"`
	Seconds       int      `json:"seconds,omitempty"`
	Limit         bool     `json:"limit,omitempty"` // 可提前結束，不算中斷
	Art           bool     `json:"art,omitempty"`   // 顯示抽到的牌
	RuleID        string   `json:"rule_id,omitempty"`
	SpreadID      string   `json:"spread_id,omitempty"`
	AllowReversed *bool    `json:"allow_reversed,omitempty"`
	Direction     string   `json:"direction,omitempty"`
	Point         string   `json:"point,omitempty"`
	Setting       string   `json:"setting,omitempty"` // relax 表示秒數由放鬆偏好決定
	Hex           *int     `json:"hex,omitempty"`     // 舊欄位，改用 direction
}

// Step 是儀式的一步。
type Step struct {
	StepParams
	Title       string   `json:"title"`
	Lead        string   `json:"lead"` // 註解之前的內容，通常是相關連結
	Text        string   `json:"text"`
	Prompts     []Prompt `json:"prompts"`
	PromptsText string   `json:"promptsText"` // 提示原文，供編輯
	Image       string   `json:"image"`       // 內容開頭的圖片，Vault 內的路徑
}

// Prompt 是一則觀想提示。
type Prompt struct {
	Text  string       `json:"text"`
	From  PromptOrigin `json:"from"`
	Value float64      `json:"value"` // 秒數，percent 時為 0 到 100
}

// PromptOrigin 是提示時間的計算方式。
type PromptOrigin string

const (
	PromptAlways  PromptOrigin = "always"
	PromptStart   PromptOrigin = "start"
	PromptEnd     PromptOrigin = "end"
	PromptPercent PromptOrigin = "percent"
)

// At 回傳提示在步驟中出現的秒數。total 為 0 表示沒有計時。
func (p Prompt) At(total float64) (seconds float64, ok bool) {
	switch p.From {
	case PromptAlways:
		return 0, true
	case PromptStart:
		return p.Value, total <= 0 || p.Value < total
	case PromptEnd:
		return total - p.Value, total > 0 && p.Value <= total
	case PromptPercent:
		return total * p.Value / 100, total > 0
	}
	return 0, false
}

// Ritual 讀取儀式。
func (v *Vault) Ritual(id string) (*Ritual, error) {
	m, n, err := v.read(Ref{KindRitual, id})
	if err != nil {
		return nil, err
	}
	return parseRitual(m, n), nil
}

func parseRitual(m Meta, n *mdnote.Note) *Ritual {
	r := &reader{note: n, path: m.Path}
	out := &Ritual{Meta: m, SeriesID: r.str("series_id"), DeckID: r.str("deck_id"), Source: r.str("source")}
	if h1 := n.Sections(1); len(h1) > 0 {
		out.Intro = n.OwnText(h1[0])
	}
	tarots := 0
	for _, s := range n.Sections(2) {
		step := r.step(s)
		if step.Kind == StepTarot {
			tarots++
		}
		out.Steps = append(out.Steps, step)
	}
	if tarots > 1 {
		r.add(ProblemInvalidStep, "一個儀式最多抽一次牌")
	}
	out.Problems = r.problems
	return out
}

var stepNumber = regexp.MustCompile(`^\d+\.\s+`)

func (r *reader) step(s mdnote.Section) Step {
	step := Step{Title: stepNumber.ReplaceAllString(s.Title, "")}
	step.Kind = StepText
	bad := func(format string, args ...any) {
		r.add(ProblemInvalidStep, "步驟「"+strings.ReplaceAll(step.Title, "%", "%%")+"」："+format, args...)
	}
	step.Text = r.note.OwnText(s)
	d, err := r.note.Directive(s, stepDirective)
	switch {
	case err != nil:
		bad("註解重複，已當作文字步驟")
	case d != nil:
		var p StepParams
		if err := json.Unmarshal([]byte(d.JSON), &p); err != nil {
			bad("註解不是正確的 JSON，已當作文字步驟")
			break
		}
		step.StepParams, step.Lead, step.Text = p, d.Before, d.After
		r.normalize(&step, bad)
	}

	first, rest, _ := strings.Cut(step.Text, "\n")
	if links := mdnote.Links(first); len(links) == 1 && links[0].IsImage && strings.HasPrefix(first, "![") && strings.HasSuffix(strings.TrimSpace(first), ")") {
		if step.Image = resolveLink(r.path, links[0].Target); step.Image != "" {
			step.Text = strings.TrimSpace(rest)
		}
	}
	for _, c := range r.note.Children(s) {
		if c.Title == sectionPrompts {
			continue
		}
		step.Text = strings.TrimSpace(step.Text + "\n\n### " + c.Title + "\n\n" + r.note.Text(c))
	}
	if c, err := r.note.Child(s, sectionPrompts); err == nil {
		step.PromptsText = r.note.Text(c)
		step.Prompts = parsePrompts(step.PromptsText, bad)
	} else if errors.Is(err, mdnote.ErrDuplicateSection) {
		bad("觀想提示重複")
	}
	return step
}

// normalize 檢查參數，補上可由標題判斷的舊資料，並移除摘要行。
func (r *reader) normalize(step *Step, bad func(string, ...any)) {
	if _, ok := stepSummaries[step.Kind]; !ok {
		bad("無法辨識的種類 %q，已當作文字步驟", step.Kind)
		step.Kind = StepText
	}
	if step.Action != "" && !slices.Contains(actions, step.Action) {
		bad("無法辨識的動畫 %q", step.Action)
		step.Action = "off"
	}
	isTimed := step.Kind == StepTimer || step.Kind == StepBreath
	if step.Seconds < 0 || step.Seconds > 86400 || isTimed && step.Seconds == 0 {
		bad("秒數應為 1 到 86400")
		step.Seconds = 0
	}
	if step.Direction != "" && !slices.Contains(directions, step.Direction) {
		bad("無法辨識的方位 %q", step.Direction)
		step.Direction = ""
	}
	if step.Point != "" && !slices.Contains(points, step.Point) {
		bad("無法辨識的中柱位置 %q", step.Point)
		step.Point = ""
	}
	if step.Direction == "" && (step.Action == "star" || step.Action == "hex") {
		if step.Hex != nil && *step.Hex >= 0 && *step.Hex < len(directions) {
			step.Direction = directions[*step.Hex]
		} else {
			step.Direction = directionIn(step.Title)
		}
		if step.Direction == "" {
			bad("缺少方位 direction")
		}
	}
	if step.Setting != "" && step.Setting != SettingRelax {
		bad("無法辨識的設定 %q", step.Setting)
		step.Setting = ""
	}
	if step.Setting == "" && step.Title == "鬆開緊繃" { // 舊資料以標題辨識
		step.Setting = SettingRelax
	}
	if step.Point == "" && step.Action == "axis" { // 沒有位置時依序示範全部
		for i, name := range pointNames {
			if strings.Contains(step.Title, name) {
				step.Point = points[i]
				break
			}
		}
	}

	first, rest, _ := strings.Cut(step.Text, "\n")
	label := stepSummaries[step.Kind]
	seconds, hasSeconds := strings.CutPrefix(first, label+" · ")
	if first != label && !hasSeconds {
		return
	}
	step.Text = strings.TrimLeft(rest, "\n")
	if hasSeconds && seconds != strconv.Itoa(step.Seconds)+" 秒" {
		r.add(ProblemSummaryMismatch, "步驟「%s」的摘要是「%s」，參數是 %d 秒", step.Title, seconds, step.Seconds)
	}
}

// directionIn 從標題判斷方位，出現不只一個時視為無法判斷。
func directionIn(title string) string {
	found := ""
	for i, name := range []string{"東", "南", "西", "北"} {
		if strings.Contains(title, name) {
			if found != "" {
				return ""
			}
			found = directions[i]
		}
	}
	return found
}

var (
	listItem   = regexp.MustCompile(`^[-*+][ \t]+(.*)$`)
	promptTime = regexp.MustCompile(`^(?:(-?)(?:(\d+):)?(\d+):([0-5]\d)|(\d+(?:\.\d+)?)%)[ \t]+(.*)$`)
)

func parsePrompts(text string, bad func(string, ...any)) []Prompt {
	var out []Prompt
	for l := range strings.SplitSeq(text, "\n") {
		item := listItem.FindStringSubmatch(l)
		if item == nil {
			if t := strings.TrimSpace(l); t != "" { // 續行接在上一則
				if len(out) == 0 {
					out = append(out, Prompt{Text: t, From: PromptAlways})
				} else {
					out[len(out)-1].Text += "\n" + t
				}
			}
			continue
		}
		p := Prompt{Text: strings.TrimSpace(item[1]), From: PromptAlways}
		if m := promptTime.FindStringSubmatch(p.Text); m != nil {
			p.Text = m[6]
			if m[5] != "" {
				p.From = PromptPercent
				p.Value, _ = strconv.ParseFloat(m[5], 64)
				if p.Value > 100 {
					bad("觀想提示的百分比超過 100")
					continue
				}
			} else {
				h, _ := strconv.Atoi(m[2])
				min, _ := strconv.Atoi(m[3])
				sec, _ := strconv.Atoi(m[4])
				p.From, p.Value = PromptStart, float64(h*3600+min*60+sec)
				if m[1] == "-" {
					p.From = PromptEnd
				}
			}
		}
		out = append(out, p)
	}
	return out
}
