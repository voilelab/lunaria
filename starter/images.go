//go:build !js

package starter

import (
	"embed"
	"io/fs"
	"os"
)

//go:embed Lunaria-Vault/牌組/*/牌圖
var images embed.FS

func addImages(vault string) error {
	src, err := fs.Sub(images, FolderName)
	if err != nil {
		return err
	}
	return os.CopyFS(vault, src)
}
