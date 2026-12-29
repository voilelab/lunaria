package desktop

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/voilelab/lunaria/lunavault"
	"github.com/voilelab/lunaria/starter"
)

const note = "---\nschema: 1\nkind: entry\nid: %\ntitle: %\nstarted_at: '2026-12-26T23:30:00+08:00'\n---\n"

func newVault(t *testing.T, id string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, id+".md"), strings.ReplaceAll(note, "%", id))
	return dir
}

func write(t *testing.T, p, text string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func start(t *testing.T, opts Options) *Service {
	t.Helper()
	s := New(opts)
	if err := s.ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.ServiceShutdown() })
	return s
}

func TestChooseAndRemember(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "Lunaria")
	picked := ""
	opts := Options{ConfigDir: cfg, PickFolder: func(string, string, bool) (string, error) { return picked, nil }}
	s := start(t, opts)
	if st := s.State(); st.IsOpen || st.Error != "" {
		t.Fatalf("初次啟動：%+v", st)
	}
	if _, err := s.Entries(); err != ErrNoVault {
		t.Fatalf("得到 %v", err)
	}
	if st, err := s.ChooseVault(); err != nil || st.IsOpen { // 取消
		t.Fatalf("取消：%+v %v", st, err)
	}

	picked = newVault(t, "a")
	if st, err := s.ChooseVault(); err != nil || st.Path != picked {
		t.Fatalf("開啟：%+v %v", st, err)
	}
	first := picked

	// 選到沒有筆記的資料夾時，保留原本的 Vault
	picked = t.TempDir()
	if st, err := s.ChooseVault(); err == nil || st.Path != first {
		t.Fatalf("空資料夾：%+v %v", st, err)
	}

	again := start(t, opts)
	list, err := again.Entries()
	if err != nil || len(list) != 1 || list[0].Day != "2026-12-26" || list[0].Clock != "23:30" {
		t.Fatalf("重開後：%+v %v", list, err)
	}

	// 上次的 Vault 不見時仍能啟動
	if err := os.RemoveAll(first); err != nil {
		t.Fatal(err)
	}
	if st := start(t, opts).State(); st.IsOpen || !strings.Contains(st.Error, first) {
		t.Fatalf("遺失時：%+v", st)
	}
}

func TestVaultPathDoesNotTouchConfig(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "Lunaria")
	other := newVault(t, "b")
	s := start(t, Options{ConfigDir: cfg, VaultPath: newVault(t, "a"), PickFolder: func(string, string, bool) (string, error) { return other, nil }})
	if st, err := s.ChooseVault(); err != nil || st.Path != other {
		t.Fatalf("%+v %v", st, err)
	}
	if _, err := os.Stat(cfg); !os.IsNotExist(err) {
		t.Fatalf("不該寫入設定：%v", err)
	}
}

func TestServeImages(t *testing.T) {
	dir := newVault(t, "a")
	write(t, filepath.Join(dir, "圖.png"), "png")
	write(t, filepath.Join(dir, "x.svg"), "<svg/>")
	s := start(t, Options{VaultPath: dir})
	get := func(method, p, etag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/", nil)
		r.URL.Path = p
		r.Header.Set("If-None-Match", etag)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	ok := get(http.MethodGet, "/圖.png", "")
	if ok.Code != http.StatusOK || ok.Body.String() != "png" || ok.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("%d %v", ok.Code, ok.Header())
	}
	if w := get(http.MethodGet, "/圖.png", ok.Header().Get("ETag")); w.Code != http.StatusNotModified {
		t.Errorf("快取：%d", w.Code)
	}
	for _, p := range []string{"/a.md", "/x.svg", "/../圖.png", "/沒有.png"} {
		if w := get(http.MethodGet, p, ""); w.Code != http.StatusNotFound {
			t.Errorf("%s：%d", p, w.Code)
		}
	}
	if w := get(http.MethodPost, "/圖.png", ""); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST：%d", w.Code)
	}
}

func TestPracticeResumesAfterRestart(t *testing.T) {
	dir, err := starter.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(t.TempDir(), "Lunaria")
	if err := (config{LastVault: dir}).save(cfg); err != nil {
		t.Fatal(err)
	}
	s := start(t, Options{ConfigDir: cfg})

	// 沒有綁定牌組的儀式要先選
	p, err := s.Prepare("ritual-1", lunavault.Overrides{}, "")
	if err != nil || len(p.Plan.Problems) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := s.Start(StartRequest{RitualID: "ritual-1"}); err == nil {
		t.Fatal("沒選牌組不該能開始")
	}
	now, err := s.Start(StartRequest{RitualID: "ritual-1", DeckID: "rws", Once: lunavault.Overrides{SpreadID: new("spread-2")}})
	if err != nil {
		t.Fatal(err)
	}
	id := now.Entry.ID
	first, err := s.Draw(id)
	if err != nil || len(first.Cards) != 3 || first.Cards[0] != nil {
		t.Fatalf("%+v %v", first, err)
	}
	if again, err := s.Draw(id); err != nil || !slices.Equal(again.Entry.Draw.Hidden, first.Entry.Draw.Hidden) {
		t.Fatalf("重複按抽牌不該重抽：%v", err)
	}
	if _, err := s.Reveal(id, []int{1}); err != nil {
		t.Fatal(err)
	}

	again := start(t, Options{ConfigDir: cfg})
	now, err = again.Session(id)
	if err != nil || now.Blocked != "" || now.Cards[0] == nil || now.Cards[0].ID != first.Entry.Draw.Hidden[0].CardID || now.Cards[1] != nil {
		t.Fatalf("重開後：%+v %v", now, err)
	}
	if p, _ := again.Prepare("ritual-1", lunavault.Overrides{}, ""); p.DeckID != "rws" {
		t.Errorf("沒有記住牌組：%q", p.DeckID)
	}

	// 儀式改過步驟後不能繼續引導，但仍可結束
	r := now.Entry.RitualID
	ritual, _ := again.Ritual(r)
	file := filepath.Join(dir, filepath.FromSlash(ritual.Path))
	data, _ := os.ReadFile(file)
	write(t, file, string(data)+"\n## 新的一步\n\n內容\n")
	now, err = again.Session(id)
	if err != nil || now.Blocked == "" {
		t.Fatalf("%+v %v", now, err)
	}
	if err := again.Finish(id, FinishRequest{Progress: lunavault.Progress{Steps: now.Entry.Steps}, IsEarly: true}); err != nil {
		t.Fatal(err)
	}
}

func TestMotionFallsBack(t *testing.T) {
	dir := newVault(t, "a")
	builtin, err := starter.Motions().Get("star")
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "star.json")
	write(t, p, strings.Replace(string(builtin.JSON), `"title": "五芒星"`, `"title": "我的"`, 1))
	s := start(t, Options{VaultPath: dir})
	if m, err := s.Motion("star"); err != nil || !strings.Contains(m.Custom, "我的") || m.Builtin == "" || m.Problem != "" {
		t.Fatalf("%+v %v", m, err)
	}
	write(t, p, `{"kind":"motion","id":"star"}`)
	if m, err := s.Motion("star"); err != nil || m.Custom != "" || m.Builtin == "" || m.Problem == "" {
		t.Fatalf("%+v %v", m, err)
	}
	if _, err := s.Motion("沒有"); err == nil {
		t.Fatal("未知動畫應失敗")
	}
}

func TestAddCardsFromFiles(t *testing.T) {
	files := t.TempDir()
	write(t, filepath.Join(files, "00 The Fool.png"), "\x89PNG\r\n\x1a\n0000")
	picked := []string{}
	s := start(t, Options{VaultPath: newVault(t, "a"), PickImages: func(string) ([]string, error) { return picked, nil }})
	id, err := s.SaveDeck("", "", "新牌組", "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.AddCards(id); n != 0 || err != nil { // 取消
		t.Fatalf("%d %v", n, err)
	}
	picked = []string{filepath.Join(files, "00 The Fool.png")}
	if n, err := s.AddCards(id); n != 1 || err != nil {
		t.Fatalf("%d %v", n, err)
	}
	if cards, err := s.Cards(id); err != nil || len(cards) != 1 || cards[0].CardKey != "fool" {
		t.Fatalf("%+v %v", cards, err)
	}
	picked = []string{filepath.Join(files, "沒有.png")}
	if _, err := s.AddCards(id); err == nil {
		t.Fatal("讀不到檔案時應失敗")
	}
}

func TestPackSourceIsRemembered(t *testing.T) {
	cfg, vault, src := filepath.Join(t.TempDir(), "Lunaria"), newVault(t, "a"), t.TempDir()
	write(t, filepath.Join(src, "lunaria-pack.json"), `{"schema":1,"id":"example","title":"範例"}`)
	rule := filepath.Join(src, "規則.md")
	write(t, rule, "---\nschema: 1\nkind: rule\nid: r\ntitle: 規則\ninclude_keys: [fool]\n---\n\n![](底圖.png)\n")
	write(t, filepath.Join(src, "底圖.png"), "\x89PNG\r\n\x1a\n")
	picked := vault
	opts := Options{ConfigDir: cfg, PickFolder: func(string, string, bool) (string, error) { return picked, nil }}
	s := start(t, opts)
	if _, err := s.ChooseVault(); err != nil {
		t.Fatal(err)
	}
	get := func(name string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/"+url.PathEscape(name), nil))
		return w
	}
	if _, err := s.ChoosePack(""); err == nil {
		t.Fatal("來源不能是 Vault 本身")
	}
	picked = src
	if p, err := s.ChoosePack(""); err != nil || p.Plan == nil {
		t.Fatalf("%+v %v", p, err)
	}
	if w := get(".pack/底圖.png"); w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("預覽要能看到來源圖片：%d %v", w.Code, w.Header())
	}
	if w := get(".pack/規則.md"); w.Code != http.StatusNotFound {
		t.Fatalf("只提供圖片：%d", w.Code)
	}
	if skipped, err := s.ApplyPack(nil, nil); err != nil || len(skipped) > 0 {
		t.Fatalf("%+v %v", skipped, err)
	}
	if w := get(".pack/底圖.png"); w.Code != http.StatusNotFound {
		t.Fatalf("套用後預覽失效：%d", w.Code)
	}
	if _, err := s.ApplyPack(nil, nil); err == nil {
		t.Fatal("同一份預覽不能套用兩次")
	}

	again := start(t, opts)
	if list, err := again.Packs(); err != nil || len(list) != 2 || !list[0].IsBuiltin || list[1].Source != src {
		t.Fatalf("%+v %v", list, err)
	}
	if p, err := again.CheckPack("example"); err != nil || p.Plan.HasChanges {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := again.ChoosePack("other"); err == nil {
		t.Fatal("不該接受別的內容包")
	}
	write(t, rule, "---\nkind: [\n---\n")
	if p, err := again.CheckPack("example"); err != nil || p.Plan != nil || len(p.Problems) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := again.ApplyPack(nil, nil); err == nil {
		t.Fatal("有問題的來源不能套用")
	}
}

func TestBuiltinPack(t *testing.T) {
	dir, err := starter.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	write(t, filepath.Join(src, "lunaria-pack.json"), `{"schema":1,"id":"lunaria","title":"冒用"}`)
	s := start(t, Options{VaultPath: dir, PickFolder: func(string, string, bool) (string, error) { return src, nil }})
	if _, err := s.ChoosePack(""); err == nil {
		t.Fatal("預設內容的 ID 不能用來匯入")
	}
	spread := lunavault.Ref{Kind: lunavault.KindSpread, ID: "spread-1"}
	if err := s.Delete(spread); err != nil {
		t.Fatal(err)
	}
	p, err := s.CheckPack(starter.PackID)
	if err != nil || !p.Plan.IsInstalled || p.Plan.HasChanges {
		t.Fatalf("%+v %v", p, err)
	}
	if skipped, err := s.ApplyPack([]lunavault.Ref{spread}, nil); err != nil || len(skipped) > 0 {
		t.Fatalf("%+v %v", skipped, err)
	}
	if _, err := s.vault.Spread("spread-1"); err != nil {
		t.Fatalf("沒有還原：%v", err)
	}
}

func TestPackUpdates(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "lunaria-pack.json"), `{"schema":1,"id":"example","title":"範例"}`)
	rule := func(id, key string) {
		write(t, filepath.Join(src, id+".md"), "---\nschema: 1\nkind: rule\nid: "+id+"\ntitle: 規則\ninclude_keys: ["+key+"]\n---\n")
	}
	rule("a", "fool")
	s := start(t, Options{ConfigDir: t.TempDir(), VaultPath: newVault(t, "a"), PickFolder: func(string, string, bool) (string, error) { return src, nil }})
	expect := func(want ...string) {
		t.Helper()
		if got, err := s.PackUpdates(); err != nil || !slices.Equal(got, want) {
			t.Fatalf("得到 %v %v，應為 %v", got, err, want)
		}
	}
	expect()
	if _, err := s.ChoosePack(""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyPack(nil, nil); err != nil {
		t.Fatal(err)
	}
	expect()

	rule("a", "star")
	expect("example")
	if _, err := s.CheckPack("example"); err != nil {
		t.Fatal(err)
	}
	if err := s.DismissPack(); err != nil {
		t.Fatal(err)
	}
	expect()
	if p, err := s.CheckPack("example"); err != nil || !p.Plan.HasChanges {
		t.Fatalf("略過後手動檢查仍要看得到：%+v %v", p, err)
	}

	rule("b", "sun")
	expect("example")
	if err := s.SetPackPaused("example", true); err != nil {
		t.Fatal(err)
	}
	expect()
	if err := s.SetPackPaused("example", false); err != nil {
		t.Fatal(err)
	}
	expect("example")
	if err := os.RemoveAll(src); err != nil {
		t.Fatal(err)
	}
	expect() // 來源不見時不打擾
}

// 以前建立的 Vault 帶有一份動畫，沒改過的要跟著 App 更新。
func TestCopiedMotionUsesBuiltin(t *testing.T) {
	old, err := os.ReadFile("testdata/copied-star.json") // 當時複製的內容，不隨內建版本更新
	if err != nil {
		t.Fatal(err)
	}
	dir := newVault(t, "a")
	p := filepath.Join(dir, "五芒星.json")
	write(t, p, string(old))
	s := start(t, Options{VaultPath: dir})
	if m, err := s.Motion("star"); err != nil || m.Custom != "" || m.Builtin == "" || m.Problem != "" {
		t.Fatalf("%+v %v", m, err)
	}
	if now, err := os.ReadFile(p); err != nil || string(now) != string(old) {
		t.Fatalf("不該動到檔案：%v", err)
	}
	write(t, p, strings.Replace(string(old), `"title": "五芒星"`, `"title": "我的"`, 1))
	if m, err := s.Motion("star"); err != nil || !strings.Contains(m.Custom, "我的") {
		t.Fatalf("改過的要照用：%+v %v", m, err)
	}
}
