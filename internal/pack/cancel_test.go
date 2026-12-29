package pack

import (
	"testing"

	"github.com/voilelab/lunaria/lunavault"
)

func (e *env) applyWithout(p *Plan, cancel ...lunavault.Ref) {
	e.t.Helper()
	if skipped, err := p.Apply(e.v, nil, cancel); err != nil || len(skipped) > 0 {
		e.t.Fatalf("套用：%v %+v", err, skipped)
	}
}

func TestCancelEach(t *testing.T) {
	e := setup(t)
	e.apply(e.plan())
	e.write(e.src, ritualPath, ritual("二"))
	e.write(e.src, "牌陣.md", "---\nschema: 1\nkind: spread\nid: s\ntitle: 新的\n---\n")
	e.remove(e.src, rulePath)
	spread := lunavault.Ref{Kind: lunavault.KindSpread, ID: "s"}
	p := e.plan()
	e.expect(p, ruleRef, ActionRemove)
	e.applyWithout(p, ritualRef, ruleRef, spread)
	e.want(ritualPath, ritual("一"))
	e.want(rulePath, rule("fool"))
	e.gone("牌陣.md")

	p = e.plan()
	e.expect(p, ritualRef, ActionKeep)
	e.expect(p, spread, ActionDeleted)
	e.expect(p, ruleRef, "") // 不再追蹤
	if p.HasChanges {
		t.Fatalf("取消過的不該再問：%+v", p.Changes)
	}
	e.apply(p, spread)
	e.write(e.src, ritualPath, ritual("三"))
	e.expect(e.plan(), ritualRef, ActionConflict)
}

func TestCancelNewDeck(t *testing.T) {
	e := setupDeck(t)
	e.addSecondCard()
	e.applyWithout(e.plan(), deckRef)
	for _, p := range []string{deckPath, cardPath, card2Path, imagePath, img2Path} {
		e.gone(p)
	}
	p := e.plan()
	e.expectAll(p, ActionDeleted, deckRef, cardRef, card2Ref, imageRef, img2Ref)
	e.apply(p, deckRef, cardRef, card2Ref, imageRef, img2Ref)
	e.want(imagePath, png("一"))
}

func TestCancelNewCard(t *testing.T) {
	e := setupDeck(t)
	e.apply(e.plan())
	e.addSecondCard()
	e.applyWithout(e.plan(), card2Ref)
	e.gone(card2Path)
	e.gone(img2Path)
}

// 保留其中一張牌時，整副牌與牌圖都要留下。
func TestCancelRemovedCard(t *testing.T) {
	e := setupDeck(t)
	e.addSecondCard()
	e.apply(e.plan())
	e.removeDeck()
	p := e.plan()
	e.expectAll(p, ActionRemove, deckRef, cardRef, card2Ref, imageRef, img2Ref)
	e.applyWithout(p, cardRef)
	e.want(deckPath, deck())
	e.want(imagePath, png("一"))
	e.want(img2Path, png("二"))
}

// 取消更新的卡牌仍引用舊圖。
func TestCancelUpdateKeepsOldImage(t *testing.T) {
	e := setupDeck(t)
	e.apply(e.plan())
	e.remove(e.src, imagePath)
	e.write(e.src, cardPath, card("fool", "新.png", "二"))
	e.write(e.src, "牌組/範例/牌圖/新.png", png("新"))
	p := e.plan()
	e.expect(p, imageRef, ActionRemove)
	e.applyWithout(p, cardRef)
	e.want(cardPath, card("fool", "00-愚者.png", "一"))
	e.want(imagePath, png("一"))
	e.gone("牌組/範例/牌圖/新.png")
}

func TestHasUpdate(t *testing.T) {
	e := setup(t)
	has := func(want bool) {
		t.Helper()
		s, err := ReadSource(e.src)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := HasUpdate(e.v, s); err != nil || got != want {
			t.Fatalf("得到 %v %v", got, err)
		}
	}
	has(false) // 還沒匯入
	e.apply(e.plan())
	has(false)
	e.write(e.src, ritualPath, ritual("二"))
	has(true)
	if err := e.plan().Dismiss(e.v); err != nil {
		t.Fatal(err)
	}
	has(false)
	e.write(e.src, ritualPath, ritual("三"))
	has(true)

	// 停止追蹤後不占用，也不會被其他內容包移除
	if err := SetPaused(e.v, "example", true); err != nil {
		t.Fatal(err)
	}
	has(false)
	b := e.second()
	p := b.plan()
	b.expect(p, ritualRef, ActionSame)
	b.apply(p)
	b.remove(b.src, ritualPath)
	p = b.plan()
	b.expect(p, ritualRef, ActionDetach)
	if err := SetPaused(e.v, "example", false); err != nil {
		t.Fatal(err)
	}
	has(false) // 仍由另一包管理
	b.apply(p)
	has(true)
}
