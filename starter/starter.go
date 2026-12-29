// Package starter 內嵌初始 Vault。
package starter

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/voilelab/lunaria/motion"
)

// FolderName 是新 Vault 的資料夾名稱。
const FolderName = "Lunaria-Vault"

// 牌圖另外處理，見 addImages。檔名不能含「・」「（）」等 go:embed 不接受的字元。
//
//go:embed Lunaria-Vault/*.md Lunaria-Vault/儀式 Lunaria-Vault/動畫 Lunaria-Vault/日誌 Lunaria-Vault/牌陣
//go:embed Lunaria-Vault/範本 Lunaria-Vault/設定 Lunaria-Vault/選牌規則
//go:embed Lunaria-Vault/牌組/*/*.md Lunaria-Vault/牌組/*/*/*.md
var files embed.FS

// Motions 回傳內建的講解動畫。
var Motions = sync.OnceValue(func() *motion.Library {
	vault, err := fs.Sub(files, FolderName)
	if err != nil {
		return nil // FolderName 是合法路徑，不會發生
	}
	l, _ := motion.Scan(vault)
	return l
})

// Create 在 parent 內建立新 Vault 並回傳路徑。目標已存在時不會覆蓋。
func Create(parent string) (_ string, err error) {
	target := filepath.Join(parent, FolderName)
	if _, err := os.Lstat(target); err == nil {
		return "", fmt.Errorf("%s 已存在：%w", target, fs.ErrExist)
	}
	vault, err := fs.Sub(files, FolderName)
	if err != nil {
		return "", err
	}
	// 先複製到暫存資料夾，完成後才更名，避免留下半套 Vault。
	tmp, err := os.MkdirTemp(parent, ".lunaria-vault-")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(tmp))
		}
	}()
	if err := os.CopyFS(tmp, vault); err != nil {
		return "", err
	}
	if err := addImages(tmp); err != nil {
		return "", err
	}
	if err := record(tmp); err != nil {
		return "", err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return "", err
	}
	return target, os.Rename(tmp, target)
}
