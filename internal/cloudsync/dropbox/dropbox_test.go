package dropbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/voilelab/lunaria/internal/cloudsync"
	"github.com/voilelab/lunaria/lunavault"
)

// server 是假的 Dropbox，路徑不分大小寫，每頁只回傳兩筆。
type server struct {
	t       *testing.T
	entries map[string]entry // 以 path_lower 為鍵
	data    map[string][]byte
	rev     int
	pages   map[string][]entry
	// fail 先處理請求，回傳 true 表示已回應
	fail func(w http.ResponseWriter, endpoint string) bool
	hits int
}

func start(t *testing.T) (*server, *Client) {
	s := &server{t: t, entries: map[string]entry{}, data: map[string][]byte{}, pages: map[string][]entry{}}
	ts := httptest.NewServer(s)
	t.Cleanup(ts.Close)
	c := New("id", "token")
	c.apiURL, c.contentURL, c.firstRetry = ts.URL+"/api", ts.URL+"/content", time.Millisecond
	return s, c
}

func (s *server) put(p string, data []byte) {
	s.rev++
	for dir := path.Dir(p); dir != "/"; dir = path.Dir(dir) {
		if k := strings.ToLower(dir); s.entries[k].Tag == "" {
			s.entries[k] = entry{Tag: "folder", Name: path.Base(dir), PathLower: k}
		}
	}
	k := strings.ToLower(p)
	s.entries[k] = entry{"file", path.Base(p), k, fmt.Sprintf("%09x", s.rev), (&Client{}).Hash(data)}
	s.data[k] = data
}

func conflict(w http.ResponseWriter, summary string) {
	w.WriteHeader(http.StatusConflict)
	json.NewEncoder(w).Encode(map[string]string{"error_summary": summary + "/.."})
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.hits++
	_, endpoint, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if s.fail != nil && s.fail(w, endpoint) {
		return
	}
	if r.Header.Get("Authorization") != "Bearer token" {
		s.t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
	}
	body, _ := io.ReadAll(r.Body)
	raw := body
	if strings.HasPrefix(r.URL.Path, "/content/") {
		raw = []byte(r.Header.Get("Dropbox-API-Arg"))
		if bytes.ContainsFunc(raw, func(c rune) bool { return c >= 0x7f }) {
			s.t.Errorf("標頭含非 ASCII 字元：%s", raw)
		}
	}
	var arg struct {
		Path, Cursor string
		Recursive    bool
		ParentRev    string `json:"parent_rev"`
		Hash         string `json:"content_hash"`
		Mode         struct {
			Tag    string `json:".tag"`
			Update string
		}
	}
	if err := json.Unmarshal(raw, &arg); err != nil {
		s.t.Errorf("參數 %s：%v", raw, err)
	}
	k := strings.ToLower(arg.Path)
	old := s.entries[k]
	switch endpoint {
	case "files/list_folder":
		if !arg.Recursive {
			s.t.Error("沒有列出子資料夾")
		}
		var all []entry
		for _, e := range s.entries {
			all = append(all, e)
		}
		slices.SortFunc(all, func(a, b entry) int { return strings.Compare(b.PathLower, a.PathLower) })
		s.page(w, all)
	case "files/list_folder/continue":
		s.page(w, s.pages[arg.Cursor])
	case "files/download":
		if old.Tag != "file" {
			conflict(w, "path/not_found")
			return
		}
		w.Write(s.data[k])
	case "files/upload":
		switch {
		case old.Tag == "folder":
			conflict(w, "path/conflict/folder")
		case old.Rev != arg.Mode.Update:
			conflict(w, "path/conflict/file")
		case arg.Hash != (&Client{}).Hash(body):
			conflict(w, "content_hash_mismatch")
		default:
			s.put(arg.Path, body)
			w.Write([]byte("{}"))
		}
	case "files/delete_v2":
		switch {
		case old.Tag == "":
			conflict(w, "path_lookup/not_found")
		case old.Rev != arg.ParentRev:
			conflict(w, "path_write/conflict/file")
		default:
			delete(s.entries, k)
			w.Write([]byte("{}"))
		}
	default:
		s.t.Errorf("未知的端點 %s", endpoint)
	}
}

func (s *server) page(w http.ResponseWriter, all []entry) {
	n := min(2, len(all))
	cursor := fmt.Sprint(len(s.pages))
	s.pages[cursor] = all[n:]
	json.NewEncoder(w).Encode(map[string]any{"entries": all[:n], "cursor": cursor, "has_more": n < len(all)})
}

var ctx = context.Background()

func TestHash(t *testing.T) {
	c := &Client{}
	for _, tt := range []struct {
		size int
		want string
	}{
		{0, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{1, "bf5d3affb73efd2ec6c36ad3112dd933efed63c4e1cbffcfa88e2759c144f2d8"},
		{blockSize, "907a506cf5e706bda5c7a29b43c9c65d8344bd2fa2f22339b359c214812af5a1"},
		{blockSize + 1, "5f858b62ccd88447586305aec6fd53c96747cfebf527cbba129a6dfed47d9624"},
	} {
		if got := c.Hash(bytes.Repeat([]byte("a"), tt.size)); got != tt.want {
			t.Errorf("%d 位元組 = %s", tt.size, got)
		}
	}
}

func TestFiles(t *testing.T) {
	s, c := start(t)
	name := `日誌/2027/😀 "引號".md`
	if err := c.Upload(ctx, name, []byte("一"), ""); err != nil {
		t.Fatal(err)
	}
	s.put("/日誌/b.md", nil)
	s.put("/日誌/c.md", nil)
	list, err := c.List(ctx)
	if err != nil || len(list) != 3 {
		t.Fatalf("%v %v", list, err)
	}
	f := list[slices.IndexFunc(list, func(f cloudsync.File) bool { return f.Path == name })]
	if data, err := c.Download(ctx, f); err != nil || string(data) != "一" || c.Hash(data) != f.Hash {
		t.Fatalf("%s %v", data, err)
	}
	if err := c.Upload(ctx, name, []byte("二"), f.Rev); err != nil {
		t.Fatal(err)
	}
	for what, err := range map[string]error{
		"以舊版本取代": c.Upload(ctx, name, []byte("三"), f.Rev),
		"新增已存在的": c.Upload(ctx, name, []byte("三"), ""),
		"以舊版本刪除": c.Delete(ctx, f),
		"刪除不存在的": c.Delete(ctx, cloudsync.File{Path: "x.md", Rev: f.Rev}),
	} {
		if !errors.Is(err, cloudsync.ErrChanged) {
			t.Errorf("%s：%v", what, err)
		}
	}
	if err := c.Upload(ctx, "日誌", nil, ""); !errors.Is(err, cloudsync.ErrRejected) {
		t.Errorf("與資料夾同名：%v", err)
	}
}

func TestFolderCase(t *testing.T) {
	got := files([]entry{
		{"file", "B.md", "/dir/sub/b.md", "1", "h"},
		{"folder", "Sub", "/dir/sub", "", ""},
		{"folder", "Dir", "/dir", "", ""},
	})
	if len(got) != 1 || got[0].Path != "Dir/Sub/B.md" {
		t.Fatalf("%v", got)
	}
}

func TestFailures(t *testing.T) {
	reply := func(code int, header, body string) func(http.ResponseWriter, string) bool {
		return func(w http.ResponseWriter, _ string) bool {
			if header != "" {
				w.Header().Set("Retry-After", header)
			}
			w.WriteHeader(code)
			io.WriteString(w, body)
			return true
		}
	}
	for _, tt := range []struct {
		name, header, body string
		code               int
		want               error // nil 表示只要失敗
		hits               int
	}{
		{"授權過期", "", `{"error_summary":"expired_access_token/."}`, 401, cloudsync.ErrUnauthorized, 1},
		{"缺少權限", "", `{"error_summary":"missing_scope/."}`, 401, nil, 1},
		{"檔名不合規定", "", `{"error_summary":"path/disallowed_name/."}`, 409, cloudsync.ErrRejected, 1},
		{"空間不足", "", `{"error_summary":"path/insufficient_space/."}`, 409, nil, 1},
		{"參數錯誤", "", `bad`, 400, nil, 1},
		{"持續忙碌", "0", `{}`, 429, nil, attempts},
		{"要求等太久", "9999", `{}`, 429, nil, 1},
		{"標頭讀不到", "", `{"error":{"retry_after":9999}}`, 429, nil, 1},
		{"伺服器錯誤", "", ``, 503, nil, attempts},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, c := start(t)
			s.fail = reply(tt.code, tt.header, tt.body)
			err := c.Upload(ctx, "a.md", nil, "")
			if err == nil || tt.want != nil && !errors.Is(err, tt.want) || s.hits != tt.hits {
				t.Fatalf("%d 次，%v", s.hits, err)
			}
			if tt.want == nil && (errors.Is(err, cloudsync.ErrChanged) || errors.Is(err, cloudsync.ErrRejected)) {
				t.Fatalf("應中止同步：%v", err)
			}
		})
	}
}

func TestRetrySucceeds(t *testing.T) {
	s, c := start(t)
	s.fail = func(w http.ResponseWriter, _ string) bool {
		if s.hits > 2 {
			return false
		}
		w.WriteHeader(http.StatusTooManyRequests)
		return true
	}
	if err := c.Upload(ctx, "a.md", []byte("內容"), ""); err != nil || string(s.data["/a.md"]) != "內容" {
		t.Fatalf("%q %v", s.data, err)
	}
}

func TestCancelWhileWaiting(t *testing.T) {
	s, c := start(t)
	c.firstRetry = time.Hour
	ctx, cancel := context.WithCancel(ctx)
	s.fail = func(w http.ResponseWriter, _ string) bool {
		w.WriteHeader(http.StatusServiceUnavailable)
		time.AfterFunc(20*time.Millisecond, cancel)
		return true
	}
	if _, err := c.List(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSync(t *testing.T) {
	s, c := start(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "本機.md"), []byte("一"), 0o644)
	s.put("/雲端/B.md", []byte("二"))
	v, err := lunavault.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	o := cloudsync.Options{Vault: v, VaultPath: dir, Remote: c, StateDir: t.TempDir()}
	if r, err := cloudsync.Sync(ctx, o); err != nil || r.Uploaded != 1 || r.Downloaded != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	os.Remove(filepath.Join(dir, "本機.md"))
	delete(s.entries, "/雲端/b.md")
	if r, err := cloudsync.Sync(ctx, o); err != nil || r.Deleted != (cloudsync.Deletes{Local: 1, Remote: 1}) {
		t.Fatalf("%+v %v", r, err)
	}
}
