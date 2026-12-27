package practice

import (
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"

	"github.com/voilelab/lunaria/lunavault"
)

// Plan 是抽牌前的檢查結果，Problems 為空才能開始。
type Plan struct {
	Deck      *lunavault.Deck   `json:"deck"`
	RuleTitle string            `json:"ruleTitle"`
	Spread    *lunavault.Spread `json:"spread"`
	Cards     []*lunavault.Card `json:"cards"` // 可抽的牌
	Problems  []string          `json:"problems"`

	ruleID        string
	allowReversed bool
}

// NewPlan 依設定找出可抽的牌。deckID 為空表示尚未選牌組。
func NewPlan(v *lunavault.Vault, deckID string, s Settings) (*Plan, error) {
	p := &Plan{Cards: []*lunavault.Card{}, Problems: []string{}, ruleID: s.RuleID, allowReversed: s.AllowReversed}
	fail := func(format string, args ...any) { p.Problems = append(p.Problems, fmt.Sprintf(format, args...)) }

	// 沒有指定牌陣時用牌位最少的
	if s.SpreadID == "" {
		for _, m := range v.List(lunavault.KindSpread) {
			sp, err := v.Spread(m.ID)
			if err != nil {
				return nil, err
			}
			if p.Spread == nil || len(sp.Slots) < len(p.Spread.Slots) {
				p.Spread = sp
			}
		}
	} else {
		sp, err := v.Spread(s.SpreadID)
		if err != nil && !unavailable(err) {
			return nil, err
		}
		p.Spread = sp
	}
	switch {
	case p.Spread == nil:
		fail("找不到牌陣，請重新選擇")
	case len(p.Spread.Problems) > 0 || len(p.Spread.Slots) == 0:
		fail("牌陣「%s」格式有誤：%s", p.Spread.Title, problemText(p.Spread.Problems))
	}

	var keys []string
	p.RuleTitle = "所有啟用的牌"
	if s.RuleID != RuleEnabled {
		r, err := v.Rule(s.RuleID)
		switch {
		case err == nil:
			p.RuleTitle, keys = r.Title, r.IncludeKeys
			if len(keys) == 0 {
				fail("選牌規則「%s」沒有列出任何牌", r.Title)
			}
		case unavailable(err):
			p.RuleTitle = ""
			fail("找不到選牌規則，請重新選擇")
		default:
			return nil, err
		}
	}

	if deckID == "" {
		fail("請選擇牌組")
		return p, nil
	}
	d, err := v.Deck(deckID)
	if unavailable(err) {
		fail("找不到綁定的牌組（%s），請修改儀式或重新選擇", deckID)
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	p.Deck = d
	all, err := v.Cards(deckID)
	if err != nil {
		return nil, err
	}
	if s.RuleID == RuleEnabled {
		for _, c := range all {
			if c.IsEnabled {
				p.Cards = append(p.Cards, c)
			}
		}
	} else {
		p.match(all, keys, fail)
	}
	if p.Spread != nil && len(p.Cards) < len(p.Spread.Slots) {
		fail("牌陣需要 %d 張牌，目前只有 %d 張可抽", len(p.Spread.Slots), len(p.Cards))
	}
	return p, nil
}

// match 要求每個牌身分恰好對應一張啟用的牌。
func (p *Plan) match(all []*lunavault.Card, keys []string, fail func(string, ...any)) {
	var missing, disabled, repeated []string
	seen := map[string]bool{}
	for _, key := range keys {
		if seen[key] {
			continue
		}
		seen[key] = true
		var found, off []*lunavault.Card
		for _, c := range all {
			if c.CardKey != key {
				continue
			}
			if c.IsEnabled {
				found = append(found, c)
			} else {
				off = append(off, c)
			}
		}
		switch {
		case len(found) == 1:
			p.Cards = append(p.Cards, found[0])
		case len(found) > 1:
			repeated = append(repeated, found[0].Title)
		case len(off) > 0:
			disabled = append(disabled, off[0].Title)
		default:
			missing = append(missing, key)
		}
	}
	for _, g := range []struct {
		label string
		names []string
	}{{"牌組缺少", missing}, {"已停用", disabled}, {"重複對應", repeated}} {
		if len(g.names) > 0 {
			fail("%s：%s", g.label, strings.Join(g.names, "、"))
		}
	}
	slices.SortStableFunc(p.Cards, func(a, b *lunavault.Card) int { return cmp.Compare(a.Order, b.Order) })
}

func unavailable(err error) bool {
	return errors.Is(err, lunavault.ErrNotFound) || errors.Is(err, lunavault.ErrDuplicateID)
}

func problemText(list []lunavault.Problem) string {
	if len(list) == 0 {
		return "沒有牌位"
	}
	return list[0].Message
}

// Draw 不重複地抽出牌陣所需的牌。
func (p *Plan) Draw() (lunavault.DrawRecord, error) {
	return p.draw(func(n int) (int, error) {
		v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
		if err != nil {
			return 0, err
		}
		return int(v.Int64()), nil
	})
}

func (p *Plan) draw(pick func(n int) (int, error)) (lunavault.DrawRecord, error) {
	if len(p.Problems) > 0 {
		return lunavault.DrawRecord{}, errors.New(strings.Join(p.Problems, "；"))
	}
	r := lunavault.DrawRecord{Deck: p.Deck, RuleID: p.ruleID, Spread: p.Spread, AllowReversed: p.allowReversed}
	for _, c := range p.Cards {
		r.EligibleKeys = append(r.EligibleKeys, c.CardKey)
	}
	pool := slices.Clone(p.Cards)
	for _, slot := range p.Spread.Slots {
		i, err := pick(len(pool))
		if err != nil {
			return r, err
		}
		c := pool[i]
		pool = slices.Delete(pool, i, i+1)
		h := lunavault.HiddenCard{Slot: slot.Order, CardKey: c.CardKey, Name: c.Title, CardID: c.ID}
		if p.allowReversed {
			side, err := pick(2)
			if err != nil {
				return r, err
			}
			h.IsReversed = side == 1
		}
		r.Cards = append(r.Cards, h)
	}
	return r, nil
}
