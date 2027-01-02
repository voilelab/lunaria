// Package pack 匯入與更新另外維護的內容包，不覆蓋使用者的修改。
package pack

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/voilelab/lunaria/lunavault"
	"github.com/voilelab/lunaria/util/safefs"
)

// ManifestFile 是內容包根目錄的說明檔。
const ManifestFile = "lunaria-pack.json"

const (
	schemaVersion = 1
	maxFileSize   = 1 << 20
	maxFiles      = 5000
	maxImageSize  = 40 << 20
	maxImageTotal = 512 << 20
	maxNoteTotal  = 64 << 20
)

// ErrNotPack 表示來源不是內容包。
var ErrNotPack = errors.New("這不是內容包")

// KindImage 是筆記引用的圖片。圖片沒有 ID，以來源內的路徑代替。
const KindImage lunavault.Kind = "image"

// supported 是內容包可以提供的筆記種類。
var supported = []lunavault.Kind{lunavault.KindRitual, lunavault.KindRule, lunavault.KindSpread, lunavault.KindDeck, lunavault.KindCard}

// Requirement 是內容包以外需要的物件。
type Requirement struct {
	lunavault.Ref
	Title string `json:"title,omitempty"` // 缺少時顯示的名稱
}

// Manifest 說明一個內容包。
type Manifest struct {
	Schema   int           `json:"schema"`
	ID       string        `json:"id"`
	Title    string        `json:"title"`
	Version  string        `json:"version,omitempty"` // 只供顯示
	Requires []Requirement `json:"requires,omitempty"`
	// Revision 是內建內容包的序號，用來避免舊版 App 蓋回舊內容。匯入的內容包一律為 0。
	Revision int `json:"revision,omitempty"`
}

type note struct {
	lunavault.Meta
	data   []byte
	deckID string   // 卡牌所屬的牌組
	images []string // 引用的圖片在來源內的路徑
}

type image struct {
	path    string
	version lunavault.Version
	read    func() ([]byte, error)
}

// Source 是讀進記憶體的內容包。Problems 不為空時不能匯入。
type Source struct {
	Manifest
	Problems []lunavault.Problem
	Ignored  []string // 內容包不支援的筆記
	Stamp    string   // 網址來源的版本，用來免下載就知道有沒有變動

	notes  []note
	images []image
	absent []string // 筆記引用、但來源沒有的圖片
}

// 也用作資料夾名稱，所以限制字元。
var validID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// ReadSource 讀取並檢查整個資料夾的內容包。內容視為不可信。
func ReadSource(dir string) (*Source, error) {
	d, err := safefs.Open(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("找不到資料夾 %s", dir)
	}
	if err != nil {
		return nil, err
	}
	defer d.Close()
	return read(d.FS())
}

func read(files fs.FS) (*Source, error) {
	s := &Source{}
	if err := s.readManifest(files); err != nil {
		return nil, err
	}
	s.Revision = 0
	if err := s.scan(files, true); err != nil {
		return nil, err
	}
	return s, nil
}

// scan 讀取所有筆記，hasImages 時也讀取它們引用的圖片。
func (s *Source) scan(files fs.FS, hasImages bool) error {
	bad := func(p string, code lunavault.ProblemCode, message string) {
		s.Problems = append(s.Problems, lunavault.Problem{Path: p, Code: code, Message: message})
	}
	first := map[lunavault.Ref]string{}
	imageSizes := map[string]int64{}
	var total int
	err := fs.WalkDir(files, ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != "." && strings.HasPrefix(e.Name(), ".") {
			if e.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		isImage := lunavault.IsImage(p)
		if !e.Type().IsRegular() || !isImage && !strings.EqualFold(path.Ext(p), ".md") { // 不跟隨符號連結
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if isImage {
			imageSizes[p] = info.Size()
			return nil
		}
		if info.Size() > maxFileSize {
			bad(p, lunavault.ProblemUnreadable, "檔案超過 1 MB")
			return nil
		}
		data, err := readFile(files, p, maxFileSize)
		if err != nil {
			return err
		}
		if total += len(data); total > maxNoteTotal {
			return errors.New("內容包的筆記太多")
		}
		m, problems := lunavault.Inspect(p, data)
		if m != nil && !slices.Contains(supported, m.Kind) {
			s.Ignored = append(s.Ignored, p)
			return nil
		}
		s.Problems = append(s.Problems, problems...)
		if m == nil {
			return nil
		}
		if other, ok := first[m.Ref]; ok {
			bad(p, lunavault.ProblemDuplicateID, fmt.Sprintf("ID %s 與 %s 重複", m.ID, other))
			return nil
		}
		first[m.Ref] = p
		added := note{Meta: *m, data: data, images: lunavault.Images(p, data)}
		if m.Kind == lunavault.KindCard {
			if added.deckID = lunavault.CardDeck(data); added.deckID == "" {
				bad(p, lunavault.ProblemMissingField, "缺少 deck_id")
			}
		}
		if s.notes = append(s.notes, added); len(s.notes) > maxFiles {
			return errors.New("內容包的檔案太多")
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("無法讀取內容包：%w", err)
	}
	if len(s.notes) == 0 && len(s.Problems) == 0 {
		bad(ManifestFile, lunavault.ProblemUnreadable, "內容包裡沒有可匯入的筆記")
	}
	slices.SortFunc(s.notes, func(a, b note) int { return cmp.Compare(a.Path, b.Path) })
	if !hasImages {
		return nil
	}
	if err := s.readImages(files, imageSizes, bad); err != nil {
		return fmt.Errorf("無法讀取內容包：%w", err)
	}
	return nil
}

// readImages 只讀筆記引用的圖片，README 的截圖等不匯入。
func (s *Source) readImages(files fs.FS, sizes map[string]int64, bad func(string, lunavault.ProblemCode, string)) error {
	seen := map[string]bool{"": true} // 空字串是外部連結
	var total int64
	for _, n := range s.notes {
		for _, p := range n.images {
			if seen[p] {
				continue
			}
			seen[p] = true
			size, ok := sizes[p]
			if !ok {
				s.absent = append(s.absent, p)
				continue
			}
			if size > maxImageSize {
				bad(p, lunavault.ProblemUnreadable, "圖片超過 40 MB")
				continue
			}
			if total += size; total > maxImageTotal {
				return errors.New("內容包的圖片太多")
			}
			data, err := readFile(files, p, size)
			if err != nil {
				return err
			}
			if err := lunavault.CheckImage(p, data); err != nil {
				bad(p, lunavault.ProblemUnreadable, err.Error())
				continue
			}
			s.images = append(s.images, image{p, safefs.VersionOf(data), func() ([]byte, error) { return data, nil }})
		}
	}
	slices.SortFunc(s.images, func(a, b image) int { return cmp.Compare(a.path, b.path) })
	return nil
}

// readFile 最多讀 limit 位元組。zip 標示的大小可能不實。
func readFile(files fs.FS, p string, limit int64) ([]byte, error) {
	f, err := files.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%s：%w", p, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s 的大小與標示不符", p)
	}
	return data, nil
}

func (s *Source) readManifest(files fs.FS) error {
	info, err := fs.Lstat(files, ManifestFile)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w：找不到 %s", ErrNotPack, ManifestFile)
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() { // 不跟隨符號連結
		return fmt.Errorf("%s 不是一般檔案", ManifestFile)
	}
	if info.Size() > maxFileSize {
		return fmt.Errorf("%s 太大", ManifestFile)
	}
	data, err := readFile(files, ManifestFile, maxFileSize)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &s.Manifest); err != nil {
		return fmt.Errorf("%s 不是正確的 JSON：%w", ManifestFile, err)
	}
	s.Title = strings.Join(strings.Fields(s.Title), " ")
	switch {
	case s.Schema > schemaVersion:
		return errors.New("內容包的格式較新，請先更新 Lunaria")
	case s.Schema < 1:
		return fmt.Errorf("%s 缺少 schema", ManifestFile)
	case !validID.MatchString(s.ID):
		return fmt.Errorf("%s 的 id 只能用小寫英文、數字與連字號", ManifestFile)
	case s.Title == "":
		return fmt.Errorf("%s 缺少 title", ManifestFile)
	}
	return nil
}
