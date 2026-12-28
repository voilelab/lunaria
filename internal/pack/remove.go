package pack

import (
	"bytes"
	"errors"
	"fmt"
	"slices"

	"github.com/voilelab/lunaria/lunavault"
)

func usedBy(title string) string { return fmt.Sprintf("「%s」仍在使用，會保留", title) }

// leaveDeletedDecks 讓使用者刪除過的牌組不會因為來源加了新牌而多出散落的卡牌。
func leaveDeletedDecks(notes []note, changes []Change) {
	isDeleted := map[string]bool{}
	for _, c := range changes {
		if c.Kind == lunavault.KindDeck && c.isAbsent() {
			isDeleted[c.ID] = true
		}
	}
	for i, n := range notes {
		if c := &changes[i]; c.Kind == lunavault.KindCard && c.Action == ActionAdd && isDeleted[n.deckID] {
			c.Action, c.Reason = ActionDeleted, "所屬的牌組已刪除"
		}
	}
}

// 儀式先決定，它使用的規則、牌陣與牌組才能一起移除；牌組要等它的卡牌決定。
var removeOrder = map[lunavault.Kind]int{lunavault.KindRitual: 0, lunavault.KindCard: 2, lunavault.KindDeck: 3}

// removals 處理來源已移除的筆記。沒改過也沒人使用才移除。
func removals(v *lunavault.Vault, in *Installed, o others, id string, inSource map[lunavault.Ref]bool) ([]Change, error) {
	var gone []Item
	for _, item := range in.Items {
		if item.Kind != KindImage && !inSource[item.Ref] {
			gone = append(gone, item)
		}
	}
	rank := func(i Item) int {
		if r, ok := removeOrder[i.Kind]; ok {
			return r
		}
		return 1
	}
	slices.SortStableFunc(gone, func(a, b Item) int { return rank(a) - rank(b) })

	u := &usage{v: v, removing: map[lunavault.Ref]bool{}}
	var out []Change
	deckOf := map[string]string{}
	keptDecks := map[string]string{}
	for _, item := range gone {
		c := Change{Ref: item.Ref, Title: item.Title, Action: ActionDetach, isTracked: true}
		m, mine, err := v.Raw(item.Ref)
		if errors.Is(err, lunavault.ErrNotFound) { // 兩邊都沒有了，不需要顯示
			c.Action = ActionSame
			out = append(out, c)
			continue
		}
		if errors.Is(err, lunavault.ErrDuplicateID) {
			c.Reason = "Vault 裡有多個檔案使用同一個 ID"
			out = append(out, c)
			continue
		}
		if err != nil {
			return nil, err
		}
		c.Title, c.Path, c.version = m.Title, m.Path, m.Version
		base, err := readBase(v, id, item.Ref)
		if err != nil {
			return nil, err
		}
		user, isUsed, err := u.of(item.Ref)
		if err != nil {
			return nil, err
		}
		switch {
		case base == nil || !bytes.Equal(base, mine):
			c.Reason = "你改過，會保留"
		case o.user(item.Ref, "") != nil:
			c.Reason = alsoIn(o.user(item.Ref, ""))
		case isUsed:
			c.Reason = usedBy(user)
		default:
			c.Action = ActionRemove
			u.removing[item.Ref] = true
		}
		switch {
		case c.Kind == lunavault.KindCard:
			deckOf[c.ID] = lunavault.CardDeck(mine)
		case c.Kind == lunavault.KindDeck && c.Action == ActionDetach:
			keptDecks[c.ID] = c.Title
		}
		out = append(out, c)
	}
	// 牌組會保留時不拆散，卡牌一起留下
	for i := range out {
		c := &out[i]
		if c.Kind != lunavault.KindCard || c.Action != ActionRemove {
			continue
		}
		if title, ok := keptDecks[deckOf[c.ID]]; ok {
			c.Action, c.Reason = ActionDetach, fmt.Sprintf("牌組「%s」會保留", title)
		}
	}
	return out, nil
}

// usage 找出誰還在使用即將移除的筆記。
type usage struct {
	v        *lunavault.Vault
	removing map[lunavault.Ref]bool
	entries  []*lunavault.Entry
	isLoaded bool
}

// of 回傳其中一個使用者的名稱。
func (u *usage) of(ref lunavault.Ref) (string, bool, error) {
	users, err := u.v.UsedBy(ref)
	if err != nil {
		return "", false, err
	}
	for _, user := range users {
		if !u.removing[user.Ref] {
			return user.Title, true, nil
		}
	}
	switch ref.Kind {
	case lunavault.KindDeck:
		return u.ofDeck(ref.ID)
	case lunavault.KindCard:
		return u.ofCard(ref.ID)
	}
	return "", false, nil
}

func (u *usage) ofDeck(id string) (string, bool, error) {
	if err := u.load(); err != nil {
		return "", false, err
	}
	for _, e := range u.entries {
		if e.Draw.DeckID == id {
			return e.Title, true, nil
		}
	}
	cards, err := u.v.Cards(id)
	if err != nil {
		return "", false, err
	}
	for _, c := range cards {
		if !u.removing[c.Ref] {
			return c.Title, true, nil
		}
	}
	return "", false, nil
}

func (u *usage) ofCard(id string) (string, bool, error) {
	if err := u.load(); err != nil {
		return "", false, err
	}
	card, err := u.v.Card(id)
	if err != nil {
		return "", false, err
	}
	for _, e := range u.entries {
		if e.Draw.DeckID != card.DeckID {
			continue
		}
		if slices.ContainsFunc(e.Draw.Cards, func(c lunavault.DrawnCard) bool { return c.IsRevealed && c.CardKey == card.CardKey }) ||
			slices.ContainsFunc(e.Draw.Hidden, func(c lunavault.HiddenCard) bool { return c.CardID == id || c.CardKey == card.CardKey }) {
			return e.Title, true, nil
		}
	}
	return "", false, nil
}

// load 讀取有抽牌的日誌。
func (u *usage) load() error {
	if u.isLoaded {
		return nil
	}
	for _, m := range u.v.List(lunavault.KindEntry) {
		e, err := u.v.Entry(m.ID)
		if err != nil {
			return err
		}
		if e.Draw != nil {
			u.entries = append(u.entries, e)
		}
	}
	u.isLoaded = true
	return nil
}
