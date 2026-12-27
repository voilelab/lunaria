package starter

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/voilelab/lunaria/lunavault"
	"github.com/voilelab/lunaria/motion"
	"github.com/voilelab/lunaria/util/mdnote"
)

func TestCreate(t *testing.T) {
	parent := t.TempDir()
	dir, err := Create(parent)
	if err != nil {
		t.Fatal(err)
	}
	v, err := lunavault.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if v.IsEmpty() || len(v.Problems()) > 0 {
		t.Fatalf("新 Vault 有問題：%+v", v.Problems())
	}
	if _, err := v.PatchEntry(v.List(lunavault.KindEntry)[0].ID, "", lunavault.EntryPatch{Weather: new("晴天")}); err != nil {
		t.Fatalf("新 Vault 無法寫入：%v", err)
	}

	if _, err := Create(parent); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("已存在時應失敗，得到 %v", err)
	}
	if left, _ := os.ReadDir(parent); len(left) != 1 {
		t.Fatalf("留下暫存檔：%v", left)
	}
}

func TestMotions(t *testing.T) {
	vault, _ := fs.Sub(files, FolderName)
	if _, problems := motion.Scan(vault); len(problems) > 0 {
		t.Fatalf("內建動畫有問題：%+v", problems)
	}
	for _, id := range lunavault.MotionActions() {
		if _, err := Motions().Get(id); err != nil {
			t.Error(err)
		}
	}
}

func TestLinksResolve(t *testing.T) {
	err := fs.WalkDir(files, ".", func(p string, _ fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(p) != ".md" {
			return err
		}
		data, err := files.ReadFile(p)
		if err != nil {
			return err
		}
		for _, l := range mdnote.Links(string(data)) {
			if strings.Contains(l.Target, "://") {
				continue
			}
			target := filepath.ToSlash(filepath.Join(filepath.Dir(p), l.Target))
			if _, err := fs.Stat(files, target); err != nil {
				t.Errorf("%s 的連結失效：%s", p, l.Target)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
