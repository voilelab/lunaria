// Package lunavault 讀寫以普通資料夾保存的 Lunaria 資料。
// 不依賴畫面框架，Markdown 檔案是唯一資料來源。
package lunavault

import (
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/voilelab/lunaria/motion"
	"github.com/voilelab/lunaria/util/mdnote"
	"github.com/voilelab/lunaria/util/safefs"
)

// SchemaVersion 是目前支援的格式版本，較新的檔案只能讀。
const SchemaVersion = 1

// Version 是檔案內容的版本。
type Version = safefs.Version

// Kind 是筆記種類。
type Kind string

const (
	KindEntry      Kind = "entry"
	KindRitual     Kind = "ritual"
	KindDeck       Kind = "deck"
	KindCard       Kind = "card"
	KindSpread     Kind = "spread"
	KindRule       Kind = "rule"
	KindPreference Kind = "preference"
	KindTemplate   Kind = "template"
	KindIndex      Kind = "index"
)

var kinds = []Kind{KindEntry, KindRitual, KindDeck, KindCard, KindSpread, KindRule, KindPreference, KindTemplate, KindIndex}

var (
	// ErrNotFound 表示沒有這個物件。
	ErrNotFound = errors.New("找不到物件")
	// ErrDuplicateID 表示同一 ID 有多個檔案，需由使用者處理。
	ErrDuplicateID = errors.New("ID 重複")
	// ErrReadOnly 表示檔案格式較新，不能寫入。
	ErrReadOnly = errors.New("檔案格式較新，只能讀取")
	// ErrConflict 表示檔案在讀取後被改過。
	ErrConflict = safefs.ErrConflict
	// ErrIdentity 表示修改動到 kind、id 或 schema。
	ErrIdentity = errors.New("不能修改物件身分")
)

// Ref 指向一個物件，與檔案位置無關。
type Ref struct {
	Kind Kind   `json:"kind"`
	ID   string `json:"id"`
}

// Meta 是索引中的物件資訊。
type Meta struct {
	Ref
	Title    string         `json:"title"`
	Path     string         `json:"path"`
	Version  safefs.Version `json:"version"`
	ReadOnly bool           `json:"readOnly"`
}

// Vault 是開啟中的資料夾，可同時由多個 goroutine 使用。
type Vault struct {
	dir *safefs.Dir

	mu       sync.RWMutex
	objects  map[Ref][]Meta // 正常只有一筆，多筆代表 ID 重複
	motions  *motion.Library
	problems []Problem
}

// Open 開啟並掃描 Vault。個別檔案的問題記在 Problems，不會讓開啟失敗。
func Open(dir string) (*Vault, error) {
	d, err := safefs.Open(dir)
	if err != nil {
		return nil, err
	}
	v := &Vault{dir: d}
	if err := v.Rescan(); err != nil {
		return nil, errors.Join(err, d.Close())
	}
	return v, nil
}

// Close 關閉 Vault。
func (v *Vault) Close() error { return v.dir.Close() }

// Rescan 重新掃描整個資料夾。失敗時保留原本的索引。
func (v *Vault) Rescan() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.rescan()
}

func (v *Vault) rescan() error {
	objects := map[Ref][]Meta{}
	var problems []Problem
	err := fs.WalkDir(v.dir.FS(), ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			if p == "." {
				return err
			}
			problems = append(problems, Problem{p, ProblemUnreadable, err.Error()})
			if e != nil && e.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if p != "." && strings.HasPrefix(e.Name(), ".") { // .obsidian、.trash、暫存檔
			if e.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !e.Type().IsRegular() || !strings.EqualFold(path.Ext(p), ".md") {
			return nil
		}
		data, version, err := v.dir.Read(p)
		if err != nil {
			problems = append(problems, Problem{p, ProblemUnreadable, err.Error()})
			return nil
		}
		meta, found := inspect(p, data, version)
		problems = append(problems, found...)
		if meta != nil {
			objects[meta.Ref] = append(objects[meta.Ref], *meta)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for ref, list := range objects {
		if len(list) > 1 {
			for _, m := range list {
				problems = append(problems, Problem{m.Path, ProblemDuplicateID, fmt.Sprintf("%s 的 ID %s 重複", ref.Kind, ref.ID)})
			}
		}
	}
	motions, broken := motion.Scan(v.dir.FS())
	for _, p := range broken {
		problems = append(problems, Problem{p.Path, motionProblem(p.Err), p.Err.Error()})
	}
	slices.SortFunc(problems, func(a, b Problem) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(string(a.Code), string(b.Code)))
	})
	v.objects, v.motions, v.problems = objects, motions, problems
	return nil
}

// inspect 讀取標頭。不受管理或無法索引的筆記回傳 nil。
func inspect(p string, data []byte, version safefs.Version) (*Meta, []Problem) {
	n, err := mdnote.Parse(data)
	if err != nil {
		return nil, []Problem{{p, ProblemInvalidNote, err.Error()}}
	}
	if !n.Has("kind") {
		return nil, nil
	}
	r := reader{note: n, path: p}
	m := &Meta{Path: p, Version: version, Title: r.str("title")}
	m.Kind = Kind(r.str("kind"))
	m.ID = r.str("id")
	if !slices.Contains(kinds, m.Kind) { // 未知種類原樣保留
		return nil, nil
	}
	schema := r.integer("schema")
	if schema != nil && *schema > SchemaVersion {
		m.ReadOnly = true
		r.add(ProblemNewerSchema, "格式版本 %d 較新，只能讀取", *schema)
	}
	if m.Title == "" {
		r.add(ProblemMissingField, "缺少 title")
	}
	if m.ID == "" {
		r.add(ProblemMissingID, "缺少 id，尚未納入管理")
		return nil, r.problems
	}
	return m, r.problems
}

// Problems 列出掃描時發現的問題。
func (v *Vault) Problems() []Problem {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return slices.Clone(v.problems)
}

// List 依路徑順序列出某種物件。日誌的路徑順序就是時間順序。
func (v *Vault) List(kind Kind) []Meta {
	v.mu.RLock()
	defer v.mu.RUnlock()
	var out []Meta
	for ref, list := range v.objects {
		if ref.Kind == kind && len(list) == 1 {
			out = append(out, list[0])
		}
	}
	slices.SortFunc(out, func(a, b Meta) int { return strings.Compare(a.Path, b.Path) })
	return out
}

// Find 查詢物件目前的位置。
func (v *Vault) Find(ref Ref) (Meta, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.find(ref)
}

func (v *Vault) find(ref Ref) (Meta, error) {
	switch list := v.objects[ref]; len(list) {
	case 0:
		return Meta{}, fmt.Errorf("%w：%s %s", ErrNotFound, ref.Kind, ref.ID)
	case 1:
		return list[0], nil
	default:
		return Meta{}, fmt.Errorf("%w：%s %s", ErrDuplicateID, ref.Kind, ref.ID)
	}
}

// load 讀取物件的最新內容。檔案被搬移時重新掃描一次。
func (v *Vault) load(ref Ref) (Meta, *mdnote.Note, error) {
	for attempt := 0; ; attempt++ {
		m, err := v.find(ref)
		if err == nil {
			data, version, readErr := v.dir.Read(m.Path)
			if readErr == nil {
				now, _ := inspect(m.Path, data, version)
				if now != nil && now.Ref == ref {
					n, err := mdnote.Parse(data)
					v.objects[ref] = []Meta{*now}
					return *now, n, err
				}
				if attempt > 0 {
					return m, nil, fmt.Errorf("%w：%s", ErrNotFound, m.Path)
				}
			} else if !errors.Is(readErr, fs.ErrNotExist) || attempt > 0 {
				return m, nil, readErr
			}
		} else if attempt > 0 || errors.Is(err, ErrDuplicateID) {
			return Meta{}, nil, err
		}
		if err := v.rescan(); err != nil {
			return Meta{}, nil, err
		}
	}
}

func (v *Vault) read(ref Ref) (Meta, *mdnote.Note, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.load(ref)
}

// Update 修改物件並寫回，未修改的內容原樣保留。
// base 是呼叫端讀取時的版本，檔案已變動時回傳 ErrConflict。空字串表示以目前內容為準。
func (v *Vault) Update(ref Ref, base safefs.Version, change func(*mdnote.Note) error) (Meta, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	m, n, err := v.load(ref)
	if err != nil {
		return Meta{}, err
	}
	if m.ReadOnly {
		return Meta{}, fmt.Errorf("%w：%s", ErrReadOnly, m.Path)
	}
	if base != "" && base != m.Version {
		return Meta{}, fmt.Errorf("%w：%s", ErrConflict, m.Path)
	}
	before := string(n.Bytes())
	if err := change(n); err != nil {
		return Meta{}, err
	}
	data := n.Bytes()
	if string(data) == before {
		return m, nil
	}
	next, _ := inspect(m.Path, data, safefs.VersionOf(data))
	if next == nil || next.Ref != ref || next.ReadOnly {
		return Meta{}, fmt.Errorf("%w：%s", ErrIdentity, m.Path)
	}
	if _, err := v.dir.Replace(m.Path, data, m.Version); err != nil {
		return Meta{}, err
	}
	v.objects[ref] = []Meta{*next}
	return *next, nil
}

// Claim 替手寫筆記補上 ID。應先取得使用者同意。
func (v *Vault) Claim(p string) (Meta, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	data, version, err := v.dir.Read(p)
	if err != nil {
		return Meta{}, err
	}
	n, err := mdnote.Parse(data)
	if err != nil {
		return Meta{}, err
	}
	r := reader{note: n, path: p}
	if !slices.Contains(kinds, Kind(r.str("kind"))) {
		return Meta{}, fmt.Errorf("%w：%s 沒有可辨識的 kind", ErrNotFound, p)
	}
	if schema := r.integer("schema"); schema != nil && *schema > SchemaVersion {
		return Meta{}, fmt.Errorf("%w：%s", ErrReadOnly, p)
	}
	if r.str("id") != "" {
		return Meta{}, fmt.Errorf("%w：%s 已有 id", ErrIdentity, p)
	}
	if !n.Has("schema") {
		if err := n.Set("schema", SchemaVersion); err != nil {
			return Meta{}, err
		}
	}
	if err := n.Set("id", NewID()); err != nil {
		return Meta{}, err
	}
	if _, err := v.dir.Replace(p, n.Bytes(), version); err != nil {
		return Meta{}, err
	}
	m, _ := inspect(p, n.Bytes(), safefs.VersionOf(n.Bytes()))
	return *m, v.rescan()
}

// NewID 產生隨機 UUID。
func NewID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Motions 回傳 Vault 內的講解動畫。
func (v *Vault) Motions() *motion.Library {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.motions
}

func motionProblem(err error) ProblemCode {
	switch {
	case errors.Is(err, motion.ErrDuplicateID):
		return ProblemDuplicateID
	case errors.Is(err, motion.ErrNewer):
		return ProblemNewerSchema
	case errors.Is(err, motion.ErrInvalid):
		return ProblemInvalidNote
	}
	return ProblemUnreadable
}

// IsEmpty 判斷是否沒有任何受管理的物件。
func (v *Vault) IsEmpty() bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return len(v.objects) == 0
}

var imageTypes = map[string]string{".webp": "image/webp", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif"}

// Image 讀取 Vault 內的圖片與其 MIME 類型，其他檔案一律拒絕。
func (v *Vault) Image(p string) (data []byte, mime string, version safefs.Version, err error) {
	mime, ok := imageTypes[strings.ToLower(path.Ext(p))]
	if !ok {
		return nil, "", "", fmt.Errorf("%w：%s 不是圖片", ErrNotFound, p)
	}
	data, version, err = v.dir.Read(p)
	return data, mime, version, err
}
