package cloudsync

import (
	"cmp"
	"slices"
	"strings"

	"github.com/voilelab/lunaria/lunavault"
	"golang.org/x/text/unicode/norm"
)

type action int

const (
	actionNone action = iota
	// 依執行順序排列，先寫入再刪除，更名中斷時才不會少檔案
	actionDownload
	actionUpload
	actionTrashLocal
	actionDeleteRemote
	actionConflict
)

// decide 由三方的內容雜湊決定動作，空字串表示檔案不存在。
func decide(base, local, remote string) action {
	switch {
	case local == remote:
		return actionNone
	case local == base && remote == "":
		return actionTrashLocal
	case local == base:
		return actionDownload
	case remote == base && local == "":
		return actionDeleteRemote
	case remote == base:
		return actionUpload
	// 兩邊都變動，其中一邊刪除時保留有內容的
	case local == "":
		return actionDownload
	case remote == "":
		return actionUpload
	}
	return actionConflict
}

// key 讓大小寫或 Unicode 組合方式不同的路徑視為同一個檔案。
func key(p string) string { return strings.ToLower(norm.NFC.String(p)) }

type localFile struct {
	path    string
	version lunavault.Version
	hash    string
}

type change struct {
	key    string
	action action
	local  localFile
	remote File
	backup bool // 取代本機檔案前先留一份
}

func (c *change) path() string { return cmp.Or(c.local.path, c.remote.Path) }

// group 依 key 整理檔案。相同 key 有多個檔案時無法判斷對應，列為問題並排除。
func group[T any](list []T, path func(T) string, skip map[string]bool) (map[string]T, []Problem) {
	out := map[string]T{}
	var problems []Problem
	for _, f := range list {
		p := path(f)
		k := key(p)
		if old, ok := out[k]; ok {
			skip[k] = true
			problems = append(problems, Problem{p, "檔名與「" + path(old) + "」只差在大小寫或字元組合，無法同步"})
			continue
		}
		out[k] = f
	}
	return out, problems
}

// plan 比對全部檔案。內容已相同的直接更新紀錄。
func plan(files map[string]string, local map[string]localFile, remote map[string]File, skip map[string]bool, choices []Choice) []change {
	keys := map[string]bool{}
	for k := range files {
		keys[k] = true
	}
	for k := range local {
		keys[k] = true
	}
	for k := range remote {
		keys[k] = true
	}
	var out []change
	for k := range keys {
		if skip[k] {
			continue
		}
		c := change{key: k, local: local[k], remote: remote[k]}
		c.action = decide(files[k], c.local.hash, c.remote.Hash)
		switch c.action {
		case actionNone:
			if c.local.hash == "" {
				delete(files, k)
			} else {
				files[k] = c.local.hash
			}
			continue
		case actionConflict:
			c.resolve(choices)
		}
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b change) int {
		return cmp.Or(cmp.Compare(a.action, b.action), strings.Compare(a.key, b.key))
	})
	return out
}

// resolve 套用使用者的選擇。選擇後內容又變動時不採用。
func (c *change) resolve(choices []Choice) {
	if strings.HasPrefix(c.key, lunavault.StateFolder+"/") { // 管理資料不打擾使用者
		c.action, c.backup = actionDownload, true
		return
	}
	i := slices.IndexFunc(choices, func(x Choice) bool { return x.Conflict == c.conflict() })
	switch {
	case i < 0:
	case choices[i].KeepLocal:
		c.action = actionUpload
	default:
		c.action, c.backup = actionDownload, true
	}
}

func (c *change) conflict() Conflict { return Conflict{c.path(), c.local.hash, c.remote.Hash} }
