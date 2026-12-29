package pack

import (
	"errors"
	"io/fs"
	"os"
	"testing"
)

// builtin 把 e.src 當成 App 內建的內容。
func (e *env) builtin(revision int) *Source {
	e.t.Helper()
	m := Manifest{Schema: 1, ID: "builtin", Title: "內建", Revision: revision}
	files := os.DirFS(e.src)
	full, err := ReadFS(m, files)
	if err != nil || len(full.Problems) > 0 {
		e.t.Fatalf("%v %+v", err, full.Problems)
	}
	s, err := ReadBuiltin(m, files, full.Items(), files)
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *env) planOf(s *Source) *Plan {
	e.t.Helper()
	p, err := NewPlan(e.v, s)
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

// 跳過幾版才升級時，沒改過的檔案仍要能直接更新。
func TestAdoptThenUpdate(t *testing.T) {
	e := setupDeck(t)
	first := e.builtin(1).Items()
	if err := os.CopyFS(e.vault, os.DirFS(e.src)); err != nil {
		t.Fatal(err)
	}
	e.write(e.vault, rulePath, rule("star"))
	e.write(e.vault, cardPath, card("fool", "00-愚者.png", "我的"))

	e.write(e.src, ritualPath, ritual("二"))
	e.write(e.src, cardPath, card("fool", "00-愚者.png", "二"))
	e.write(e.src, imagePath, png("二"))
	s := e.builtin(3)
	if err := s.Adopt(e.v, 1, first); err != nil {
		t.Fatal(err)
	}
	p := e.planOf(s)
	e.expectAll(p, ActionUpdate, ritualRef, imageRef)
	e.expect(p, ruleRef, ActionKeep)
	e.expect(p, cardRef, ActionConflict)
	e.expect(p, deckRef, ActionSame)
	e.apply(p)
	e.want(ritualPath, ritual("二"))
	e.want(imagePath, png("二"))
	e.want(cardPath, card("fool", "00-愚者.png", "我的"))
	if p := e.planOf(s); p.HasChanges {
		t.Fatalf("%+v", p.Changes)
	}

	if _, err := NewPlan(e.v, e.builtin(2)); !errors.Is(err, ErrNewer) {
		t.Fatalf("舊版 App 不該蓋回舊內容：%v", err)
	}
}

func TestAdoptThenRemove(t *testing.T) {
	e := setup(t)
	first := e.builtin(1).Items()
	if err := os.CopyFS(e.vault, os.DirFS(e.src)); err != nil {
		t.Fatal(err)
	}
	e.write(e.vault, rulePath, rule("star"))
	e.remove(e.src, ritualPath)
	e.remove(e.src, rulePath)
	e.write(e.src, "牌陣.md", "---\nschema: 1\nkind: spread\nid: s\ntitle: 新的\n---\n")
	s := e.builtin(2)
	if err := s.Adopt(e.v, 1, first); err != nil {
		t.Fatal(err)
	}
	p := e.planOf(s)
	e.expect(p, ritualRef, ActionRemove)
	e.expect(p, ruleRef, ActionDetach)
}

func TestAdoptRespectsOwner(t *testing.T) {
	e := setup(t)
	e.apply(e.plan())
	s := e.builtin(1)
	if err := s.Adopt(e.v, 1, s.Items()); err != nil {
		t.Fatal(err)
	}
	e.expect(e.planOf(s), ritualRef, ActionOwned)
	e.expect(e.plan(), ritualRef, ActionSame)
}

func TestRecord(t *testing.T) {
	e := setupDeck(t)
	if err := os.CopyFS(e.vault, os.DirFS(e.src)); err != nil {
		t.Fatal(err)
	}
	if err := e.builtin(1).Record(e.v.WriteState); err != nil {
		t.Fatal(err)
	}
	files, err := e.v.StateFS()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Stat(files, basePath("builtin", ritualRef)); err != nil {
		t.Fatalf("要保存原文供之後比對：%v", err)
	}
	e.write(e.src, ritualPath, ritual("二"))
	e.expect(e.planOf(e.builtin(2)), ritualRef, ActionUpdate)
}

func TestImportIgnoresRevision(t *testing.T) {
	e := setup(t)
	e.write(e.src, ManifestFile, `{"schema":1,"id":"example","title":"範例","revision":9}`)
	if s, err := ReadSource(e.src); err != nil || s.Revision != 0 {
		t.Fatalf("%+v %v", s, err)
	}
}
