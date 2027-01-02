package pack

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/voilelab/lunaria/lunavault"
	"github.com/voilelab/lunaria/util/safefs"
)

const (
	packsFolder   = "packs"
	installedFile = "installed.json"
)

// Item 是由內容包管理的物件。
type Item struct {
	lunavault.Ref
	Title   string            `json:"title"`
	Path    string            `json:"path,omitempty"`    // 圖片在 Vault 內的位置
	Version lunavault.Version `json:"version,omitempty"` // 上次匯入時的版本。筆記有 base 檔時以它為準
}

// Installed 是 Vault 內的匯入紀錄。
type Installed struct {
	Manifest
	Items    []Item `json:"items"`
	Shared   []Item `json:"shared,omitempty"`  // 也有、但由其他內容包管理的物件
	Handled  string `json:"handled,omitempty"` // 已套用或略過的來源摘要，相同時不再提示
	Stamp    string `json:"stamp,omitempty"`   // Handled 當時的 Source.Stamp
	IsPaused bool   `json:"paused,omitempty"`  // 停止追蹤，保留紀錄供之後重新啟用
}

func (in *Installed) has(ref lunavault.Ref) bool {
	return slices.ContainsFunc(in.Items, func(i Item) bool { return i.Ref == ref })
}

func (in *Installed) find(ref lunavault.Ref) (Item, bool) {
	if i := slices.IndexFunc(in.Items, func(i Item) bool { return i.Ref == ref }); i >= 0 {
		return in.Items[i], true
	}
	return Item{}, false
}

func (in *Installed) drop(ref lunavault.Ref) {
	is := func(i Item) bool { return i.Ref == ref }
	in.Items = slices.DeleteFunc(in.Items, is)
	in.Shared = slices.DeleteFunc(in.Shared, is)
}

func (in *Installed) sort() {
	byRef := func(a, b Item) int {
		return strings.Compare(string(a.Kind)+"/"+a.ID, string(b.Kind)+"/"+b.ID)
	}
	slices.SortFunc(in.Items, byRef)
	slices.SortFunc(in.Shared, byRef)
}

func (in *Installed) save(v *lunavault.Vault) error {
	data, err := in.encode()
	if err != nil {
		return err
	}
	return v.WriteState(installedName(in.ID), data)
}

// load 讀取匯入紀錄，沒有匯入過時回傳 fs.ErrNotExist。
func load(v *lunavault.Vault, id string) (*Installed, error) {
	files, err := v.StateFS()
	if err != nil {
		return nil, err
	}
	data, err := fs.ReadFile(files, installedName(id))
	if err != nil {
		return nil, err
	}
	in := &Installed{}
	if err := json.Unmarshal(data, in); err != nil || in.ID != id {
		return nil, fmt.Errorf("內容包 %s 的匯入紀錄已損壞", id)
	}
	if in.Schema > schemaVersion {
		return nil, fmt.Errorf("內容包 %s 的匯入紀錄較新，請先更新 Lunaria", id)
	}
	return in, nil
}

// List 列出已匯入的內容包。壞掉的紀錄以錯誤回報，不影響其他內容包。
func List(v *lunavault.Vault) ([]*Installed, error) {
	files, err := v.StateFS()
	if err != nil {
		return nil, err
	}
	dirs, err := fs.ReadDir(files, packsFolder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []*Installed
	var errs []error
	for _, d := range dirs {
		if !validID.MatchString(d.Name()) {
			continue
		}
		in, err := load(v, d.Name())
		if errors.Is(err, fs.ErrNotExist) { // 首次匯入中斷，重新匯入即可
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		out = append(out, in)
	}
	return out, errors.Join(errs...)
}

// Missing 列出 Vault 缺少的必要物件。
func Missing(v *lunavault.Vault, requires []Requirement) []Requirement {
	out := []Requirement{}
	for _, r := range requires {
		if _, err := v.Find(r.Ref); errors.Is(err, lunavault.ErrNotFound) {
			out = append(out, r)
		}
	}
	return out
}

// basePath 以雜湊命名，因為 ID 可能含有不能當檔名的字元。
func basePath(id string, ref lunavault.Ref) string {
	sum := sha256.Sum256([]byte(ref.ID))
	return fmt.Sprintf("%s/%s/base/%s-%s.md", packsFolder, id, ref.Kind, hex.EncodeToString(sum[:16]))
}

// readBase 讀取上次匯入的原文，沒有時回傳 nil。
func readBase(v *lunavault.Vault, id string, ref lunavault.Ref) ([]byte, error) {
	files, err := v.StateFS()
	if err != nil {
		return nil, err
	}
	data, err := fs.ReadFile(files, basePath(id, ref))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

// baseVersion 回傳上次匯入時的版本，不知道時為空。
func (in *Installed) baseVersion(v *lunavault.Vault, id string, ref lunavault.Ref) (lunavault.Version, error) {
	item, ok := in.find(ref)
	if !ok {
		return "", nil
	}
	base, err := readBase(v, id, ref)
	if err != nil || base == nil {
		return item.Version, err
	}
	return safefs.VersionOf(base), nil
}
