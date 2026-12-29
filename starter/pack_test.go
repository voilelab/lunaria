package starter

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/voilelab/lunaria/internal/pack"
	"github.com/voilelab/lunaria/lunavault"
)

var update = flag.Bool("update", false, "預設內容改過時產生下一版雜湊")

func TestRevisionMatchesContent(t *testing.T) {
	s, err := pack.ReadFS(manifest(0), os.DirFS(FolderName))
	if err != nil || len(s.Problems) > 0 {
		t.Fatalf("%v %+v", err, s.Problems)
	}
	n, err := revision()
	if err != nil {
		t.Fatal(err)
	}
	var now []pack.Item
	if n > 0 {
		if now, err = revisionItems(n); err != nil {
			t.Fatal(err)
		}
	}
	if slices.Equal(now, s.Items()) {
		return
	}
	if !*update {
		t.Fatal("預設內容改過，請執行 go test ./starter -update 並提交新的 revisions 檔案")
	}
	data, err := json.MarshalIndent(s.Items(), "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fmt.Sprintf("revisions/%d.json", n+1), append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func open(t *testing.T) (*lunavault.Vault, string) {
	t.Helper()
	dir, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	v, err := lunavault.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { v.Close() })
	return v, dir
}

func plan(t *testing.T, v *lunavault.Vault) *pack.Plan {
	t.Helper()
	s, err := Pack()
	if err != nil {
		t.Fatal(err)
	}
	p, err := pack.NewPlan(v, s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNewVaultIsTracked(t *testing.T) {
	v, _ := open(t)
	p := plan(t, v)
	if !p.IsInstalled || p.HasChanges || len(p.NoImages) > 0 || len(p.Changes) == 0 {
		t.Fatalf("%+v", p)
	}
	for _, c := range p.Changes {
		if c.Action != pack.ActionSame {
			t.Errorf("%s：%s", c.Path, c.Action)
		}
	}
}

// 既有 Vault 沒有紀錄，也可能改過、刪除過預設內容。
func TestAdoptExistingVault(t *testing.T) {
	v, dir := open(t)
	if err := os.RemoveAll(filepath.Join(dir, lunavault.StateFolder)); err != nil {
		t.Fatal(err)
	}
	card := filepath.Join(dir, "牌組/偉特塔羅/大阿卡納/00-愚者.md")
	mine, err := os.ReadFile(card)
	if err != nil {
		t.Fatal(err)
	}
	mine = append(mine, "\n我的筆記\n"...)
	if err := os.WriteFile(card, mine, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "牌陣/一張.md")); err != nil {
		t.Fatal(err)
	}
	if err := v.Rescan(); err != nil {
		t.Fatal(err)
	}
	for range 2 { // 重複執行沒有影響
		if err := Adopt(v); err != nil {
			t.Fatal(err)
		}
	}
	p := plan(t, v)
	if !p.IsInstalled || p.HasChanges {
		t.Fatalf("納入時不該有變更：%+v", p)
	}
	want := map[string]pack.Action{"rws-fool": pack.ActionKeep, "spread-1": pack.ActionDeleted}
	for _, c := range p.Changes {
		w, ok := want[c.ID]
		if !ok {
			w = pack.ActionSame
		}
		if c.Action != w {
			t.Errorf("%s：得到 %s，應為 %s", c.ID, c.Action, w)
		}
	}
	if got, _ := os.ReadFile(card); string(got) != string(mine) {
		t.Fatal("不該動到筆記")
	}
}
