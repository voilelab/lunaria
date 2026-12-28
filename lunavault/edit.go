package lunavault

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/voilelab/lunaria/util/mdnote"
)

// ErrInput 表示輸入內容不完整或不合法。
var ErrInput = errors.New("內容有誤")

func inputError(format string, args ...any) error {
	return fmt.Errorf("%w：%s", ErrInput, fmt.Sprintf(format, args...))
}

// rename 修改 title 與相同文字的 H1，檔名不變。
func rename(n *mdnote.Note, title string) error {
	title = singleLine(title)
	if title == "" {
		return inputError("請填寫名稱")
	}
	old, err := n.String("title")
	if err != nil {
		return err
	}
	if h1 := n.Sections(1); len(h1) == 1 && h1[0].Title == old && old != title {
		if err := n.RenameSection(1, old, title); err != nil {
			return err
		}
	}
	return n.Set("title", title)
}

// setIntro 修改 H1 之下、第一個子標題之前的內容。
func setIntro(n *mdnote.Note, text string) error {
	h1 := n.Sections(1)
	if len(h1) == 0 {
		if strings.TrimSpace(text) == "" {
			return nil
		}
		return inputError("筆記沒有主標題，無法修改說明")
	}
	return n.SetOwnText(1, h1[0].Title, text)
}

// setOrDelete 寫入欄位，空字串時移除。
func setOrDelete(n *mdnote.Note, key, value string) error {
	if value = strings.TrimSpace(value); value == "" {
		return n.Delete(key)
	}
	return n.Set(key, value)
}

// setOrUnset 寫入欄位，nil 時移除。
func setOrUnset[T any](n *mdnote.Note, key string, value *T) error {
	if value == nil {
		return n.Delete(key)
	}
	return n.Set(key, *value)
}

// CardPatch 是可修改的卡牌欄位，nil 表示不變。
type CardPatch struct {
	Title         *string `json:"title"`
	CardKey       *string `json:"cardKey"`
	IsEnabled     *bool   `json:"isEnabled"`
	Upright       *string `json:"upright"`
	Reversed      *string `json:"reversed"`
	Contemplation *string `json:"contemplation"`
	Notes         *string `json:"notes"`
}

// PatchCard 只改指定的欄位與段落。
func (v *Vault) PatchCard(id string, base Version, p CardPatch) error {
	_, err := v.Update(Ref{KindCard, id}, base, func(n *mdnote.Note) error {
		if p.Title != nil {
			if err := rename(n, *p.Title); err != nil {
				return err
			}
		}
		if p.CardKey != nil {
			key := strings.TrimSpace(*p.CardKey)
			if key == "" { // 沒有標準身分的牌以自己的 ID 辨識
				key = id
			}
			arcana := "other"
			if isMajor(key) {
				arcana = "major"
			}
			if old, _ := n.String("card_key"); old != key {
				if err := errors.Join(n.Set("card_key", key), n.Set("arcana", arcana)); err != nil {
					return err
				}
			}
		}
		if err := setIf(n, "enabled", p.IsEnabled); err != nil {
			return err
		}
		for _, s := range []struct {
			title string
			text  *string
		}{{"正位", p.Upright}, {"逆位", p.Reversed}, {"觀想", p.Contemplation}, {"我的筆記", p.Notes}} {
			if s.text != nil {
				if err := n.SetSection(2, s.title, strings.TrimSpace(*s.text)); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return err
}

// SetEnabledCards 設定牌組中啟用的牌。
func (v *Vault) SetEnabledCards(deckID string, enabled []string) error {
	if len(enabled) == 0 {
		return inputError("至少要啟用一張牌")
	}
	cards, err := v.Cards(deckID)
	if err != nil {
		return err
	}
	for _, c := range cards {
		if want := slices.Contains(enabled, c.ID); want != c.IsEnabled {
			if err := v.PatchCard(c.ID, "", CardPatch{IsEnabled: &want}); err != nil {
				return err
			}
		}
	}
	return nil
}

// SaveDeck 修改牌組，id 為空時建立新牌組。allowReversed 為 nil 時移除逆位預設。回傳牌組 ID。
func (v *Vault) SaveDeck(id string, base Version, title, description string, allowReversed *bool) (string, error) {
	if id != "" {
		_, err := v.Update(Ref{KindDeck, id}, base, func(n *mdnote.Note) error {
			return errors.Join(rename(n, title), setIntro(n, description), setOrUnset(n, "allow_reversed", allowReversed))
		})
		return id, err
	}
	title = singleLine(title)
	if title == "" {
		return "", inputError("請填寫名稱")
	}
	id = NewID()
	n, err := newNote(KindDeck, id, title, "")
	if err != nil {
		return "", err
	}
	if err := errors.Join(setIntro(n, description), setIf(n, "allow_reversed", allowReversed)); err != nil {
		return "", err
	}
	_, err = v.create(v.freeFolder("牌組/"+SafeName(title), id), SafeName(title), id, n)
	return id, err
}

// freeFolder 找出尚未使用的資料夾名稱。
func (v *Vault) freeFolder(folder, id string) string {
	if _, err := fs.Stat(v.dir.FS(), folder); err == nil {
		return folder + " " + id[:8]
	}
	return folder
}

// ImageFile 是要加入 Vault 的圖片，保存原始內容。
type ImageFile struct {
	Name string // 含副檔名
	Data []byte
}

const maxImageSize = 40 << 20

// check 確認內容真的是圖片，並以實際格式決定副檔名。
func (f ImageFile) check() (name, ext string, err error) {
	name = SafeName(strings.TrimSuffix(path.Base(strings.ReplaceAll(f.Name, "\\", "/")), path.Ext(f.Name)))
	if len(f.Data) > maxImageSize {
		return "", "", inputError("%s 超過 40 MB", f.Name)
	}
	mime := http.DetectContentType(f.Data)
	for _, e := range []string{".webp", ".png", ".jpg", ".gif"} {
		if imageTypes[e] == mime {
			return name, e, nil
		}
	}
	return "", "", inputError("%s 不是支援的圖片（PNG、JPEG、WebP、GIF）", f.Name)
}

// SaveImage 把圖片存進資料夾並回傳路徑，不覆蓋同名檔案。
func (v *Vault) SaveImage(folder string, f ImageFile) (string, error) {
	name, ext, err := f.check()
	if err != nil {
		return "", err
	}
	for i := 1; i < 1000; i++ {
		p := folder + "/" + name + ext
		if i > 1 {
			p = fmt.Sprintf("%s/%s %d%s", folder, name, i, ext)
		}
		old, _, readErr := v.dir.Read(p)
		if readErr == nil && string(old) == string(f.Data) { // 內容相同就共用
			return p, nil
		}
		if _, err = v.dir.Create(p, f.Data); !errors.Is(err, fs.ErrExist) {
			return p, err
		}
	}
	return "", err
}

// AddCards 以圖片建立卡牌，檔名就是牌名。先檢查全部圖片再寫入。
func (v *Vault) AddCards(deckID string, files []ImageFile) error {
	deck, err := v.Deck(deckID)
	if err != nil {
		return err
	}
	for _, f := range files {
		if _, _, err := f.check(); err != nil {
			return err
		}
	}
	cards, err := v.Cards(deckID)
	if err != nil {
		return err
	}
	order := -1
	for _, c := range cards {
		order = max(order, c.Order)
	}
	folder := path.Dir(deck.Path)
	for _, f := range files {
		order++
		image, err := v.SaveImage(folder+"/牌圖", f)
		if err != nil {
			return err
		}
		title := singleLine(strings.TrimSuffix(path.Base(f.Name), path.Ext(f.Name)))
		id, key, arcana := NewID(), guessArcanum(title), "major"
		if key == "" {
			key, arcana = id, "other"
		}
		name := fmt.Sprintf("%02d-%s", order, SafeName(title))
		at := folder + "/" + name + ".md"
		n, err := newNote(KindCard, id, title, fmt.Sprintf("[%s](%s)\n\n![%s](%s)", singleLine(deck.Title), mdnote.EscapeTarget(relativeLink(at, deck.Path)), title, mdnote.EscapeTarget(relativeLink(at, image))))
		if err != nil {
			return err
		}
		if err := errors.Join(n.Set("deck_id", deckID), n.Set("card_key", key), n.Set("deck_order", order), n.Set("arcana", arcana), n.Set("enabled", true)); err != nil {
			return err
		}
		if n, err = mdnote.Parse(append(n.Bytes(), "\n## 正位\n\n## 逆位\n\n## 我的筆記\n"...)); err != nil {
			return err
		}
		if _, err := v.create(folder, name, id, n); err != nil {
			return err
		}
	}
	return nil
}

// CopyDeck 複製整副牌與牌圖，回傳新牌組 ID。
func (v *Vault) CopyDeck(id, title string) (string, error) {
	deck, err := v.Deck(id)
	if err != nil {
		return "", err
	}
	if title = singleLine(title); title == "" {
		return "", inputError("請填寫名稱")
	}
	cards, err := v.Cards(id)
	if err != nil {
		return "", err
	}
	images := map[string][]byte{} // 先讀完再寫入，避免留下半套
	for _, c := range cards {
		if c.Image == "" {
			continue
		}
		data, _, _, err := v.Image(c.Image)
		if errors.Is(err, syscall.ENETDOWN) { // 網頁版的牌圖還沒下載
			return "", errors.New("牌圖還沒下載完，請確認網路連線後再試")
		}
		if err == nil {
			images[c.Image] = data
		}
	}
	newID := NewID()
	from, to := path.Dir(deck.Path), v.freeFolder("牌組/"+SafeName(title), newID)
	// 保留資料夾內的相對位置，連結才不會失效
	target := func(p string) string {
		if rest, ok := strings.CutPrefix(p, from+"/"); ok {
			return to + "/" + rest
		}
		return to + "/" + path.Base(p)
	}
	duplicate := func(ref Ref, id string, change func(*mdnote.Note) error) error {
		m, n, err := v.read(ref)
		if err != nil {
			return err
		}
		if err := errors.Join(n.Set("id", id), change(n)); err != nil {
			return err
		}
		p := target(m.Path)
		_, err = v.create(path.Dir(p), strings.TrimSuffix(path.Base(p), ".md"), id, n)
		return err
	}
	if err := duplicate(deck.Ref, newID, func(n *mdnote.Note) error { return rename(n, title) }); err != nil {
		return "", err
	}
	for _, c := range cards {
		if c.Image != "" {
			if data, ok := images[c.Image]; ok {
				if _, err := v.dir.Create(target(c.Image), data); err != nil && !errors.Is(err, fs.ErrExist) {
					return "", err
				}
			}
		}
		cardID := NewID()
		err := duplicate(c.Ref, cardID, func(n *mdnote.Note) error {
			if c.CardKey == c.ID { // 以自己的 ID 辨識的自訂牌
				if err := n.Set("card_key", cardID); err != nil {
					return err
				}
			}
			return n.Set("deck_id", newID)
		})
		if err != nil {
			return "", err
		}
	}
	return newID, nil
}

// TrashDeck 把牌組與卡牌筆記移到 .trash。牌圖留在原處，因為舊日誌可能用到。
func (v *Vault) TrashDeck(id string) error {
	cards, err := v.Cards(id)
	if err != nil {
		return err
	}
	for _, c := range cards {
		if err := v.Trash(c.Ref); err != nil {
			return err
		}
	}
	return v.Trash(Ref{KindDeck, id})
}

// Usage 是引用某個物件的筆記。
type Usage struct {
	Ref
	Title string `json:"title"`
}

// UsedBy 列出引用牌組、牌陣或規則的儀式與偏好，以及使用某個儀式的日誌。
func (v *Vault) UsedBy(ref Ref) ([]Usage, error) {
	out := []Usage{}
	if ref.Kind == KindRitual {
		for _, m := range v.List(KindEntry) {
			e, err := v.Entry(m.ID)
			if err != nil {
				return nil, err
			}
			if e.RitualID == ref.ID {
				out = append(out, Usage{m.Ref, m.Title})
			}
		}
		return out, nil
	}
	is := func(p *string, id string) bool { return p != nil && *p == id }
	for _, m := range v.List(KindRitual) {
		r, err := v.Ritual(m.ID)
		if err != nil {
			return nil, err
		}
		isUsed := ref.Kind == KindDeck && r.DeckID == ref.ID
		for _, s := range r.Steps {
			isUsed = isUsed || ref.Kind == KindSpread && s.SpreadID == ref.ID || ref.Kind == KindRule && s.RuleID == ref.ID
		}
		if isUsed {
			out = append(out, Usage{m.Ref, m.Title})
		}
	}
	for _, m := range v.List(KindPreference) {
		p, err := v.Preference(m.ID)
		if err != nil {
			return nil, err
		}
		if ref.Kind == KindSpread && is(p.SpreadID, ref.ID) || ref.Kind == KindRule && is(p.RuleID, ref.ID) {
			out = append(out, Usage{m.Ref, m.Title})
		}
	}
	return out, nil
}

// SpreadEdit 是牌陣的編輯內容，ID 為空時建立新牌陣。
type SpreadEdit struct {
	ID           string  `json:"id"`
	Version      Version `json:"version"`
	Title        string  `json:"title"`
	AspectRatio  float64 `json:"aspectRatio"`
	CardWidthPct float64 `json:"cardWidthPct"`
	Guide        string  `json:"guide"`
	Background   string  `json:"background"` // Vault 內的路徑
	Slots        []Slot  `json:"slots"`
}

var slotColumns = []string{"順序", "牌位", "X", "Y", "角度"}

// SaveSpread 儲存牌陣並回傳 ID。牌位依清單順序重新編號。
func (v *Vault) SaveSpread(in SpreadEdit) (string, error) {
	if len(in.Slots) == 0 {
		return "", inputError("至少要有一個牌位")
	}
	if in.AspectRatio < .2 || in.AspectRatio > 5 || in.CardWidthPct <= 0 || in.CardWidthPct > 100 {
		return "", inputError("畫布比例或牌寬超出範圍")
	}
	num := func(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
	rows := make([][]string, len(in.Slots))
	for i, s := range in.Slots {
		if s.Name = singleLine(s.Name); s.Name == "" {
			return "", inputError("請填寫第 %d 個牌位的名稱", i+1)
		}
		if s.X < 0 || s.X > 100 || s.Y < 0 || s.Y > 100 {
			return "", inputError("牌位「%s」超出畫布", s.Name)
		}
		rows[i] = []string{strconv.Itoa(i + 1), s.Name, num(s.X), num(s.Y), num(s.Rotation)}
	}
	write := func(n *mdnote.Note, at string) error {
		h1 := n.Sections(1)
		if len(h1) == 0 {
			return inputError("筆記沒有主標題")
		}
		background := ""
		if in.Background != "" {
			background = relativeLink(at, in.Background)
		}
		return errors.Join(
			n.Set("aspect_ratio", in.AspectRatio), n.Set("card_width_pct", in.CardWidthPct),
			setOrDelete(n, "guide", in.Guide), setOrDelete(n, "background", background),
			n.SetTable(1, h1[0].Title, slotColumns, rows),
		)
	}
	if in.ID != "" {
		m, err := v.Find(Ref{KindSpread, in.ID})
		if err != nil {
			return "", err
		}
		_, err = v.Update(m.Ref, in.Version, func(n *mdnote.Note) error { return errors.Join(rename(n, in.Title), write(n, m.Path)) })
		return in.ID, err
	}
	title := singleLine(in.Title)
	if title == "" {
		return "", inputError("請填寫名稱")
	}
	id := NewID()
	n, err := newNote(KindSpread, id, title, "座標以左上角為原點，單位是畫布百分比。旋轉角度以順時針為正。")
	if err != nil {
		return "", err
	}
	if err := write(n, "牌陣/x.md"); err != nil {
		return "", err
	}
	_, err = v.create("牌陣", SafeName(title), id, n)
	return id, err
}

const sectionRuleCards = "可用牌張"

// SaveRule 儲存選牌規則並回傳 ID，id 為空時建立新規則。
func (v *Vault) SaveRule(id string, base Version, title string, keys []string) (string, error) {
	if len(keys) == 0 {
		return "", inputError("至少要選一張牌")
	}
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = arcanumName(k)
	}
	write := func(n *mdnote.Note) error {
		return errors.Join(rename(n, title), n.Set("include_keys", keys), n.SetSection(2, sectionRuleCards, strings.Join(names, "、")))
	}
	if id != "" {
		_, err := v.Update(Ref{KindRule, id}, base, write)
		return id, err
	}
	if title = singleLine(title); title == "" {
		return "", inputError("請填寫名稱")
	}
	id = NewID()
	n, err := newNote(KindRule, id, title, "以標準牌身分比對已啟用的牌。每個身分都應恰好對應一張牌。")
	if err != nil {
		return "", err
	}
	if err := write(n); err != nil {
		return "", err
	}
	_, err = v.create("選牌規則", SafeName(title), id, n)
	return id, err
}

// SetPreference 讓某範圍的偏好與 o 完全一致，nil 的欄位會移除而改為繼承。
func (v *Vault) SetPreference(scope Scope, targetID, title string, o Overrides) error {
	p, err := v.PreferenceFor(scope, targetID)
	if err != nil {
		return err
	}
	if p == nil {
		if o == (Overrides{}) {
			return nil
		}
		return v.SavePreference(scope, targetID, title, o)
	}
	_, err = v.Update(p.Ref, p.Version, func(n *mdnote.Note) error {
		for key, isSet := range map[string]bool{
			"rule_id": o.RuleID != nil, "spread_id": o.SpreadID != nil, "allow_reversed": o.AllowReversed != nil,
			"animate": o.Animate != nil, "details": o.Details != nil, "bell": o.Bell != nil, "show_clock": o.ShowClock != nil,
			"auto_advance": o.AutoAdvance != nil, "show_prompts": o.ShowPrompts != nil, "prompt_bell": o.PromptBell != nil,
			"relax_seconds": o.RelaxSeconds != nil, "observe_seconds": o.ObserveSeconds != nil, "meditate_seconds": o.MeditateSeconds != nil,
		} {
			if !isSet {
				if err := n.Delete(key); err != nil {
					return err
				}
			}
		}
		return o.writeTo(n)
	})
	return err
}

var (
	htmlComment  = regexp.MustCompile(`(?s)<!--.*?-->`)
	markdownLink = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
)

// Hit 是一筆搜尋結果。
type Hit struct {
	Ref
	Title   string `json:"title"`
	DeckID  string `json:"deckId"` // 卡牌所屬的牌組
	Snippet string `json:"snippet"`
}

// Search 搜尋標題與內文，空白分隔的詞必須全部出現。標題符合的排在前面。
func (v *Vault) Search(query string, limit int) ([]Hit, error) {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return []Hit{}, nil
	}
	has := func(text string) bool {
		return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) })
	}
	var titled, others []Hit
	for _, kind := range []Kind{KindEntry, KindRitual, KindCard, KindDeck, KindSpread, KindRule} {
		list := v.List(kind)
		if kind == KindEntry { // 新的日誌在前
			slices.Reverse(list)
		}
		for _, m := range list {
			data, _, err := v.dir.Read(m.Path)
			if err != nil {
				continue // 掃描後才移走的檔案
			}
			n, err := mdnote.Parse(data)
			if err != nil {
				continue
			}
			// 註解含未翻開的牌與機器參數，不能搜尋也不能顯示
			body := markdownLink.ReplaceAllString(htmlComment.ReplaceAllString(n.Body(), ""), "$1")
			hit := Hit{Ref: m.Ref, Title: m.Title}
			if kind == KindCard {
				hit.DeckID, _ = n.String("deck_id")
			}
			switch {
			case has(strings.ToLower(m.Title)):
				titled = append(titled, hit)
			case has(strings.ToLower(m.Title + "\n" + body)):
				hit.Snippet = snippet(body, words)
				others = append(others, hit)
			}
		}
	}
	out := append(titled, others...)
	if len(out) > limit {
		out = out[:limit]
	}
	return append([]Hit{}, out...), nil
}

// snippet 取出第一個符合的行，過長時只留前後文。
func snippet(body string, words []string) string {
	for l := range strings.SplitSeq(body, "\n") {
		lower := strings.ToLower(l)
		for _, w := range words {
			i := strings.Index(lower, w)
			if i < 0 {
				continue
			}
			runes := []rune(strings.TrimSpace(strings.TrimLeft(l, "#>-*| ")))
			at := len([]rune(lower[:i])) // 大小寫轉換可能改變長度，只作為大略位置
			if len(runes) > 90 {
				start := max(0, min(at-30, len(runes)-90))
				runes = runes[start : start+90]
			}
			return string(runes)
		}
	}
	return ""
}
