package desktop

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/voilelab/lunaria/internal/pack/remote"
)

func packZip(t *testing.T, key string) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for name, text := range map[string]string{
		"lunaria-pack.json": `{"schema":1,"id":"example","title":"範例"}`,
		"規則.md":             "---\nschema: 1\nkind: rule\nid: r\ntitle: 規則\ninclude_keys: [" + key + "]\n---\n",
	} {
		f, err := w.Create(name)
		if err == nil {
			_, err = f.Write([]byte(text))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestPackFromURL(t *testing.T) {
	data, requests := packZip(t, "fool"), 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = w.Write(data)
	}))
	defer server.Close()
	s := start(t, Options{ConfigDir: t.TempDir(), VaultPath: newVault(t, "a")})
	s.remote = remote.New(server.Client())
	address := server.URL + "/p.zip"
	if p, err := s.FetchPack(address, ""); err != nil || p.Plan == nil || p.Source != address || !p.CanRetry {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := s.ApplyPack(nil, nil); err != nil {
		t.Fatal(err)
	}
	if list, err := s.Packs(); err != nil || len(list) != 2 || list[1].Source != address || !list[1].IsURL {
		t.Fatalf("%+v %v", list, err)
	}

	expect := func(wantRequests int, want ...string) {
		t.Helper()
		requests = 0
		if got, err := s.PackUpdates(); err != nil || !slices.Equal(got, want) || requests != wantRequests {
			t.Fatalf("得到 %v %v，下載 %d 次", got, err, requests)
		}
	}
	later := func() { s.checks[address] = remoteCheck{at: time.Now().Add(-2 * checkInterval)} }
	expect(1)
	data = packZip(t, "star")
	expect(0) // 一小時內不重查
	later()
	expect(1, "example")
	expect(0, "example")
	if p, err := s.CheckPack("example"); err != nil || !p.Plan.HasChanges {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := s.ApplyPack(nil, nil); err != nil {
		t.Fatal(err)
	}
	expect(0)
	server.Close()
	later()
	expect(0) // 離線時不打擾
}

func TestPackFromZip(t *testing.T) {
	data := packZip(t, "fool")
	s := start(t, Options{ConfigDir: t.TempDir(), VaultPath: newVault(t, "a"), PickZip: func(string) (string, []byte, error) { return "課程.zip", data, nil }})
	if p, err := s.ChoosePackZip("other"); err == nil {
		t.Fatalf("不該接受別的內容包：%+v", p)
	}
	if p, err := s.ChoosePackZip(""); err != nil || p.Source != "課程.zip" || p.CanRetry {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := s.ApplyPack(nil, nil); err != nil {
		t.Fatal(err)
	}
	if list, err := s.Packs(); err != nil || len(list) != 2 || list[1].Source != "" {
		t.Fatalf("zip 不能當成來源：%+v %v", list, err)
	}
	data = nil
	if p, err := s.ChoosePackZip(""); err != nil || p != nil {
		t.Fatalf("取消：%+v %v", p, err)
	}
}
