package pack

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/voilelab/lunaria/lunavault"
)

const (
	ritualPath = "儀式/範例/日課.md"
	rulePath   = "選牌規則/範例.md"
)

var (
	ritualRef = lunavault.Ref{Kind: lunavault.KindRitual, ID: "example-ritual"}
	ruleRef   = lunavault.Ref{Kind: lunavault.KindRule, ID: "example-rule"}
)

func ritual(text string) string {
	return "---\nschema: 1\nkind: ritual\nid: example-ritual\ntitle: 日課\n---\n\n# 日課\n\n## 1. 呼吸\n\n" + text + "\n\n## 2. 結束\n\n睜眼\n"
}

func rule(keys string) string {
	return "---\nschema: 1\nkind: rule\nid: example-rule\ntitle: 範例\ninclude_keys: [" + keys + "]\n---\n"
}

type env struct {
	t          *testing.T
	vault, src string
	v          *lunavault.Vault
}

func setup(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, vault: t.TempDir(), src: t.TempDir()}
	e.write(e.src, ManifestFile, `{"schema":1,"id":"example","title":"範例","version":"1"}`)
	e.write(e.src, "README.md", "說明\n")
	e.write(e.src, ritualPath, ritual("一"))
	e.write(e.src, rulePath, rule("fool"))
	v, err := lunavault.Open(e.vault)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { v.Close() })
	e.v = v
	return e
}

func (e *env) write(root, name, text string) {
	e.t.Helper()
	p := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) remove(root, name string) {
	e.t.Helper()
	if err := os.Remove(filepath.Join(root, name)); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) want(name, text string) {
	e.t.Helper()
	data, err := os.ReadFile(filepath.Join(e.vault, name))
	if err != nil || string(data) != text {
		e.t.Fatalf("%s：%v\n%s", name, err, data)
	}
}

func (e *env) gone(name string) {
	e.t.Helper()
	if _, err := os.Stat(filepath.Join(e.vault, name)); !os.IsNotExist(err) {
		e.t.Fatalf("%s 應該不存在：%v", name, err)
	}
}

func (e *env) plan() *Plan {
	e.t.Helper()
	s, err := ReadSource(e.src)
	if err != nil {
		e.t.Fatal(err)
	}
	p, err := NewPlan(e.v, s)
	if err != nil {
		e.t.Fatalf("%v %+v", err, s.Problems)
	}
	return p
}

func (e *env) apply(p *Plan, take ...lunavault.Ref) {
	e.t.Helper()
	if skipped, err := p.Apply(e.v, take, nil); err != nil || len(skipped) > 0 {
		e.t.Fatalf("套用：%v %+v", err, skipped)
	}
}

func action(p *Plan, ref lunavault.Ref) Action {
	for _, c := range p.Changes {
		if c.Ref == ref {
			return c.Action
		}
	}
	return ""
}

func (e *env) expect(p *Plan, ref lunavault.Ref, want Action) {
	e.t.Helper()
	if got := action(p, ref); got != want {
		e.t.Fatalf("%s：得到 %q，應為 %q", ref.ID, got, want)
	}
}

func (e *env) trash() []string {
	var out []string
	_ = fs.WalkDir(os.DirFS(e.vault), ".trash", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			data, _ := os.ReadFile(filepath.Join(e.vault, p))
			out = append(out, string(data))
		}
		return nil
	})
	return out
}

func TestImportTwice(t *testing.T) {
	e := setup(t)
	p := e.plan()
	e.expect(p, ritualRef, ActionAdd)
	if _, err := os.Stat(filepath.Join(e.vault, "儀式")); err == nil {
		t.Fatal("預覽不該寫入")
	}
	e.apply(p)
	e.want(ritualPath, ritual("一"))
	e.gone("README.md")
	if list, err := List(e.v); err != nil || len(list) != 1 || list[0].Version != "1" || len(list[0].Items) != 2 {
		t.Fatalf("%+v %v", list, err)
	}
	if p := e.plan(); p.HasChanges || action(p, ritualRef) != ActionSame {
		t.Fatalf("重複匯入不該有變更：%+v", p)
	}
}

func TestUpdateKeepsUserEdits(t *testing.T) {
	e := setup(t)
	e.apply(e.plan())
	e.write(e.src, ritualPath, ritual("二"))
	e.write(e.vault, rulePath, rule("star"))
	p := e.plan()
	e.expect(p, ritualRef, ActionUpdate)
	e.expect(p, ruleRef, ActionKeep)
	e.apply(p)
	e.want(ritualPath, ritual("二"))
	e.want(rulePath, rule("star"))
	if len(e.trash()) != 0 {
		t.Fatal("沒改過的檔案不需備份")
	}
}

func TestConflict(t *testing.T) {
	e := setup(t)
	e.apply(e.plan())
	e.write(e.src, ritualPath, ritual("來源"))
	e.write(e.vault, ritualPath, ritual("我的"))
	p := e.plan()
	e.expect(p, ritualRef, ActionConflict)
	i := slices.IndexFunc(p.Changes, func(c Change) bool { return c.Ref == ritualRef })
	if h := p.Changes[i].Hunks; !slices.Equal(h, []Hunk{{"1. 呼吸", "我的", "來源"}}) {
		t.Fatalf("差異：%+v", h)
	}

	e.apply(p) // 預設保留，且不再重問
	e.want(ritualPath, ritual("我的"))
	p = e.plan()
	e.expect(p, ritualRef, ActionKeep)
	if p.HasChanges {
		t.Fatal("來源沒再改過，不該重問")
	}

	e.write(e.src, ritualPath, ritual("來源二"))
	p = e.plan()
	e.expect(p, ritualRef, ActionConflict)
	e.apply(p, ritualRef)
	e.want(ritualPath, ritual("來源二"))
	if got := e.trash(); !slices.Equal(got, []string{ritual("我的")}) {
		t.Fatalf("備份：%q", got)
	}
}

func TestAdoptExisting(t *testing.T) {
	e := setup(t)
	e.write(e.vault, "我的/日課.md", ritual("一"))
	e.write(e.vault, rulePath, rule("star"))
	p := e.plan()
	e.expect(p, ritualRef, ActionSame)
	e.expect(p, ruleRef, ActionConflict)
	if !p.HasChanges {
		t.Fatal("首次匯入一定要確認")
	}
	e.apply(p)
	e.gone(ritualPath)
	e.write(e.src, ritualPath, ritual("二"))
	e.apply(e.plan())
	e.want("我的/日課.md", ritual("二")) // 搬移過的檔案仍能更新
	e.want(rulePath, rule("star"))
}

func TestDeletedStaysDeleted(t *testing.T) {
	e := setup(t)
	e.apply(e.plan())
	e.remove(e.vault, ritualPath)
	e.write(e.src, ritualPath, ritual("二"))
	p := e.plan()
	e.expect(p, ritualRef, ActionDeleted)
	if p.HasChanges {
		t.Fatal("刪除過的不算變更")
	}
	e.apply(p)
	e.gone(ritualPath)
	p = e.plan()
	e.expect(p, ritualRef, ActionDeleted)
	e.apply(p, ritualRef)
	e.want(ritualPath, ritual("二"))
	e.expect(e.plan(), ritualRef, ActionSame)
}

func TestRemovedFromSource(t *testing.T) {
	const other = "選牌規則/其他.md"
	otherRule := strings.ReplaceAll(rule("sun"), "example-rule", "other")
	withRule := strings.Replace(ritual("一"), "\n一\n", "\n<!-- lunaria-step {\"kind\":\"tarot\",\"rule_id\":\"example-rule\"} -->\n", 1)

	for name, c := range map[string]struct {
		change       func(e *env)
		ritual, rule Action
	}{
		"沒人使用":  {func(*env) {}, ActionRemove, ActionRemove},
		"使用者改過": {func(e *env) { e.write(e.vault, ritualPath, withRule+"筆記\n") }, ActionDetach, ActionDetach}, // 規則仍被保留的儀式使用
		"有日誌": {func(e *env) {
			e.write(e.vault, "日誌/a.md", "---\nschema: 1\nkind: entry\nid: a\ntitle: a\nritual_id: example-ritual\n---\n")
		}, ActionDetach, ActionDetach},
		"已刪除": {func(e *env) { e.remove(e.vault, ritualPath) }, ActionSame, ActionRemove},
	} {
		t.Run(name, func(t *testing.T) {
			e := setup(t)
			e.write(e.src, ritualPath, withRule)
			e.write(e.src, other, otherRule)
			e.apply(e.plan())
			c.change(e)
			e.remove(e.src, ritualPath)
			e.remove(e.src, rulePath)
			p := e.plan()
			e.expect(p, ritualRef, c.ritual)
			e.expect(p, ruleRef, c.rule)
			e.apply(p)
			if c.rule == ActionRemove {
				e.gone(rulePath)
			} else {
				e.want(rulePath, rule("fool"))
			}
			if p := e.plan(); p.HasChanges || len(p.Changes) != 1 {
				t.Fatalf("移除後不該再追蹤：%+v", p.Changes)
			}
		})
	}
}

func TestPathTaken(t *testing.T) {
	e := setup(t)
	e.write(e.vault, rulePath, "我的筆記\n")
	e.apply(e.plan())
	e.want(rulePath, "我的筆記\n")
	e.want("選牌規則/範例 2.md", rule("fool"))
}

func TestChangedAfterPreview(t *testing.T) {
	e := setup(t)
	e.apply(e.plan())
	e.write(e.src, ritualPath, ritual("二"))
	e.write(e.src, rulePath, rule("sun"))
	p := e.plan()
	e.write(e.vault, ritualPath, ritual("剛改的"))
	skipped, err := p.Apply(e.v, nil, nil)
	if err != nil || len(skipped) != 1 || skipped[0].Path != ritualPath {
		t.Fatalf("%+v %v", skipped, err)
	}
	e.want(ritualPath, ritual("剛改的"))
	e.want(rulePath, rule("sun"))
	e.expect(e.plan(), ritualRef, ActionConflict)
}

func TestResumeAfterInterruption(t *testing.T) {
	e := setup(t)
	e.apply(e.plan())
	// 已寫入 Vault，但紀錄還是舊的
	e.write(e.src, ritualPath, ritual("二"))
	e.write(e.vault, ritualPath, ritual("二"))
	p := e.plan()
	e.expect(p, ritualRef, ActionSame)
	e.apply(p)
	e.write(e.src, ritualPath, ritual("三"))
	e.expect(e.plan(), ritualRef, ActionUpdate)
}

func TestDuplicateInVaultIsBlocked(t *testing.T) {
	e := setup(t)
	e.write(e.vault, "a.md", ritual("甲"))
	e.write(e.vault, "b.md", ritual("乙"))
	p := e.plan()
	e.expect(p, ritualRef, ActionBlocked)
	e.apply(p)
	e.want("a.md", ritual("甲"))
	e.gone(ritualPath)
}

func TestInvalidSource(t *testing.T) {
	for name, change := range map[string]func(e *env){
		"ID 重複": func(e *env) { e.write(e.src, "儀式/另一份.md", ritual("二")) },
		"無法解析":  func(e *env) { e.write(e.src, "壞.md", "---\nkind: [\n---\n") },
		"格式較新":  func(e *env) { e.write(e.src, "新.md", strings.Replace(rule("sun"), "schema: 1", "schema: 9", 1)) },
		"沒有 ID": func(e *env) { e.write(e.src, "無.md", "---\nkind: rule\ntitle: x\n---\n") },
		"太大":    func(e *env) { e.write(e.src, "大.md", strings.Repeat("x", maxFileSize+1)) },
	} {
		t.Run(name, func(t *testing.T) {
			e := setup(t)
			change(e)
			s, err := ReadSource(e.src)
			if err != nil || len(s.Problems) == 0 {
				t.Fatalf("%+v %v", s, err)
			}
			if _, err := NewPlan(e.v, s); err == nil {
				t.Fatal("應整包拒絕")
			}
		})
	}
	for name, text := range map[string]string{
		"路徑穿越": `{"schema":1,"id":"../x","title":"x"}`, "較新": `{"schema":2,"id":"x","title":"x"}`,
		"沒有名稱": `{"schema":1,"id":"x"}`, "不是 JSON": `{`,
	} {
		e := setup(t)
		e.write(e.src, ManifestFile, text)
		if _, err := ReadSource(e.src); err == nil {
			t.Errorf("%s 應失敗", name)
		}
	}
	if _, err := ReadSource(t.TempDir()); err == nil {
		t.Error("沒有說明檔應失敗")
	}
}

func TestSourceSkipsUnsupported(t *testing.T) {
	e := setup(t)
	e.write(e.src, "日誌.md", "---\nschema: 1\nkind: entry\nid: a\ntitle: a\n---\n")
	e.write(e.src, ".git/x.md", ritual("隱藏"))
	outside := filepath.Join(t.TempDir(), "x.md")
	if err := os.WriteFile(outside, []byte(rule("sun")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(e.src, "連結.md")); err != nil {
		t.Skip(err)
	}
	p := e.plan()
	if !slices.Equal(p.Ignored, []string{"日誌.md"}) || len(p.Changes) != 2 {
		t.Fatalf("%+v", p)
	}
}

func TestMissingRequirements(t *testing.T) {
	e := setup(t)
	e.write(e.src, ManifestFile, `{"schema":1,"id":"example","title":"範例","requires":[{"kind":"deck","id":"d","title":"牌組"},{"kind":"rule","id":"example-rule"}]}`)
	if p := e.plan(); len(p.Missing) != 1 || p.Missing[0].Title != "牌組" {
		t.Fatalf("%+v", p.Missing)
	}
}

func TestDiff(t *testing.T) {
	for name, c := range map[string]struct {
		mine, theirs string
		want         []Hunk
	}{
		"兩處": {"## A\n1\n同\n## B\n2\n尾", "## A\n一\n同\n## B\n二\n尾", []Hunk{{"A", "1", "一"}, {"B", "2", "二"}}},
		"新增": {"## A\n1\n", "## A\n1\n## B\n2\n", []Hunk{{"B", "", "## B\n2"}}},
		"刪除": {"## A\n1\n2\n", "## A\n2\n", []Hunk{{"A", "1", ""}}},
	} {
		if got := diff(c.mine, c.theirs); !slices.Equal(got, c.want) {
			t.Errorf("%s：%+v", name, got)
		}
	}
}
