package remote

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const (
	manifest = `{"schema":1,"id":"example","title":"範例"}`
	rule     = "---\nschema: 1\nkind: rule\nid: r\ntitle: 規則\ninclude_keys: [fool]\n---\n\n![](<圖/底 圖.png>)\n"
	png      = "\x89PNG\r\n\x1a\n"
	commit   = "0123456789abcdef0123456789abcdef01234567"
)

func TestParseGitHub(t *testing.T) {
	for address, want := range map[string]struct {
		r    repo
		file string
	}{
		"https://github.com/o/r":                            {repo{"o", "r", "HEAD", ""}, ""},
		"https://github.com/o/r.git/":                       {repo{"o", "r", "HEAD", ""}, ""},
		"https://github.com/o/r/tree/dev/課程/一":              {repo{"o", "r", "dev", "課程/一"}, ""},
		"https://github.com/o/r/archive/refs/heads/a/b.zip": {repo{"o", "r", "a/b", ""}, ""},
		"https://github.com/o/r/blob/main/dist/p.zip":       {repo{"o", "r", "main", ""}, "dist/p.zip"},
		"https://github.com/o/r/releases/download/1/p.zip":  {},
		"https://github.com/o":                              {},
		"https://example.com/o/r":                           {},
	} {
		u, err := url.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		r, file := parseGitHub(u)
		if r == nil {
			r = &repo{}
		}
		if *r != want.r || file != want.file {
			t.Errorf("%s：%+v %q", address, *r, file)
		}
	}
}

func TestNormalize(t *testing.T) {
	if got, err := Normalize(" github.com/o/r#readme "); err != nil || got != "https://github.com/o/r" {
		t.Errorf("%q %v", got, err)
	}
	for _, bad := range []string{"", "http://example.com/a.zip", "file:///etc/passwd", "https://user:pass@example.com/"} {
		if got, err := Normalize(bad); err == nil {
			t.Errorf("%q 應該失敗：%q", bad, got)
		}
	}
}

func TestOpen(t *testing.T) {
	files := map[string]string{"課程/lunaria-pack.json": manifest, "課程/規則.md": rule, "課程/圖/底 圖.png": png, "課程/沒用到.png": png, "README.md": "x"}
	isDown := true // 第一次先失敗，確認會重試
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/o/r/commits/main", func(w http.ResponseWriter, _ *http.Request) {
		if isDown {
			isDown = false
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(commit))
	})
	mux.HandleFunc("/repos/o/r/git/trees/"+commit, func(w http.ResponseWriter, _ *http.Request) {
		tree := []map[string]any{{"path": "課程/連結.md", "mode": "120000", "type": "blob"}}
		for p, text := range files {
			tree = append(tree, map[string]any{"path": p, "mode": "100644", "type": "blob", "size": len(text)})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"tree": tree})
	})
	mux.HandleFunc("/repos/o/limited/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) })
	for p, text := range files {
		mux.HandleFunc((&url.URL{Path: "/o/r/" + commit + "/" + p}).EscapedPath(), func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(text)) })
	}
	mux.HandleFunc("/p.zip", func(w http.ResponseWriter, _ *http.Request) {
		var out bytes.Buffer
		z := zip.NewWriter(&out)
		for p, text := range files {
			f, _ := z.Create(p)
			_, _ = f.Write([]byte(text))
		}
		_ = z.Close()
		_, _ = w.Write(out.Bytes())
	})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "沒用到") {
			t.Error("不該下載沒用到的圖片")
		}
		mux.ServeHTTP(w, r)
	}))
	defer server.Close()
	c := &Client{server.Client(), server.URL, server.URL}

	for address, stamp := range map[string]string{"https://github.com/o/r/tree/main/課程": commit + "/課程", server.URL + "/p.zip": ""} {
		p, err := c.Open(t.Context(), address)
		if err != nil || stamp != "" && p.Stamp != stamp || p.Stamp == "" {
			t.Fatalf("%s：%+v %v", address, p, err)
		}
		for range 2 { // 放掉內容後可以重新下載
			s, err := p.Read(t.Context())
			if err != nil || s.ID != "example" || s.Stamp != p.Stamp || len(s.Problems) > 0 || len(s.Items()) != 2 {
				t.Fatalf("%s：%+v %v", address, s, err)
			}
		}
	}
	for address, want := range map[string]string{
		"https://github.com/o/none":    "找不到",
		"https://github.com/o/limited": "一小時後",
		server.URL + "/none.zip":       "找不到",
	} {
		if _, err := c.Open(t.Context(), address); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s：%v", address, err)
		}
	}
}
