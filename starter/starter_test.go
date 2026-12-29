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

// 新增檔案時，go:embed 的清單可能漏掉它。
func TestCreateCopiesEverything(t *testing.T) {
	dir, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	err = fs.WalkDir(os.DirFS(FolderName), ".", func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil && filepath.Base(p) != ".DS_Store" {
			t.Error(err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMotions(t *testing.T) {
	if _, problems := motion.Scan(motionFiles); len(problems) > 0 {
		t.Fatalf("內建動畫有問題：%+v", problems)
	}
	for _, id := range lunavault.MotionActions() {
		if _, err := Motions().Get(id); err != nil {
			t.Error(err)
		}
	}
}

func TestMotionsAreNotCopied(t *testing.T) {
	dir, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, motion.Folder)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("新 Vault 不該有內建動畫：%v", err)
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
			if _, err := os.Stat(target); err != nil {
				t.Errorf("%s 的連結失效：%s", p, l.Target)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
