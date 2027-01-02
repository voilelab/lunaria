package pack

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"
)

// MaxArchive 是 zip 檔的大小上限。
const MaxArchive = maxImageTotal

// ReadZip 讀取並檢查 zip 檔裡的內容包，可以多包一層資料夾。內容視為不可信。
func ReadZip(data []byte) (*Source, error) {
	if len(data) > MaxArchive {
		return nil, fmt.Errorf("zip 檔超過 %d MB", MaxArchive>>20)
	}
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) { // 以 fs.FS 讀取，不會碰到外面
		return nil, errors.New("這不是 zip 檔，或檔案已損壞")
	}
	for _, f := range r.File {
		if f.Flags&1 != 0 {
			return nil, errors.New("不支援有密碼的 zip 檔")
		}
		if !utf8.ValidString(f.Name) {
			return nil, errors.New("zip 檔的檔名不是 UTF-8，請換一個壓縮程式")
		}
	}
	files, err := packRoot(r)
	if err != nil {
		return nil, err
	}
	return read(files)
}

// packRoot 找出說明檔所在的資料夾。
func packRoot(files fs.FS) (fs.FS, error) {
	if _, err := fs.Stat(files, ManifestFile); !errors.Is(err, fs.ErrNotExist) {
		return files, err
	}
	found, err := fs.Glob(files, "*/"+ManifestFile)
	if err != nil {
		return nil, err
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("%w：找不到 %s", ErrNotPack, ManifestFile)
	case 1:
		return fs.Sub(files, path.Dir(found[0]))
	}
	return nil, fmt.Errorf("裡面有多個內容包：%s", strings.Join(found, "、"))
}
