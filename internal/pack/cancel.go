package pack

import (
	"slices"

	"github.com/voilelab/lunaria/lunavault"
)

// linkAdded 讓卡牌跟著牌組取消，避免留下散落的卡牌。
func linkAdded(notes []note, changes []Change) {
	for i, n := range notes {
		deck := lunavault.Ref{Kind: lunavault.KindDeck, ID: n.deckID}
		if n.Kind == lunavault.KindCard && slices.ContainsFunc(notes, func(d note) bool { return d.Ref == deck }) {
			changes[i].Links = []lunavault.Ref{deck}
		}
	}
}

// imageLinks 列出來源中引用某張圖片、且會匯入的筆記。
func imageLinks(notes []note, changes []Change, p string) []lunavault.Ref {
	var out []lunavault.Ref
	for i, n := range notes {
		if a := changes[i].Action; a != ActionDeleted && a != ActionOwned && slices.Contains(n.images, p) {
			out = append(out, n.Ref)
		}
	}
	return out
}

// linkRemoved 記下即將移除的筆記之間的引用：使用者保留其中一個時，它用到的也要留下，牌組與卡牌不拆散。
func linkRemoved(v *lunavault.Vault, removed []Change, deckOf map[string]string) error {
	isRemoving := map[lunavault.Ref]bool{}
	cards := map[string][]lunavault.Ref{}
	for _, c := range removed {
		if c.Action != ActionRemove {
			continue
		}
		isRemoving[c.Ref] = true
		if c.Kind == lunavault.KindCard {
			cards[deckOf[c.ID]] = append(cards[deckOf[c.ID]], c.Ref)
		}
	}
	for i := range removed {
		c := &removed[i]
		if c.Action != ActionRemove {
			continue
		}
		if deck := (lunavault.Ref{Kind: lunavault.KindDeck, ID: deckOf[c.ID]}); c.Kind == lunavault.KindCard && isRemoving[deck] {
			c.Links = append(c.Links, deck)
		}
		if c.Kind == lunavault.KindDeck {
			c.Links = append(c.Links, cards[c.ID]...)
		}
		users, err := v.UsedBy(c.Ref)
		if err != nil {
			return err
		}
		for _, u := range users {
			if isRemoving[u.Ref] {
				c.Links = append(c.Links, u.Ref)
			}
		}
	}
	return nil
}

// imageLosers 列出目前引用各圖片、但會被更新或移除的筆記。
func imageLosers(v *lunavault.Vault, changes []Change) (map[string][]lunavault.Ref, error) {
	out := map[string][]lunavault.Ref{}
	for _, c := range changes {
		if c.Kind == KindImage || c.Action != ActionUpdate && c.Action != ActionMerge && c.Action != ActionRemove {
			continue
		}
		m, data, err := v.Raw(c.Ref)
		if err != nil {
			return nil, err
		}
		for _, p := range lunavault.Images(m.Path, data) {
			out[p] = append(out[p], c.Ref)
		}
	}
	return out, nil
}

// canceled 加上受牽連的物件。與 PackDialog.vue 的規則一致。
func (p *Plan) canceled(cancel []lunavault.Ref) map[lunavault.Ref]bool {
	out := map[lunavault.Ref]bool{}
	is := func(ref lunavault.Ref) bool { return out[ref] }
	for isChanged := true; isChanged; {
		isChanged = false
		for _, c := range p.Changes {
			if out[c.Ref] {
				continue
			}
			isCanceled := slices.Contains(cancel, c.Ref)
			switch c.Action {
			case ActionUpdate, ActionMerge:
			case ActionAdd:
				isCanceled = isCanceled || len(c.Links) > 0 && !slices.ContainsFunc(c.Links, func(r lunavault.Ref) bool { return !out[r] })
			case ActionRemove:
				isCanceled = isCanceled || slices.ContainsFunc(c.Links, is)
			default:
				continue
			}
			if isCanceled {
				out[c.Ref], isChanged = true, true
			}
		}
	}
	return out
}

// cancel 只更新紀錄：取消的新增視同刪除過，取消的更新視同使用者改過，取消的移除不再追蹤。
func (c Change) cancel(v *lunavault.Vault, in *Installed) error { return c.track(v, in) }
