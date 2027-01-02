package remote

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	for address, want := range map[string]string{
		" example.com/a.tar.gz#x ":                         "https://example.com/a.tar.gz",
		"https://github.com/o/r/blob/main/課程/p.zip":        "https://raw.githubusercontent.com/o/r/main/%E8%AA%B2%E7%A8%8B/p.zip",
		"https://github.com/o/r/raw/refs/heads/main/p.zip": "https://raw.githubusercontent.com/o/r/refs/heads/main/p.zip",
		"https://github.com/o/r/releases/download/1/p.zip": "https://github.com/o/r/releases/download/1/p.zip",
	} {
		if got, err := Normalize(address); err != nil || got != want {
			t.Errorf("%s：%q %v", address, got, err)
		}
	}
	for _, bad := range []string{"", "http://example.com/a.zip", "file:///etc/passwd", "https://user:pass@example.com/", "github.com/o/r", "https://github.com/o/r/tree/main/a"} {
		if got, err := Normalize(bad); err == nil {
			t.Errorf("%q 應該失敗：%q", bad, got)
		}
	}
}

func TestFetch(t *testing.T) {
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for name, text := range map[string]string{
		"lunaria-pack.json": `{"schema":1,"id":"example","title":"範例"}`,
		"規則.md":             "---\nschema: 1\nkind: rule\nid: r\ntitle: 規則\ninclude_keys: [fool]\n---\n",
	} {
		f, err := z.Create(name)
		if err == nil {
			_, err = f.Write([]byte(text))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	isDown := true // 第一次先失敗，確認會重試
	mux := http.NewServeMux()
	mux.HandleFunc("/p.zip", func(w http.ResponseWriter, _ *http.Request) {
		if isDown {
			isDown = false
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write(out.Bytes())
	})
	mux.HandleFunc("/page", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) })
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	if s, err := Fetch(t.Context(), server.Client(), server.URL+"/p.zip"); err != nil || s.ID != "example" || len(s.Items()) != 1 {
		t.Fatalf("%+v %v", s, err)
	}
	for p, want := range map[string]string{"/none.zip": "找不到", "/page": "不是 zip 或 tar.gz"} {
		if _, err := Fetch(t.Context(), server.Client(), server.URL+p); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s：%v", p, err)
		}
	}
}
