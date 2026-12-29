package pack

import (
	"errors"
	"fmt"
	"slices"

	"github.com/voilelab/lunaria/lunavault"
)

// others 是 Vault 裡的其他內容包。一個物件只由一個內容包管理。
type others []*Installed

func loadOthers(v *lunavault.Vault, id string) (others, error) {
	list, err := List(v)
	if list == nil && err != nil {
		return nil, fmt.Errorf("無法讀取其他內容包的紀錄：%w", err)
	}
	// 個別壞掉的紀錄略過，否則所有內容包都無法更新
	return slices.DeleteFunc(list, func(in *Installed) bool { return in.ID == id }), nil
}

// isFor 判斷紀錄是否指同一個物件。圖片的 ID 是來源內的路徑，各內容包可能不同，所以比對 Vault 的位置。
func (i Item) isFor(ref lunavault.Ref, p string) bool {
	if ref.Kind == KindImage {
		return i.Kind == KindImage && i.Path == p
	}
	return i.Ref == ref
}

// owner 回傳管理某物件的其他內容包，沒有時為 nil。
func (o others) owner(ref lunavault.Ref, p string) *Installed {
	for _, in := range o { // 停止追蹤的不再占用
		if !in.IsPaused && slices.ContainsFunc(in.Items, func(i Item) bool { return i.isFor(ref, p) }) {
			return in
		}
	}
	return nil
}

// user 回傳也含有某物件的其他內容包，不論由誰管理或是否停止追蹤。
func (o others) user(ref lunavault.Ref, p string) *Installed {
	for _, in := range o {
		if slices.ContainsFunc(slices.Concat(in.Items, in.Shared), func(i Item) bool { return i.isFor(ref, p) }) {
			return in
		}
	}
	return nil
}

// release 讓其他內容包交出已被接手的物件。
func (o others) release(v *lunavault.Vault, taken []Change) error {
	var errs []error
	for _, in := range o {
		isChanged := false
		for _, c := range taken {
			i := slices.IndexFunc(in.Items, func(i Item) bool { return i.isFor(c.Ref, c.Path) })
			if i < 0 {
				continue
			}
			item := in.Items[i]
			in.drop(item.Ref)
			in.Shared = append(in.Shared, item)
			isChanged = true
		}
		if isChanged {
			errs = append(errs, in.save(v))
		}
	}
	return errors.Join(errs...)
}

// setOwned 標成由其他內容包管理。
func (c *Change) setOwned(owner *Installed, isSame bool) {
	c.Action, c.isSame = ActionOwned, isSame
	c.Reason = fmt.Sprintf("由「%s」管理", owner.Title)
	if c.version != "" && !isSame {
		c.Reason += "，內容不同"
	}
}

// isAbsent 表示物件不在 Vault，套用後預設也不會有。
func (c *Change) isAbsent() bool {
	return c.Action == ActionDeleted || c.Action == ActionOwned && c.version == ""
}

func alsoIn(in *Installed) string { return fmt.Sprintf("「%s」也有，會保留", in.Title) }
