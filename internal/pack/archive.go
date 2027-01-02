package pack

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/voilelab/lunaria/lunavault"
)

// MaxArchive 是壓縮檔的大小上限。
const MaxArchive = maxImageTotal

// ReadArchive 讀取並檢查 zip 或 tar.gz 裡的內容包，可以多包一層資料夾。內容視為不可信。
func ReadArchive(data []byte) (*Source, error) {
	if len(data) > MaxArchive {
		return nil, fmt.Errorf("壓縮檔超過 %d MB", MaxArchive>>20)
	}
	if bytes.HasPrefix(data, []byte{0x1f, 0x8b}) {
		var err error
		if data, err = tarToZip(data); err != nil {
			return nil, err
		}
	}
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) { // 以 fs.FS 讀取，不會碰到外面
		return nil, errors.New("這不是 zip 或 tar.gz 檔，或檔案已損壞")
	}
	for _, f := range r.File {
		if f.Flags&1 != 0 {
			return nil, errors.New("不支援有密碼的 zip 檔")
		}
		if !utf8.ValidString(f.Name) {
			return nil, errors.New("壓縮檔的檔名不是 UTF-8，請換一個壓縮程式")
		}
	}
	files, err := packRoot(r)
	if err != nil {
		return nil, err
	}
	return read(files)
}

// tarToZip 把 tar.gz 換成不壓縮的 zip，只留內容包用得到的檔案。
func tarToZip(data []byte) ([]byte, error) {
	broken := errors.New("tar.gz 檔已損壞")
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, broken
	}
	const limit = maxImageTotal + maxNoteTotal
	rest := &io.LimitedReader{R: gz, N: limit + 1} // 解壓後的大小
	r := tar.NewReader(rest)
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if rest.N <= 0 {
			return nil, errors.New("壓縮檔的內容太多")
		}
		if err != nil {
			return nil, broken
		}
		name := path.Clean(h.Name)
		if h.Typeflag != tar.TypeReg || !fs.ValidPath(name) && utf8.ValidString(name) { // 跳過連結與外面的路徑
			continue
		}
		if path.Base(name) != ManifestFile && !strings.EqualFold(path.Ext(name), ".md") && !lunavault.IsImage(name) {
			continue
		}
		f, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			return nil, err
		}
		if n, err := io.Copy(f, io.LimitReader(r, limit)); err != nil || n != h.Size {
			return nil, broken
		}
		if out.Len() > limit { // 稀疏檔展開後可能更大
			return nil, errors.New("壓縮檔的內容太多")
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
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
