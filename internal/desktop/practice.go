package desktop

import (
	"cmp"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/voilelab/lunaria/internal/practice"
	"github.com/voilelab/lunaria/lunavault"
	"github.com/voilelab/lunaria/motion"
	"github.com/voilelab/lunaria/starter"
)

// Choice 是選單的一個選項。
type Choice struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Preparation 是開始前顯示的設定與檢查結果。
type Preparation struct {
	Ritual    *lunavault.Ritual `json:"ritual"`
	Inherited practice.Settings `json:"inherited"` // 不含本次調整
	Settings  practice.Settings `json:"settings"`
	Uses      practice.Uses     `json:"uses"`
	Plan      *practice.Plan    `json:"plan"` // 不需抽牌時為 nil
	DeckID    string            `json:"deckId"`
	Decks     []Choice          `json:"decks"`
	Rules     []Choice          `json:"rules"`
	Spreads   []Choice          `json:"spreads"`
}

// Prepare 依設定檢查儀式能否開始。deckID 只用於沒有綁定牌組的儀式。
func (s *Service) Prepare(ritualID string, once lunavault.Overrides, deckID string) (*Preparation, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	r, err := v.Ritual(ritualID)
	if err != nil {
		return nil, err
	}
	p := &Preparation{Ritual: r, Uses: practice.UsesOf(r), Decks: choices(v, lunavault.KindDeck), Spreads: choices(v, lunavault.KindSpread)}
	p.Rules = append([]Choice{{practice.RuleEnabled, "所有啟用的牌"}}, choices(v, lunavault.KindRule)...)
	if p.Uses.Draw {
		p.DeckID = cmp.Or(r.DeckID, deckID)
		if p.DeckID == "" {
			s.mu.RLock()
			last := s.lastDeck
			s.mu.RUnlock()
			if slices.ContainsFunc(p.Decks, func(c Choice) bool { return c.ID == last }) {
				p.DeckID = last
			}
		}
	}
	d, err := deckOf(v, p.DeckID)
	if err != nil {
		return nil, err
	}
	if p.Inherited, err = practice.Resolve(v, r, d, lunavault.Overrides{}); err != nil {
		return nil, err
	}
	p.Settings = p.Inherited.Apply(once)
	if !p.Uses.Draw {
		return p, nil
	}
	p.Plan, err = practice.NewPlan(v, p.DeckID, p.Settings)
	return p, err
}

// deckOf 讀取牌組，未選擇或不能用時為 nil，由 NewPlan 說明原因。
func deckOf(v *lunavault.Vault, id string) (*lunavault.Deck, error) {
	if id == "" {
		return nil, nil
	}
	d, err := v.Deck(id)
	if errors.Is(err, lunavault.ErrNotFound) || errors.Is(err, lunavault.ErrDuplicateID) {
		return nil, nil
	}
	return d, err
}

func choices(v *lunavault.Vault, kind lunavault.Kind) []Choice {
	out := []Choice{}
	for _, m := range v.List(kind) {
		out = append(out, Choice{m.ID, m.Title})
	}
	return out
}

// StartRequest 是開始練習時的輸入。
type StartRequest struct {
	RitualID    string              `json:"ritualId"`
	Once        lunavault.Overrides `json:"once"`
	DeckID      string              `json:"deckId"`
	Remember    bool                `json:"remember"` // 將本次調整存為此儀式的預設
	Intention   string              `json:"intention"`
	MoodBefore  string              `json:"moodBefore"`
	Weather     string              `json:"weather"`
	MoonPhase   string              `json:"moonPhase"`
	MoonPercent int                 `json:"moonPercent"`
}

// Session 是進行中的練習，由日誌與儀式組成，因此關閉 App 後可以接續。
type Session struct {
	Entry    *lunavault.Entry  `json:"entry"`
	Settings practice.Settings `json:"settings"`
	Steps    []lunavault.Step  `json:"steps"`
	DeckID   string            `json:"deckId"`  // 抽牌前使用的牌組
	Cards    []*lunavault.Card `json:"cards"`   // 已翻開的牌，與 entry.draw.cards 同順序，未翻開為 null
	Blocked  string            `json:"blocked"` // 無法繼續引導的原因，仍可結束並保存
}

// Start 建立進行中的日誌並開始練習。
func (s *Service) Start(req StartRequest) (*Session, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	p, err := s.Prepare(req.RitualID, req.Once, req.DeckID)
	if err != nil {
		return nil, err
	}
	if len(p.Ritual.Steps) == 0 {
		return nil, errors.New("這個儀式沒有任何步驟")
	}
	if p.Plan != nil && len(p.Plan.Problems) > 0 {
		return nil, errors.New(p.Plan.Problems[0])
	}
	titles := make([]string, len(p.Ritual.Steps))
	for i, step := range p.Ritual.Steps {
		titles[i] = step.Title
	}
	if p.Plan != nil {
		p.Settings.SpreadID = p.Plan.Spread.ID // 記下預設選到的牌陣
	}
	m, err := v.CreateEntry(lunavault.NewEntry{
		Ritual: p.Ritual, StartedAt: time.Now(), Settings: p.Settings.Snapshot(p.Ritual), DeckID: p.DeckID,
		Weather: req.Weather, MoonPhase: req.MoonPhase, MoonPercent: &req.MoonPercent, MoodBefore: req.MoodBefore,
		Intention: req.Intention, StepTitles: titles, HasDraw: p.Uses.Draw,
	})
	if err != nil {
		return nil, err
	}
	// 練習已建立，記住偏好失敗不影響進行
	if req.Remember && req.Once != (lunavault.Overrides{}) {
		if err := v.SavePreference(lunavault.ScopeRitual, p.Ritual.ID, p.Ritual.Title+"偏好", req.Once); err != nil {
			slog.Warn("無法儲存儀式偏好", "error", err)
		}
	}
	if p.Uses.Draw && p.Ritual.DeckID == "" {
		s.rememberDeck(p.DeckID)
	}
	return s.Session(m.ID)
}

func (s *Service) rememberDeck(id string) {
	s.mu.Lock()
	s.lastDeck = id
	s.mu.Unlock()
	if s.opts.VaultPath != "" {
		return
	}
	c, err := loadConfig(s.opts.ConfigDir)
	if err == nil {
		c.LastDeck = id
		err = c.save(s.opts.ConfigDir)
	}
	if err != nil {
		slog.Warn("無法記住牌組", "error", err)
	}
}

// Session 讀取練習目前的狀態。
func (s *Service) Session(entryID string) (*Session, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	e, err := v.Entry(entryID)
	if err != nil {
		return nil, err
	}
	out := &Session{Entry: e, Steps: []lunavault.Step{}, DeckID: e.DeckID}
	out.Cards, err = drawnCards(v, e.Draw)
	if err != nil {
		return nil, err
	}
	r, err := v.Ritual(e.RitualID)
	if err != nil {
		out.Blocked = "找不到這次使用的儀式"
		return out, nil
	}
	out.Settings = practice.Defaults(r, nil).Apply(e.Settings) // 逆位已記在日誌
	isSame := len(r.Steps) == len(e.Steps)
	for i := 0; isSame && i < len(r.Steps); i++ {
		isSame = strings.Join(strings.Fields(r.Steps[i].Title), " ") == e.Steps[i].Title
	}
	if !isSame {
		out.Blocked = "儀式的步驟在練習開始後改過"
		return out, nil
	}
	out.Steps = out.Settings.Steps(r)
	return out, nil
}

// drawnCards 找出已翻開的牌。卡牌筆記搬移後改用牌組與牌身分比對。
func drawnCards(v *lunavault.Vault, d *lunavault.Draw) ([]*lunavault.Card, error) {
	if d == nil {
		return []*lunavault.Card{}, nil
	}
	out := make([]*lunavault.Card, len(d.Cards))
	byPath := map[string]string{}
	for _, m := range v.List(lunavault.KindCard) {
		byPath[m.Path] = m.ID
	}
	var deck []*lunavault.Card
	for i, c := range d.Cards {
		if !c.IsRevealed {
			continue
		}
		if id, ok := byPath[c.Path]; ok {
			card, err := v.Card(id)
			if err == nil {
				out[i] = card
				continue
			}
		}
		if deck == nil {
			var err error
			if deck, err = v.Cards(d.DeckID); err != nil {
				return nil, err
			}
		}
		for _, card := range deck {
			if card.CardKey == c.CardKey {
				out[i] = card
				break
			}
		}
	}
	return out, nil
}

// Draw 抽牌並立即存檔。已抽過時回傳原本的結果，不會重抽。
func (s *Service) Draw(entryID string) (*Session, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	now, err := s.Session(entryID)
	if err != nil || now.Entry.Draw != nil {
		return now, err
	}
	plan, err := practice.NewPlan(v, now.DeckID, now.Settings)
	if err != nil {
		return nil, err
	}
	record, err := plan.Draw()
	if err != nil {
		return nil, err
	}
	if err := v.RecordDraw(entryID, record); err != nil && !errors.Is(err, lunavault.ErrAlreadyDrawn) {
		return nil, err
	}
	return s.Session(entryID)
}

// Reveal 翻開牌位，存檔成功才回傳牌面。
func (s *Service) Reveal(entryID string, slots []int) (*Session, error) {
	v, err := s.current()
	if err != nil {
		return nil, err
	}
	if err := v.Reveal(entryID, slots); err != nil {
		return nil, err
	}
	return s.Session(entryID)
}

// SaveProgress 儲存目前步驟、時間與觀察。
func (s *Service) SaveProgress(entryID string, p lunavault.Progress) error {
	v, err := s.current()
	if err != nil {
		return err
	}
	return v.SaveProgress(entryID, p)
}

// FinishRequest 是結束練習時的輸入。
type FinishRequest struct {
	Progress lunavault.Progress   `json:"progress"`
	IsEarly  bool                 `json:"isEarly"`
	Patch    lunavault.EntryPatch `json:"patch"`
}

// Finish 結束練習並保存感受。
func (s *Service) Finish(entryID string, req FinishRequest) error {
	v, err := s.current()
	if err != nil {
		return err
	}
	return v.FinishEntry(entryID, req.Progress, req.IsEarly, time.Now(), req.Patch)
}

// PatchEntry 修改日誌。version 不符表示檔案在外部改過。
func (s *Service) PatchEntry(entryID, version string, p lunavault.EntryPatch) error {
	v, err := s.current()
	if err != nil {
		return err
	}
	_, err = v.PatchEntry(entryID, lunavault.Version(version), p)
	return err
}

// AppendReview 追加一則回顧。
func (s *Service) AppendReview(entryID, text string) error {
	v, err := s.current()
	if err != nil {
		return err
	}
	_, err = v.AppendReview(entryID, time.Now(), text)
	return err
}

// MotionSource 是動畫的 JSON。custom 無法繪製時改用 builtin。
type MotionSource struct {
	Custom  string `json:"custom"`
	Builtin string `json:"builtin"`
	Problem string `json:"problem"` // Vault 內的版本無法使用的原因
}

// Motion 讀取講解動畫，優先使用 Vault 內自訂的版本。
func (s *Service) Motion(id string) (MotionSource, error) {
	v, err := s.current()
	if err != nil {
		return MotionSource{}, err
	}
	found, err := motion.Find(id, v.Motions(), starter.Motions())
	if err != nil {
		return MotionSource{}, err
	}
	var out MotionSource
	if found.Custom != nil && (found.Builtin == nil || !starter.IsCopiedMotion(found.Custom.JSON)) {
		out.Custom = string(found.Custom.JSON)
	}
	if found.Builtin != nil {
		out.Builtin = string(found.Builtin.JSON)
	}
	if found.Problem != nil {
		out.Problem = found.Problem.Error()
	}
	return out, nil
}
