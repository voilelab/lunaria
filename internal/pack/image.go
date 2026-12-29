package pack

import (
	"errors"
	"io/fs"
	"path"
	"slices"

	"github.com/voilelab/lunaria/lunavault"
	"github.com/voilelab/lunaria/util/safefs"
)

// place 是一篇筆記引用圖片時，圖片在 Vault 內應有的位置。
type place struct {
	path    string
	isUnset bool // 筆記不會匯入，不需要這張圖
}

// locate 依筆記在 Vault 的位置換算圖片位置。使用者搬過整個牌組時，新圖才會放對地方。
// changes 與 notes 的順序相同。
func locate(notes []note, changes []Change) map[string][]place {
	out := map[string][]place{}
	for i, n := range notes {
		c := changes[i]
		at := lunavault.Images(c.Path, n.data)
		for k, name := range n.images {
			if name != "" && at[k] != "" {
				out[name] = append(out[name], place{at[k], c.Action == ActionDeleted || c.Action == ActionOwned})
			}
		}
	}
	return out
}

func hasImage(v *lunavault.Vault, p string) bool {
	_, _, _, err := v.Image(p)
	return err == nil
}

// compareImage 與 compare 規則相同，但以路徑對應、以版本代替 base。
func compareImage(v *lunavault.Vault, in *Installed, o others, img image, places []place) (Change, error) {
	ref := lunavault.Ref{Kind: KindImage, ID: img.path}
	item, isTracked := in.find(ref)
	c := Change{Ref: ref, Title: path.Base(img.path), Path: img.path, image: &img, isTracked: isTracked}
	var paths []string
	if isTracked {
		paths = append(paths, item.Path)
	}
	for _, p := range places {
		paths = append(paths, p.path)
	}
	if len(paths) > 0 {
		c.Path = paths[0]
	}
	if i := slices.IndexFunc(paths, func(p string) bool { return hasImage(v, p) }); i >= 0 {
		c.Path = paths[i]
	}

	_, _, mine, err := v.Image(c.Path)
	theirs := img.version
	owner := o.owner(ref, c.Path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if owner != nil {
			c.setOwned(owner, false)
			return c, nil
		}
		c.Action = ActionAdd
		if isTracked {
			c.Action = ActionDeleted
		} else if len(places) > 0 && !slices.ContainsFunc(places, func(p place) bool { return !p.isUnset }) {
			c.Action, c.Reason = ActionDeleted, "沒有匯入使用它的筆記"
		}
		return c, nil
	case errors.Is(err, safefs.ErrPath):
		c.Action, c.Reason = ActionBlocked, "Vault 的同一路徑不是一般檔案"
		return c, nil
	case err != nil:
		return c, err
	}
	c.version = mine
	switch {
	case owner != nil:
		c.setOwned(owner, mine == theirs)
	case mine == theirs:
		c.Action = ActionSame
	case isTracked && mine == item.Version:
		c.Action = ActionUpdate
	case isTracked && theirs == item.Version:
		c.Action = ActionKeep
	default:
		c.Action = ActionConflict
	}
	return c, nil
}

// imageRemovals 處理來源已移除的圖片。沒換過也沒有筆記引用才移除。
func imageRemovals(v *lunavault.Vault, in *Installed, o others, inSource map[lunavault.Ref]bool, changes []Change) ([]Change, error) {
	var out []Change
	var users map[string]string
	var links map[string][]lunavault.Ref
	for _, item := range in.Items {
		if item.Kind != KindImage || inSource[item.Ref] {
			continue
		}
		c := Change{Ref: item.Ref, Title: item.Title, Path: item.Path, Action: ActionDetach, isTracked: true}
		_, _, mine, err := v.Image(item.Path)
		if errors.Is(err, fs.ErrNotExist) {
			c.Action = ActionSame
			out = append(out, c)
			continue
		}
		if err != nil {
			return nil, err
		}
		if users == nil {
			if users, err = imageUsers(v, changes); err != nil {
				return nil, err
			}
			if links, err = imageLosers(v, changes); err != nil {
				return nil, err
			}
		}
		c.version = mine
		title, isUsed := users[item.Path]
		switch {
		case mine != item.Version:
			c.Reason = "你換過，會保留"
		case o.user(item.Ref, item.Path) != nil:
			c.Reason = alsoIn(o.user(item.Ref, item.Path))
		case isUsed:
			c.Reason = usedBy(title)
		default:
			c.Action, c.Links = ActionRemove, links[item.Path]
		}
		out = append(out, c)
	}
	return out, nil
}

// imageUsers 列出套用後仍被引用的圖片，以及其中一篇筆記的名稱。
func imageUsers(v *lunavault.Vault, changes []Change) (map[string]string, error) {
	out := map[string]string{}
	add := func(title, p string, data []byte) {
		for _, name := range lunavault.Images(p, data) {
			out[name] = title
		}
	}
	isReplaced := map[lunavault.Ref]bool{}
	for _, c := range changes {
		switch c.Action {
		case ActionAdd, ActionUpdate:
			if c.Kind != KindImage {
				add(c.Title, c.Path, c.data)
			}
			isReplaced[c.Ref] = true
		case ActionMerge:
			add(c.Title, c.Path, c.merged)
			isReplaced[c.Ref] = true
		case ActionRemove:
			isReplaced[c.Ref] = true
		}
	}
	for _, kind := range []lunavault.Kind{lunavault.KindEntry, lunavault.KindRitual, lunavault.KindDeck, lunavault.KindCard, lunavault.KindSpread, lunavault.KindRule} {
		for _, m := range v.List(kind) {
			if isReplaced[m.Ref] {
				continue
			}
			m, data, err := v.Raw(m.Ref)
			if err != nil {
				return nil, err
			}
			add(m.Title, m.Path, data)
		}
	}
	return out, nil
}

// Image 讀取預覽中的來源圖片，供衝突時比較。
func (p *Plan) Image(name string) ([]byte, bool) {
	for _, c := range p.Changes {
		if c.image != nil && c.ID == name {
			data, err := c.image.read()
			return data, err == nil
		}
	}
	return nil, false
}
