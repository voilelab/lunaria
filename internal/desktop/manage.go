package desktop

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/voilelab/lunaria/internal/practice"
	"github.com/voilelab/lunaria/lunavault"
)

// Arcana 列出大阿卡納的標準身分。
func (s *Service) Arcana() []lunavault.Arcanum { return lunavault.MajorArcana() }

// PatchCard 修改卡牌。
func (s *Service) PatchCard(id, version string, p lunavault.CardPatch) error {
	v, err := s.current()
	if err != nil {
		return err
	}
	return v.PatchCard(id, lunavault.Version(version), p)
}

// Deck 讀取牌組說明，供編輯使用。
func (s *Service) Deck(id string) (*lunavault.Deck, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	return v.Deck(id)
}

// SaveDeck 修改牌組名稱、說明、逆位預設與啟用的牌。id 為空時建立新牌組。
func (s *Service) SaveDeck(id, version, title, description string, allowReversed *bool, enabled []string) (string, error) {
	v, err := s.current()
	if err != nil {
		return "", err
	}
	id, err = v.SaveDeck(id, lunavault.Version(version), title, description, allowReversed)
	if err != nil || len(enabled) == 0 {
		return id, err
	}
	return id, v.SetEnabledCards(id, enabled)
}

// CopyDeck 複製牌組。
func (s *Service) CopyDeck(id, title string) (string, error) {
	v, err := s.current()
	if err != nil {
		return "", err
	}
	return v.CopyDeck(id, title)
}

// AddCards 讓使用者選圖片並加入牌組，回傳加入的張數，取消時為 0。
func (s *Service) AddCards(deckID string) (int, error) {
	v, err := s.current()
	if err != nil {
		return 0, err
	}
	paths, err := s.opts.PickImages("選擇牌圖，檔名會成為牌名")
	if err != nil || len(paths) == 0 {
		return 0, err
	}
	files := make([]lunavault.ImageFile, len(paths))
	for i, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return 0, fmt.Errorf("無法讀取 %s：%w", filepath.Base(p), err)
		}
		files[i] = lunavault.ImageFile{Name: filepath.Base(p), Data: data}
	}
	return len(files), v.AddCards(deckID, files)
}

// 圖片用途對應的資料夾。
var imageFolders = map[string]string{"spread": "牌陣/背景", "ritual": "儀式/圖片"}

// SaveImage 保存一張圖片並回傳 Vault 內的路徑。content 為 base64。
func (s *Service) SaveImage(use, name, content string) (string, error) {
	v, err := s.current()
	if err != nil {
		return "", err
	}
	folder, ok := imageFolders[use]
	if !ok {
		return "", fmt.Errorf("未知的圖片用途 %q", use)
	}
	data, err := base64.StdEncoding.DecodeString(content)
	if err != nil {
		return "", errors.New("圖片內容無法讀取")
	}
	return v.SaveImage(folder, lunavault.ImageFile{Name: name, Data: data})
}

// SaveSpread 儲存牌陣。
func (s *Service) SaveSpread(in lunavault.SpreadEdit) (string, error) {
	v, err := s.current()
	if err != nil {
		return "", err
	}
	return v.SaveSpread(in)
}

// Rules 列出選牌規則。
func (s *Service) Rules() ([]*lunavault.Rule, error) {
	return load(s, lunavault.KindRule, (*lunavault.Vault).Rule)
}

// SaveRule 儲存選牌規則。
func (s *Service) SaveRule(id, version, title string, keys []string) (string, error) {
	v, err := s.current()
	if err != nil {
		return "", err
	}
	return v.SaveRule(id, lunavault.Version(version), title, keys)
}

// SaveRitual 儲存儀式。
func (s *Service) SaveRitual(in lunavault.RitualEdit) (string, error) {
	v, err := s.current()
	if err != nil {
		return "", err
	}
	return v.SaveRitual(in)
}

// UsedBy 列出引用某個物件的筆記，刪除前顯示。
func (s *Service) UsedBy(ref lunavault.Ref) ([]lunavault.Usage, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	return v.UsedBy(ref)
}

// Delete 把物件移到 .trash。刪除牌組時包含卡牌筆記。
func (s *Service) Delete(ref lunavault.Ref) error {
	v, err := s.current()
	if err != nil {
		return err
	}
	switch ref.Kind {
	case lunavault.KindDeck:
		return v.TrashDeck(ref.ID)
	case lunavault.KindEntry, lunavault.KindRitual, lunavault.KindSpread, lunavault.KindRule, lunavault.KindCard:
		return v.Trash(ref)
	}
	return fmt.Errorf("不能刪除 %s", ref.Kind)
}

// PreferenceEdit 是某個範圍的偏好與可用選項。
type PreferenceEdit struct {
	Own       lunavault.Overrides `json:"own"`
	Inherited practice.Settings   `json:"inherited"` // 上層的結果，只有個別儀式適用
	Uses      practice.Uses       `json:"uses"`
	Rules     []Choice            `json:"rules"`
	Spreads   []Choice            `json:"spreads"`
}

// Preference 讀取某個範圍自己的偏好。
func (s *Service) Preference(scope lunavault.Scope, targetID string) (*PreferenceEdit, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	out := &PreferenceEdit{
		Uses:    practice.Uses{Draw: true, Relax: true, Observe: true, Meditate: true, Timer: true, Prompts: true},
		Spreads: choices(v, lunavault.KindSpread),
		Rules:   append([]Choice{{practice.RuleEnabled, "所有啟用的牌"}}, choices(v, lunavault.KindRule)...),
	}
	if p, err := v.PreferenceFor(scope, targetID); err != nil {
		return nil, err
	} else if p != nil {
		out.Own = p.Overrides
	}
	if scope == lunavault.ScopeRitual {
		r, err := v.Ritual(targetID)
		if err != nil {
			return nil, err
		}
		out.Uses = practice.UsesOf(r)
		d, err := deckOf(v, r.DeckID)
		if err != nil {
			return nil, err
		}
		if out.Inherited, err = practice.Inherited(v, r, d); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SavePreference 儲存某個範圍的偏好，沒有指定的欄位改為繼承。
func (s *Service) SavePreference(scope lunavault.Scope, targetID, title string, o lunavault.Overrides) error {
	v, err := s.current()
	if err != nil {
		return err
	}
	return v.SetPreference(scope, targetID, title, o)
}

// ManualEntry 是補登紀錄的輸入。
type ManualEntry struct {
	Title       string               `json:"title"`
	RitualID    string               `json:"ritualId"`
	StartedAt   string               `json:"startedAt"` // 當地時間 2006-01-02T15:04
	Minutes     int                  `json:"minutes"`
	MoonPhase   string               `json:"moonPhase"`
	MoonPercent int                  `json:"moonPercent"`
	Patch       lunavault.EntryPatch `json:"patch"`
}

// AddEntry 補登一筆紀錄並回傳 ID。
func (s *Service) AddEntry(e ManualEntry) (string, error) {
	v, err := s.current()
	if err != nil {
		return "", err
	}
	at, err := time.ParseInLocation("2006-01-02T15:04", e.StartedAt, time.Local)
	if err != nil {
		return "", errors.New("請填寫正確的日期與時間")
	}
	return v.AddEntry(lunavault.ManualEntry{
		Title: e.Title, RitualID: e.RitualID, StartedAt: at, Minutes: e.Minutes,
		MoonPhase: e.MoonPhase, MoonPercent: &e.MoonPercent, Patch: e.Patch,
	})
}

const searchLimit = 100

// Search 搜尋整個 Vault。
func (s *Service) Search(query string) ([]lunavault.Hit, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	return v.Search(query, searchLimit)
}

// Stats 統計一段期間的練習，空字串表示不限。
func (s *Service) Stats(from, to string) (practice.Stats, error) {
	entries, err := load(s, lunavault.KindEntry, (*lunavault.Vault).Entry)
	if err != nil {
		return practice.Stats{}, err
	}
	v, err := s.current()
	if err != nil {
		return practice.Stats{}, err
	}
	names := map[string]string{}
	for _, m := range v.List(lunavault.KindRitual) {
		names[m.ID] = m.Title
	}
	return practice.Summarize(entries, names, from, to), nil
}
