package pack

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/voilelab/lunaria/lunavault"
)

const (
	deckPath  = "牌組/範例/範例.md"
	cardPath  = "牌組/範例/大阿卡納/00-愚者.md"
	imagePath = "牌組/範例/牌圖/00-愚者.png"
	card2Path = "牌組/範例/大阿卡納/01-魔術師.md"
	img2Path  = "牌組/範例/牌圖/01-魔術師.png"
)

var (
	deckRef  = lunavault.Ref{Kind: lunavault.KindDeck, ID: "example-deck"}
	cardRef  = lunavault.Ref{Kind: lunavault.KindCard, ID: "example-fool"}
	card2Ref = lunavault.Ref{Kind: lunavault.KindCard, ID: "example-magician"}
	imageRef = lunavault.Ref{Kind: KindImage, ID: imagePath}
	img2Ref  = lunavault.Ref{Kind: KindImage, ID: img2Path}
)

func png(text string) string { return "\x89PNG\r\n\x1a\n" + text }

func deck() string {
	return "---\nschema: 1\nkind: deck\nid: example-deck\ntitle: 範例牌組\n---\n\n# 範例牌組\n"
}

func card(key, image, text string) string {
	return "---\nschema: 1\nkind: card\nid: example-" + key + "\ntitle: " + key + "\ndeck_id: example-deck\ncard_key: " + key + "\n---\n\n# " + key + "\n\n![](../牌圖/" + image + ")\n\n## 正位\n\n" + text + "\n"
}

func setupDeck(t *testing.T) *env {
	t.Helper()
	e := setup(t)
	e.write(e.src, deckPath, deck())
	e.write(e.src, cardPath, card("fool", "00-愚者.png", "一"))
	e.write(e.src, imagePath, png("一"))
	return e
}

func (e *env) addSecondCard() {
	e.t.Helper()
	e.write(e.src, card2Path, card("magician", "01-魔術師.png", "一"))
	e.write(e.src, img2Path, png("二"))
}

func (e *env) removeDeck() {
	e.t.Helper()
	if err := os.RemoveAll(filepath.Join(e.src, "牌組")); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) expectAll(p *Plan, want Action, refs ...lunavault.Ref) {
	e.t.Helper()
	for _, ref := range refs {
		e.expect(p, ref, want)
	}
}

func TestImportDeck(t *testing.T) {
	e := setupDeck(t)
	e.write(e.src, "截圖.png", png("沒人引用"))
	p := e.plan()
	e.expectAll(p, ActionAdd, deckRef, cardRef, imageRef)
	if data, ok := p.Image(imagePath); !ok || string(data) != png("一") {
		t.Fatal("預覽要能讀到來源圖片")
	}
	e.apply(p)
	e.gone("截圖.png")
	c, err := e.v.Card(cardRef.ID)
	if err != nil || c.Image != imagePath {
		t.Fatalf("%+v %v", c, err)
	}
	e.want(imagePath, png("一"))
	if p := e.plan(); p.HasChanges {
		t.Fatalf("重複匯入不該有變更：%+v", p.Changes)
	}
}

func TestUpdateImage(t *testing.T) {
	e := setupDeck(t)
	e.apply(e.plan())
	e.write(e.src, imagePath, png("二"))
	p := e.plan()
	e.expect(p, imageRef, ActionUpdate)
	e.expect(p, cardRef, ActionSame)
	e.apply(p)
	e.want(imagePath, png("二"))

	e.write(e.vault, imagePath, png("我的"))
	e.expect(e.plan(), imageRef, ActionKeep)
	e.write(e.src, imagePath, png("三"))
	p = e.plan()
	e.expect(p, imageRef, ActionConflict)
	e.apply(p) // 保留後不再重問
	e.want(imagePath, png("我的"))
	e.expect(e.plan(), imageRef, ActionKeep)

	e.write(e.src, imagePath, png("四"))
	e.apply(e.plan(), imageRef)
	e.want(imagePath, png("四"))
	if got := e.trash(); !slices.Equal(got, []string{png("我的")}) {
		t.Fatalf("備份：%q", got)
	}
}

func TestDeletedImage(t *testing.T) {
	e := setupDeck(t)
	e.apply(e.plan())
	e.remove(e.vault, imagePath)
	p := e.plan()
	e.expect(p, imageRef, ActionDeleted)
	e.apply(p)
	e.gone(imagePath)
	e.apply(e.plan(), imageRef)
	e.want(imagePath, png("一"))
}

// 改檔名會讓卡牌連到別的圖，所以當成衝突。
func TestImagePathTaken(t *testing.T) {
	e := setupDeck(t)
	e.write(e.vault, imagePath, png("別的"))
	p := e.plan()
	e.expect(p, imageRef, ActionConflict)
	e.apply(p)
	e.want(imagePath, png("別的"))
}

func TestMovedDeck(t *testing.T) {
	e := setupDeck(t)
	e.apply(e.plan())
	if err := os.Rename(filepath.Join(e.vault, "牌組/範例"), filepath.Join(e.vault, "我的牌")); err != nil {
		t.Fatal(err)
	}
	e.write(e.src, imagePath, png("二"))
	e.write(e.src, cardPath, card("fool", "新圖.png", "二"))
	e.write(e.src, "牌組/範例/牌圖/新圖.png", png("新"))
	e.write(e.src, deckPath, deck()+"\n![](牌圖/00-愚者.png)\n")
	p := e.plan()
	e.expectAll(p, ActionUpdate, cardRef, imageRef)
	e.apply(p)
	e.want("我的牌/牌圖/00-愚者.png", png("二"))
	e.want("我的牌/牌圖/新圖.png", png("新"))
	e.gone("牌組/範例")
	if p := e.plan(); p.HasChanges {
		t.Fatalf("%+v", p.Changes)
	}
}

// 使用者刪掉的牌組不會因為來源加牌而多出散落的檔案。
func TestDeletedDeckStaysDeleted(t *testing.T) {
	e := setupDeck(t)
	e.apply(e.plan())
	if err := e.v.TrashDeck(deckRef.ID); err != nil {
		t.Fatal(err)
	}
	e.addSecondCard()
	p := e.plan()
	e.expectAll(p, ActionDeleted, deckRef, cardRef, card2Ref, img2Ref)
	if p.HasChanges {
		t.Fatal("不該有變更")
	}
	e.apply(p)
	e.gone(card2Path)
	e.gone(img2Path)
	e.apply(e.plan(), deckRef, cardRef, card2Ref, img2Ref)
	e.want(card2Path, card("magician", "01-魔術師.png", "一"))
	e.want(img2Path, png("二"))
}

func TestReplacedImageIsRemoved(t *testing.T) {
	e := setupDeck(t)
	e.apply(e.plan())
	e.remove(e.src, imagePath)
	e.write(e.src, cardPath, card("fool", "新圖.png", "一"))
	e.write(e.src, "牌組/範例/牌圖/新圖.png", png("新"))
	p := e.plan()
	e.expect(p, imageRef, ActionRemove)

	// 卡牌沒套用時還在用舊圖
	e.write(e.vault, cardPath, card("fool", "00-愚者.png", "剛改的"))
	if skipped, err := p.Apply(e.v, nil, nil); err != nil || len(skipped) != 1 {
		t.Fatalf("%+v %v", skipped, err)
	}
	e.want(imagePath, png("一"))

	e.write(e.src, cardPath, card("fool", "新圖.png", "也改了")) // 同一段都改過才是衝突
	p = e.plan()
	e.expect(p, cardRef, ActionConflict)
	e.expect(p, imageRef, ActionDetach)
}

func TestDeckRemovedFromSource(t *testing.T) {
	all := []lunavault.Ref{deckRef, cardRef, card2Ref, imageRef, img2Ref}
	entry := func(id string) string {
		return "---\nschema: 1\nkind: entry\nid: a\ntitle: a\ndeck_id: " + id + "\n---\n\n## 抽牌結果\n\n| 順序 | 牌位 | 卡牌 | 方向 | 牌身分 |\n|---|---|---|---|---|\n| 1 | 一 | fool | 正位 | fool |\n"
	}
	for name, c := range map[string]struct {
		change func(e *env)
		want   Action
	}{
		"沒人使用":  {func(*env) {}, ActionRemove},
		"別副的日誌": {func(e *env) { e.write(e.vault, "日誌/a.md", entry("other")) }, ActionRemove},
		"有日誌":   {func(e *env) { e.write(e.vault, "日誌/a.md", entry("example-deck")) }, ActionDetach},
		"改過一張":  {func(e *env) { e.write(e.vault, cardPath, card("fool", "00-愚者.png", "我的")) }, ActionDetach},
		"自己加的牌": {func(e *env) {
			e.write(e.vault, "牌組/範例/x.md", strings.ReplaceAll(card("sun", "x.png", ""), "example-sun", "mine"))
		}, ActionDetach},
		"儀式綁定": {func(e *env) {
			e.write(e.vault, "儀式/我的.md", "---\nschema: 1\nkind: ritual\nid: mine\ntitle: 我的\ndeck_id: example-deck\n---\n\n# 我的\n\n## 1. 呼吸\n")
		}, ActionDetach},
	} {
		t.Run(name, func(t *testing.T) {
			e := setupDeck(t)
			e.addSecondCard()
			e.apply(e.plan())
			c.change(e)
			e.removeDeck()
			p := e.plan()
			e.expectAll(p, c.want, all...)
			e.apply(p)
			if c.want == ActionRemove {
				e.gone(deckPath)
				e.gone(imagePath)
			} else {
				e.want(deckPath, deck())
				e.want(img2Path, png("二"))
			}
			if p := e.plan(); p.HasChanges {
				t.Fatalf("%+v", p.Changes)
			}
		})
	}
}

// 牌組還在時，只移除來源拿掉的那張。
func TestCardRemovedFromSource(t *testing.T) {
	e := setupDeck(t)
	e.addSecondCard()
	e.apply(e.plan())
	e.remove(e.src, card2Path)
	e.remove(e.src, img2Path)
	p := e.plan()
	e.expectAll(p, ActionRemove, card2Ref, img2Ref)
	e.expectAll(p, ActionSame, deckRef, cardRef, imageRef)
}

func TestInvalidDeckSource(t *testing.T) {
	for name, change := range map[string]func(e *env){
		"不是圖片": func(e *env) { e.write(e.src, imagePath, "version https://git-lfs.github.com/spec/v1\n") },
		"沒有牌組欄": func(e *env) {
			e.write(e.src, cardPath, strings.Replace(card("fool", "x.png", ""), "deck_id: example-deck\n", "", 1))
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := setupDeck(t)
			change(e)
			if s, err := ReadSource(e.src); err != nil || len(s.Problems) != 1 {
				t.Fatalf("%+v %v", s, err)
			}
		})
	}
}

func TestMissingImage(t *testing.T) {
	e := setupDeck(t)
	e.remove(e.src, imagePath)
	outside := filepath.Join(t.TempDir(), "x.png")
	if err := os.WriteFile(outside, []byte(png("外")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(e.src, imagePath)); err != nil {
		t.Skip(err)
	}
	if p := e.plan(); !slices.Equal(p.NoImages, []string{imagePath}) {
		t.Fatalf("%q", p.NoImages)
	}
	e.write(e.vault, imagePath, png("一")) // Vault 已有就不提醒
	if p := e.plan(); len(p.NoImages) > 0 {
		t.Fatalf("%q", p.NoImages)
	}
}

func TestSpreadBackground(t *testing.T) {
	e := setup(t)
	e.write(e.src, "牌陣/範例.md", "---\nschema: 1\nkind: spread\nid: example-spread\ntitle: 範例\nbackground: 底圖.png\n---\n")
	e.write(e.src, "牌陣/底圖.png", png("底"))
	e.apply(e.plan())
	e.want("牌陣/底圖.png", png("底"))
}

// 內建的整副牌也能當成內容包匯入。
func TestImportStarterDeck(t *testing.T) {
	const folder = "牌組/偉特塔羅"
	e := setup(t)
	if err := os.CopyFS(filepath.Join(e.src, folder), os.DirFS("../../starter/Lunaria-Vault/"+folder)); err != nil {
		t.Fatal(err)
	}
	p := e.plan()
	if len(p.NoImages) > 0 {
		t.Fatalf("%q", p.NoImages)
	}
	e.apply(p)
	cards, err := e.v.Cards("rws")
	if err != nil || len(cards) == 0 {
		t.Fatal(err)
	}
	for _, c := range cards {
		if _, _, _, err := e.v.Image(c.Image); err != nil {
			t.Error(err)
		}
	}
	if p := e.plan(); p.HasChanges {
		t.Fatal("重複匯入不該有變更")
	}
}
