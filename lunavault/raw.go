package lunavault

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/voilelab/lunaria/util/mdnote"
	"github.com/voilelab/lunaria/util/safefs"
)

// stateFolder 放不屬於筆記的管理資料，掃描時略過。
const stateFolder = ".lunaria"

// Inspect 讀取筆記原文的標頭，供匯入外部檔案。沒有可辨識的 kind 時回傳 nil。
func Inspect(p string, data []byte) (*Meta, []Problem) {
	return inspect(p, data, safefs.VersionOf(data))
}

// Raw 讀取物件目前的原文。
func (v *Vault) Raw(ref Ref) (Meta, []byte, error) {
	m, n, err := v.read(ref)
	if err != nil {
		return Meta{}, nil, err
	}
	return m, n.Bytes(), nil
}

func checkRaw(p string, ref Ref, data []byte) (Meta, error) {
	m, _ := Inspect(p, data)
	if m == nil || m.Ref != ref {
		return Meta{}, fmt.Errorf("%w：%s", ErrIdentity, p)
	}
	if m.ReadOnly {
		return Meta{}, fmt.Errorf("%w：%s", ErrReadOnly, p)
	}
	return *m, nil
}

// AddRaw 以原文新增物件。路徑被占用時檔名加編號，ID 已存在時回傳 ErrDuplicateID。
// 只核對索引，大量新增前應先 Rescan。
func (v *Vault) AddRaw(p string, ref Ref, data []byte) (Meta, error) {
	if _, err := checkRaw(p, ref, data); err != nil {
		return Meta{}, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, err := v.find(ref); err == nil {
		return Meta{}, fmt.Errorf("%w：%s %s", ErrDuplicateID, ref.Kind, ref.ID)
	} else if !errors.Is(err, ErrNotFound) {
		return Meta{}, err
	}
	base, ext := strings.TrimSuffix(p, path.Ext(p)), path.Ext(p)
	for i := 1; ; i++ {
		if i > 1 {
			p = fmt.Sprintf("%s %d%s", base, i, ext)
		}
		_, err := v.dir.Create(p, data)
		if errors.Is(err, fs.ErrExist) && i < 1000 {
			continue
		}
		if err != nil {
			return Meta{}, err
		}
		m, err := checkRaw(p, ref, data)
		v.objects[ref] = []Meta{m}
		return m, err
	}
}

// ReplaceRaw 以原文取代物件，檔案已不是 base 版本時回傳 ErrConflict。
// backup 為 true 時先在 .trash 留一份舊內容。
func (v *Vault) ReplaceRaw(ref Ref, base Version, data []byte, backup bool) (Meta, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	m, n, err := v.load(ref)
	if err != nil {
		return Meta{}, err
	}
	if m.ReadOnly {
		return Meta{}, fmt.Errorf("%w：%s", ErrReadOnly, m.Path)
	}
	if m.Version != base {
		return Meta{}, fmt.Errorf("%w：%s", ErrConflict, m.Path)
	}
	next, err := checkRaw(m.Path, ref, data)
	if err != nil {
		return Meta{}, err
	}
	if backup {
		if _, err := v.dir.Create(trashPath(m.Path), n.Bytes()); err != nil {
			return Meta{}, err
		}
	}
	if _, err := v.dir.Replace(m.Path, data, base); err != nil {
		return Meta{}, err
	}
	v.objects[ref] = []Meta{next}
	return next, nil
}

// trashPath 是物件移到 .trash 後的路徑，加上時間避免重名。
func trashPath(p string) string {
	ext := path.Ext(p)
	return ".trash/" + strings.TrimSuffix(p, ext) + " " + time.Now().Format("20060102-150405.000") + ext
}

// IsImage 以副檔名判斷是否為支援的圖片。
func IsImage(p string) bool { return imageTypes[strings.ToLower(path.Ext(p))] != "" }

// CheckImage 確認內容是支援的圖片。
func CheckImage(p string, data []byte) error {
	_, _, err := ImageFile{Name: p, Data: data}.check()
	return err
}

// Images 列出筆記引用的圖片在 Vault 內的路徑，超出範圍時為空字串。
// 順序只由內容決定，所以能比較同一份內容放在不同位置時的路徑。
func Images(p string, data []byte) []string {
	n, err := mdnote.Parse(data)
	if err != nil {
		return nil
	}
	var out []string
	r := &reader{note: n, path: p}
	for _, key := range []string{"background", "spread_background"} {
		if target := r.str(key); target != "" {
			out = append(out, resolveLink(p, target))
		}
	}
	for _, l := range mdnote.Links(n.Body()) {
		if l.IsImage {
			out = append(out, resolveLink(p, l.Target))
		}
	}
	return out
}

// CardDeck 讀取卡牌原文所屬的牌組 ID。
func CardDeck(data []byte) string {
	n, err := mdnote.Parse(data)
	if err != nil {
		return ""
	}
	return (&reader{note: n}).str("deck_id")
}

// AddImage 新增圖片，不覆蓋既有檔案。
func (v *Vault) AddImage(p string, data []byte) error {
	if err := checkImage(p, data); err != nil {
		return err
	}
	_, err := v.dir.Create(p, data)
	return err
}

// ReplaceImage 取代圖片，檔案已不是 base 版本時回傳 ErrConflict。
// backup 為 true 時先在 .trash 留一份舊圖。
func (v *Vault) ReplaceImage(p string, base Version, data []byte, backup bool) error {
	if err := checkImage(p, data); err != nil {
		return err
	}
	if backup {
		old, version, err := v.dir.Read(p)
		if err != nil {
			return err
		}
		if version != base {
			return fmt.Errorf("%w：%s", ErrConflict, p)
		}
		if _, err := v.dir.Create(trashPath(p), old); err != nil {
			return err
		}
	}
	_, err := v.dir.Replace(p, data, base)
	return err
}

// TrashImage 把圖片移到 .trash，檔案已不是 base 版本時回傳 ErrConflict。
func (v *Vault) TrashImage(p string, base Version) error {
	_, _, version, err := v.Image(p)
	if err != nil {
		return err
	}
	if version != base {
		return fmt.Errorf("%w：%s", ErrConflict, p)
	}
	return v.dir.Move(p, trashPath(p))
}

func checkImage(p string, data []byte) error {
	if !IsImage(p) {
		return inputError("%s 不是支援的圖片", p)
	}
	return CheckImage(p, data)
}

// StateFS 提供管理資料的唯讀檢視。
func (v *Vault) StateFS() (fs.FS, error) { return fs.Sub(v.dir.FS(), stateFolder) }

// WriteState 寫入一個管理資料檔案。
func (v *Vault) WriteState(name string, data []byte) error {
	p := stateFolder + "/" + name
	_, version, err := v.dir.Read(p)
	if errors.Is(err, fs.ErrNotExist) {
		_, err = v.dir.Create(p, data)
		return err
	}
	if err != nil {
		return err
	}
	if version == safefs.VersionOf(data) {
		return nil
	}
	_, err = v.dir.Replace(p, data, version)
	return err
}
