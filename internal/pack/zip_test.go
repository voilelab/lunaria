package pack

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"
)

const (
	zipManifest = `{"schema":1,"id":"example","title":"範例"}`
	zipRule     = "---\nschema: 1\nkind: rule\nid: r\ntitle: 規則\ninclude_keys: [fool]\n---\n\n![](圖/底圖.png)\n"
)

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for name, text := range files {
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

func TestReadZip(t *testing.T) {
	for _, root := range []string{"", "課程-main/"} {
		s, err := ReadZip(zipOf(t, map[string]string{
			root + ManifestFile: zipManifest, root + "規則.md": zipRule, root + "圖/底圖.png": "\x89PNG\r\n\x1a\n",
			"__MACOSX/" + root + "._規則.md": "x", "../外面.md": zipRule,
		}))
		if err != nil || len(s.notes) == 0 || len(s.images) != 1 || s.ID != "example" {
			t.Fatalf("%q：%+v %v", root, s, err)
		}
	}
}

func TestReadZipRejects(t *testing.T) {
	locked := zipOf(t, map[string]string{ManifestFile: zipManifest})
	locked[bytes.Index(locked, []byte("PK\x01\x02"))+8] |= 1
	// 竄改標示的大小，內容其實更大
	bomb := zipOf(t, map[string]string{ManifestFile: zipManifest + strings.Repeat(" ", 2<<20)})
	size := bytes.Index(bomb, []byte("PK\x01\x02")) + 24
	copy(bomb[size:], []byte{10, 0, 0, 0})
	for name, data := range map[string][]byte{
		"不是 zip": []byte("x"),
		"有密碼":    locked,
		"大小不實":   bomb,
		"檔名編碼":   zipOf(t, map[string]string{ManifestFile: zipManifest, "\xb3\x57.md": zipRule}),
		"多個內容包":  zipOf(t, map[string]string{"a/" + ManifestFile: zipManifest, "b/" + ManifestFile: zipManifest}),
	} {
		if s, err := ReadZip(data); err == nil {
			t.Errorf("%s 應該失敗：%+v", name, s)
		}
	}
	if _, err := ReadZip(zipOf(t, map[string]string{"a.md": zipRule})); !errors.Is(err, ErrNotPack) {
		t.Errorf("得到 %v", err)
	}
}
