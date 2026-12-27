package safefs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func open(t *testing.T) (*Dir, string) {
	t.Helper()
	dir := t.TempDir()
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d, dir
}

func noTemps(t *testing.T, dir string) {
	t.Helper()
	filepath.WalkDir(dir, func(p string, _ fs.DirEntry, _ error) error {
		if IsTemp(filepath.ToSlash(p)) {
			t.Errorf("留下暫存檔 %s", p)
		}
		return nil
	})
}

func TestReplace(t *testing.T) {
	d, dir := open(t)
	base, err := d.Create("日誌/2026/a.md", []byte("一"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "日誌/2026/a.md"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Replace("日誌/2026/a.md", []byte("二"), base); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Replace("日誌/2026/a.md", []byte("三"), base); !errors.Is(err, ErrConflict) {
		t.Fatalf("舊版本應衝突，得到 %v", err)
	}
	got, _, _ := d.Read("日誌/2026/a.md")
	if string(got) != "二" {
		t.Fatalf("內容 = %s", got)
	}
	if info, _ := os.Stat(filepath.Join(dir, "日誌/2026/a.md")); info.Mode().Perm() != 0o600 {
		t.Errorf("權限改變：%v", info.Mode())
	}
	noTemps(t, dir)
}

func TestCreateDoesNotOverwrite(t *testing.T) {
	d, dir := open(t)
	if _, err := d.Create("a.md", []byte("原文")); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Create("a.md", []byte("新")); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("得到 %v", err)
	}
	got, _, _ := d.Read("a.md")
	if string(got) != "原文" {
		t.Fatalf("被覆蓋：%s", got)
	}
	noTemps(t, dir)
}

func TestMove(t *testing.T) {
	d, _ := open(t)
	d.Create("a.md", []byte("a"))
	d.Create("b.md", []byte("b"))
	if err := d.Move("a.md", "b.md"); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("得到 %v", err)
	}
	if err := d.Move("a.md", "../a.md"); !errors.Is(err, ErrPath) {
		t.Fatalf("得到 %v", err)
	}
	if err := d.Move("a.md", ".trash/日誌/a.md"); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := d.Read(".trash/日誌/a.md"); string(got) != "a" {
		t.Fatalf("內容 = %s", got)
	}
	if _, _, err := d.Read("a.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("來源仍在：%v", err)
	}
}

func TestRejectsEscape(t *testing.T) {
	d, dir := open(t)
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.md")
	os.WriteFile(secret, []byte("外部"), 0o644)
	os.Symlink(outside, filepath.Join(dir, "link"))
	os.Symlink(secret, filepath.Join(dir, "file.md"))

	for _, name := range []string{"../x.md", "/etc/passwd", "a/../../x.md", `..\x.md`, "", ".", "link/secret.md", "file.md"} {
		if _, _, err := d.Read(name); err == nil {
			t.Errorf("Read(%q) 應失敗", name)
		}
		if _, err := d.Replace(name, []byte("x"), VersionOf([]byte("外部"))); err == nil {
			t.Errorf("Replace(%q) 應失敗", name)
		}
	}
	for _, name := range []string{"../x.md", "link/new.md"} {
		if _, err := d.Create(name, nil); err == nil {
			t.Errorf("Create(%q) 應失敗", name)
		}
	}
	if got, _ := os.ReadFile(secret); string(got) != "外部" {
		t.Fatal("外部檔案被改動")
	}
}

func TestConcurrentReplace(t *testing.T) {
	d, dir := open(t)
	base, _ := d.Create("a.md", []byte("0"))
	var ok atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := d.Replace("a.md", []byte("1"), base); err == nil {
				ok.Add(1)
			} else if !errors.Is(err, ErrConflict) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if ok.Load() != 1 {
		t.Fatalf("同一版本成功 %d 次", ok.Load())
	}
	noTemps(t, dir)
}
