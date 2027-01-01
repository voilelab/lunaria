package starter

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/voilelab/lunaria/internal/pack"
	"github.com/voilelab/lunaria/lunavault"
	"github.com/voilelab/lunaria/util/safefs"
)

// PackID 是預設內容的內容包 ID，匯入的內容包不能使用。
const PackID = "lunaria"

// 各版預設內容的物件與雜湊。改了內容後執行 go test ./starter -update 產生下一版。
//
//go:embed revisions/*.json
var revisions embed.FS

// firstRevision 是開始記錄前的內容，既有 Vault 以它為比對起點，所以不能修改。
const firstRevision = 1

func revisionItems(n int) ([]pack.Item, error) {
	data, err := fs.ReadFile(revisions, fmt.Sprintf("revisions/%d.json", n))
	if err != nil {
		return nil, err
	}
	var items []pack.Item
	return items, json.Unmarshal(data, &items)
}

// revision 是目前內容的序號，由 1 起連續編號。
func revision() (int, error) {
	list, err := fs.ReadDir(revisions, "revisions")
	return len(list), err
}

func manifest(revision int) pack.Manifest {
	return pack.Manifest{Schema: 1, ID: PackID, Title: "Lunaria 預設內容", Revision: revision}
}

// Pack 讀取預設內容中可以更新的部分：儀式、牌組、牌陣與選牌規則。
var Pack = sync.OnceValues(func() (*pack.Source, error) {
	n, err := revision()
	if err != nil {
		return nil, err
	}
	items, err := revisionItems(n)
	if err != nil {
		return nil, err
	}
	notes, err := fs.Sub(files, FolderName)
	if err != nil {
		return nil, err
	}
	images, err := imageFS()
	if err != nil {
		return nil, err
	}
	return pack.ReadBuiltin(manifest(n), notes, items, images)
})

// Adopt 讓既有 Vault 之後能更新預設內容。已有紀錄時不做任何事。
func Adopt(v *lunavault.Vault) error {
	s, err := Pack()
	if err != nil {
		return err
	}
	items, err := revisionItems(firstRevision)
	if err != nil {
		return err
	}
	return s.Adopt(v, firstRevision, items)
}

// record 在建立中的 Vault 寫入紀錄。
func record(vault string) error {
	s, err := Pack()
	if err != nil {
		return err
	}
	return s.Record(func(name string, data []byte) error {
		p := filepath.Join(vault, lunavault.StateFolder, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		return os.WriteFile(p, data, 0o644)
	})
}

// Versions 是各版預設內容的雜湊，用來判斷檔案是否未經修改。
var Versions = sync.OnceValues(func() (map[lunavault.Version]bool, error) {
	out := map[lunavault.Version]bool{}
	n, err := revision()
	if err != nil {
		return nil, err
	}
	for i := range n {
		items, err := revisionItems(i + 1)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			out[item.Version] = true
		}
	}
	// 日誌範例、說明等不在內容包裡的檔案
	err = fs.WalkDir(files, ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		data, err := files.ReadFile(p)
		out[safefs.VersionOf(data)] = true
		return err
	})
	return out, err
})
