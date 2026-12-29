package desktop

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/voilelab/lunaria/internal/pack"
	"github.com/voilelab/lunaria/lunavault"
	"github.com/voilelab/lunaria/starter"
)

// PackSummary 是已匯入的內容包。
type PackSummary struct {
	ID      string             `json:"id"`
	Title   string             `json:"title"`
	Version string             `json:"version"`
	Source  string             `json:"source"` // 這台電腦還沒指定來源時為空
	Missing []pack.Requirement `json:"missing"`
	// IsBuiltin 表示內容隨 App 提供，不需要來源資料夾。
	IsBuiltin bool `json:"isBuiltin"`
	IsPaused  bool `json:"isPaused"` // 已停止追蹤
}

// PackPreview 是匯入或更新前的預覽。Problems 不為空時沒有 Plan。
type PackPreview struct {
	Title    string              `json:"title"`
	Source   string              `json:"source"`
	Plan     *pack.Plan          `json:"plan"`
	Problems []lunavault.Problem `json:"problems"`
}

// pendingPack 保留預覽當時的內容，套用時不重讀來源。
type pendingPack struct {
	vault *lunavault.Vault
	dir   string
	id    string // 指定某個內容包的來源時才有
	plan  *pack.Plan
}

// Packs 列出已匯入的內容包。
func (s *Service) Packs() ([]PackSummary, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	_ = s.adopt(v) // 寫不進去時只是不列出預設內容，檢查更新時才回報
	list, err := pack.List(v)
	out := make([]PackSummary, 0, len(list))
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range list {
		out = append(out, PackSummary{p.ID, p.Title, p.Version, s.packSources[p.ID], pack.Missing(v, p.Requires), p.ID == starter.PackID, p.IsPaused})
	}
	slices.SortStableFunc(out, func(a, b PackSummary) int { // 預設內容排在最前面
		return cmp.Compare(b.builtinRank(), a.builtinRank())
	})
	return out, err
}

func (p PackSummary) builtinRank() int {
	if p.IsBuiltin {
		return 1
	}
	return 0
}

// adopt 讓既有 Vault 開始追蹤預設內容，已有紀錄時不做任何事。
func (s *Service) adopt(v *lunavault.Vault) error {
	s.adoptMu.Lock()
	defer s.adoptMu.Unlock()
	return starter.Adopt(v)
}

// ChoosePack 讓使用者選來源資料夾並產生預覽，取消時回傳 nil。
// id 不為空時，只接受該內容包的來源。
func (s *Service) ChoosePack(id string) (*PackPreview, error) {
	if _, err := s.current(); err != nil {
		return nil, err
	}
	dir, err := s.opts.PickFolder("選擇含有 "+pack.ManifestFile+" 的資料夾", "選擇", false)
	if err != nil || dir == "" {
		return nil, err
	}
	return s.previewPack(dir, id)
}

// CheckPack 以記住的來源檢查更新，預設內容則與 App 內建的比較。
func (s *Service) CheckPack(id string) (*PackPreview, error) {
	if id == starter.PackID {
		return s.previewBuiltin()
	}
	s.mu.RLock()
	dir := s.packSources[id]
	s.mu.RUnlock()
	if dir == "" {
		return nil, errors.New("還沒有指定來源資料夾")
	}
	return s.previewPack(dir, id)
}

// RetryPack 重新檢查剛才的來源。
func (s *Service) RetryPack() (*PackPreview, error) {
	s.mu.RLock()
	p := s.pending
	s.mu.RUnlock()
	if p == nil {
		return nil, errors.New("請重新選擇來源資料夾")
	}
	return s.previewPack(p.dir, p.id)
}

func (s *Service) previewBuiltin() (*PackPreview, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	if err := s.adopt(v); err != nil {
		return nil, err
	}
	src, err := starter.Pack()
	if err != nil {
		return nil, err
	}
	return s.preview(v, src, "", src.ID)
}

func (s *Service) previewPack(dir, id string) (*PackPreview, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	isNested := overlaps(s.path, dir)
	s.mu.RUnlock()
	if isNested {
		return nil, errors.New("內容包要放在 Vault 以外的資料夾")
	}
	src, err := pack.ReadSource(dir)
	if err != nil {
		return nil, err
	}
	if src.ID == starter.PackID {
		return nil, fmt.Errorf("%s 的 id 不能用 %s，這是預設內容的 ID", pack.ManifestFile, src.ID)
	}
	if id != "" && src.ID != id {
		return nil, fmt.Errorf("這個資料夾是「%s」，不是要更新的內容包", src.Title)
	}
	if err := s.adopt(v); err != nil { // 先記錄預設內容，才知道哪些已有人管理
		return nil, err
	}
	out, err := s.preview(v, src, dir, id)
	if err == nil && out.Plan != nil && out.Plan.IsInstalled {
		return out, s.rememberPack(src.ID, dir)
	}
	return out, err
}

func (s *Service) preview(v *lunavault.Vault, src *pack.Source, dir, id string) (*PackPreview, error) {
	var err error
	out := &PackPreview{Title: src.Title, Source: dir, Problems: src.Problems}
	if len(src.Problems) == 0 {
		if out.Plan, err = pack.NewPlan(v, src); err != nil {
			return nil, err
		}
	}
	s.mu.Lock()
	s.pending = &pendingPack{v, dir, id, out.Plan}
	s.mu.Unlock()
	return out, nil
}

// overlaps 判斷兩個資料夾是否相同或互相包含。
func overlaps(a, b string) bool {
	resolve := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return p
	}
	a, b = resolve(a), resolve(b)
	inside := func(parent, child string) bool {
		rel, err := filepath.Rel(parent, child)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	return inside(a, b) || inside(b, a)
}

// packImagePrefix 以 . 開頭，不會與 Vault 的內容相撞。
const packImagePrefix = ".pack/"

// servePackImage 提供預覽中的來源圖片，讓使用者比較後再決定。
func (s *Service) servePackImage(w http.ResponseWriter, r *http.Request, name string) {
	s.mu.RLock()
	p := s.pending
	s.mu.RUnlock()
	if p == nil || p.plan == nil {
		http.NotFound(w, r)
		return
	}
	data, ok := p.plan.Image(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(data)) // 匯入時已確認是圖片
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		_, _ = w.Write(data)
	}
}

// takePending 取出剛才的預覽，每份只能用一次。
func (s *Service) takePending() (*pendingPack, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pending
	if p == nil || p.plan == nil || p.vault != s.vault {
		return nil, errors.New("預覽已失效，請重新檢查")
	}
	s.pending = nil
	return p, nil
}

// PackUpdates 在背景檢查更新，回傳有新內容的內容包 ID。
// 來源不存在或沒有權限時略過，手動檢查時才回報。
func (s *Service) PackUpdates() ([]string, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	out := []string{}
	if s.adopt(v) == nil {
		if src, err := starter.Pack(); err == nil {
			if ok, _ := pack.HasUpdate(v, src); ok {
				out = append(out, src.ID)
			}
		}
	}
	list, _ := pack.List(v)
	s.mu.RLock()
	sources := s.packSources // 只會整份換掉，不會就地修改
	s.mu.RUnlock()
	for _, in := range list {
		dir := sources[in.ID]
		if dir == "" || in.IsPaused || in.ID == starter.PackID {
			continue
		}
		src, err := pack.ReadSource(dir)
		if err != nil || src.ID != in.ID || len(src.Problems) > 0 {
			continue
		}
		if ok, _ := pack.HasUpdate(v, src); ok {
			out = append(out, in.ID)
		}
	}
	return out, nil
}

// DismissPack 略過預覽中的版本，來源再有變動時才提示。
func (s *Service) DismissPack() error {
	p, err := s.takePending()
	if err != nil {
		return err
	}
	return p.plan.Dismiss(p.vault)
}

// SetPackPaused 停止或重新追蹤內容包，已匯入的檔案不變。
func (s *Service) SetPackPaused(id string, isPaused bool) error {
	v, err := s.current()
	if err != nil {
		return err
	}
	return pack.SetPaused(v, id, isPaused)
}

// ApplyPack 套用剛才的預覽。take 是要採用來源版本或加回來的物件，cancel 是不要套用的變更。
func (s *Service) ApplyPack(take, cancel []lunavault.Ref) ([]pack.Skipped, error) {
	p, err := s.takePending()
	if err != nil {
		return nil, err
	}
	skipped, err := p.plan.Apply(p.vault, take, cancel)
	err = errors.Join(err, p.vault.Rescan())
	if p.dir != "" { // 預設內容沒有來源資料夾
		err = errors.Join(err, s.rememberPack(p.plan.Pack.ID, p.dir))
	}
	return skipped, err
}

// rememberPack 記住來源位置。位置因電腦而異，不寫進 Vault。
func (s *Service) rememberPack(id, dir string) error {
	s.mu.Lock()
	isKnown := s.packSources[id] == dir
	sources := maps.Clone(s.packSources)
	if sources == nil {
		sources = map[string]string{}
	}
	sources[id] = dir
	s.packSources = sources
	s.mu.Unlock()
	if isKnown || s.opts.VaultPath != "" {
		return nil
	}
	c, err := loadConfig(s.opts.ConfigDir)
	if err == nil {
		c.PackSources = sources
		err = c.save(s.opts.ConfigDir)
	}
	if err != nil {
		return fmt.Errorf("無法記住內容包的來源：%w", err)
	}
	return nil
}
