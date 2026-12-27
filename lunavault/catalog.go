package lunavault

import (
	"cmp"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/voilelab/lunaria/util/mdnote"
)

// Deck 是一副牌。可抽的牌由卡牌筆記決定，不看索引內文。
type Deck struct {
	Meta
	Description   string    `json:"description"`
	AllowReversed *bool     `json:"allowReversed"` // 逆位的預設，nil 表示未指定
	Problems      []Problem `json:"problems"`
}

// Card 是一張牌。
type Card struct {
	Meta
	DeckID        string    `json:"deckId"`
	CardKey       string    `json:"cardKey"` // 跨牌組的牌身分
	Order         int       `json:"order"`
	Arcana        string    `json:"arcana"`
	IsEnabled     bool      `json:"isEnabled"`
	Image         string    `json:"image"` // Vault 內的路徑
	Upright       string    `json:"upright"`
	Reversed      string    `json:"reversed"`
	Notes         string    `json:"notes"`
	Contemplation string    `json:"contemplation"`
	Problems      []Problem `json:"problems"`
}

// Slot 是一個牌位。座標為畫布百分比，角度順時針。
type Slot struct {
	Order    int     `json:"order"`
	Name     string  `json:"name"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Rotation float64 `json:"rotation"`
}

// Spread 是牌陣。
type Spread struct {
	Meta
	AspectRatio  float64   `json:"aspectRatio"`
	CardWidthPct float64   `json:"cardWidthPct"`
	Guide        string    `json:"guide"`      // 牌位連線圖
	Background   string    `json:"background"` // Vault 內的路徑
	Slots        []Slot    `json:"slots"`
	Problems     []Problem `json:"problems"`
}

// Rule 是選牌規則。
type Rule struct {
	Meta
	IncludeKeys []string  `json:"includeKeys"`
	Problems    []Problem `json:"problems"`
}

// Preference 是一層偏好。
type Preference struct {
	Meta
	Scope    Scope  `json:"scope"`
	TargetID string `json:"targetId"`
	Overrides
	LegacyDeckID string    `json:"legacyDeckId"` // 舊欄位，只作為選牌組時的預選
	Problems     []Problem `json:"problems"`
}

// Deck 讀取牌組。
func (v *Vault) Deck(id string) (*Deck, error) {
	m, n, err := v.read(Ref{KindDeck, id})
	if err != nil {
		return nil, err
	}
	r := &reader{note: n, path: m.Path}
	d := &Deck{Meta: m, AllowReversed: r.boolean("allow_reversed")}
	d.Problems = r.problems
	if h1 := n.Sections(1); len(h1) > 0 {
		d.Description = n.OwnText(h1[0])
	}
	return d, nil
}

// Card 讀取卡牌。
func (v *Vault) Card(id string) (*Card, error) {
	m, n, err := v.read(Ref{KindCard, id})
	if err != nil {
		return nil, err
	}
	return parseCard(m, n), nil
}

// Cards 依順序列出牌組的牌。個別檔案讀取失敗時仍回傳其餘的牌與錯誤。
func (v *Vault) Cards(deckID string) ([]*Card, error) {
	var out []*Card
	var errs []error
	for _, m := range v.List(KindCard) {
		c, err := v.Card(m.ID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if c.DeckID == deckID {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b *Card) int { return cmp.Compare(a.Order, b.Order) })
	return out, errors.Join(errs...)
}

func parseCard(m Meta, n *mdnote.Note) *Card {
	r := &reader{note: n, path: m.Path}
	r.require("deck_id", "card_key")
	c := &Card{
		Meta: m, DeckID: r.str("deck_id"), CardKey: r.str("card_key"),
		Order: deref(r.integer("deck_order"), 0), Arcana: r.str("arcana"),
		IsEnabled: deref(r.boolean("enabled"), true),
		Upright:   r.text("正位"), Reversed: r.text("逆位"), Notes: r.text("我的筆記"), Contemplation: r.text("觀想"),
	}
	if c.CardKey == "" {
		c.CardKey = m.ID // 自訂牌以自己的 id 辨識
	}
	for _, l := range mdnote.Links(n.Body()) {
		if l.IsImage {
			c.Image = resolveLink(m.Path, l.Target)
			break
		}
	}
	c.Problems = r.problems
	return c
}

// Spread 讀取牌陣。
func (v *Vault) Spread(id string) (*Spread, error) {
	m, n, err := v.read(Ref{KindSpread, id})
	if err != nil {
		return nil, err
	}
	return parseSpread(m, n), nil
}

func parseSpread(m Meta, n *mdnote.Note) *Spread {
	r := &reader{note: n, path: m.Path}
	r.require("aspect_ratio", "card_width_pct")
	s := &Spread{Meta: m, AspectRatio: r.number("aspect_ratio"), CardWidthPct: r.number("card_width_pct"), Guide: r.str("guide")}
	if p := r.str("background"); p != "" {
		s.Background = resolveLink(m.Path, p)
	}
	defer func() { s.Problems = r.problems }()

	var t *mdnote.Table
	if h1 := n.Sections(1); len(h1) > 0 {
		t = n.Table(h1[0])
	}
	if t == nil || len(t.Rows) == 0 {
		r.add(ProblemMissingField, "缺少牌位表格")
		return s
	}
	for i := range t.Rows {
		order, err1 := strconv.Atoi(t.Cell(i, "順序"))
		x, err2 := strconv.ParseFloat(t.Cell(i, "X"), 64)
		y, err3 := strconv.ParseFloat(t.Cell(i, "Y"), 64)
		var rotation float64
		var err4 error
		if text := t.Cell(i, "角度"); text != "" {
			rotation, err4 = strconv.ParseFloat(text, 64)
		}
		if errors.Join(err1, err2, err3, err4) != nil {
			r.add(ProblemInvalidField, "牌位表格第 %d 列的數字格式錯誤", i+1)
			continue
		}
		s.Slots = append(s.Slots, Slot{order, t.Cell(i, "牌位"), x, y, rotation})
	}
	slices.SortStableFunc(s.Slots, func(a, b Slot) int { return cmp.Compare(a.Order, b.Order) })
	for i, slot := range s.Slots {
		if slot.Order != i+1 {
			r.add(ProblemInvalidField, "牌位順序應從 1 開始連續編號")
			break
		}
	}
	return s
}

// Rule 讀取選牌規則。
func (v *Vault) Rule(id string) (*Rule, error) {
	m, n, err := v.read(Ref{KindRule, id})
	if err != nil {
		return nil, err
	}
	r := &reader{note: n, path: m.Path}
	r.require("include_keys")
	out := &Rule{Meta: m, IncludeKeys: r.list("include_keys")}
	out.Problems = r.problems
	return out, nil
}

// Preference 讀取一層偏好。
func (v *Vault) Preference(id string) (*Preference, error) {
	m, n, err := v.read(Ref{KindPreference, id})
	if err != nil {
		return nil, err
	}
	r := &reader{note: n, path: m.Path}
	p := &Preference{
		Meta: m, Scope: Scope(r.str("scope")), TargetID: r.str("target_id"),
		Overrides: r.overrides(), LegacyDeckID: r.str("deck_id"),
	}
	if !slices.Contains([]Scope{ScopeGlobal, ScopeSeries, ScopeRitual}, p.Scope) {
		r.add(ProblemInvalidField, "scope 應為 global、series 或 ritual")
	}
	p.Problems = r.problems
	return p, nil
}

// 牌位快照寫成「序號 / 名稱 / x / y / 角度」，名稱中的斜線需編碼。
var (
	slotEncode = strings.NewReplacer("%", "%25", "/", "%2F")
	slotDecode = strings.NewReplacer("%25", "%", "%2F", "/", "%2f", "/")
)

// String 產生日誌使用的牌位快照。
func (s Slot) String() string {
	num := func(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
	return strings.Join([]string{strconv.Itoa(s.Order), slotEncode.Replace(s.Name), num(s.X), num(s.Y), num(s.Rotation)}, " / ")
}

func parseSlot(text string) (Slot, error) {
	p := strings.Split(text, "/")
	if len(p) != 5 {
		return Slot{}, fmt.Errorf("應有五個部分：%s", text)
	}
	for i := range p {
		p[i] = strings.TrimSpace(p[i])
	}
	order, err1 := strconv.Atoi(p[0])
	x, err2 := strconv.ParseFloat(p[2], 64)
	y, err3 := strconv.ParseFloat(p[3], 64)
	rotation, err4 := strconv.ParseFloat(p[4], 64)
	return Slot{order, slotDecode.Replace(p[1]), x, y, rotation}, errors.Join(err1, err2, err3, err4)
}

// resolveLink 把相對連結轉成 Vault 內的路徑，外部連結或超出範圍時為空字串。
func resolveLink(from, target string) string {
	target, _, _ = strings.Cut(target, "#")
	if target == "" || strings.Contains(target, "://") || strings.HasPrefix(target, "/") || strings.HasPrefix(target, "data:") {
		return ""
	}
	p := path.Join(path.Dir(from), target)
	if p == ".." || strings.HasPrefix(p, "../") {
		return ""
	}
	return p
}
