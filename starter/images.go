//go:build !js

package starter

import (
	"embed"
	"io/fs"
	"os"
)

//go:embed Lunaria-Vault/牌組/*/牌圖
var images embed.FS

func imageFS() (fs.FS, error) { return fs.Sub(images, FolderName) }

func addImages(vault string) error {
	src, err := imageFS()
	if err != nil {
		return err
	}
	return os.CopyFS(vault, src)
}
