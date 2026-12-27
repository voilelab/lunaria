package motion

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Folder 是建議放動畫的資料夾。其他位置的動畫也會讀取，但只有這裡會回報壞掉的 JSON。
const Folder = "動畫"

const maxSize = 1 << 20 // 動畫不會這麼大，略過其他用途的大型 JSON

// Problem 是掃描時發現的問題。
type Problem struct {
	Path string
	Err  error
}

// Library 是一個檔案系統中的動畫，以 ID 查詢。
type Library struct {
	files fs.FS
	paths map[string][]string
}

// Scan 找出所有動畫。個別檔案的問題不影響其他動畫。
func Scan(files fs.FS) (*Library, []Problem) {
	l := &Library{files: files, paths: map[string][]string{}}
	var problems []Problem
	_ = fs.WalkDir(files, ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil { // 無法讀取的資料夾由呼叫端的掃描回報
			if e != nil && e.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if p != "." && strings.HasPrefix(e.Name(), ".") {
			if e.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !e.Type().IsRegular() || !strings.EqualFold(path.Ext(p), ".json") {
			return nil
		}
		m, err := l.read(p)
		switch {
		case err == nil:
			l.paths[m.ID] = append(l.paths[m.ID], p)
		case errors.Is(err, errOther):
		case strings.HasPrefix(p, Folder+"/") || errors.Is(err, ErrNewer):
			problems = append(problems, Problem{p, err})
		}
		return nil
	})
	for id, list := range l.paths {
		if len(list) > 1 {
			for _, p := range list {
				problems = append(problems, Problem{p, fmt.Errorf("%w：%s", ErrDuplicateID, id)})
			}
		}
	}
	slices.SortFunc(problems, func(a, b Problem) int { return strings.Compare(a.Path, b.Path) })
	return l, problems
}

func (l *Library) read(p string) (*Motion, error) {
	info, err := fs.Stat(l.files, p)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxSize {
		return nil, errOther
	}
	data, err := fs.ReadFile(l.files, p)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Get 讀取動畫目前的內容。nil 的 Library 視為沒有任何動畫。
func (l *Library) Get(id string) (*Motion, error) {
	if l == nil {
		return nil, fmt.Errorf("%w：%s", ErrNotFound, id)
	}
	switch list := l.paths[id]; len(list) {
	case 0:
		return nil, fmt.Errorf("%w：%s", ErrNotFound, id)
	case 1:
		m, err := l.read(list[0])
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, errOther) || err == nil && m.ID != id {
			return nil, fmt.Errorf("%w：%s", ErrNotFound, id) // 掃描後被移走或改掉
		}
		return m, err
	default:
		return nil, fmt.Errorf("%w：%s", ErrDuplicateID, id)
	}
}

// Source 是一個動畫可用的版本。
type Source struct {
	Custom  *Motion // 使用者的版本，沒有或有誤時為 nil
	Builtin *Motion // 內建版本，沒有時為 nil
	Problem error   // 使用者的版本無法使用的原因
}

// Find 同時查詢使用者與內建的動畫，兩者都不能用時回傳錯誤。
func Find(id string, custom, builtin *Library) (Source, error) {
	var s Source
	var err error
	if s.Custom, err = custom.Get(id); err != nil && !errors.Is(err, ErrNotFound) {
		s.Problem = err
	}
	if s.Builtin, err = builtin.Get(id); err != nil && s.Custom == nil {
		return s, errors.Join(s.Problem, err)
	}
	return s, nil
}
