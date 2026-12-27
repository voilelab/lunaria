package motion

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const valid = `{"schema":1,"kind":"motion","id":"star","title":"五芒星","seconds":19,
"param":"direction","variants":{"east":{}},
"captions":[{"at":0,"text":"開始"}],
"layers":[{"type":"text","x":1,"y":2,"time":[0,46],"自訂":true}]}`

func TestParse(t *testing.T) {
	m, err := Parse([]byte(valid))
	if err != nil || m.ID != "star" || m.Title != "五芒星" || string(m.JSON) != valid {
		t.Fatalf("%+v %v", m, err)
	}
	for _, c := range []struct{ old, text, want string }{
		{`"id":"star",`, ``, "缺少 id"},
		{`"seconds":19`, `"seconds":0`, "seconds"},
		{`"seconds":19`, `"seconds":"19"`, "seconds 的型別錯誤"},
		{`"seconds":19`, `"seconds":19,"height":1000`, "height"},
		{`"variants":{"east":{}},`, ``, "variants"},
		{`"at":0,`, ``, "第 1 則說明"},
		{`"x":1,`, ``, "第 1 個元件缺少座標"},
		{`[0,46]`, `[46,0]`, "time"},
		{`"type":"text",`, ``, "type"},
	} {
		_, err := Parse([]byte(strings.Replace(valid, c.old, c.text, 1)))
		if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s → %v", c.want, err)
		}
	}
	if _, err := Parse([]byte(`{"schema":2,"kind":"motion","layers":"新格式"}`)); !errors.Is(err, ErrNewer) {
		t.Errorf("得到 %v", err)
	}
}

func file(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }

func TestLibrary(t *testing.T) {
	files := fstest.MapFS{
		"動畫/星.json":        file(valid),
		"動畫/壞.json":        file(`{`),
		"動畫/缺.json":        file(`{"kind":"motion","id":"x"}`),
		"其他/壞.json":        file(`{`),
		"其他/清單.json":       file(`[1]`),
		"其他/a.json":        file(strings.Replace(valid, "star", "dup", 1)),
		"其他/b.json":        file(strings.Replace(valid, "star", "dup", 1)),
		".obsidian/x.json": file(strings.Replace(valid, "star", "hidden", 1)),
	}
	l, problems := Scan(files)
	var paths []string
	for _, p := range problems {
		paths = append(paths, p.Path)
	}
	if want := []string{"其他/a.json", "其他/b.json", "動畫/壞.json", "動畫/缺.json"}; !slices.Equal(paths, want) {
		t.Fatalf("問題：%+v", problems)
	}
	if m, err := l.Get("star"); err != nil || m.ID != "star" {
		t.Fatalf("%+v %v", m, err)
	}
	for id, want := range map[string]error{"dup": ErrDuplicateID, "hidden": ErrNotFound, "x": ErrNotFound} {
		if _, err := l.Get(id); !errors.Is(err, want) {
			t.Errorf("%s 得到 %v", id, err)
		}
	}
	// 掃描後的修改直接生效
	files["動畫/星.json"] = file(strings.Replace(valid, "五芒星", "改過", 1))
	if m, _ := l.Get("star"); m == nil || m.Title != "改過" {
		t.Errorf("%+v", m)
	}
	delete(files, "動畫/星.json")
	if _, err := l.Get("star"); !errors.Is(err, ErrNotFound) {
		t.Errorf("得到 %v", err)
	}
}

func TestFind(t *testing.T) {
	files := fstest.MapFS{"動畫/a.json": file(valid)}
	custom, _ := Scan(files)
	builtin, _ := Scan(fstest.MapFS{"x.json": file(valid)})

	if s, err := Find("star", custom, builtin); err != nil || s.Custom == nil || s.Builtin == nil || s.Problem != nil {
		t.Fatalf("%+v %v", s, err)
	}
	if s, err := Find("star", nil, builtin); err != nil || s.Custom != nil || s.Problem != nil {
		t.Fatalf("沒有自訂版本：%+v %v", s, err)
	}
	files["動畫/a.json"] = file(strings.Replace(valid, `"seconds":19`, `"seconds":-1`, 1))
	if s, err := Find("star", custom, builtin); err != nil || s.Custom != nil || s.Builtin == nil || !errors.Is(s.Problem, ErrInvalid) {
		t.Fatalf("自訂版本有誤：%+v %v", s, err)
	}
	if _, err := Find("star", custom, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("沒有內建可用：%v", err)
	}
	if _, err := Find("none", custom, builtin); !errors.Is(err, ErrNotFound) {
		t.Fatalf("得到 %v", err)
	}
}
