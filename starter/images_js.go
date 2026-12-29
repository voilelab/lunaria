package starter

import (
	"io/fs"
	"os"
	"path/filepath"
)

const imageDir = "/tmp/starter" // 與 frontend/src/web/files.ts 一致

func imageFS() (fs.FS, error) { return os.DirFS(imageDir), nil }

// 牌圖不內嵌，由前端提供，讀取時才下載。連結不會讀取內容。
func addImages(vault string) error {
	return filepath.WalkDir(imageDir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(imageDir, p)
		if err != nil {
			return err
		}
		target := filepath.Join(vault, rel)
		if e.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return os.Link(p, target)
	})
}
