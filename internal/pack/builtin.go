package pack

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/voilelab/lunaria/lunavault"
	"github.com/voilelab/lunaria/util/safefs"
)

// ReadFS 讀取沒有說明檔的內容，並檢查引用的圖片。
func ReadFS(m Manifest, files fs.FS) (*Source, error) {
	s := &Source{Manifest: m}
	if err := s.scan(files, true); err != nil {
		return nil, err
	}
	return s, nil
}

// ReadBuiltin 讀取 App 內建的內容。圖片的版本取自 items，要寫入時才從 images 讀取，網頁版不必先下載。
func ReadBuiltin(m Manifest, notes fs.FS, items []Item, images fs.FS) (*Source, error) {
	s := &Source{Manifest: m}
	if err := s.scan(notes, false); err != nil {
		return nil, err
	}
	s.Ignored = nil // 日誌、偏好等只在建立 Vault 時提供
	for _, i := range items {
		if i.Kind == KindImage {
			s.images = append(s.images, image{i.Path, i.Version, func() ([]byte, error) { return fs.ReadFile(images, i.Path) }})
		}
	}
	return s, nil
}

// Items 列出來源的所有物件與版本。
func (s *Source) Items() []Item {
	out := make([]Item, 0, len(s.notes)+len(s.images))
	for _, n := range s.notes {
		out = append(out, Item{Ref: n.Ref, Title: n.Title, Version: safefs.VersionOf(n.data)})
	}
	for _, i := range s.images {
		out = append(out, Change{Ref: lunavault.Ref{Kind: KindImage, ID: i.path}, Title: path.Base(i.path), Path: i.path, image: &i}.item())
	}
	return out
}

// Record 產生全部內容都已匯入的紀錄，供建立新 Vault 時一起寫入。
func (s *Source) Record(write func(name string, data []byte) error) error {
	in := &Installed{Manifest: s.Manifest, Items: s.Items(), Handled: s.digest()}
	return s.record(in, write)
}

func (s *Source) record(in *Installed, write func(name string, data []byte) error) error {
	for _, n := range s.notes {
		if i, ok := in.find(n.Ref); ok && i.Version == safefs.VersionOf(n.data) {
			if err := write(basePath(in.ID, n.Ref), n.data); err != nil {
				return err
			}
		}
	}
	data, err := in.encode()
	if err != nil {
		return err
	}
	return write(installedName(in.ID), data)
}

// Adopt 替還沒有紀錄的 Vault 補上內建內容的紀錄，不動任何筆記。
// first 是開始記錄前的內容：之後比對時，不同的視為使用者改過，找不到的視為刪除過。
func (s *Source) Adopt(v *lunavault.Vault, revision int, first []Item) error {
	_, err := load(v, s.ID)
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	o, err := loadOthers(v, s.ID)
	if err != nil {
		return err
	}
	in := &Installed{Manifest: s.Manifest}
	in.Revision = revision
	if slices.Equal(first, s.Items()) {
		in.Handled = s.digest()
	}
	for _, i := range first {
		if o.owner(i.Ref, i.Path) != nil {
			in.Shared = append(in.Shared, i)
		} else {
			in.Items = append(in.Items, i)
		}
	}
	if err := s.record(in, v.WriteState); err != nil {
		return fmt.Errorf("無法記錄預設內容：%w", err)
	}
	return nil
}

func installedName(id string) string { return packsFolder + "/" + id + "/" + installedFile }

func (in *Installed) encode() ([]byte, error) {
	in.sort()
	data, err := json.MarshalIndent(in, "", "  ")
	return append(data, '\n'), err
}
