package pack

import (
	"bytes"
	"errors"
	"io/fs"
	"slices"

	"github.com/voilelab/lunaria/lunavault"
	"github.com/voilelab/lunaria/util/safefs"
)

// Action 是套用時對一個物件的處理。
type Action string

const (
	ActionSame     Action = "same"     // 內容相同，只更新紀錄
	ActionAdd      Action = "add"      // 新增
	ActionUpdate   Action = "update"   // 只有來源改過
	ActionMerge    Action = "merge"    // 兩邊改了卡牌的不同段落，合併後都保留
	ActionConflict Action = "conflict" // 兩邊都改過，預設保留使用者的
	ActionKeep     Action = "keep"     // 只有使用者改過
	ActionDeleted  Action = "deleted"  // 使用者刪除過，預設不加回來
	ActionRemove   Action = "remove"   // 來源已移除，移到 .trash
	ActionDetach   Action = "detach"   // 來源已移除但仍保留，不再追蹤
	ActionOwned    Action = "owned"    // 由其他內容包管理，預設不處理
	ActionBlocked  Action = "blocked"  // Vault 的檔案有問題，不處理
)

// Change 是一個物件的預定處理。
type Change struct {
	lunavault.Ref
	Title  string `json:"title"`
	Path   string `json:"path"`
	Action Action `json:"action"`
	Reason string `json:"reason"`
	Hunks  []Hunk `json:"hunks"` // 衝突的兩個版本，或合併前後的差異
	// Links 是取消時互相牽連的物件。新增：全部取消時一併取消；移除：任一個保留時一併保留。
	Links []lunavault.Ref `json:"links"`

	isTracked bool
	isSame    bool              // 由其他內容包管理時，內容是否相同
	version   lunavault.Version // 預覽時 Vault 的版本
	path      string            // 新增時的位置
	data      []byte            // 來源的筆記內容
	merged    []byte            // 合併後的內容
	image     *image            // 來源的圖片
}

// Plan 是一次匯入或更新的預覽，建立時不寫入任何檔案。
type Plan struct {
	Pack        Manifest      `json:"pack"`
	OldVersion  string        `json:"oldVersion"`
	IsInstalled bool          `json:"isInstalled"`
	HasChanges  bool          `json:"hasChanges"` // 有需要使用者確認的變更
	Changes     []Change      `json:"changes"`
	Missing     []Requirement `json:"missing"`
	NoImages    []string      `json:"noImages"` // 筆記引用、但來源與 Vault 都沒有的圖片
	Ignored     []string      `json:"ignored"`

	digest    string
	stamp     string
	installed *Installed
	others    others
}

// ErrNewer 表示 Vault 紀錄的內建內容比這個 App 新。
var ErrNewer = errors.New("這個 Vault 的預設內容來自較新的 Lunaria，請先更新 App")

// NewPlan 比較上次匯入、來源與 Vault 三份內容。
func NewPlan(v *lunavault.Vault, s *Source) (*Plan, error) {
	if len(s.Problems) > 0 {
		return nil, errors.New("內容包有問題，無法匯入")
	}
	if err := v.Rescan(); err != nil {
		return nil, err
	}
	p := &Plan{Pack: s.Manifest, Changes: []Change{}, NoImages: []string{}, Ignored: append([]string{}, s.Ignored...), digest: s.digest(), stamp: s.Stamp}
	in, err := load(v, s.ID)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		in = &Installed{}
	case err != nil:
		return nil, err
	default:
		p.IsInstalled, p.OldVersion = true, in.Version
	}
	if in.Revision > s.Revision {
		return nil, ErrNewer
	}
	p.installed = in
	if p.others, err = loadOthers(v, s.ID); err != nil {
		return nil, err
	}

	inSource := map[lunavault.Ref]bool{}
	for _, n := range s.notes {
		inSource[n.Ref] = true
		c, err := compare(v, in, p.others, s.ID, n)
		if err != nil {
			return nil, err
		}
		p.Changes = append(p.Changes, c)
	}
	leaveDeletedDecks(s.notes, p.Changes)
	linkAdded(s.notes, p.Changes)
	placed := locate(s.notes, p.Changes)
	var images []Change
	for _, i := range s.images {
		c, err := compareImage(v, in, p.others, i, placed[i.path])
		if err != nil {
			return nil, err
		}
		inSource[c.Ref] = true
		c.Links = imageLinks(s.notes, p.Changes, i.path)
		images = append(images, c)
	}
	for _, name := range s.absent {
		if !slices.ContainsFunc(placed[name], func(u place) bool { return u.isUnset || hasImage(v, u.path) }) {
			p.NoImages = append(p.NoImages, name)
		}
	}
	removed, err := removals(v, in, p.others, s.ID, inSource)
	if err != nil {
		return nil, err
	}
	p.Changes = append(p.Changes, removed...)
	p.Changes = append(p.Changes, images...)
	// 圖片最後移除，引用它的筆記要先更新
	unused, err := imageRemovals(v, in, p.others, inSource, p.Changes)
	if err != nil {
		return nil, err
	}
	p.Changes = append(p.Changes, unused...)

	for _, r := range Missing(v, s.Requires) {
		if !inSource[r.Ref] {
			p.Missing = append(p.Missing, r)
		}
	}
	p.HasChanges = !p.IsInstalled || slices.ContainsFunc(p.Changes, func(c Change) bool {
		return slices.Contains([]Action{ActionAdd, ActionUpdate, ActionMerge, ActionConflict, ActionRemove, ActionDetach, ActionBlocked}, c.Action)
	})
	return p, nil
}

// compare 決定來源中一個物件的處理，符合第一個條件就停。
func compare(v *lunavault.Vault, in *Installed, o others, id string, n note) (Change, error) {
	c := Change{Ref: n.Ref, Title: n.Title, Path: n.Path, path: n.Path, data: n.data, isTracked: in.has(n.Ref)}
	var m lunavault.Meta
	var mine []byte
	_, err := v.Find(n.Ref) // 剛掃描過，不存在時不必像 Raw 那樣重掃
	if err == nil {
		m, mine, err = v.Raw(n.Ref)
	}
	owner := o.owner(n.Ref, "")
	if errors.Is(err, lunavault.ErrNotFound) {
		if owner != nil {
			c.setOwned(owner, false)
			return c, nil
		}
		c.Action = ActionAdd
		if c.isTracked {
			c.Action = ActionDeleted
		}
		return c, nil
	}
	if errors.Is(err, lunavault.ErrDuplicateID) {
		c.Action, c.Reason = ActionBlocked, "Vault 裡有多個檔案使用同一個 ID"
		return c, nil
	}
	if err != nil {
		return c, err
	}
	c.Path, c.version = m.Path, m.Version
	if owner != nil {
		c.setOwned(owner, bytes.Equal(mine, n.data))
		return c, nil
	}
	if bytes.Equal(mine, n.data) {
		c.Action = ActionSame
		return c, nil
	}
	if m.ReadOnly {
		c.Action, c.Reason = ActionBlocked, "Vault 裡的檔案格式較新，只能讀取"
		return c, nil
	}
	base, err := in.baseVersion(v, id, n.Ref)
	if err != nil {
		return c, err
	}
	switch base {
	case m.Version:
		c.Action = ActionUpdate
	case safefs.VersionOf(n.data):
		c.Action, c.Title = ActionKeep, m.Title
	default:
		return c, c.merge(v, id, mine)
	}
	return c, nil
}

// merge 處理兩邊都改過的筆記。只有卡牌會自動合併，其他筆記的段落彼此相關。
func (c *Change) merge(v *lunavault.Vault, id string, mine []byte) error {
	c.Action, c.Hunks = ActionConflict, diff(string(mine), string(c.data))
	if c.Kind != lunavault.KindCard {
		return nil
	}
	base, err := readBase(v, id, c.Ref)
	if err != nil || base == nil {
		return err
	}
	merged := mergeCard(c.Path, c.Ref, base, mine, c.data)
	switch {
	case merged == nil:
	case bytes.Equal(merged, mine): // 來源的修改已經在裡面
		c.Action, c.Hunks = ActionSame, nil
	default:
		c.Action, c.merged, c.Hunks = ActionMerge, merged, diff(string(mine), string(merged))
	}
	return nil
}
