package pack

import (
	"strings"
	"testing"

	"github.com/voilelab/lunaria/lunavault"
)

const baseCard = "---\nschema: 1\nkind: card\nid: c\ntitle: 愚者\ndeck_id: d\ncard_key: fool\nenabled: true\n---\n\n# 愚者\n\n![](a.png)\n\n## 正位\n\n出發\n\n## 逆位\n\n魯莽\n\n## 我的筆記\n"

func TestMergeCard(t *testing.T) {
	edit := func(pairs ...string) string { return strings.NewReplacer(pairs...).Replace(baseCard) }
	for name, c := range map[string]struct{ mine, theirs, want string }{
		"不同段落":      {baseCard + "\n我的心得\n", edit("出發", "啟程"), edit("出發", "啟程") + "\n我的心得\n"},
		"相鄰段落":      {edit("出發", "我的"), edit("魯莽", "衝動"), edit("出發", "我的", "魯莽", "衝動")},
		"相鄰欄位":      {edit("enabled: true", "enabled: false"), edit("card_key: fool", "card_key: zero"), edit("enabled: true", "enabled: false", "card_key: fool", "card_key: zero")},
		"改得一樣":      {edit("出發", "啟程", "魯莽", "衝動"), edit("出發", "啟程"), edit("出發", "啟程", "魯莽", "衝動")},
		"來源加段落":     {baseCard + "\n心得\n", edit("## 我的筆記", "## 觀想\n\n星空\n\n## 我的筆記"), edit("## 我的筆記", "## 觀想\n\n星空\n\n## 我的筆記") + "\n心得\n"},
		"使用者在檔尾加段落": {baseCard + "\n## 另外\n\n文字\n", baseCard + "\n預設文字\n", baseCard + "\n預設文字\n\n## 另外\n\n文字\n"},
		"使用者刪除段落":   {edit("## 逆位\n\n魯莽\n\n", ""), edit("出發", "啟程"), edit("出發", "啟程", "## 逆位\n\n魯莽\n\n", "")},
		"同一段":       {edit("出發", "我的"), edit("出發", "啟程"), ""},
		"刪除與修改":     {edit("## 逆位\n\n魯莽\n\n", ""), edit("魯莽", "衝動"), ""},
		"換行不同":      {strings.ReplaceAll(baseCard, "\n", "\r\n"), edit("出發", "啟程"), ""},
	} {
		got := mergeCard("c.md", lunavault.Ref{Kind: lunavault.KindCard, ID: "c"}, []byte(baseCard), []byte(c.mine), []byte(c.theirs))
		if string(got) != c.want {
			t.Errorf("%s：得到\n%s\n應為\n%s", name, got, c.want)
		}
	}
}

func TestMergeCardUpdate(t *testing.T) {
	e := setupDeck(t)
	e.apply(e.plan())
	notes := "\n## 我的筆記\n\n心得\n"
	e.write(e.vault, cardPath, card("fool", "00-愚者.png", "一")+notes)
	e.write(e.src, cardPath, card("fool", "00-愚者.png", "二"))
	p := e.plan()
	e.expect(p, cardRef, ActionMerge)
	if !p.HasChanges {
		t.Fatal("合併要先讓使用者確認")
	}
	e.apply(p)
	e.want(cardPath, card("fool", "00-愚者.png", "二")+notes)
	e.expect(e.plan(), cardRef, ActionKeep)

	e.write(e.src, cardPath, card("fool", "00-愚者.png", "三"))
	p = e.plan()
	e.expect(p, cardRef, ActionMerge) // 之後仍能繼續合併
	e.applyWithout(p, cardRef)
	e.want(cardPath, card("fool", "00-愚者.png", "二")+notes)
	e.expect(e.plan(), cardRef, ActionKeep)
}

// 合併後改用新圖，舊圖沒人引用就移除；取消合併則保留。
func TestMergeCardImage(t *testing.T) {
	for _, isCanceled := range []bool{false, true} {
		e := setupDeck(t)
		e.apply(e.plan())
		mine := card("fool", "00-愚者.png", "我的")
		e.write(e.vault, cardPath, mine)
		e.remove(e.src, imagePath)
		e.write(e.src, cardPath, card("fool", "新.png", "一"))
		e.write(e.src, "牌組/範例/牌圖/新.png", png("新"))
		p := e.plan()
		e.expect(p, cardRef, ActionMerge)
		if isCanceled {
			e.applyWithout(p, cardRef)
			e.want(cardPath, mine)
			e.want(imagePath, png("一"))
			continue
		}
		e.apply(p)
		e.want(cardPath, card("fool", "新.png", "我的"))
		e.gone(imagePath)
	}
}
