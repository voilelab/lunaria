package lunavault

import (
	"fmt"
	"io/fs"
	"strings"
)

// IsSynced 判斷檔案是否屬於 Vault 內容。隱藏的檔案與資料夾不算，管理資料除外。
func IsSynced(p string) bool {
	p = strings.TrimPrefix(p, StateFolder+"/")
	return fs.ValidPath(p) && !strings.HasPrefix(p, ".") && !strings.Contains(p, "/.")
}

// Files 列出屬於 Vault 內容的所有檔案。任何資料夾無法讀取時失敗，避免誤判為已刪除。
func (v *Vault) Files() ([]string, error) {
	var out []string
	err := fs.WalkDir(v.dir.FS(), ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			if p != "." && p != StateFolder && !IsSynced(p) {
				return fs.SkipDir
			}
			return nil
		}
		if e.Type().IsRegular() && IsSynced(p) {
			out = append(out, p)
		}
		return nil
	})
	return out, err
}

// ReadFile 讀取任意檔案的原文。
func (v *Vault) ReadFile(p string) ([]byte, Version, error) { return v.dir.Read(p) }

// CreateFile 新增任意檔案，已存在時回傳 fs.ErrExist。完成一批後應 Rescan。
func (v *Vault) CreateFile(p string, data []byte) error {
	_, err := v.dir.Create(p, data)
	return err
}

// ReplaceFile 取代任意檔案，已不是 base 版本時回傳 ErrConflict。完成一批後應 Rescan。
// backup 為 true 時先在 .trash 留一份舊內容。
func (v *Vault) ReplaceFile(p string, base Version, data []byte, backup bool) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if backup {
		old, err := v.readBase(p, base)
		if err != nil {
			return err
		}
		if _, err := v.dir.Create(trashPath(p), old); err != nil {
			return err
		}
	}
	_, err := v.dir.Replace(p, data, base)
	return err
}

// TrashFile 把任意檔案移到 .trash，已不是 base 版本時回傳 ErrConflict。完成一批後應 Rescan。
func (v *Vault) TrashFile(p string, base Version) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, err := v.readBase(p, base); err != nil {
		return err
	}
	return v.dir.Move(p, trashPath(p))
}

func (v *Vault) readBase(p string, base Version) ([]byte, error) {
	data, now, err := v.dir.Read(p)
	if err == nil && now != base {
		err = fmt.Errorf("%w：%s", ErrConflict, p)
	}
	return data, err
}
