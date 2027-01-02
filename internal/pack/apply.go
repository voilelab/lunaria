package pack

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/voilelab/lunaria/lunavault"
)

// Skipped 是預覽後檔案又有變動而沒有套用的物件。
type Skipped struct {
	Title  string `json:"title"`
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Apply 套用預覽。take 列出要採用來源版本的衝突、要還原的已刪除物件，
// 以及要從其他內容包接手的物件。cancel 列出不要套用的新增、更新與移除。
// 每個檔案先寫 Vault 再寫紀錄，中斷後重新匯入即可接續。
func (p *Plan) Apply(v *lunavault.Vault, take, cancel []lunavault.Ref) ([]Skipped, error) {
	next := &Installed{Manifest: p.Pack, Items: slices.Clone(p.installed.Items)}
	for _, i := range p.installed.Shared { // 來源已移除的不再記
		if slices.ContainsFunc(p.Changes, func(c Change) bool { return c.Ref == i.Ref }) {
			next.Shared = append(next.Shared, i)
		}
	}
	skipped := []Skipped{}
	if err := v.Rescan(); err != nil {
		return nil, err
	}
	canceled := p.canceled(cancel)
	var failed error
	var taken []Change // 從其他內容包接手的
	for _, c := range p.Changes {
		if c.Kind == KindImage && c.Action == ActionRemove && len(skipped) > 0 {
			continue // 沒套用的筆記可能還在用，下次再移除
		}
		var err error
		if canceled[c.Ref] {
			err = c.cancel(v, next)
		} else {
			err = c.apply(v, next, slices.Contains(take, c.Ref))
		}
		if isStale(err) {
			skipped = append(skipped, Skipped{c.Title, c.Path, err.Error()})
			continue
		}
		if err != nil {
			failed = err
			break
		}
		if c.Action == ActionOwned && next.has(c.Ref) {
			taken = append(taken, c)
		}
	}
	if failed != nil { // 沒有全部完成，不標成新版本
		next.Version = p.OldVersion
	} else if len(skipped) == 0 {
		next.Handled, next.Stamp = p.digest, p.stamp
	}
	if err := next.save(v); err != nil {
		return skipped, errors.Join(failed, err)
	}
	return skipped, errors.Join(failed, p.others.release(v, taken))
}

func isStale(err error) bool {
	for _, target := range []error{lunavault.ErrConflict, lunavault.ErrNotFound, lunavault.ErrDuplicateID, lunavault.ErrReadOnly, fs.ErrNotExist, fs.ErrExist} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

func (c Change) apply(v *lunavault.Vault, in *Installed, isTaken bool) error {
	if c.Action == ActionOwned && !isTaken {
		in.drop(c.Ref)
		in.Shared = append(in.Shared, c.item())
		return nil
	}
	if c.Kind == KindImage {
		return c.applyImage(v, in, isTaken)
	}
	var err error
	switch c.Action {
	case ActionBlocked, ActionKeep:
		return nil
	case ActionDeleted:
		if !isTaken {
			return nil
		}
		_, err = v.AddRaw(c.path, c.Ref, c.data)
	case ActionAdd:
		_, err = v.AddRaw(c.path, c.Ref, c.data)
	case ActionUpdate:
		_, err = v.ReplaceRaw(c.Ref, c.version, c.data, false)
	case ActionMerge:
		_, err = v.ReplaceRaw(c.Ref, c.version, c.merged, false)
	case ActionConflict:
		if isTaken {
			_, err = v.ReplaceRaw(c.Ref, c.version, c.data, true)
		}
	case ActionOwned:
		switch {
		case c.version == "":
			_, err = v.AddRaw(c.path, c.Ref, c.data)
		case !c.isSame:
			_, err = v.ReplaceRaw(c.Ref, c.version, c.data, true)
		}
	case ActionRemove:
		err = v.TrashVersion(c.Ref, c.version)
	}
	if err != nil {
		return err
	}
	return c.track(v, in)
}

// track 把紀錄更新成來源的版本，不動 Vault 的檔案。
func (c Change) track(v *lunavault.Vault, in *Installed) error {
	if c.data != nil {
		if err := v.WriteState(basePath(in.ID, c.Ref), c.data); err != nil {
			return err
		}
	}
	in.drop(c.Ref)
	if c.data != nil || c.image != nil { // 來源已移除的不再追蹤，base 檔留著無妨
		in.Items = append(in.Items, c.item())
	}
	return nil
}

func (c Change) applyImage(v *lunavault.Vault, in *Installed, isTaken bool) error {
	add := func() error {
		data, err := c.image.read()
		if err != nil {
			return fmt.Errorf("無法讀取圖片 %s：%w", c.Title, err)
		}
		return v.AddImage(c.Path, data)
	}
	replace := func(backup bool) error {
		data, err := c.image.read()
		if err != nil {
			return fmt.Errorf("無法讀取圖片 %s：%w", c.Title, err)
		}
		return v.ReplaceImage(c.Path, c.version, data, backup)
	}
	var err error
	switch c.Action {
	case ActionBlocked, ActionKeep:
		return nil
	case ActionDeleted:
		if !isTaken {
			return nil
		}
		err = add()
	case ActionAdd:
		err = add()
	case ActionUpdate:
		err = replace(false)
	case ActionConflict:
		if isTaken {
			err = replace(true)
		}
	case ActionOwned:
		switch {
		case c.version == "":
			err = add()
		case !c.isSame:
			err = replace(true)
		}
	case ActionRemove:
		err = v.TrashImage(c.Path, c.version)
	}
	if err != nil {
		return err
	}
	return c.track(v, in)
}

// item 是套用後的紀錄。
func (c Change) item() Item {
	if c.Kind != KindImage {
		return Item{Ref: c.Ref, Title: c.Title}
	}
	return Item{c.Ref, c.Title, c.Path, c.image.version}
}
