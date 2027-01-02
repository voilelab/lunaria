package pack

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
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

func tarOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var out bytes.Buffer
	gz := gzip.NewWriter(&out)
	w := tar.NewWriter(gz)
	err := w.WriteHeader(&tar.Header{Name: "連結.md", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	for name, text := range files {
		err = errors.Join(err, w.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(text))}))
		_, writeErr := w.Write([]byte(text))
		err = errors.Join(err, writeErr)
	}
	if err = errors.Join(err, w.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestReadArchive(t *testing.T) {
	for _, root := range []string{"", "課程-main/", "./"} {
		files := map[string]string{
			root + ManifestFile: zipManifest, root + "規則.md": zipRule, root + "圖/底圖.png": "\x89PNG\r\n\x1a\n",
			"__MACOSX/._規則.md": "x", "../外面.md": "x",
		}
		for name, data := range map[string][]byte{"zip": zipOf(t, files), "tar.gz": tarOf(t, files)} {
			if name == "zip" && root == "./" { // 只有 tar 常見這種寫法
				continue
			}
			s, err := ReadArchive(data)
			if err != nil || len(s.notes) != 1 || len(s.images) != 1 || len(s.Problems) > 0 || s.ID != "example" {
				t.Errorf("%s %q：%+v %v", name, root, s, err)
			}
		}
	}
}

func TestReadArchiveRejects(t *testing.T) {
	locked := zipOf(t, map[string]string{ManifestFile: zipManifest})
	locked[bytes.Index(locked, []byte("PK\x01\x02"))+8] |= 1
	// 竄改標示的大小，內容其實更大
	bomb := zipOf(t, map[string]string{ManifestFile: zipManifest + strings.Repeat(" ", 2<<20)})
	size := bytes.Index(bomb, []byte("PK\x01\x02")) + 24
	copy(bomb[size:], []byte{10, 0, 0, 0})
	for name, data := range map[string][]byte{
		"不是壓縮檔":     []byte("x"),
		"tar.gz 損壞": tarOf(t, map[string]string{ManifestFile: zipManifest})[:40],
		"有密碼":       locked,
		"大小不實":      bomb,
		"檔名編碼":      zipOf(t, map[string]string{ManifestFile: zipManifest, "\xb3\x57.md": zipRule}),
		"多個內容包":     zipOf(t, map[string]string{"a/" + ManifestFile: zipManifest, "b/" + ManifestFile: zipManifest}),
	} {
		if s, err := ReadArchive(data); err == nil {
			t.Errorf("%s 應該失敗：%+v", name, s)
		}
	}
	if _, err := ReadArchive(zipOf(t, map[string]string{"a.md": zipRule})); !errors.Is(err, ErrNotPack) {
		t.Errorf("得到 %v", err)
	}
}
