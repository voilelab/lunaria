// Package desktop 把 Vault 提供給畫面，只做轉接。
package desktop

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/voilelab/lunaria/internal/pack/remote"
	"github.com/voilelab/lunaria/lunavault"
	"github.com/voilelab/lunaria/starter"
)

// ErrNoVault 表示還沒開啟 Vault。
var ErrNoVault = errors.New("尚未開啟 Vault")

// Options 是建立服務所需的外部相依。
type Options struct {
	ConfigDir string
	VaultPath string // 指定時不使用上次的 Vault，也不寫入設定
	// PickFolder 開啟選資料夾對話框，取消時回傳空字串。isWritable 表示之後會寫入。
	PickFolder func(title, button string, isWritable bool) (string, error)
	// PickImages 開啟可複選的圖片對話框，取消時回傳空清單。
	PickImages func(title string) ([]string, error)
	// PickZip 讓使用者選一個 zip 檔並讀取內容，取消時 data 為 nil。
	PickZip func(title string) (name string, data []byte, err error)
}

// Service 是畫面使用的 API。
type Service struct {
	opts Options

	mu          sync.RWMutex
	vault       *lunavault.Vault
	path        string
	lastDeck    string
	lastError   string
	packSources map[string]string // 資料夾或網址
	pending     *pendingPack
	sync        syncState

	adoptMu sync.Mutex // 同時只補一次預設內容的紀錄

	remote   *remote.Client
	remoteMu sync.Mutex // 背景檢查同時只下載一次
	checks   map[string]remoteCheck
}

// New 建立服務。
func New(opts Options) *Service { return &Service{opts: opts, remote: remote.New(http.DefaultClient)} }

// State 是目前的 Vault 狀態。
type State struct {
	IsOpen   bool                `json:"isOpen"`
	Path     string              `json:"path"`
	Name     string              `json:"name"`
	Problems []lunavault.Problem `json:"problems"`
	Error    string              `json:"error"` // 啟動時無法開啟上次 Vault 的原因
}

// start 開啟上次使用的 Vault。失敗時顯示歡迎畫面，不中斷啟動。
func (s *Service) start() {
	p := s.opts.VaultPath
	if p == "" {
		c, err := loadConfig(s.opts.ConfigDir)
		if err != nil {
			s.lastError = fmt.Sprintf("無法讀取設定：%v", err)
			return
		}
		p, s.lastDeck, s.packSources = c.LastVault, c.LastDeck, c.PackSources
	}
	if p == "" {
		return
	}
	if err := s.open(p); err != nil {
		s.lastError = err.Error()
	}
}

// ServiceShutdown 關閉 Vault。
func (s *Service) ServiceShutdown() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vault == nil {
		return nil
	}
	v := s.vault
	s.vault = nil
	return v.Close()
}

// open 開啟成功後才取代目前的 Vault。
func (s *Service) open(p string) error {
	v, err := lunavault.Open(p)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("找不到資料夾 %s", p)
	}
	if err != nil {
		return fmt.Errorf("無法開啟 %s：%w", p, err)
	}
	if v.IsEmpty() {
		return errors.Join(fmt.Errorf("%s 裡沒有 Lunaria 筆記", p), v.Close())
	}
	s.mu.Lock()
	old := s.vault
	s.vault, s.path, s.lastError = v, p, ""
	s.mu.Unlock()
	if old != nil {
		return old.Close()
	}
	return nil
}

func (s *Service) remember(p string) error {
	if s.opts.VaultPath != "" {
		return nil
	}
	c, err := loadConfig(s.opts.ConfigDir)
	if err == nil {
		if c.LastVault != p {
			c = config{LastVault: p, PackSources: c.PackSources}
		}
		err = c.save(s.opts.ConfigDir)
	}
	if err != nil {
		return fmt.Errorf("Vault 已開啟，但無法記住位置：%w", err)
	}
	return nil
}

// State 回傳目前狀態。
func (s *Service) State() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st := State{Error: s.lastError}
	if s.vault != nil {
		st.IsOpen, st.Path, st.Name = true, s.path, filepath.Base(s.path)
		st.Problems = s.vault.Problems()
	}
	return st
}

// ChooseVault 讓使用者選擇既有 Vault。取消時維持原狀。
func (s *Service) ChooseVault() (State, error) {
	p, err := s.opts.PickFolder("選擇 Lunaria Vault", "開啟", true)
	if err != nil || p == "" {
		return s.State(), err
	}
	if err := s.open(p); err != nil {
		return s.State(), err
	}
	return s.State(), s.remember(p)
}

// CreateVault 在使用者選的位置建立新 Vault。取消時維持原狀。
func (s *Service) CreateVault() (State, error) {
	parent, err := s.opts.PickFolder("選擇要放置新 Vault 的位置", "建立", true)
	if err != nil || parent == "" {
		return s.State(), err
	}
	p, err := starter.Create(parent)
	if errors.Is(err, fs.ErrExist) {
		return s.State(), fmt.Errorf("這個位置已經有 %s 資料夾", starter.FolderName)
	}
	if err != nil {
		return s.State(), fmt.Errorf("無法建立 Vault：%w", err)
	}
	if err := s.open(p); err != nil {
		return s.State(), err
	}
	return s.State(), s.remember(p)
}

// Rescan 重新讀取整個 Vault。
func (s *Service) Rescan() (State, error) {
	v, err := s.current()
	if err != nil {
		return s.State(), err
	}
	err = v.Rescan()
	return s.State(), err
}

func (s *Service) current() (*lunavault.Vault, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.vault == nil {
		return nil, ErrNoVault
	}
	return s.vault, nil
}

// EntrySummary 是列表用的日誌摘要。
type EntrySummary struct {
	ID              string           `json:"id"`
	Title           string           `json:"title"`
	RitualID        string           `json:"ritualId"`
	StartedAt       time.Time        `json:"startedAt"`
	Day             string           `json:"day"` // 當地日期
	Clock           string           `json:"clock"`
	Status          lunavault.Status `json:"status"`
	IsExample       bool             `json:"isExample"`
	Detail          string           `json:"detail"`
	HasDraw         bool             `json:"hasDraw"`
	DurationSeconds *int             `json:"durationSeconds"`
}

// Entries 由新到舊列出日誌。
func (s *Service) Entries() ([]EntrySummary, error) {
	list, err := load(s, lunavault.KindEntry, (*lunavault.Vault).Entry)
	if err != nil {
		return nil, err
	}
	out := make([]EntrySummary, 0, len(list))
	for _, e := range list {
		sum := EntrySummary{
			ID: e.ID, Title: e.Title, RitualID: e.RitualID, StartedAt: e.StartedAt, Status: e.Status, IsExample: e.IsExample,
			HasDraw: e.Draw != nil, DurationSeconds: e.DurationSeconds, Detail: cmp.Or(e.MoodAfter, e.MoodBefore),
		}
		if !e.StartedAt.IsZero() { // 以紀錄當時的時區顯示
			sum.Day, sum.Clock = e.StartedAt.Format(time.DateOnly), e.StartedAt.Format("15:04")
		}
		if e.Draw != nil {
			sum.Detail = cmp.Or(e.Draw.SpreadName, sum.Detail)
		}
		out = append(out, sum)
	}
	slices.SortStableFunc(out, func(a, b EntrySummary) int { return b.StartedAt.Compare(a.StartedAt) })
	return out, nil
}

// Entry 讀取一篇日誌。
func (s *Service) Entry(id string) (*lunavault.Entry, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	return v.Entry(id)
}

// DeckSummary 是列表用的牌組摘要。
type DeckSummary struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	Cover        string `json:"cover"`
	CardCount    int    `json:"cardCount"`
	EnabledCount int    `json:"enabledCount"`
}

// Decks 列出牌組。
func (s *Service) Decks() ([]DeckSummary, error) {
	decks, err := load(s, lunavault.KindDeck, (*lunavault.Vault).Deck)
	if err != nil {
		return nil, err
	}
	cards, err := load(s, lunavault.KindCard, (*lunavault.Vault).Card)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(cards, func(a, b *lunavault.Card) int { return cmp.Compare(a.Order, b.Order) })
	out := make([]DeckSummary, 0, len(decks))
	for _, d := range decks {
		sum := DeckSummary{ID: d.ID, Title: d.Title, Description: d.Description}
		for _, c := range cards {
			if c.DeckID != d.ID {
				continue
			}
			sum.CardCount++
			if c.IsEnabled {
				sum.EnabledCount++
			}
			if sum.Cover == "" {
				sum.Cover = c.Image
			}
		}
		out = append(out, sum)
	}
	return out, nil
}

// Cards 依順序列出牌組的牌。
func (s *Service) Cards(deckID string) ([]*lunavault.Card, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	if _, err := v.Deck(deckID); err != nil {
		return nil, err
	}
	return v.Cards(deckID)
}

// Spreads 列出牌陣，牌位少的在前。
func (s *Service) Spreads() ([]*lunavault.Spread, error) {
	list, err := load(s, lunavault.KindSpread, (*lunavault.Vault).Spread)
	slices.SortStableFunc(list, func(a, b *lunavault.Spread) int { return cmp.Compare(len(a.Slots), len(b.Slots)) })
	return list, err
}

// Rituals 列出儀式。
func (s *Service) Rituals() ([]*lunavault.Ritual, error) {
	return load(s, lunavault.KindRitual, (*lunavault.Vault).Ritual)
}

// Ritual 讀取一份儀式。
func (s *Service) Ritual(id string) (*lunavault.Ritual, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	return v.Ritual(id)
}

// load 讀取某種物件的全部內容。掃描後才消失的檔案略過。
func load[T any](s *Service, kind lunavault.Kind, get func(*lunavault.Vault, string) (T, error)) ([]T, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	out := []T{}
	for _, m := range v.List(kind) {
		item, err := get(v, m.ID)
		if errors.Is(err, lunavault.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

// ServeHTTP 提供 Vault 內的圖片，以及內容包預覽中的圖片。
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	v, err := s.current()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if theirs, ok := strings.CutPrefix(name, packImagePrefix); ok {
		s.servePackImage(w, r, theirs)
		return
	}
	data, mime, version, err := v.Image(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", mime)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-cache") // 每次以 ETag 核對，換圖後立即更新
	etag := `"` + string(version) + `"`
	h.Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if r.Method == http.MethodGet {
		_, _ = w.Write(data)
	}
}
