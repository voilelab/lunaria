package cloudsync

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/voilelab/lunaria/lunavault"
	"github.com/voilelab/lunaria/starter"
	"github.com/voilelab/lunaria/util/safefs"
)

// cloud 是記憶體中的假雲端。
type cloud struct {
	account string
	files   map[string]File
	data    map[string][]byte
	rev     int
	before  func(op, path string) error // 每次操作前呼叫
}

func newCloud() *cloud {
	return &cloud{account: "a", files: map[string]File{}, data: map[string][]byte{}}
}

func (c *cloud) Account() string         { return c.account }
func (c *cloud) Hash(data []byte) string { return "h" + string(safefs.VersionOf(data)) }

func (c *cloud) put(p, text string) {
	c.rev++
	c.files[p] = File{p, fmt.Sprint(c.rev), c.Hash([]byte(text))}
	c.data[p] = []byte(text)
}

func (c *cloud) remove(p string) {
	delete(c.files, p)
	delete(c.data, p)
}

func (c *cloud) hook(op, p string) error {
	if c.before == nil {
		return nil
	}
	return c.before(op, p)
}

func (c *cloud) List(context.Context) ([]File, error) {
	if err := c.hook("list", ""); err != nil {
		return nil, err
	}
	return slices.Collect(maps.Values(c.files)), nil
}

func (c *cloud) Download(_ context.Context, f File) ([]byte, error) {
	if err := c.hook("download", f.Path); err != nil {
		return nil, err
	}
	return c.data[f.Path], nil
}

func (c *cloud) Upload(_ context.Context, p string, data []byte, rev string) error {
	if err := c.hook("upload", p); err != nil {
		return err
	}
	if c.files[p].Rev != rev {
		return ErrChanged
	}
	c.put(p, string(data))
	return nil
}

func (c *cloud) Delete(_ context.Context, f File) error {
	if err := c.hook("delete", f.Path); err != nil {
		return err
	}
	if c.files[f.Path].Rev != f.Rev {
		return ErrChanged
	}
	c.remove(f.Path)
	return nil
}

func (c *cloud) text() map[string]string {
	out := map[string]string{}
	for p, d := range c.data {
		out[p] = string(d)
	}
	return out
}

// device 是一台裝置，有自己的 Vault 與同步紀錄。
type device struct {
	t     *testing.T
	dir   string
	opts  Options
	cloud *cloud
}

func newDevice(t *testing.T, c *cloud, dir string) *device {
	t.Helper()
	v, err := lunavault.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { v.Close() })
	return &device{t, dir, Options{Vault: v, VaultPath: dir, Remote: c, StateDir: filepath.Join(t.TempDir(), "config")}, c}
}

func (d *device) write(p, text string) {
	d.t.Helper()
	p = filepath.Join(d.dir, p)
	if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(text), 0o644)); err != nil {
		d.t.Fatal(err)
	}
}

func (d *device) remove(p string) {
	d.t.Helper()
	if err := os.Remove(filepath.Join(d.dir, p)); err != nil {
		d.t.Fatal(err)
	}
}

func (d *device) text() map[string]string {
	d.t.Helper()
	paths, err := d.opts.Vault.Files()
	if err != nil {
		d.t.Fatal(err)
	}
	out := map[string]string{}
	for _, p := range paths {
		data, _, err := d.opts.Vault.ReadFile(p)
		if err != nil {
			d.t.Fatal(err)
		}
		out[p] = string(data)
	}
	return out
}

// trash 列出 .trash 內各檔案的內容。
func (d *device) trash() []string {
	var out []string
	filepath.WalkDir(filepath.Join(d.dir, ".trash"), func(p string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			data, _ := os.ReadFile(p)
			out = append(out, string(data))
		}
		return nil
	})
	return out
}

func (d *device) sync() *Result {
	d.t.Helper()
	r, err := Sync(context.Background(), d.opts)
	if err != nil {
		d.t.Fatal(err)
	}
	return r
}

func want(t *testing.T, got, want map[string]string) {
	t.Helper()
	if !maps.Equal(got, want) {
		t.Fatalf("內容 = %v，應為 %v", got, want)
	}
}

type texts = map[string]string

func TestDecisions(t *testing.T) {
	// 空字串表示刪除，上次同步的內容都是「舊」
	for _, tt := range []struct {
		name, local, remote string
		want                string // 同步後兩邊的內容
		trashed             bool
	}{
		{"都沒變", "舊", "舊", "舊", false},
		{"雲端改過", "舊", "新", "新", false},
		{"雲端刪除", "舊", "", "", true},
		{"本機改過", "新", "舊", "新", false},
		{"兩邊改成相同", "新", "新", "新", false},
		{"本機改過、雲端刪除", "新", "", "新", false},
		{"本機刪除", "", "舊", "", false},
		{"本機刪除、雲端改過", "", "新", "新", false},
		{"都刪除", "", "", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := newCloud()
			d := newDevice(t, c, t.TempDir())
			d.write("日誌/a.md", "舊")
			d.sync()
			if tt.local == "" {
				d.remove("日誌/a.md")
			} else {
				d.write("日誌/a.md", tt.local)
			}
			if tt.remote == "" {
				c.remove("日誌/a.md")
			} else if tt.remote != "舊" {
				c.put("日誌/a.md", tt.remote)
			}
			expected := texts{}
			if tt.want != "" {
				expected["日誌/a.md"] = tt.want
			}
			if r := d.sync(); len(r.Conflicts)+len(r.Problems)+r.Postponed > 0 {
				t.Fatalf("結果 = %+v", r)
			}
			want(t, d.text(), expected)
			want(t, c.text(), expected)
			if got := len(d.trash()) > 0; got != tt.trashed {
				t.Errorf(".trash = %v", d.trash())
			}
			c.before = func(op, p string) error {
				if op != "list" {
					t.Errorf("已同步仍 %s %s", op, p)
				}
				return nil
			}
			d.sync()
		})
	}
}

func TestConflict(t *testing.T) {
	setup := func(t *testing.T) (*cloud, *device, Conflict) {
		c := newCloud()
		d := newDevice(t, c, t.TempDir())
		d.write("a.md", "舊")
		d.sync()
		d.write("a.md", "本機")
		c.put("a.md", "雲端")
		r := d.sync()
		if len(r.Conflicts) != 1 || r.Conflicts[0].Path != "a.md" {
			t.Fatalf("衝突 = %v", r.Conflicts)
		}
		want(t, d.text(), texts{"a.md": "本機"})
		want(t, c.text(), texts{"a.md": "雲端"})
		return c, d, r.Conflicts[0]
	}
	t.Run("保留本機", func(t *testing.T) {
		c, d, x := setup(t)
		d.opts.Choices = []Choice{{x, true}}
		d.sync()
		want(t, c.text(), texts{"a.md": "本機"})
	})
	t.Run("採用雲端", func(t *testing.T) {
		_, d, x := setup(t)
		d.opts.Choices = []Choice{{x, false}}
		d.sync()
		want(t, d.text(), texts{"a.md": "雲端"})
		if got := d.trash(); !slices.Equal(got, []string{"本機"}) {
			t.Fatalf(".trash = %v", got)
		}
	})
	t.Run("選擇後又變動", func(t *testing.T) {
		c, d, x := setup(t)
		c.put("a.md", "雲端二")
		d.opts.Choices = []Choice{{x, true}}
		if r := d.sync(); len(r.Conflicts) != 1 {
			t.Fatalf("衝突 = %v", r.Conflicts)
		}
		want(t, c.text(), texts{"a.md": "雲端二"})
	})
}

func TestStateFolderUsesCloud(t *testing.T) {
	c := newCloud()
	d := newDevice(t, c, t.TempDir())
	d.write(".lunaria/packs/x/installed.json", "本機")
	c.put(".lunaria/packs/x/installed.json", "雲端")
	if r := d.sync(); len(r.Conflicts) > 0 {
		t.Fatalf("衝突 = %v", r.Conflicts)
	}
	want(t, d.text(), texts{".lunaria/packs/x/installed.json": "雲端"})
}

func TestTwoDevices(t *testing.T) {
	c := newCloud()
	a, b := newDevice(t, c, t.TempDir()), newDevice(t, c, t.TempDir())
	a.write("a.md", "一")
	a.sync()
	b.sync()
	b.write("a.md", "二")
	b.write("b.md", "新")
	b.sync()
	a.sync()
	want(t, a.text(), texts{"a.md": "二", "b.md": "新"})
	// 更名
	a.remove("b.md")
	a.write("c.md", "新")
	a.sync()
	b.sync()
	want(t, b.text(), texts{"a.md": "二", "c.md": "新"})
	want(t, c.text(), b.text())
}

func TestHiddenFilesStay(t *testing.T) {
	c := newCloud()
	d := newDevice(t, c, t.TempDir())
	for _, p := range []string{".trash/a.md", ".obsidian/app.json", "牌組/.hidden", ".lunaria/.safefs-tmp-x"} {
		d.write(p, "本機")
	}
	c.put(".obsidian/other.json", "雲端")
	d.sync()
	want(t, c.text(), texts{".obsidian/other.json": "雲端"})
	want(t, d.text(), texts{})
}

func TestResumeAfterFailure(t *testing.T) {
	c := newCloud()
	d := newDevice(t, c, t.TempDir())
	for i := range 30 {
		d.write(fmt.Sprintf("%02d.md", i), fmt.Sprint(i))
	}
	offline := errors.New("離線")
	n := 0
	c.before = func(op, _ string) error {
		if op == "upload" {
			if n++; n > 25 {
				return offline
			}
		}
		return nil
	}
	r, err := Sync(context.Background(), d.opts)
	if !errors.Is(err, offline) || r.Uploaded != 25 {
		t.Fatalf("上傳 %d，錯誤 %v", r.Uploaded, err)
	}
	c.before = nil
	d.write("00.md", "中斷後修改") // 已上傳的部分有紀錄，不會變成衝突
	if r := d.sync(); r.Uploaded != 6 || len(r.Conflicts) > 0 {
		t.Fatalf("結果 = %+v", r)
	}
	want(t, c.text(), d.text())
}

func TestInterruptedFirstUpload(t *testing.T) {
	// 雲端只有一部分時，還沒上傳的內建檔案不能當成雲端已刪除
	c := newCloud()
	d := newDevice(t, c, t.TempDir())
	d.opts.IsPristine = func(lunavault.Version) bool { return true }
	d.write("a.md", "a")
	d.write("b.md", "b")
	c.before = func(op, p string) error {
		if op == "upload" && p == "b.md" {
			return errors.New("離線")
		}
		return nil
	}
	if _, err := Sync(context.Background(), d.opts); err == nil {
		t.Fatal("應失敗")
	}
	c.before = nil
	d.sync()
	want(t, c.text(), texts{"a.md": "a", "b.md": "b"})
	want(t, d.text(), c.text())
}

func TestCancel(t *testing.T) {
	c := newCloud()
	d := newDevice(t, c, t.TempDir())
	d.write("a.md", "a")
	d.write("b.md", "b")
	ctx, cancel := context.WithCancel(context.Background())
	d.opts.Progress = func(done, _ int) {
		if done == 1 {
			cancel()
		}
	}
	r, err := Sync(ctx, d.opts)
	if !errors.Is(err, context.Canceled) || r.Uploaded != 1 {
		t.Fatalf("上傳 %d，錯誤 %v", r.Uploaded, err)
	}
}

func TestChangedDuringSync(t *testing.T) {
	c := newCloud()
	d := newDevice(t, c, t.TempDir())
	for _, p := range []string{"down.md", "up.md", "del.md"} {
		d.write(p, "舊")
	}
	d.sync()
	c.put("down.md", "雲端")
	d.write("up.md", "本機")
	d.remove("del.md")
	c.before = func(op, p string) error {
		switch op {
		case "download":
			d.write(p, "途中")
		case "upload", "delete":
			c.put(p, "途中")
		}
		return nil
	}
	if r := d.sync(); r.Postponed != 3 {
		t.Fatalf("結果 = %+v", r)
	}
	want(t, d.text(), texts{"down.md": "途中", "up.md": "本機"})
	want(t, c.text(), texts{"down.md": "雲端", "up.md": "途中", "del.md": "途中"})
	c.before = nil
	if r := d.sync(); len(r.Conflicts) != 2 || d.text()["del.md"] != "途中" {
		t.Fatalf("結果 = %+v", r)
	}
}

func TestManyDeletesNeedApproval(t *testing.T) {
	c := newCloud()
	d := newDevice(t, c, t.TempDir())
	for i := range freeDeletes + 1 {
		d.write(fmt.Sprintf("%d.md", i), "x")
	}
	d.sync()
	for p := range c.text() {
		c.remove(p)
	}
	d.write("新.md", "x")
	r := d.sync()
	if r.NeedsApproval == nil || *r.NeedsApproval != (Deletes{Local: freeDeletes + 1}) {
		t.Fatalf("結果 = %+v", r)
	}
	if len(c.files) > 0 || len(d.text()) != freeDeletes+2 {
		t.Fatal("同意前就動了檔案")
	}
	d.opts.Approved = *r.NeedsApproval
	d.sync()
	want(t, d.text(), texts{"新.md": "x"})
}

func TestBadFilesDoNotBlockOthers(t *testing.T) {
	c := newCloud()
	d := newDevice(t, c, t.TempDir())
	d.write("ok.md", "x")
	d.write("bad.md", "x")
	c.put("Same.md", "一")
	c.put("same.md", "二")
	c.before = func(op, p string) error {
		if op == "upload" && p == "bad.md" {
			return ErrRejected
		}
		return nil
	}
	r := d.sync()
	if len(r.Problems) != 2 || c.text()["ok.md"] != "x" {
		t.Fatalf("結果 = %+v", r)
	}
	want(t, d.text(), texts{"ok.md": "x", "bad.md": "x"})
}

func TestUnicodeAndCase(t *testing.T) {
	c := newCloud()
	d := newDevice(t, c, t.TempDir())
	d.write("Caf\u00e9.md", "x")
	c.put("cafe\u0301.md", "x")
	if r := d.sync(); r.Uploaded+r.Downloaded > 0 {
		t.Fatalf("結果 = %+v", r)
	}
	d.write("Caf\u00e9.md", "y")
	d.sync()
	want(t, c.text(), texts{"cafe\u0301.md": "y"}) // 沿用雲端的檔名
}

func TestOtherAccount(t *testing.T) {
	c := newCloud()
	d := newDevice(t, c, t.TempDir())
	d.write("a.md", "a")
	d.sync()
	other := newCloud()
	other.account = "b"
	d.opts.Remote = other
	d.sync()
	want(t, d.text(), texts{"a.md": "a"}) // 不當成雲端已刪除
	want(t, other.text(), texts{"a.md": "a"})
}

// newStarter 建立一台剛開啟、只有初始 Vault 的裝置。
func newStarter(t *testing.T, c *cloud) *device {
	t.Helper()
	dir, err := starter.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	versions, err := starter.Versions()
	if err != nil {
		t.Fatal(err)
	}
	d := newDevice(t, c, dir)
	d.opts.IsPristine = func(v lunavault.Version) bool { return versions[v] }
	return d
}

func TestNewDeviceFollowsCloud(t *testing.T) {
	c := newCloud()
	a := newStarter(t, c)
	a.sync()
	want(t, c.text(), a.text())

	var edited, removed string
	for p := range a.text() {
		if strings.HasPrefix(p, "儀式/") && strings.HasSuffix(p, ".md") {
			if edited == "" {
				edited = p
			} else if removed == "" {
				removed = p
			}
		}
	}
	a.write(edited, a.text()[edited]+"\n自己的修改\n")
	a.remove(removed)
	a.write("日誌/a.md", "a")
	a.sync()

	b := newStarter(t, c)
	b.write("日誌/b.md", "b")
	if r := b.sync(); len(r.Conflicts)+len(r.Problems) > 0 {
		t.Fatalf("結果 = %+v", r)
	}
	a.sync()
	want(t, b.text(), a.text())
	if got := b.text(); got["日誌/b.md"] != "b" || got[removed] != "" || !strings.Contains(got[edited], "自己的修改") {
		t.Fatal("沒有合併兩台的內容")
	}
}

func TestBrokenState(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, stateFile), []byte("{"), 0o644)
	if s, err := LoadState(dir); err != nil || s.Files != nil {
		t.Fatalf("%+v %v", s, err)
	}
}
