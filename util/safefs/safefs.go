// Package safefs 將檔案操作限制在單一資料夾內，並以原子替換寫入。
package safefs

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

var (
	// ErrConflict 表示檔案在讀取後被改過。
	ErrConflict = errors.New("檔案已被其他程式修改")
	// ErrPath 表示路徑不合法或指向資料夾外。
	ErrPath = errors.New("路徑不合法")
)

const tempPrefix = ".safefs-tmp-"

// Version 是檔案內容的雜湊，用來偵測外部修改。
type Version string

// VersionOf 計算內容的版本。
func VersionOf(data []byte) Version {
	sum := sha256.Sum256(data)
	return Version(hex.EncodeToString(sum[:]))
}

// Dir 是受限的根目錄。路徑一律用斜線分隔的相對路徑。
type Dir struct {
	root *os.Root
	mu   sync.Mutex // 讓「核對版本＋替換」在程式內不交錯
}

// Open 開啟既有資料夾。
func Open(dir string) (*Dir, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &Dir{root: root}, nil
}

// Close 釋放資料夾。
func (d *Dir) Close() error { return d.root.Close() }

// FS 提供唯讀檢視。
func (d *Dir) FS() fs.FS { return d.root.FS() }

// Read 讀取一般檔案，不跟隨符號連結。
func (d *Dir) Read(name string) ([]byte, Version, error) {
	if err := d.regular(name); err != nil {
		return nil, "", err
	}
	data, err := d.root.ReadFile(filepath.FromSlash(name))
	if err != nil {
		return nil, "", err
	}
	return data, VersionOf(data), nil
}

// Replace 在版本仍為 base 時替換既有檔案，否則回傳 ErrConflict。
func (d *Dir) Replace(name string, data []byte, base Version) (Version, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if err := d.check(name, base); err != nil {
		return "", err
	}
	info, err := d.root.Lstat(filepath.FromSlash(name))
	if err != nil {
		return "", err
	}
	tmp, err := d.writeTemp(path.Dir(name), data, info.Mode().Perm())
	if err != nil {
		return "", err
	}
	// 暫存檔寫完後再核對一次，縮短與外部程式的競爭時間。
	if err := d.check(name, base); err != nil {
		return "", errors.Join(err, d.root.Remove(tmp))
	}
	if err := d.root.Rename(tmp, filepath.FromSlash(name)); err != nil {
		return "", errors.Join(err, d.root.Remove(tmp))
	}
	return VersionOf(data), d.syncDir(path.Dir(name))
}

// Create 建立新檔與所需的上層資料夾，已存在時回傳 fs.ErrExist。
func (d *Dir) Create(name string, data []byte) (Version, error) {
	if !valid(name) {
		return "", fmt.Errorf("%w：%s", ErrPath, name)
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	dst := filepath.FromSlash(name)
	if err := d.root.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	tmp, err := d.writeTemp(path.Dir(name), data, 0o644)
	if err != nil {
		return "", err
	}
	if err := d.publish(tmp, dst); err != nil {
		return "", errors.Join(err, d.root.Remove(tmp))
	}
	return VersionOf(data), d.syncDir(path.Dir(name))
}

// Move 搬移檔案並建立所需的上層資料夾，目標已存在時回傳 fs.ErrExist。
func (d *Dir) Move(from, to string) error {
	if !valid(to) {
		return fmt.Errorf("%w：%s", ErrPath, to)
	}
	if err := d.regular(from); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	dst := filepath.FromSlash(to)
	if err := d.root.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return d.publish(filepath.FromSlash(from), dst)
}

// publish 把暫存檔變成新檔，不覆蓋既有檔案。
func (d *Dir) publish(tmp, dst string) error {
	err := d.root.Link(tmp, dst)
	if err == nil {
		return d.root.Remove(tmp)
	}
	if errors.Is(err, fs.ErrExist) {
		return err
	}
	// 部分檔案系統不支援硬連結，改為檢查後更名。
	if _, statErr := d.root.Lstat(dst); statErr == nil {
		return &fs.PathError{Op: "create", Path: dst, Err: fs.ErrExist}
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return statErr
	}
	return d.root.Rename(tmp, dst)
}

func (d *Dir) check(name string, base Version) error {
	_, now, err := d.Read(name)
	if err != nil {
		return err
	}
	if now != base {
		return fmt.Errorf("%w：%s", ErrConflict, name)
	}
	return nil
}

func (d *Dir) regular(name string) error {
	if !valid(name) {
		return fmt.Errorf("%w：%s", ErrPath, name)
	}
	info, err := d.root.Lstat(filepath.FromSlash(name))
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w：%s 不是一般檔案", ErrPath, name)
	}
	return nil
}

func (d *Dir) writeTemp(dir string, data []byte, perm fs.FileMode) (string, error) {
	name := filepath.Join(filepath.FromSlash(dir), tempPrefix+rand.Text())
	f, err := d.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return "", errors.Join(err, d.root.Remove(name))
	}
	return name, nil
}

// syncDir 讓更名結果落盤。Windows 不支援同步目錄。
func (d *Dir) syncDir(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	f, err := d.root.Open(filepath.FromSlash(dir))
	if err != nil {
		return err
	}
	defer f.Close()
	// 檔案已替換完成，不支援目錄同步的檔案系統不視為失敗。
	_ = f.Sync()
	return nil
}

func valid(name string) bool {
	return fs.ValidPath(name) && name != "." && !strings.ContainsAny(name, "\\\x00")
}

// IsTemp 判斷是否為寫入中斷留下的暫存檔。
func IsTemp(name string) bool { return strings.HasPrefix(path.Base(name), tempPrefix) }
