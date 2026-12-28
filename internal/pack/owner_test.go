package pack

import (
	"slices"
	"testing"
)

// second 是同一個 Vault 的另一個內容包，內容與 e 相同。
func (e *env) second() *env {
	e.t.Helper()
	b := &env{t: e.t, vault: e.vault, src: e.t.TempDir(), v: e.v}
	b.write(b.src, ManifestFile, `{"schema":1,"id":"second","title":"另一包"}`)
	b.write(b.src, ritualPath, ritual("一"))
	b.write(b.src, rulePath, rule("fool"))
	return b
}

func TestOwnedByFirstPack(t *testing.T) {
	a := setup(t)
	a.apply(a.plan())
	b := a.second()
	b.write(b.src, ritualPath, ritual("另一版"))
	p := b.plan()
	b.expect(p, ritualRef, ActionOwned)
	b.apply(p)
	b.want(ritualPath, ritual("一"))
	if p := b.plan(); p.HasChanges {
		t.Fatalf("不歸它管的不算變更：%+v", p.Changes)
	}

	// 管理者仍能更新
	a.write(a.src, ritualPath, ritual("二"))
	a.expect(a.plan(), ritualRef, ActionUpdate)
	a.apply(a.plan())
	a.want(ritualPath, ritual("二"))
}

func TestSharedIsNotRemoved(t *testing.T) {
	a := setup(t)
	a.apply(a.plan())
	b := a.second()
	b.apply(b.plan())

	a.remove(a.src, rulePath)
	p := a.plan()
	a.expect(p, ruleRef, ActionDetach)
	a.apply(p)
	a.want(rulePath, rule("fool"))

	// 原本的管理者放手後由另一包接續
	p = b.plan()
	b.expect(p, ruleRef, ActionSame)
	b.apply(p)
	b.remove(b.src, rulePath)
	p = b.plan()
	b.expect(p, ruleRef, ActionRemove)
	b.apply(p)
	b.gone(rulePath)
}

func TestTakeOver(t *testing.T) {
	a := setup(t)
	a.apply(a.plan())
	b := a.second()
	b.write(b.src, ritualPath, ritual("另一版"))
	b.apply(b.plan(), ritualRef, ruleRef)
	b.want(ritualPath, ritual("另一版"))
	if got := b.trash(); !slices.Equal(got, []string{ritual("一")}) {
		t.Fatalf("只備份內容不同的：%q", got)
	}
	b.expect(b.plan(), ritualRef, ActionSame)
	a.expect(a.plan(), ritualRef, ActionOwned)

	// 交出的一方仍含有它，所以新的管理者不會移除
	b.remove(b.src, rulePath)
	b.expect(b.plan(), ruleRef, ActionDetach)
}

// 舊版可能讓兩包同時管理，先檢查的一方讓出。
func TestBothTracked(t *testing.T) {
	a := setup(t)
	a.apply(a.plan())
	b := a.second()
	b.apply(b.plan())
	in, err := load(b.v, "second")
	if err != nil {
		t.Fatal(err)
	}
	in.Items, in.Shared = in.Shared, nil
	if err := in.save(b.v); err != nil {
		t.Fatal(err)
	}
	a.remove(a.src, rulePath)
	a.expect(a.plan(), ruleRef, ActionDetach)
	b.expect(b.plan(), ritualRef, ActionOwned)
	b.apply(b.plan())
	a.expect(a.plan(), ritualRef, ActionSame)
}

func TestOwnedDeck(t *testing.T) {
	a := setupDeck(t)
	a.apply(a.plan())
	b := a.second()
	b.write(b.src, deckPath, deck())
	b.write(b.src, cardPath, card("fool", "00-愚者.png", "一"))
	b.write(b.src, imagePath, png("另一張"))
	p := b.plan()
	b.expectAll(p, ActionOwned, deckRef, cardRef, imageRef)
	b.apply(p)
	b.want(imagePath, png("一"))

	b.apply(b.plan(), imageRef)
	b.want(imagePath, png("另一張"))
	a.expect(a.plan(), imageRef, ActionOwned)

	a.removeDeck()
	p = a.plan()
	a.expectAll(p, ActionDetach, deckRef, cardRef)
	a.apply(p)
	a.want(cardPath, card("fool", "00-愚者.png", "一"))
}

func TestOwnedDeckWasDeleted(t *testing.T) {
	a := setupDeck(t)
	a.apply(a.plan())
	if err := a.v.TrashDeck(deckRef.ID); err != nil {
		t.Fatal(err)
	}
	b := a.second()
	b.write(b.src, deckPath, deck())
	b.write(b.src, cardPath, card("fool", "00-愚者.png", "一"))
	b.write(b.src, imagePath, png("一"))
	b.addSecondCard()
	p := b.plan()
	b.expectAll(p, ActionOwned, deckRef, cardRef)
	b.expectAll(p, ActionDeleted, card2Ref, img2Ref) // 不留下散落的卡牌
	b.apply(p, deckRef, cardRef, imageRef)
	b.want(cardPath, card("fool", "00-愚者.png", "一"))
	b.want(imagePath, png("一"))
	b.gone(card2Path)
}
